package check

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// Checks that need the outside world. Each one skips with what it would have
// needed when the services are not enabled, so a run without network says "not
// checked" rather than "fine".

// --- things that simply have to resolve ------------------------------------

// rule: CC-CFG-012 report-resolvable
func reportResolvable(c Context) Result {
	report := strings.TrimSpace(c.Config.Report)
	if report == "" {
		return skip("no report identifier to resolve")
	}
	// The report has placeholder forms of its own, CC-CFG-013's, such as
	// zenodo.example; resolves leaves out the ones every field shares. The R
	// package still looks both up.
	if isDOIPlaceholder(report) {
		return placeholderLink(report)
	}
	if !strings.HasPrefix(report, "http") {
		return fail(fmt.Sprintf("'%s' is not a resolvable URL", report)).at(c.Config.Line("report"))
	}
	if !c.Services.Enabled() {
		return needsServices(RequiresService["CC-CFG-012"])
	}
	return c.Services.resolves(report).at(c.Config.Line("report"))
}

// rule: CC-MET-004 paper-reference-resolves
func paperReferenceResolves(c Context) Result {
	return paperResolves(c.Services, c.Config.Paper.Reference, c.Config.Line("paper.reference"))
}

// paperResolves is CC-MET-004 for a reference wherever it was written: the
// file's paper.reference, or the link an issue gives (`check ready`). line is
// where the answer points, 0 for nowhere in the file.
func paperResolves(services *Services, reference string, line int) Result {
	reference = strings.TrimSpace(reference)
	if reference == "" {
		return skip("no reference to resolve")
	}
	if !bareURL.MatchString(reference) {
		return skip("the reference is not a URL, so there is nothing to resolve")
	}
	if !services.Enabled() {
		return needsServices(RequiresService["CC-MET-004"])
	}
	return services.resolves(reference).at(line)
}

// rule: CC-MET-009 reference-other-resolves
func referenceOtherResolves(c Context) Result {
	if !c.Config.Paper.ReferenceOtherIsList || len(c.Config.Paper.ReferenceOther) == 0 {
		return skip("no reference-other sequence")
	}
	if !c.Services.Enabled() {
		return needsServices(RequiresService["CC-MET-009"])
	}

	var urls, paths []string
	for i, entry := range c.Config.Paper.ReferenceOther {
		entry = strings.TrimSpace(entry)
		if !bareURL.MatchString(entry) {
			// Not a URL is a finding about the form, CC-CFG-030's to report.
			continue
		}
		urls = append(urls, entry)
		paths = append(paths, referenceOtherPath(i))
	}
	if len(urls) == 0 {
		return skip("no reference-other entry is a URL, so there is nothing to resolve")
	}

	// The R package differs, deliberately not followed: its url_resolves fails
	// on a 403, 429 or 5xx, it passes when some entries could not be reached
	// as long as none failed, and it lists the URLs without their reasons.
	resolution := c.Services.resolveAll(urls)
	var lines []int
	for _, i := range resolution.failed {
		lines = append(lines, c.Config.Line(paths[i]))
	}
	return resolution.verdict("reference-other entries that do not resolve", lines,
		fmt.Sprintf("%d entry(s) resolve", resolution.resolved))
}

// rule: CC-MET-010 reference-other-openalex-copies
func referenceOtherOpenAlexCopies(c Context) Result {
	if c.Services.crossref() {
		return skip("only OpenAlex lists the copies of a work")
	}
	if c.Config.Paper.HasReferenceOther && !c.Config.Paper.ReferenceOtherIsList {
		return skip("reference-other is not a sequence, see CC-CFG-029")
	}
	work, result := workFor(c, "CC-MET-010")
	if result != nil {
		return *result
	}
	missing := missingReferenceOther(work.DOIs, c.Config.Paper.Reference, c.Config.Paper.ReferenceOther)
	if len(missing) == 0 {
		return pass("")
	}
	return fail("OpenAlex lists further DOIs of the work; if they are copies of it, add to reference-other: " +
		strings.Join(missing, ", "))
}

// missingReferenceOther is the DOIs a source lists for a work that neither the
// paper's reference nor reference-other names, as https://doi.org/ URLs in
// lower case. Only candidates: OpenAlex merges can be wrong, so a person
// decides.
//
// DOIs compare as DOIs, and one that differs from a reference only by a
// trailing version (`v2`) is the same copy - but is suggested as the source
// has it, because the version is part of some DOIs.
func missingReferenceOther(listed []string, reference string, other []string) []string {
	// As workFor reads the paper's reference, so a URL that carries a DOI
	// counts; and as OpenAlex and `reference-other` write one, bare.
	bare := func(reference string) string { return strings.ToLower(DOIIn(reference)) }
	key := func(reference string) string { return versionSuffix.ReplaceAllString(bare(reference), "") }
	named := map[string]bool{key(reference): true}
	for _, entry := range other {
		named[key(entry)] = true
	}
	var missing []string
	for _, doi := range listed {
		if k := key(doi); k != "" && !named[k] {
			named[k] = true
			missing = append(missing, "https://doi.org/"+bare(doi))
		}
	}
	return missing
}

// rule: CC-BUN-004 repository-reachable
func repositoryReachable(c Context) Result {
	if len(c.Config.Repository) == 0 {
		return skip("no repository recorded")
	}
	if !c.Services.Enabled() {
		return needsServices(RequiresService["CC-BUN-004"])
	}

	// A repository that answered 403 or 503 used to pass: only a 404 was
	// counted against it (chekhov#11).
	return c.Services.resolveAll(c.Config.Repository).verdict("repository(s) that do not answer",
		[]int{c.Config.Line("repository")}, strings.Join(c.Config.Repository, ", "))
}

// rule: CC-BUN-001 manifest-files-exist
//
// The specification is explicit about where to look: "The relative paths MUST
// be relative to the location of the codecheck.yml." A copy of an output under
// codecheck/outputs/ is what the R package archives after a check, not where
// the manifest says the file is, so it does not count here.
func manifestFilesExist(c Context) Result {
	if len(c.Config.Manifest) == 0 {
		return skip("no manifest to inspect")
	}
	if c.Bundle == nil {
		return skip("no bundle to look in")
	}

	var missing []string
	var lines []int
	looked := 0
	for _, item := range c.Config.Manifest {
		if item.File == "" {
			continue
		}
		looked++
		found, err := c.Bundle.Exists(item.File)
		if err != nil {
			return unanswered(err, "could not look in "+c.Bundle.Describe())
		}
		if !found {
			missing = append(missing, item.File)
			lines = append(lines, c.Config.Line(item.path+".file"))
		}
	}
	if len(missing) > 0 {
		return fail("manifest file(s) not where the configuration says: " + strings.Join(missing, ", ")).
			at(lines...)
	}
	// A manifest that declares a check without output files, see CC-CFG-005,
	// has nothing to look for, and an item with no file is CC-CFG-005's.
	if looked == 0 {
		return skip("no manifest files to look for")
	}
	return pass(fmt.Sprintf("%d manifest file(s) present", looked))
}

// --- ORCID -----------------------------------------------------------------

type orcidPerson struct {
	Name struct {
		GivenNames struct {
			Value string `json:"value"`
		} `json:"given-names"`
		FamilyName struct {
			Value string `json:"value"`
		} `json:"family-name"`
		CreditName struct {
			Value string `json:"value"`
		} `json:"credit-name"`
	} `json:"name"`
	// Emails and ResearcherURLs are read for a registration only: is there a
	// way to reach this person besides GitHub (codecheckers/chekhov#49).
	Emails struct {
		Email []struct {
			Email    string `json:"email"`
			Verified bool   `json:"verified"`
		} `json:"email"`
	} `json:"emails"`
	ResearcherURLs struct {
		ResearcherURL []struct {
			URL struct {
				Value string `json:"value"`
			} `json:"url"`
		} `json:"researcher-url"`
	} `json:"researcher-urls"`
}

// ORCIDProfile is what a codechecker's registration needs from an ORCID
// record: does it exist, and does it give a way to reach the person.
type ORCIDProfile struct {
	// Name is the given and family names; PublishedName the one the person
	// publishes under, when they set one. Either is empty when the record
	// keeps it private.
	Name, PublishedName string
	// Emails are the public addresses. ORCID answers no address both for a
	// person who has none and for one who keeps it private, and either way
	// there is none to reach them by.
	Emails []string
	// Unverified counts those of Emails ORCID has not verified: an address
	// nobody has confirmed belongs to the person, or works.
	Unverified int
	// Pages are the researcher's own links, where an address may be.
	Pages []string
}

// ORCIDProfile reads a public ORCID record. An identifier ORCID does not know
// is IsNotFound; any other error is ORCID not answering, which says nothing
// about the identifier.
func (s *Services) ORCIDProfile(ctx context.Context, orcid string) (ORCIDProfile, error) {
	if !s.Enabled() {
		return ORCIDProfile{}, fmt.Errorf("external services not enabled, this needs the ORCID API")
	}
	person, err := s.orcidPerson(ctx, orcid)
	if err != nil {
		return ORCIDProfile{}, err
	}
	profile := ORCIDProfile{Name: strings.TrimSpace(person.Name.GivenNames.Value + " " + person.Name.FamilyName.Value),
		PublishedName: strings.TrimSpace(person.Name.CreditName.Value)}
	for _, email := range person.Emails.Email {
		if address := strings.TrimSpace(email.Email); address != "" {
			profile.Emails = append(profile.Emails, address)
			if !email.Verified {
				profile.Unverified++
			}
		}
	}
	for _, page := range person.ResearcherURLs.ResearcherURL {
		if link := strings.TrimSpace(page.URL.Value); link != "" {
			profile.Pages = append(profile.Pages, link)
		}
	}
	return profile, nil
}

// GitHubLogin is an account's login as GitHub spells it; IsNotFound for none.
func (s *Services) GitHubLogin(ctx context.Context, login string) (string, error) {
	if !s.Enabled() {
		return "", errors.New("external services not enabled, this needs the GitHub API")
	}
	var user struct {
		Login string `json:"login"`
	}
	err := s.githubContext(ctx, strings.TrimSuffix(s.GitHub, "/")+"/users/"+url.PathEscape(login), &user)
	return user.Login, err
}

// ORCIDWellFormed reports whether an ORCID is written as one, bare, with a
// check digit that holds: what CC-MET-001 asks of an ORCID in a codecheck.yml,
// asked of one in a registration.
func ORCIDWellFormed(orcid string) bool {
	return orcidPattern.MatchString(orcid) && orcidCheckDigitHolds(orcid)
}

// rule: CC-MET-002 orcid-resolves
//
// Only a 404 is an ORCID that does not resolve. ORCID answering 5xx or 429,
// or not at all, says nothing about the identifier, so an ORCID it could not
// be asked about is "could not check" and named as such - never folded into a
// pass, which the reply does not show. The R package passes when some could
// not be asked, and counts rather than names them.
func orcidResolves(c Context) Result {
	people := toLookUp(c)
	if len(people) == 0 {
		return skip("no well-formed ORCID to look up")
	}
	if !c.Services.Enabled() {
		return needsServices(RequiresService["CC-MET-002"])
	}

	var unresolved, unasked []string
	var lines []int
	var unreachable error
	asked := map[string]bool{}
	for _, person := range people {
		if asked[person.ORCID] {
			continue
		}
		asked[person.ORCID] = true
		_, err := orcidRecord(c, person.ORCID)
		switch {
		case IsNotFound(err):
			unresolved = append(unresolved, person.ORCID)
			lines = append(lines, c.Config.Line(person.orcidPath()))
		case err != nil:
			unasked = append(unasked, person.ORCID)
			unreachable = err
		}
	}
	notAsked := ""
	if len(unasked) > 0 {
		notAsked = fmt.Sprintf("could not ask ORCID about %s (%s)", strings.Join(unasked, ", "), unreachable)
	}
	switch {
	case len(unresolved) > 0:
		detail := "ORCID(s) with no record: " + strings.Join(unresolved, ", ")
		if notAsked != "" {
			detail += "; " + notAsked
		}
		return fail(detail).at(lines...)
	case notAsked != "":
		return skip(notAsked)
	}
	return pass(fmt.Sprintf("%d ORCID(s) resolve", len(asked)))
}

// rule: CC-MET-003 orcid-name-match
func orcidNameMatch(c Context) Result {
	people := toLookUp(c)
	if len(people) == 0 {
		return skip("no well-formed ORCID to compare a name against")
	}
	if !c.Services.Enabled() {
		return needsServices(RequiresService["CC-MET-003"])
	}

	var mismatched []string
	var lines []int
	compared := 0
	for _, person := range people {
		record, err := orcidRecord(c, person.ORCID)
		if err != nil {
			continue
		}
		compared++
		family := record.Name.FamilyName.Value
		// The family name is the part that survives initials, transliteration
		// and the order names are written in, so it is what is compared -
		// with accents folded and umlauts spelt out either way.
		if family != "" && !containsName(person.Name, family) {
			mismatched = append(mismatched, fmt.Sprintf("%s is %s %s at ORCID",
				person.Name, record.Name.GivenNames.Value, family))
			lines = append(lines, c.Config.Line(person.path+".name"))
		}
	}
	if compared == 0 {
		return skip("no ORCID record could be read")
	}
	if len(mismatched) > 0 {
		return fail("name(s) that differ from the ORCID record: " +
			strings.Join(mismatched, "; ")).at(lines...)
	}
	return pass(fmt.Sprintf("%d name(s) match", compared))
}

func orcidRecord(c Context, orcid string) (orcidPerson, error) {
	return c.Services.orcidPerson(context.Background(), orcid)
}

// orcidPerson reads a public ORCID record: the one request behind the rules
// and a registration alike.
func (s *Services) orcidPerson(ctx context.Context, orcid string) (orcidPerson, error) {
	var person orcidPerson
	err := s.getJSONContext(ctx, s.ORCID+"/"+orcid+"/person", nil, &person)
	return person, err
}

// --- Crossref --------------------------------------------------------------

type crossrefWork struct {
	Message struct {
		Title  []string `json:"title"`
		Author []struct {
			Given  string `json:"given"`
			Family string `json:"family"`
			ORCID  string `json:"ORCID"`
		} `json:"author"`
		// Subject, Abstract and ContainerTitle say what the paper is about.
		// No rule reads them - they are what `codecheckers suggest` matches a
		// codechecker's declared fields against, see internal/suggest.
		Subject        []string `json:"subject"`
		Abstract       string   `json:"abstract"`
		ContainerTitle []string `json:"container-title"`
	} `json:"message"`
}

// Work is what a metadata source says about a DOI.
//
// One shape whichever source answered, so that the rules compare the same
// fields either way and only one place knows which source was asked.
type Work struct {
	Title    string
	Journal  string
	Abstract string
	// Subjects is what the paper is about, broadest first.
	Subjects []string
	Authors  []WorkAuthor
	// DOIs is every DOI the source lists for the work, its own and those of
	// each copy: OpenAlex merges the records of a preprint on two servers, or
	// of a preprint and its version of record. Only OpenAlex says; empty for
	// Crossref.
	DOIs []string
}

// A WorkAuthor is one author as a metadata source names them.
type WorkAuthor struct {
	Name string
	// Family is the surname, which is what CC-MET-007 compares: Crossref
	// gives it, OpenAlex gives one display name and it has to be taken from
	// the end of it.
	Family string
	ORCID  string
}

// Work asks the configured source what a paper is.
//
// The one door: the rules reach it through workFor and the commands call it
// directly, so a deployment that switches source switches everything at once
// and nothing asks the other one by accident.
func (s *Services) Work(doi string) (Work, error) {
	doi = DOIIn(doi)
	if doi == "" {
		return Work{}, fmt.Errorf("that is not a DOI")
	}
	if !s.Enabled() {
		return Work{}, fmt.Errorf("asking %s needs the external services", s.MetadataSource())
	}

	if s.crossref() {
		work, err := s.crossrefWorkOf(doi)
		if err != nil {
			return Work{}, err
		}
		return work.work(), nil
	}
	work, err := s.openAlexWorkOf(doi)
	if err != nil {
		return Work{}, err
	}
	return work.work(), nil
}

// WorkURL is where Work asks about a DOI, as a public reply may name it.
func (s *Services) WorkURL(doi string) string {
	if s.crossref() {
		return s.crossrefWorkURL(DOIIn(doi))
	}
	return s.openAlexWorkURL(DOIIn(doi))
}

// MetadataSource is where the bot asks what a paper is, named as a reply or a
// report should credit it: OpenAlex unless a deployment says otherwise.
//
// The default lives here rather than at each call, so that a Services built by
// hand - a test, a command line run - behaves like a deployment.
func (s *Services) MetadataSource() string {
	if s.crossref() {
		return "Crossref"
	}
	return "OpenAlex"
}

// crossref reports whether this deployment asked for the old source. Matched
// however it was written, because config.Load validates what a settings file
// says but a Services built by hand - a test, a command - goes around it.
func (s *Services) crossref() bool {
	return s != nil && strings.EqualFold(strings.TrimSpace(s.Metadata), "crossref")
}

// work is the described paper, in the terms every caller speaks.
func (w crossrefWork) work() Work {
	described := Work{
		Abstract: w.Message.Abstract,
		Subjects: w.Message.Subject,
	}
	if len(w.Message.Title) > 0 {
		described.Title = w.Message.Title[0]
	}
	if len(w.Message.ContainerTitle) > 0 {
		described.Journal = w.Message.ContainerTitle[0]
	}
	for _, author := range w.Message.Author {
		described.Authors = append(described.Authors, WorkAuthor{
			Name:   strings.TrimSpace(author.Given + " " + author.Family),
			Family: author.Family,
			ORCID:  ORCIDDigits(author.ORCID),
		})
	}
	return described
}

// rule: CC-MET-005 paper-title-match
//
// CC-MET-005 to 008 read whichever source config/settings names, OpenAlex by
// default; codecheckers/register#220 took the vendor out of their names for
// that reason. The `codecheck` R package still asks Crossref for the same four
// - a deliberate difference, with codecheckers/codecheck#92 open to close it.
func paperTitleMatch(c Context) Result {
	work, result := workFor(c, "CC-MET-005")
	if result != nil {
		return *result
	}
	source := c.Services.MetadataSource()
	if work.Title == "" {
		return skip(source + " records no title for this DOI")
	}
	if Normalise(work.Title) == Normalise(c.Config.Paper.Title) {
		return pass("")
	}
	return fail(fmt.Sprintf("the title is '%s' but %s says '%s'",
		c.Config.Paper.Title, source, work.Title)).at(c.Config.Line("paper.title"))
}

// rule: CC-MET-006 paper-author-count-match
func paperAuthorCountMatch(c Context) Result {
	work, result := workFor(c, "CC-MET-006")
	if result != nil {
		return *result
	}
	source := c.Services.MetadataSource()
	if len(work.Authors) == 0 {
		return skip(source + " records no authors for this DOI")
	}
	if len(work.Authors) == len(c.Config.Paper.Authors) {
		return pass(fmt.Sprintf("%d author(s)", len(work.Authors)))
	}
	return fail(fmt.Sprintf("the file lists %d author(s), %s %d",
		len(c.Config.Paper.Authors), source, len(work.Authors))).at(c.Config.Line("paper.authors"))
}

// rule: CC-MET-007 paper-author-name-match
func paperAuthorNameMatch(c Context) Result {
	work, result := workFor(c, "CC-MET-007")
	if result != nil {
		return *result
	}
	source := c.Services.MetadataSource()
	if len(work.Authors) == 0 {
		return skip(source + " records no authors for this DOI")
	}

	names := normaliseAll(c.Config.Paper.Authors)
	var missing []string
	for _, author := range work.Authors {
		if author.Family == "" {
			continue
		}
		if !namedIn(names, author) {
			missing = append(missing, author.Name)
		}
	}
	if len(missing) > 0 {
		return fail(fmt.Sprintf("author(s) %s lists but the file does not: %s",
			source, strings.Join(missing, ", "))).at(c.Config.Line("paper.authors"))
	}
	return pass("")
}

// namedIn reports whether the file lists an author the source names.
//
// Three ways, because the surname is a guess when the source gives one name
// and it has to be taken from the end of it: OpenAlex's "Josiah Carberry Jr."
// has the surname "Jr.", and a file that correctly says "Josiah Carberry"
// must not be reported as missing an author it lists. The whole name either
// way round catches that, and the middle name the file leaves out.
func namedIn(names []string, author WorkAuthor) bool {
	whole := Normalise(author.Name)
	family := Normalise(author.Family)
	for _, name := range names {
		switch {
		case family != "" && strings.Contains(name, family):
			return true
		case whole != "" && (strings.Contains(name, whole) || strings.Contains(whole, name)):
			return true
		}
	}
	return false
}

// rule: CC-MET-008 paper-author-orcid-match
func paperAuthorORCIDMatch(c Context) Result {
	work, result := workFor(c, "CC-MET-008")
	if result != nil {
		return *result
	}
	source := c.Services.MetadataSource()

	inFile := map[string]bool{}
	for _, author := range c.Config.Paper.Authors {
		if author.ORCID != "" {
			inFile[ORCIDDigits(author.ORCID)] = true
		}
	}

	var missing []string
	compared := 0
	for _, author := range work.Authors {
		if author.ORCID == "" {
			continue
		}
		compared++
		if !inFile[author.ORCID] {
			missing = append(missing, author.Name+" ("+author.ORCID+")")
		}
	}
	if compared == 0 {
		return skip(source + " records no author ORCID for this DOI")
	}
	if len(missing) > 0 {
		return fail(fmt.Sprintf("ORCID(s) %s has but the file does not: %s",
			source, strings.Join(missing, ", "))).at(c.Config.Line("paper.authors"))
	}
	return pass(fmt.Sprintf("%d ORCID(s) match", compared))
}

// workFor fetches the paper once, and returns the result the caller should
// report instead when there is nothing to compare against.
func workFor(c Context, rule string) (Work, *Result) {
	doi := DOIIn(c.Config.Paper.Reference)
	if doi == "" {
		result := skip("the paper reference is not a DOI")
		return Work{}, &result
	}
	if !c.Services.Enabled() {
		result := needsServices(RequiresService[rule])
		return Work{}, &result
	}

	work, err := c.Services.Work(doi)
	if err != nil {
		result := skip(err.Error())
		return Work{}, &result
	}
	return work, nil
}

// crossrefWorkOf is the one request to Crossref, for the rules and for
// CrossrefWork alike.
func (s *Services) crossrefWorkOf(doi string) (crossrefWork, error) {
	var work crossrefWork
	if err := s.getJSON(s.crossrefWorkURL(doi), nil, &work); err != nil {
		return crossrefWork{}, fmt.Errorf("could not ask Crossref about %s: %w", doi, err)
	}
	return work, nil
}

func (s *Services) crossrefWorkURL(doi string) string { return s.Crossref + "/works/" + doi }

// --- helpers ---------------------------------------------------------------

var (
	versionSuffix = regexp.MustCompile(`\.?v[0-9]+$`)
	doiInText     = regexp.MustCompile(`10\.[0-9]{4,}/[^\s"'<>]+`)
	orcidInText   = regexp.MustCompile(`[0-9]{4}-[0-9]{4}-[0-9]{4}-[0-9]{3}[0-9Xx]`)
	spaces        = regexp.MustCompile(`\s+`)
	notLetters    = regexp.MustCompile(`[^\p{L}\p{N} ]+`)
)

// DOIIn pulls the DOI out of a reference, which may be a bare DOI, a
// doi.org URL, or a URL that carries one.
func DOIIn(reference string) string {
	match := doiInText.FindString(reference)
	return strings.TrimRight(match, ".,;)")
}

// ORCIDDigits pulls the ORCID out of however it was written: bare, as a URL,
// with or without a scheme. The check digit is uppercase, as ORCID writes it.
func ORCIDDigits(orcid string) string { return strings.ToUpper(orcidInText.FindString(orcid)) }

// Normalise makes two names or titles comparable: case, punctuation and
// repeated spaces differ between a codecheck.yml and a metadata record without
// meaning anything.
func Normalise(text string) string {
	text = strings.ToLower(strings.TrimSpace(text))
	text = notLetters.ReplaceAllString(text, " ")
	return strings.TrimSpace(spaces.ReplaceAllString(text, " "))
}

// FoldAccents takes the marks off the Latin letters names are written with,
// so that a name typed without them - `Nestor` for `Néstor` - still matches.
// A mark written as a character of its own, as decomposed text has it, is
// dropped; a letter with its mark built in is looked up in a table, because
// decomposing it would need golang.org/x/text. A letter not in the table is
// compared as written. The table is lower case: fold after lowering.
func FoldAccents(text string) string {
	return accents.Replace(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, text))
}

var accents = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ä", "a", "ã", "a", "å", "a", "ą", "a",
	"ç", "c", "ć", "c", "č", "c",
	"é", "e", "è", "e", "ê", "e", "ë", "e", "ę", "e", "ě", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i",
	"ł", "l", "ñ", "n", "ń", "n", "ň", "n",
	"ó", "o", "ò", "o", "ô", "o", "ö", "o", "õ", "o", "ø", "o", "ő", "o",
	"ř", "r", "ś", "s", "š", "s", "ş", "s", "ß", "ss",
	"ú", "u", "ù", "u", "û", "u", "ü", "u", "ů", "u", "ű", "u",
	"ý", "y", "ÿ", "y", "ź", "z", "ż", "z", "ž", "z",
)

// NameSpellings are the ways a name is compared: as Normalise writes it,
// without accents, and - when it has an umlaut - once more with the umlaut
// spelt out, because `Müller` is typed `Muller` and `Mueller` both.
func NameSpellings(name string) []string {
	lower := strings.ToLower(name)
	spellings := []string{Normalise(FoldAccents(lower))}
	if spelt := umlauts.Replace(lower); spelt != lower {
		spellings = append(spellings, Normalise(FoldAccents(spelt)))
	}
	return spellings
}

var umlauts = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue")

// containsName says whether part, in any of its spellings, is in name, in
// any of its: `Nüst` is in `Daniel Nuest`, and `Nuest` in `Daniel Nüst`.
func containsName(name, part string) bool {
	for _, whole := range NameSpellings(name) {
		for _, spelt := range NameSpellings(part) {
			if strings.Contains(whole, spelt) {
				return true
			}
		}
	}
	return false
}

func normaliseAll(people []Person) []string {
	names := make([]string, 0, len(people))
	for _, person := range people {
		names = append(names, Normalise(person.Name))
	}
	return names
}

// everyone is the people with an ORCID, authors and codecheckers alike.
func everyone(c Context) []Person {
	var people []Person
	for _, person := range append(append([]Person{}, c.Config.Paper.Authors...),
		c.Config.Codechecker...) {
		if strings.TrimSpace(person.ORCID) != "" {
			people = append(people, person)
		}
	}
	return people
}

// toLookUp is the people whose ORCID is worth asking ORCID about. One that is
// malformed, mistyped or the template's placeholder is CC-MET-001's and
// CC-CFG-023's to report, and looking it up would only report it a second
// time as an ORCID nobody has - or, written as a URL, ask for a path that is
// not one. The R package looks up a mistyped one; it gets the 404.
func toLookUp(c Context) []Person {
	var people []Person
	for _, person := range everyone(c) {
		if orcidPattern.MatchString(person.ORCID) && person.ORCID != orcidPlaceholder &&
			orcidCheckDigitHolds(person.ORCID) {
			people = append(people, person)
		}
	}
	return people
}
