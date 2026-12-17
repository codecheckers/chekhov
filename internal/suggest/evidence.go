package suggest

import (
	"cmp"
	"fmt"
	"regexp"
	"strings"

	"github.com/codecheckers/chekhov/internal/check"
	"github.com/codecheckers/chekhov/internal/command"
)

// What the check is about, from whatever the editor had to hand.
//
// By the time somebody is looking for a codechecker the register holds nothing
// about this check yet - that row is written when the check is finished - so
// the evidence has to come from the conversation: the repository, the paper's
// DOI, or the prose of an abstract or a data and software availability
// statement pasted under the command.

// A Hint is one thing an editor named, already read for what kind of thing it
// is. Classified in one place, so that "a DOI" means the same everywhere.
type Hint struct {
	// Kind is "doi", "repository" or "text".
	Kind  string
	Value string
	// From is where the text came from, for the reply to say what it read.
	// Empty means the comment the command was written in; the fallback to the
	// checks issue says so instead, because claiming to have read a comment
	// that said nothing is worse than saying nothing.
	From string
	// IsThisCheck says the text is the check's own issue, whose first
	// repository is the one under check. A repository written in any other
	// text may be another check's.
	IsThisCheck bool
}

// Read classifies one word an editor wrote.
//
// What counts as a repository is check's to say - the same forms a check
// command accepts - so this asks it rather than keeping a second copy of the
// patterns.
func Read(word string) Hint {
	word = strings.TrimSpace(strings.Trim(word, "<>`"))
	switch target, doi := check.TargetIn(word), check.DOIIn(word); {
	case word == "":
		return Hint{Kind: "text"}
	case target != "":
		return Hint{Kind: "repository", Value: target}
	case doi != "":
		return Hint{Kind: "doi", Value: doi}
	default:
		return Hint{Kind: "text", Value: word}
	}
}

// Hints reads the arguments of the command, and the text pasted under it.
//
// The text is one hint rather than one per word: an abstract is prose, and
// matching it happens against the vocabulary, not word by word.
func Hints(args []string, text string) []Hint {
	var hints []Hint
	var words []string
	for _, arg := range args {
		if hint := Read(arg); hint.Kind == "text" {
			words = append(words, hint.Value)
		} else {
			hints = append(hints, hint)
		}
	}
	// Whatever was not a target is prose too, and joins the pasted text: an
	// editor who writes `codecheckers suggest spatial statistics in R` means
	// those words.
	if prose := strings.TrimSpace(strings.Join(words, " ") + "\n" + text); prose != "" {
		hints = append(hints, Hint{Kind: "text", Value: prose})
	}
	return hints
}

// Gather follows every hint and collects what it says about the check.
//
// A hint that cannot be followed is recorded and the rest continue: a Crossref
// outage must not cost the editor the languages of the repository.
func Gather(services *check.Services, vocabulary Vocabulary, hints []Hint) Evidence {
	var evidence Evidence
	for _, hint := range hints {
		if len(evidence.Named) > 0 {
			break
		}
		switch hint.Kind {
		case "doi":
			gatherDOI(services, &evidence, vocabulary, hint.Value)
		case "repository":
			gatherRepository(services, &evidence, vocabulary, hint.Value, true)
		case "text":
			evidence.addLanguages(mentioned(hint.Value, vocabulary.Languages)...)
			evidence.addFields(fieldsMentioned(hint.Value, vocabulary.Fields)...)
			evidence.note(cmp.Or(hint.From, "the text of the comment"), "")
			// A repository or a DOI written inside the prose is worth
			// following: an availability statement is usually nothing but.
			thisCheck := hint.IsThisCheck
			for _, found := range targetsIn(hint.Value) {
				switch found.Kind {
				case "doi":
					gatherDOI(services, &evidence, vocabulary, found.Value)
				case "repository":
					gatherRepository(services, &evidence, vocabulary, found.Value, thisCheck)
					thisCheck = false
				}
				if len(evidence.Named) > 0 {
					break
				}
			}
		}
	}
	return evidence
}

// AddAuthorsNamedIn adds who wrote the works whose DOIs a text names, for
// leaving them out, where the text is not what to match on.
func (e *Evidence) AddAuthorsNamedIn(services *check.Services, text Hint) {
	for _, found := range targetsIn(text.Value) {
		if found.Kind != "doi" {
			continue
		}
		if _, err := e.readWork(services, found.Value); err == nil {
			e.note(text.From, "")
		}
	}
}

// readWork asks what a DOI names, and records that it was asked and who wrote it.
func (e *Evidence) readWork(services *check.Services, doi string) (check.Work, error) {
	work, err := services.Work(doi)
	if err != nil {
		e.couldNotRead(doi, err)
		return work, err
	}
	e.note(services.MetadataSource()+", for "+doi, services.WorkURL(doi))
	e.Authors = append(e.Authors, work.Authors...)
	return work, nil
}

func gatherDOI(services *check.Services, evidence *Evidence, vocabulary Vocabulary, doi string) {
	work, err := evidence.readWork(services, doi)
	if err != nil {
		return
	}

	// What the source says the paper is about is taken as it is written, and
	// not only where the lists happen to use the same words: "melanopsin" is
	// not in anybody's fields today and is exactly the word that would find
	// the one person who could check that paper tomorrow.
	evidence.addFields(work.Subjects...)

	about := strings.Join([]string{work.Title, work.Journal, work.Abstract}, " ")
	evidence.addLanguages(mentioned(about, vocabulary.Languages)...)
	evidence.addFields(fieldsMentioned(about, vocabulary.Fields)...)
}

// gatherRepository reads one. Only the repository under check can say that it
// has its codechecker already.
func gatherRepository(services *check.Services, evidence *Evidence, vocabulary Vocabulary, target string,
	thisCheck bool) {
	spec, err := check.ResolveTarget(target, services)
	if err != nil {
		evidence.couldNotRead(target, err)
		return
	}
	if check.IsCertificateID(target) {
		evidence.note("the register, for "+target, PageOf(services.RegisterFile("register.csv")))
	}
	counted := services.LanguagesURL(spec)
	if counted != "" {
		if languages, err := services.Languages(spec); err != nil {
			evidence.couldNotRead(spec.String(), err)
		} else {
			evidence.note(spec.String(), spec.URL())
			evidence.note("languages of "+spec.String(), counted)
			evidence.addLanguages(languages...)
		}
	}

	found, err := services.RepositoryEvidence(spec)
	if err != nil {
		evidence.couldNotRead(spec.String(), err)
		if counted == "" {
			// A deposit is one record, which would not answer for its tags either.
			return
		}
	} else {
		evidence.note(spec.String(), spec.URL())
		evidence.addRepository(services, vocabulary, spec, found, thisCheck)
		if len(evidence.Named) > 0 {
			return
		}
	}

	tags, err := services.Tags(spec)
	if err != nil && !check.IsNotFound(err) {
		evidence.couldNotRead(spec.String(), err)
	}
	if len(tags) == 0 {
		return
	}
	evidence.note("tags of "+spec.String(), services.TagsURL(spec))
	for _, tag := range tags {
		// Tags are chosen with care, and one that is a whole language is one:
		// "r", and not the "go" in "go-to".
		evidence.addLanguages(vocabulary.language(tag)...)
		evidence.addFields(fieldsMentioned(tag, vocabulary.Fields)...)
	}
}

// addRepository takes what a repository's files say. Only terms the lists
// declare are taken, so that nothing somebody else wrote reaches a reply.
func (e *Evidence) addRepository(services *check.Services, vocabulary Vocabulary,
	spec check.RepositorySpec, found check.RepositoryEvidence, thisCheck bool) {
	in := ", in " + spec.Copy().String()
	for _, file := range found.Unread {
		e.couldNotRead(file.Name+in, file.Err)
	}
	if found.Config != nil {
		e.note(found.ConfigFile.Name+in, found.ConfigFile.URL)
		if named := found.Config.NamedCodecheckers(); thisCheck && len(named) > 0 {
			e.Named, e.NamedIn = named, command.Source{What: found.ConfigFile.Name + in, URL: found.ConfigFile.URL}
			return
		}
		paper := found.Config.Paper
		e.addLanguages(mentioned(paper.Title, vocabulary.Languages)...)
		e.addFields(fieldsMentioned(paper.Title, vocabulary.Fields)...)
		for _, author := range paper.Authors {
			e.Authors = append(e.Authors, check.WorkAuthor{Name: author.Name, ORCID: author.ORCID})
		}
		// This is the paper under check, unlike a DOI in a README.
		if doi := found.Config.PaperDOI(); doi != "" {
			gatherDOI(services, e, vocabulary, doi)
		}
	}
	if len(found.FileLanguages) > 0 {
		e.note("languages of "+spec.String()+", inferred from file names", spec.URL())
		e.addLanguages(found.FileLanguages...)
	}
	for _, file := range found.Dependencies {
		e.note(described(file.EvidenceFile)+in, file.URL)
		if !file.Lock {
			e.addLanguages(file.Languages...)
		}
		for _, declared := range file.Packages {
			e.addPackage(vocabulary, declared, file.Lock)
		}
	}
	if found.Skipped > 0 {
		e.Unread = append(e.Unread, fmt.Sprintf("%d more dependency files%s: only the first %d are read",
			found.Skipped, in, len(found.Dependencies)))
	}
	if found.Readme != nil {
		// Fields only: the platform counts the languages, and "make sure you
		// go to the folder" is not two of them.
		e.note(described(*found.Readme)+in, found.Readme.URL)
		e.addWeakFields(fromProse, fieldsMentioned(proseOf(found.Readme.Text), vocabulary.Fields)...)
	}
}

// described names a file that was read, and says so when it was not read whole.
func described(file check.EvidenceFile) string {
	if file.Cut {
		return file.Name + " (only the start)"
	}
	return file.Name
}

// addPackage takes a package whose name somebody declares, such as Rcpp or
// tensorflow, and the fields the package table gives for it. Of a lock file
// only the table's: it names what the packages pull in, and Rcpp under sf is
// not a language the paper is written in.
func (e *Evidence) addPackage(vocabulary Vocabulary, declared check.Package, fromLock bool) {
	if !fromLock {
		e.addLanguages(vocabulary.language(declared.Name)...)
		e.addFields(vocabulary.field(declared.Name)...)
	}
	for _, row := range rowsOf(declared) {
		for _, field := range packageTable()[row].Fields {
			e.addWeakFields(row, vocabulary.field(field)...)
		}
	}
}

// notProse is what a README holds besides its text, in the order it is taken
// out after its code blocks: code, comments, images and badges, the targets of links, HTML and bare
// addresses.
var notProse = []struct {
	pattern *regexp.Regexp
	keep    string
}{
	{regexp.MustCompile("`[^`\n]*`"), " "},
	{regexp.MustCompile(`(?s)<!--.*?(-->|\z)`), " "},
	{regexp.MustCompile(`!\[[^\]]*\](\([^)]*\)|\[[^\]]*\])`), " "},
	{regexp.MustCompile(`\]\([^)]*\)`), "] "},
	{regexp.MustCompile(`</?[A-Za-z][^>]*>`), " "},
	{regexp.MustCompile(`\bhttps?://\S+`), " "},
}

func proseOf(readme string) string {
	readme = check.WithoutCodeBlocks(readme)
	for _, part := range notProse {
		readme = part.pattern.ReplaceAllString(readme, part.keep)
	}
	return readme
}

// targetsIn finds the repositories and DOIs written inside prose.
//
// Only a link, a `type::path` spec or a DOI counts here. A bare `owner/repo`
// is a repository when an editor names it as the target of the command, and
// ordinary punctuation in a sentence when it is not: "and/or", "input/output",
// "km/h" and "R/Bioconductor" all match the shape, and following each one
// would cost an API call and a line of apology in the reply.
func targetsIn(text string) []Hint {
	var found []Hint
	for _, word := range strings.FieldsFunc(text, func(r rune) bool {
		return r == ' ' || r == '\n' || r == '\t' || r == ',' || r == ';' || r == '(' || r == ')'
	}) {
		word = strings.Trim(word, ".<>`\"'")
		if !strings.Contains(word, "://") && !check.IsRepositorySpec(word) &&
			check.DOIIn(word) == "" {
			continue
		}
		if hint := Read(word); hint.Kind != "text" && hint.Value != "" {
			found = append(found, hint)
		}
	}
	return found
}

// mentioned finds the vocabulary terms a piece of prose uses.
//
// Whole words only, so that "R" is the language and not the r in "research",
// and "go" is not every "going". A term of several words - "geospatial data
// analysis" - is looked for as it is written.
func mentioned(text string, vocabulary []string) []string {
	return mentionedAs(text, vocabulary, normaliseWords)
}

// mentionedAs finds the terms in a text after both went through the same
// normalisation, or a term written "MATLAB/Octave" could never be found in a
// sentence, where the slash has already become a space.
func mentionedAs(text string, vocabulary []string, normalise func(string) string) []string {
	haystack := normalise(text)
	var found []string
	for _, term := range vocabulary {
		if needle := normalise(term); strings.TrimSpace(needle) != "" && strings.Contains(haystack, needle) {
			found = append(found, term)
		}
	}
	return found
}

// normaliseWords is a piece of text reduced to its words, lowercased, with a
// space at each end so that a search for " r " cannot match the r in
// "research" nor "go" every "going".
func normaliseWords(text string) string {
	words := strings.FieldsFunc(strings.ToLower(text), notWord)
	for i, word := range words {
		// A dot or a dash is part of a name - node.js, f#, c++, scikit-learn -
		// but not at the end of a sentence, where it would hide the word.
		words[i] = strings.Trim(word, ".-")
	}
	return " " + strings.Join(words, " ") + " "
}

func notWord(r rune) bool {
	return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
		r == '+' || r == '#' || r == '-' || r == '.')
}
