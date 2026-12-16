// Package check runs the CODECHECK validation rules against a codecheck.yml.
//
// One function per rule, and the function knows nothing about specification
// versions: which rules run comes from the rule file of the version the
// configuration declares, and how loudly a failure is reported comes from that
// rule's severity. A requirement hardened in 2.0 is the same check reported
// more loudly, not a second code path.
//
// This mirrors the codecheck R package function for function, under the same
// rule identifiers, so that the two implementations can be diffed.
package check

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Status of one check. A check that cannot reach a verdict returns StatusSkip:
// "could not check" is not a failed check.
type Status string

const (
	StatusPass Status = "pass"
	StatusFail Status = "fail"
	StatusSkip Status = "skip"
)

// Result of running one check.
type Result struct {
	Status Status
	Detail string
	// Lines are the lines of the configuration the finding is about, in
	// order, for a reader who has to find them: a manifest item without a
	// file is item 3 to the check and line 14 to the person fixing it.
	Lines []int
}

func pass(detail string) Result { return Result{Status: StatusPass, Detail: detail} }
func fail(detail string) Result { return Result{Status: StatusFail, Detail: detail} }
func skip(detail string) Result { return Result{Status: StatusSkip, Detail: detail} }

// at says where in the file a result is about. A zero line is a node that is
// not there, and is left out rather than reported as line 0.
func (r Result) at(lines ...int) Result {
	for _, line := range lines {
		if line > 0 {
			r.Lines = append(r.Lines, line)
		}
	}
	slices.Sort(r.Lines)
	r.Lines = slices.Compact(r.Lines)
	return r
}

// A Func checks one rule against the file under validation.
type Func func(Context) Result

// Checks maps a rule identifier to the function that checks it. A rule missing
// here is not checked, and the tests fail unless it is listed in
// NotImplemented.
var Checks = map[string]Func{
	"CC-CFG-001": yamlParses,
	"CC-CFG-002": explicitDocument,
	"CC-CFG-003": fileNameAndLocation,
	"CC-CFG-004": manifestPresent,
	"CC-CFG-005": manifestItemFile,
	"CC-CFG-006": manifestPathRelative,
	"CC-CFG-007": manifestItemComment,
	"CC-CFG-008": codecheckerPresent,
	"CC-CFG-009": codecheckerName,
	"CC-CFG-010": codecheckerORCID,
	"CC-CFG-011": reportPresent,
	"CC-CFG-013": reportDOINotPlaceholder,
	"CC-CFG-014": versionPresent,
	"CC-CFG-015": versionKnown,
	"CC-CFG-016": paperPresent,
	"CC-CFG-017": paperTitle,
	"CC-CFG-018": paperAuthors,
	"CC-CFG-019": paperAuthorName,
	"CC-CFG-020": paperAuthorORCID,
	"CC-CFG-021": paperReference,
	"CC-CFG-022": referenceNotBarePDF,
	"CC-CFG-023": noPlaceholderValues,
	"CC-CFG-024": summaryPresent,
	"CC-CFG-025": certificatePresent,
	"CC-CFG-026": certificateIDFormat,
	"CC-CFG-027": referenceIsURL,
	"CC-CFG-028": referencePrefersDOI,
	"CC-CFG-029": referenceOtherIsList,
	"CC-CFG-030": referenceOtherItemForm,
	"CC-CFG-031": referencePDFIsArchived,
	"CC-CFG-032": referenceOtherPrefersDOI,
	"CC-CFG-033": referenceOtherNotReference,
	"CC-CFG-034": certificateMatchesReserved,
	"CC-BUN-002": codecheckDirectoryPresent,
	"CC-BUN-003": reportFilePresent,
	"CC-BUN-005": licencePresent,
	"CC-MET-001": orcidFormat,

	// These need the outside world, see services.go and RequiresService: they
	// skip with what they would have needed unless the services are enabled.
	"CC-CFG-012": reportResolvable,
	"CC-MET-002": orcidResolves,
	"CC-MET-003": orcidNameMatch,
	"CC-MET-004": paperReferenceResolves,
	"CC-MET-005": paperTitleMatch,
	"CC-MET-006": paperAuthorCountMatch,
	"CC-MET-007": paperAuthorNameMatch,
	"CC-MET-008": paperAuthorORCIDMatch,
	"CC-MET-009": referenceOtherResolves,
	"CC-MET-010": referenceOtherOpenAlexCopies,
	"CC-BUN-001": manifestFilesExist,
	"CC-BUN-004": repositoryReachable,
	"CC-REP-001": reportDOIVersionSpecific,
	"CC-REP-002": reportDOINewestVersion,
	"CC-REP-004": zenodoCertificateIDMatch,
	"CC-REP-005": zenodoCodecheckerNamesMatch,
	"CC-REP-006": zenodoCodecheckerORCIDsMatch,
	"CC-REP-007": zenodoCertificatePDFPresent,
	"CC-REP-008": zenodoCertificatePDFName,
	"CC-REP-009": zenodoCertificateSourcePresent,
	"CC-REP-010": zenodoCertificateSourceUnambiguous,
	"CC-REG-001": certificateUnique,
	"CC-REG-002": certificateIDSequence,
	"CC-REG-003": repositorySpecFormat,
	"CC-REG-004": typeKnown,
	"CC-REG-005": venueKnown,
	"CC-REG-006": issueExists,
	"CC-REG-007": issueReferencesCertificate,
	"CC-REG-008": issueLabelsMatchRow,
	"CC-REG-009": repositoryInOrganisation,
}

// NotImplemented are the rules nothing checks yet, each with the reason. It is
// empty: every rule of both specification versions has a check. The map stays
// because TestEveryRuleAccountedFor reads it, so a rule added to the register
// that nobody has got to yet has somewhere to be recorded rather than being
// ignored.
var NotImplemented = map[string]string{}

// --- the file itself -------------------------------------------------------

// rule: CC-CFG-001 yaml-parses
func yamlParses(c Context) Result {
	// The encoding is checked on the raw bytes and before the parse: an invalid
	// byte inside a quoted scalar makes the YAML parser fail with a scanner
	// error rather than saying the file is not UTF-8.
	if c.Raw != nil && !utf8.Valid(c.Raw) {
		return fail("the file is not valid UTF-8 encoded").at(firstInvalidLine(c.Raw))
	}
	if c.ParseError != nil {
		// No line of its own, although the parser's message carries one:
		// yaml.v3 gives the line the enclosing construct started on, and for a
		// parser error one too few - "line 2" for a flow sequence opened on
		// line 3 and broken on line 4. The message says it in the parser's
		// words; a line in the report's own column would be a wrong one.
		return fail(fmt.Sprintf("the file is not valid YAML: %s", c.ParseError))
	}
	if c.Raw == nil {
		return pass("")
	}
	return pass("valid UTF-8 YAML")
}

// rule: CC-CFG-002 explicit-document
func explicitDocument(c Context) Result {
	if c.Raw == nil {
		return skip("no file on disk to inspect")
	}
	// Directives such as %YAML 1.2, which the specification recommends,
	// comments and blank lines may come before the marker, and the marker may
	// carry a comment or a tag after it - as check_explicit_document in the R
	// package reads it.
	const missing = "the file does not start with the document marker '---' " +
		"(only directives, comments and blank lines may precede it)"
	number, offset := documentStart(c.Raw)
	if offset == len(c.Raw) {
		return fail(missing)
	}
	first, _, _ := bytes.Cut(c.Raw[offset:], []byte("\n"))
	if documentMarker.Match(bytes.TrimSpace(first)) {
		return pass("")
	}
	return fail(missing).at(number + 1)
}

// rule: CC-CFG-003 file-name-and-location
func fileNameAndLocation(c Context) Result {
	if c.Path == "" {
		return skip("no file on disk to inspect")
	}
	if filepath.Base(c.Path) == "codecheck.yml" {
		return pass("")
	}
	return fail(fmt.Sprintf("the file is named %s, not codecheck.yml", filepath.Base(c.Path)))
}

// --- manifest --------------------------------------------------------------

// rule: CC-CFG-004 manifest-present
func manifestPresent(c Context) Result {
	// The rule is about the node being there. An empty manifest is odd but not
	// a violation, and the specification does not make it one.
	if !c.Config.HasManifest {
		return fail("no root-level manifest")
	}
	return pass(fmt.Sprintf("%d manifest item(s)", len(c.Config.Manifest)))
}

// rule: CC-CFG-005 manifest-item-file
func manifestItemFile(c Context) Result {
	if len(c.Config.Manifest) == 0 {
		return skip("no manifest to inspect")
	}
	// A single item with a comment and no file node declares a check of a
	// workflow that writes no files, as .manifest_no_files_comment does in the
	// R package. `file: ""` is not that: it is an entry not filled in yet.
	if only := c.Config.Manifest[0]; len(c.Config.Manifest) == 1 && !only.HasFile &&
		strings.TrimSpace(only.Comment) != "" {
		return pass("the manifest declares a check without output files")
	}
	var without []string
	var lines []int
	for i, item := range c.Config.Manifest {
		if strings.TrimSpace(item.File) == "" {
			without = append(without, fmt.Sprint(i+1))
			lines = append(lines, c.Config.Line(item.path))
		}
	}
	if len(without) == 0 {
		return pass("")
	}
	return fail("manifest item(s) without a file: " + strings.Join(without, ", ")).at(lines...)
}

// rule: CC-CFG-006 manifest-path-relative
func manifestPathRelative(c Context) Result {
	if len(c.Config.Manifest) == 0 {
		return skip("no manifest files to inspect")
	}
	// An absolute path, a Windows drive letter or a parent-directory step all
	// leave the bundle, which is what the rule is about.
	leaves := regexp.MustCompile(`^(/|~|[A-Za-z]:)|(^|/)\.\.(/|$)`)
	var outside []string
	var lines []int
	for _, item := range c.Config.Manifest {
		if item.File != "" && leaves.MatchString(item.File) {
			outside = append(outside, item.File)
			lines = append(lines, c.Config.Line(item.path+".file"))
		}
	}
	if len(outside) == 0 {
		return pass("")
	}
	return fail("path(s) not relative to the bundle: " + strings.Join(outside, ", ")).at(lines...)
}

// rule: CC-CFG-007 manifest-item-comment
func manifestItemComment(c Context) Result {
	if len(c.Config.Manifest) == 0 {
		return skip("no manifest to inspect")
	}
	var lines []int
	for _, item := range c.Config.Manifest {
		if strings.TrimSpace(item.Comment) == "" {
			lines = append(lines, c.Config.Line(item.path))
		}
	}
	if len(lines) == 0 {
		return pass("every manifest item has a comment")
	}
	return fail(fmt.Sprintf("%d manifest item(s) have no comment to explain them", len(lines))).at(lines...)
}

// --- codechecker and report ------------------------------------------------

// rule: CC-CFG-008 codechecker-present
func codecheckerPresent(c Context) Result {
	if len(c.Config.Codechecker) == 0 {
		return fail("no codechecker recorded").at(c.Config.Line("codechecker"))
	}
	return pass(fmt.Sprintf("%d codechecker(s)", len(c.Config.Codechecker)))
}

// rule: CC-CFG-009 codechecker-name
func codecheckerName(c Context) Result {
	return everyPersonHas(c, c.Config.Codechecker, "codechecker", "name",
		func(p Person) string { return p.Name })
}

// rule: CC-CFG-010 codechecker-orcid
func codecheckerORCID(c Context) Result {
	return everyPersonHas(c, c.Config.Codechecker, "codechecker", "an ORCID",
		func(p Person) string { return p.ORCID })
}

// rule: CC-CFG-011 report-present
func reportPresent(c Context) Result {
	if strings.TrimSpace(c.Config.Report) == "" {
		return fail("no report identifier").at(c.Config.Line("report"))
	}
	return pass(c.Config.Report)
}

// rule: CC-CFG-013 report-doi-not-placeholder
func reportDOINotPlaceholder(c Context) Result {
	report := strings.TrimSpace(c.Config.Report)
	if report == "" {
		return skip("no report identifier to inspect")
	}
	if isDOIPlaceholder(report) {
		return fail(fmt.Sprintf("'%s' is a placeholder", report)).at(c.Config.Line("report"))
	}
	return pass("")
}

// --- specification version -------------------------------------------------

// rule: CC-CFG-014 version-present
func versionPresent(c Context) Result {
	if strings.TrimSpace(c.Config.Version) == "" {
		return fail("no version node; the newest specification is assumed")
	}
	return pass(c.Config.Version)
}

// rule: CC-CFG-015 version-known
//
// A version this build cannot read never gets here: the run is refused before
// any rule, see SpecVersion. What is left is a version it can read at an
// address that was never published, the historical spec/1.0 form.
func versionKnown(c Context) Result {
	version := strings.TrimSpace(c.Config.Version)
	if version == "" {
		return skip("no version node to inspect")
	}
	if SpecVersionFromURL(version) == "" {
		return fail(fmt.Sprintf("'%s' is not a published specification version", version)).
			at(c.Config.Line("version"))
	}
	return pass("")
}

// --- paper metadata --------------------------------------------------------

// rule: CC-CFG-016 paper-present
func paperPresent(c Context) Result {
	if !c.Config.HasPaper {
		return fail("no paper metadata")
	}
	return pass("")
}

// rule: CC-CFG-017 paper-title
func paperTitle(c Context) Result {
	if !c.Config.HasPaper {
		return skip("no paper metadata to inspect")
	}
	if strings.TrimSpace(c.Config.Paper.Title) == "" {
		return fail("the paper has no title").at(c.Config.Line("paper.title"))
	}
	return pass("")
}

// rule: CC-CFG-018 paper-authors
func paperAuthors(c Context) Result {
	if !c.Config.HasPaper {
		return skip("no paper metadata to inspect")
	}
	if len(c.Config.Paper.Authors) == 0 {
		return fail("the paper has no authors").at(c.Config.Line("paper.authors"))
	}
	return pass(fmt.Sprintf("%d author(s)", len(c.Config.Paper.Authors)))
}

// rule: CC-CFG-019 paper-author-name
func paperAuthorName(c Context) Result {
	return everyPersonHas(c, c.Config.Paper.Authors, "author", "name",
		func(p Person) string { return p.Name })
}

// rule: CC-CFG-020 paper-author-orcid
func paperAuthorORCID(c Context) Result {
	return everyPersonHas(c, c.Config.Paper.Authors, "author", "an ORCID",
		func(p Person) string { return p.ORCID })
}

// rule: CC-CFG-021 paper-reference
func paperReference(c Context) Result {
	if strings.TrimSpace(c.Config.Paper.Reference) == "" {
		return fail("the paper has no reference").at(c.Config.Line("paper.reference"))
	}
	return pass(c.Config.Paper.Reference)
}

// rule: CC-CFG-022 reference-not-bare-pdf
func referenceNotBarePDF(c Context) Result {
	reference := strings.TrimSpace(c.Config.Paper.Reference)
	if reference == "" {
		return skip("no reference to inspect")
	}
	if !isPDFLink(reference) {
		return pass("")
	}
	if isWebArchiveLink(reference) {
		// Reported by CC-CFG-031 instead, which is advisory: an archived
		// snapshot is what the specification asks for where nothing better
		// exists.
		return pass("a PDF link, but an archived one")
	}
	return fail(fmt.Sprintf("'%s' is a direct PDF link; prefer a DOI or a landing page", reference)).
		at(c.Config.Line("paper.reference"))
}

// rule: CC-CFG-031 reference-pdf-is-archived
func referencePDFIsArchived(c Context) Result {
	reference := strings.TrimSpace(c.Config.Paper.Reference)
	if reference == "" || !isPDFLink(reference) {
		return skip("the reference is not a PDF link")
	}
	if isWebArchiveLink(reference) {
		return pass("archived snapshot of a PDF")
	}
	return fail("a direct PDF link that is not archived; a Wayback Machine snapshot lasts longer").
		at(c.Config.Line("paper.reference"))
}

// rule: CC-CFG-027 reference-is-url
func referenceIsURL(c Context) Result {
	reference := strings.TrimSpace(c.Config.Paper.Reference)
	if reference == "" {
		return skip("no reference to inspect")
	}
	if bareURL.MatchString(reference) {
		return pass("")
	}
	return fail(fmt.Sprintf("'%s' is not a bare URL; tools do not extract a URL from surrounding text", reference)).
		at(c.Config.Line("paper.reference"))
}

// rule: CC-CFG-028 reference-prefers-doi
func referencePrefersDOI(c Context) Result {
	reference := strings.TrimSpace(c.Config.Paper.Reference)
	if reference == "" {
		return skip("no reference to inspect")
	}
	if doiPattern.MatchString(reference) {
		return pass("")
	}
	return fail("the reference is not a DOI, which is preferred for long-term availability").
		at(c.Config.Line("paper.reference"))
}

// rule: CC-CFG-029 reference-other-is-list
func referenceOtherIsList(c Context) Result {
	if !c.Config.Paper.HasReferenceOther {
		return skip("no reference-other")
	}
	if !c.Config.Paper.ReferenceOtherIsList {
		return fail("reference-other is not a sequence").at(c.Config.Line("paper.reference-other"))
	}
	return pass(fmt.Sprintf("%d further reference(s)", len(c.Config.Paper.ReferenceOther)))
}

// rule: CC-CFG-030 reference-other-item-form
func referenceOtherItemForm(c Context) Result {
	if !c.Config.Paper.ReferenceOtherIsList {
		return skip("no reference-other sequence")
	}
	var notURL []string
	var lines []int
	for i, entry := range c.Config.Paper.ReferenceOther {
		if !bareURL.MatchString(strings.TrimSpace(entry)) {
			notURL = append(notURL, entry)
			lines = append(lines, c.Config.Line(referenceOtherPath(i)))
		}
	}
	if len(notURL) == 0 {
		return pass("")
	}
	return fail("reference-other entries that are not resolvable URLs: " + strings.Join(notURL, ", ")).
		at(lines...)
}

// rule: CC-CFG-032 reference-other-prefers-doi
func referenceOtherPrefersDOI(c Context) Result {
	if !c.Config.Paper.ReferenceOtherIsList {
		return skip("no reference-other sequence")
	}
	var notDOI []string
	var lines []int
	for i, entry := range c.Config.Paper.ReferenceOther {
		// What is not a URL at all is CC-CFG-030's to report.
		if entry = strings.TrimSpace(entry); bareURL.MatchString(entry) && workKey(entry) == "" {
			notDOI = append(notDOI, entry)
			lines = append(lines, c.Config.Line(referenceOtherPath(i)))
		}
	}
	if len(notDOI) == 0 {
		return pass("")
	}
	return fail("reference-other entries that are not DOIs: " + strings.Join(notDOI, ", ")).at(lines...)
}

// rule: CC-CFG-033 reference-other-not-reference
func referenceOtherNotReference(c Context) Result {
	if !c.Config.Paper.ReferenceOtherIsList {
		return skip("no reference-other sequence")
	}
	// The identity the register drops repeats by: a DOI however it is written,
	// and anything else as it is.
	identity := func(reference string) string {
		if key := workKey(reference); key != "" {
			return key
		}
		return strings.TrimSpace(reference)
	}
	// The reference counts as already seen, so that an entry repeating it is
	// found like one repeating an earlier entry.
	seen := map[string]bool{}
	if reference := identity(c.Config.Paper.Reference); reference != "" {
		seen[reference] = true
	}
	var repeats []string
	var lines []int
	for i, entry := range c.Config.Paper.ReferenceOther {
		key := identity(entry)
		// A blank entry is CC-CFG-030's to report, not a repeat of another.
		if key == "" {
			continue
		}
		if seen[key] {
			if entry = strings.TrimSpace(entry); !slices.Contains(repeats, entry) {
				repeats = append(repeats, entry)
			}
			lines = append(lines, c.Config.Line(referenceOtherPath(i)))
		}
		seen[key] = true
	}
	if len(repeats) == 0 {
		return pass("")
	}
	return fail("reference-other entries that repeat paper.reference or another entry: " +
		strings.Join(repeats, ", ")).at(lines...)
}

// --- certificate and summary -----------------------------------------------

// rule: CC-CFG-024 summary-present
func summaryPresent(c Context) Result {
	if strings.TrimSpace(c.Config.Summary) == "" {
		return fail("no summary of the check").at(c.Config.Line("summary"))
	}
	return pass("")
}

// rule: CC-CFG-025 certificate-present
func certificatePresent(c Context) Result {
	if strings.TrimSpace(c.Config.Certificate) == "" {
		return fail("no certificate identifier").at(c.Config.Line("certificate"))
	}
	return pass(c.Config.Certificate)
}

// rule: CC-CFG-026 certificate-id-format
func certificateIDFormat(c Context) Result {
	certificate := strings.TrimSpace(c.Config.Certificate)
	if certificate == "" {
		return skip("no certificate identifier to inspect")
	}
	if certificateID.MatchString(certificate) {
		return pass("")
	}
	return fail(fmt.Sprintf("'%s' is not of the form YYYY-NNN", certificate)).
		at(c.Config.Line("certificate"))
}

// rule: CC-CFG-034 certificate-matches-reserved
func certificateMatchesReserved(c Context) Result {
	certificate := strings.TrimSpace(c.Config.Certificate)
	if certificate == "" {
		return skip("no certificate identifier to compare")
	}
	reserved := strings.TrimSpace(c.Reserved)
	if reserved == "" {
		return skip("no identifier reserved for this configuration is known")
	}
	if certificate == reserved {
		return pass("")
	}
	return fail(fmt.Sprintf("the file says certificate %s, and this check reserved %s", certificate, reserved)).
		at(c.Config.Line("certificate"))
}

// rule: CC-CFG-023 no-placeholder-values
func noPlaceholderValues(c Context) Result {
	var found []string
	var lines []int
	for _, value := range c.Config.Strings {
		if isPlaceholder(value.Value) {
			found = append(found, value.Value)
			lines = append(lines, value.Line)
		}
	}
	// The report has placeholder forms of its own, CC-CFG-013's: those the
	// loop above has not already named.
	if report := strings.TrimSpace(c.Config.Report); isDOIPlaceholder(report) && !isPlaceholder(report) {
		found = append(found, report)
		lines = append(lines, c.Config.Line("report"))
	}
	if len(found) == 0 {
		return pass("")
	}
	return fail("placeholder value(s) left in the file: " + strings.Join(found, ", ")).at(lines...)
}

// --- metadata form ---------------------------------------------------------

// rule: CC-MET-001 orcid-format
func orcidFormat(c Context) Result {
	// Both the paper's authors and the codecheckers, because the rule is about
	// the form of an ORCID wherever it appears in the file.
	people := everyone(c)
	if len(people) == 0 {
		return skip("no ORCID to inspect")
	}
	var malformed, mistyped []string
	var malformedLines, mistypedLines []int
	for _, person := range people {
		orcid := person.ORCID
		switch {
		case !orcidPattern.MatchString(orcid):
			malformed = append(malformed, orcid)
			malformedLines = append(malformedLines, c.Config.Line(person.orcidPath()))
		// The template's placeholder has no valid check digit, and is
		// reported by CC-CFG-023 no-placeholder-values instead.
		case orcid != orcidPlaceholder && !orcidCheckDigitHolds(orcid):
			mistyped = append(mistyped, orcid)
			mistypedLines = append(mistypedLines, c.Config.Line(person.orcidPath()))
		}
	}
	// Both findings in one detail: CC-MET-002 looks up neither, so one left out
	// here would be reported by nothing until the other was fixed.
	var findings []string
	if len(malformed) > 0 {
		findings = append(findings, "ORCIDs must be plain and without URL prefix, but found: "+
			strings.Join(malformed, ", "))
	}
	if len(mistyped) > 0 {
		findings = append(findings, "ORCID(s) with a wrong check digit, likely a typo: "+
			strings.Join(mistyped, ", "))
	}
	if len(findings) > 0 {
		return fail(strings.Join(findings, "; ")).at(append(malformedLines, mistypedLines...)...)
	}
	return pass(fmt.Sprintf("%d ORCID(s)", len(people)))
}

// orcidCheckDigitHolds reports whether a well-formed ORCID's last character is
// its check digit: ISO 7064 11,2 over the first fifteen digits, as
// https://support.orcid.org/hc/en-us/articles/360006897674 describes, and as
// orcid_checksum_valid does in the R package.
func orcidCheckDigitHolds(orcid string) bool {
	digits := strings.ReplaceAll(orcid, "-", "")
	if len(digits) != 16 {
		return false
	}
	total := 0
	for _, digit := range digits[:15] {
		total = (total + int(digit-'0')) * 2
	}
	return digits[15] == "0123456789X"[(12-total%11)%11]
}

// --- the bundle on disk ----------------------------------------------------

// rule: CC-BUN-002 codecheck-directory-present
func codecheckDirectoryPresent(c Context) Result {
	entries, problem := bundleListing(c, "")
	if problem.Status != "" {
		return problem
	}
	if name := codecheckDir(entries); name != "" {
		return pass(name)
	}
	return fail("the bundle has no codecheck/ or .codecheck/ directory")
}

// rule: CC-BUN-003 report-file-present
func reportFilePresent(c Context) Result {
	entries, problem := bundleListing(c, "")
	if problem.Status != "" {
		return problem
	}
	name := codecheckDir(entries)
	if name == "" {
		return skip("no codecheck/ directory to look in")
	}
	inside, problem := bundleListing(c, name)
	if problem.Status != "" {
		return problem
	}

	var reports []string
	for _, entry := range inside {
		if !entry.IsDir && strings.EqualFold(filepath.Ext(entry.Name), ".pdf") {
			reports = append(reports, entry.Name)
		}
	}
	if len(reports) == 0 {
		return fail(fmt.Sprintf("no PDF, the certificate, in the %s/ directory", name))
	}
	return pass(strings.Join(reports, ", "))
}

// rule: CC-BUN-005 licence-present
//
// The rule asks whether the repository under check states a licence, not
// whether it has a file called LICENSE: an OSF node and a Zenodo record state
// one in their metadata, and have no file to find. The codecheck R package
// looks only for the file, because it only ever sees a bundle on disk.
func licencePresent(c Context) Result {
	if c.Bundle == nil {
		return skip("no bundle to inspect")
	}
	licence, err := c.Bundle.Licence()
	if err != nil {
		return unanswered(err, "could not read "+c.Bundle.Describe())
	}
	if licence == "" {
		missing := "no " + licenceFiles + " file at the root of the bundle"
		if _, archive := c.Bundle.(metadataLicence); archive {
			missing += ", and its metadata states no licence"
		}
		return fail(missing)
	}
	return pass(licence)
}

// bundleListing reads one directory of the bundle, or says why it could not.
//
// A bundle that cannot be looked at is a skip, never a failure: a repository
// the services are switched off for, an API having a bad day and a directory
// that is not on disk all say nothing about the codecheck.yml. A zero Result
// means there is nothing to report and the entries can be used.
func bundleListing(c Context, dir string) ([]BundleEntry, Result) {
	if c.Bundle == nil {
		return nil, skip("no bundle to inspect")
	}
	entries, err := c.Bundle.List(dir)
	if err != nil {
		where := c.Bundle.Describe()
		if dir != "" {
			where += "/" + dir
		}
		return nil, unanswered(err, "could not read "+where)
	}
	return entries, Result{}
}

// unanswered is a bundle that could not answer, as a skip: the services are
// switched off, or the error, after what saying puts in front of it - nothing
// where the reply names the bundle already.
func unanswered(err error, saying string) Result {
	if errors.Is(err, errNoServices) {
		return needsServices("the bundle under check")
	}
	if saying == "" {
		return skip(err.Error())
	}
	return skip(saying + ": " + err.Error())
}

// codecheckDir is the name of the bundle's codecheck directory, empty when it
// has none.
func codecheckDir(entries []BundleEntry) string {
	for _, name := range []string{"codecheck", ".codecheck"} {
		for _, entry := range entries {
			if entry.IsDir && entry.Name == name {
				return name
			}
		}
	}
	return ""
}

// --- helpers shared by several checks --------------------------------------

// licenceFiles is what licenceFile matches, said to a reader.
const licenceFiles = "LICENSE, LICENCE or COPYING"

// orcidPlaceholder is the template's ORCID: well formed, nobody's, and with
// no check digit that holds.
const orcidPlaceholder = "0000-0000-0000-0000"

var (
	bareURL       = regexp.MustCompile(`^https?://\S+$`)
	doiReference  = regexp.MustCompile(`(?i)^(?:https?://(?:dx\.)?doi\.org/|doi:)(10\..+)$`)
	doiPattern    = regexp.MustCompile(`doi\.org/|^doi:|^10\.[0-9]{4,}/`)
	certificateID = regexp.MustCompile(`^[0-9]{4}-[0-9]{3}$`)
	orcidPattern  = regexp.MustCompile(`^[0-9]{4}-[0-9]{4}-[0-9]{4}-[0-9]{3}[0-9X]$`)
	pdfLink       = regexp.MustCompile(`(?i)\.pdf($|[?#])`)
	webArchive    = regexp.MustCompile(`(?i)web\.archive\.org/|archive\.ph/|webcitation\.org/`)
	// placeholder is the template's markers, which are written in capitals:
	// matched in any case, TODO would find Todorov in an author's name and
	// mastodon in a link. The R package matches the same way.
	placeholder = regexp.MustCompile(`FIXME|TODO|XXXX|` + regexp.QuoteMeta(orcidPlaceholder))
	// doiPlaceholder is is_doi_placeholder in the R package: the report has
	// placeholder forms of its own, such as zenodo.example, that would be a
	// fair word anywhere else in the file. Matched anywhere in the report, as
	// there, so a report at example-lab.org is a placeholder to both.
	doiPlaceholder = regexp.MustCompile(`(?i)FIXME|TODO|placeholder|example|XXXXX`)
	documentMarker = regexp.MustCompile(`^---(\s|$)`)
	licenceFile    = regexp.MustCompile(`(?i)^(LICEN[CS]E|COPYING)(\..*)?$`)
)

// firstInvalidLine is the line of the first byte that is not UTF-8.
func firstInvalidLine(raw []byte) int {
	for i, line := range bytes.Split(raw, []byte("\n")) {
		if !utf8.Valid(line) {
			return i + 1
		}
	}
	return 0
}

// workKey is the DOI of a reference written as the register reads one - a
// doi.org URL or `doi:` - in lower case, and empty for anything else. The R
// package's normalize_work_key, which CC-CFG-032 and CC-CFG-033 mirror: a bare
// `10.x/y` is no URL for them to judge. CC-MET-010 reads a DOI wherever it is
// written, with DOIIn, as the rules that ask a metadata source do.
func workKey(reference string) string {
	match := doiReference.FindStringSubmatch(strings.TrimSpace(reference))
	if match == nil {
		return ""
	}
	return strings.ToLower(match[1])
}

// referenceOtherPath is where one entry of reference-other is, see Config.Line.
func referenceOtherPath(i int) string { return fmt.Sprintf("paper.reference-other.%d", i) }

// orcidPath is where a person's ORCID is, or where it would go.
func (p Person) orcidPath() string { return p.path + ".ORCID" }

func isPDFLink(reference string) bool        { return pdfLink.MatchString(reference) }
func isWebArchiveLink(reference string) bool { return webArchive.MatchString(reference) }
func isPlaceholder(value string) bool        { return placeholder.MatchString(value) }
func isDOIPlaceholder(report string) bool    { return doiPlaceholder.MatchString(report) }

// placeholderLink is a rule that resolves links passing over one the template
// left unfilled: not checked, because there is nothing there yet to check.
func placeholderLink(url string) Result {
	return skip(fmt.Sprintf("'%s' is a placeholder, so there is nothing to resolve yet", url))
}

// everyPersonHas reports the people in a sequence that lack a field, by
// position and by line, which is how a reader finds them in the file.
func everyPersonHas(c Context, people []Person, kind, field string, get func(Person) string) Result {
	if len(people) == 0 {
		return skip("no " + kind + " to inspect")
	}
	var without []string
	var lines []int
	for i, person := range people {
		if strings.TrimSpace(get(person)) == "" {
			without = append(without, fmt.Sprint(i+1))
			lines = append(lines, c.Config.Line(person.path))
		}
	}
	if len(without) == 0 {
		return pass("")
	}
	article := "a "
	if strings.HasPrefix(field, "an ") {
		article = ""
	}
	return fail(fmt.Sprintf("%s(s) without %s%s: %s", kind, article, field,
		strings.Join(without, ", "))).at(lines...)
}
