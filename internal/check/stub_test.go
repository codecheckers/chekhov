package check

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/codecheckers/chekhov/internal/testserver"
)

// The offline half of the coverage for the checks that need external services.
//
// The cassette tests replay what the real services answered, which proves the
// payloads are read correctly. These stubs do the other half: the answers a
// published CODECHECK almost never gives - a concept DOI, a superseded record,
// a name that does not match, a publisher blocking robots - and the skips that
// must not be mistaken for passes.
//
// Every case names the rule it exercises, and TestOfflineCoverageOfServiceRules
// fails when a rule that needs a service has no case here and none in the
// cassette tests.

// stub is a fake of every service, on one test server. Each service gets its
// own path prefix so that the routes cannot collide.
type stub struct {
	*testserver.Server
	services *Services
	// row is the register row the configuration is judged as, when a case
	// proposes one that is not in register.csv (#21).
	row *RegisterRow
}

func newStub(t *testing.T) *stub {
	t.Helper()

	server := &stub{Server: testserver.New(t)}
	url := server.URL
	server.services = &Services{Access: Access{
		HTTP:          server.Client(),
		Register:      "codecheckers/testing",
		Zenodo:        url + "/zenodo",
		ORCID:         url + "/orcid",
		Crossref:      url + "/crossref",
		OpenAlex:      url + "/openalex",
		GitHub:        url + "/github",
		RawContent:    url + "/raw",
		GitLab:        url + "/gitlab",
		OSF:           url + "/osf",
		ZenodoSandbox: url + "/zenodo-sandbox",
		// The year stubConfig's certificate is numbered in, whatever the date.
		Now: func() time.Time { return time.Date(2026, time.June, 15, 12, 0, 0, 0, time.UTC) },
	}}
	return server
}

// register serves a register.csv, and venues.csv when venues is not empty.
// proposedRow is the row stubConfig's certificate would be registered with,
// agreeing with issueJSON and venuesRow.
var proposedRow = RegisterRow{Certificate: "2026-001", Repository: "github::codecheckers/demo",
	Type: "journal", Venue: "GigaScience", Issue: "42"}

// proposing serves a register that does not have 2026-001 yet and proposes
// its row, changed by edit, as `check register` does (#21).
func proposing(edit func(*RegisterRow)) func(*stub) {
	return func(s *stub) {
		s.serveEverythingWell()
		s.register("Certificate,Repository,Type,Venue,Issue\n"+
			"2025-001,github::codecheckers/older,journal,GigaScience,41\n", venuesRow)
		row := proposedRow
		if edit != nil {
			edit(&row)
		}
		s.row = &row
	}
}

// placed proposes the row with its repository and venue given, judged with the
// venues.csv given.
func placed(repository, venue, venuesCSV string) func(*stub) {
	return func(s *stub) {
		proposing(func(row *RegisterRow) { row.Repository, row.Venue = repository, venue })(s)
		s.register("Certificate,Repository,Type,Venue,Issue\n", venuesCSV)
	}
}

func (s *stub) register(registerCSV, venuesCSV string) {
	s.Text("/raw/codecheckers/testing/HEAD/register.csv", registerCSV)
	if venuesCSV == "" {
		s.Status("/raw/codecheckers/testing/HEAD/venues.csv", http.StatusNotFound)
		return
	}
	s.Text("/raw/codecheckers/testing/HEAD/venues.csv", venuesCSV)
}

// run validates a codecheck.yml against the stubbed services and returns one
// rule's result. The %s in the configuration is the test server's URL, for the
// rules whose subject is a URL taken from the file itself.
func (s *stub) run(t *testing.T, configuration, rule string) RuleResult {
	t.Helper()
	return s.runFrom(t, configuration, "", rule)
}

// runFrom validates as though the configuration had been fetched from a
// repository, so that the rules about the bundle have one to look in.
func (s *stub) runFrom(t *testing.T, configuration, repository, rule string) RuleResult {
	t.Helper()
	s.services.reset()

	context := s.context(t, configuration, repository)
	context.Row = s.row
	report, err := Run(context, "2.0", false)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	return resultFor(t, report, rule)
}

// context is a configuration as the checks see it, with the bundle of the
// repository it came from when the case names one.
func (s *stub) context(t *testing.T, configuration, repository string) Context {
	t.Helper()
	context := FromBytes([]byte(strings.ReplaceAll(configuration, "{{server}}", s.URL)))
	context = context.WithServices(s.services)
	if repository == "" {
		return context
	}
	spec, err := ParseRepositorySpec(repository)
	if err != nil {
		t.Fatalf("%s: %v", repository, err)
	}
	context.RepositorySpec = spec
	context.Bundle = bundleFor(spec, s.services)
	return context
}

// --- the configurations the cases are built from ---------------------------

// A complete certificate. Every case takes this and changes the one thing it
// is about, so that a failure is about that thing and not about the fixture.
//
// The URLs point at the stub server rather than at doi.org and github.com,
// because the rules that resolve a URL take it from the file: a real-looking
// URL here would be a real request. The DOI and the repository are still
// recognisable inside them, which is what the checks parse out.
const stubConfig = `---
version: https://codecheck.org.uk/spec/config/2.0/
manifest:
  - file: figure1.png
    comment: manuscript Figure 1
paper:
  title: "A paper whose code runs"
  authors:
    - name: Josiah Carberry
      ORCID: 0000-0002-1825-0097
  reference: "{{server}}/doi/10.5555/preprint.1"
codechecker:
  - name: Stephen J. Eglen
    ORCID: 0000-0001-8607-8025
report: "{{server}}/doi/10.5281/zenodo.1234567"
summary: All outputs reproduced.
repository: "{{server}}/github.com/codecheckers/demo"
certificate: 2026-001
`

// with returns the configuration with one line replaced, named by its key.
func with(key, line string) string {
	var out []string
	for _, existing := range strings.Split(stubConfig, "\n") {
		if strings.HasPrefix(existing, key+":") {
			if line != "" {
				out = append(out, line)
			}
			continue
		}
		out = append(out, existing)
	}
	return strings.Join(out, "\n")
}

// withReferenceOther adds further references, which 2.0 introduced and no
// published certificate carries yet.
func withReferenceOther(entries ...string) string {
	const reference = `  reference: "{{server}}/doi/10.5555/preprint.1"`
	other := reference + "\n  reference-other:"
	for _, entry := range entries {
		other += "\n    - \"" + entry + "\""
	}
	return strings.Replace(stubConfig, reference, other, 1)
}

const (
	zenodoRecordJSON = `{
	  "id": 1234567,
	  "doi": "10.5281/zenodo.1234567",
	  "conceptdoi": "10.5281/zenodo.1234566",
	  "files": [{"key": "codecheck.pdf"}, {"key": "codecheck.Rmd"}],
	  "metadata": {
	    "title": "CODECHECK Certificate 2026-001",
	    "creators": [{"name": "Eglen, Stephen J.", "orcid": "0000-0001-8607-8025"}],
	    "relations": {"version": [{"index": 0, "is_last": true, "count": 1}]}
	  }
	}`
	orcidPersonJSON = `{"name": {"given-names": {"value": "Stephen"}, "family-name": {"value": "Eglen"}}}`
	carberryJSON    = `{"name": {"given-names": {"value": "Josiah"}, "family-name": {"value": "Carberry"}}}`
	crossrefJSON    = `{"message": {
	  "title": ["A paper whose code runs"],
	  "author": [{"given": "Josiah", "family": "Carberry", "ORCID": "https://orcid.org/0000-0002-1825-0097"}]
	}}`
	openAlexJSON = `{"results": [{
	  "display_name": "A paper whose code runs",
	  "primary_location": {"source": {"display_name": "A Journal"}},
	  "primary_topic": {"display_name": "Reproducible Research Practices",
	    "subfield": {"display_name": "Library and Information Sciences"},
	    "field": {"display_name": "Computer Science"},
	    "domain": {"display_name": "Physical Sciences"}},
	  "topics": [{"display_name": "Reproducible Research Practices"}],
	  "keywords": [{"display_name": "Reproducibility", "score": 0.9}],
	  "concepts": [{"display_name": "Computer science", "score": 0.6},
	    {"display_name": "Incidental", "score": 0.1}],
	  "abstract_inverted_index": {"The": [0], "code": [1], "runs": [2]},
	  "authorships": [{"author": {"display_name": "Josiah Carberry",
	    "orcid": "https://orcid.org/0000-0002-1825-0097"}}]
	}]}`
	registerRow = "Certificate,Repository,Type,Venue,Issue\n" +
		"2026-001,github::codecheckers/demo,journal,GigaScience,42\n"
	// Two journals, so a journal's issue needs a label naming it; one
	// community venue, which its type label names alone; and one whose
	// label in venues.csv is an issue label rather than a type.
	venuesRow = "name,longname,label\n" +
		"GigaScience,GigaScience,journal\n" +
		"JOSIS,Journal of Spatial Information Science,journal\n" +
		"codecheck,CODECHECK,community\n" +
		"codecheck NL,CODECHECK NL,check-nl\n"
	issueJSON = `{"number": 42, "title": "Carberry | 2026-001", "state": "closed",
	  "labels": [{"name": "id assigned"}, {"name": "journal"}, {"name": "GigaScience"}]}`
)

// serveEverythingWell wires the answers a certificate in good order gets, so a
// case only has to override the one route it is about.
func (s *stub) serveEverythingWell() {
	s.JSON("/zenodo/records/1234567", zenodoRecordJSON)
	s.JSON("/orcid/0000-0001-8607-8025/person", orcidPersonJSON)
	s.JSON("/orcid/0000-0002-1825-0097/person", carberryJSON)
	s.JSON("/crossref/works/10.5555/preprint.1", crossrefJSON)
	s.JSON("/openalex/works", openAlexJSON)
	s.JSON("/github/repos/codecheckers/testing/issues/42", issueJSON)
	s.Text("/raw/codecheckers/demo/HEAD/figure1.png", "PNG")
	s.JSON("/github/repos/codecheckers/demo/contents/", `[
	  {"name": "codecheck", "type": "dir"},
	  {"name": "LICENSE", "type": "file"},
	  {"name": "figure1.png", "type": "file"}
	]`)
	s.JSON("/github/repos/codecheckers/demo/contents/codecheck", `[
	  {"name": "codecheck.pdf", "type": "file"}
	]`)
	s.Text("/doi/10.5281/zenodo.1234567", "the certificate")
	s.Text("/doi/10.5555/preprint.1", "the paper")
	s.Text("/github.com/codecheckers/demo", "the repository")
	s.register(registerRow, venuesRow)
}

// withFiles serves everything well, with a Zenodo record carrying these files.
func withFiles(names ...string) func(*stub) {
	return func(s *stub) {
		s.serveEverythingWell()
		s.JSON("/zenodo/records/1234567", strings.Replace(zenodoRecordJSON,
			`"files": [{"key": "codecheck.pdf"}, {"key": "codecheck.Rmd"}]`, `"files": `+jsonList("key", names...), 1))
	}
}

// withLabels serves everything well, with the checks issue carrying these labels.
func withLabels(names ...string) func(*stub) {
	return func(s *stub) {
		s.serveEverythingWell()
		s.JSON("/github/repos/codecheckers/testing/issues/42", strings.Replace(issueJSON,
			`"labels": [{"name": "id assigned"}, {"name": "journal"}, {"name": "GigaScience"}]`,
			`"labels": `+jsonList("name", names...), 1))
	}
}

// withRow is withLabels for a row of another type and venue, "community,codecheck".
func withRow(typeAndVenue string, labels ...string) func(*stub) {
	return func(s *stub) {
		withLabels(labels...)(s)
		s.register(strings.Replace(registerRow, "journal,GigaScience", typeAndVenue, 1), venuesRow)
	}
}

// jsonList is a JSON list of objects with one key each.
func jsonList(key string, values ...string) string {
	objects := make([]string, 0, len(values))
	for _, value := range values {
		objects = append(objects, `{"`+key+`": "`+value+`"}`)
	}
	return "[" + strings.Join(objects, ", ") + "]"
}

// --- the cases -------------------------------------------------------------

type stubCase struct {
	name string
	rule string
	// configuration defaults to stubConfig when empty.
	configuration string
	// repository is the spec the configuration was fetched from, for the
	// rules that look in the bundle around it. Empty means a configuration
	// with no bundle at all.
	repository string
	// metadata names the source to ask about a paper, empty meaning the
	// default, which is OpenAlex.
	metadata string
	routes   func(*stub)
	want     Outcome
	detail   string // a fragment the detail has to contain
	// lines are where in stubConfig the finding points, checked when set.
	lines []int
}

var stubCases = []stubCase{
	// --- Zenodo ---
	{
		name:          "the report names the concept DOI, which follows the latest version",
		rule:          "CC-REP-001",
		configuration: with("report", `report: "{{server}}/doi/10.5281/zenodo.1234566"`),
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.JSON("/zenodo/records/1234566", zenodoRecordJSON)
			s.Text("/doi/10.5281/zenodo.1234566", "the certificate")
		},
		want:   OutcomeWarning,
		detail: "concept DOI",
		lines:  []int{15},
	},
	{
		name: "a newer version of the record has been published",
		rule: "CC-REP-002",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.JSON("/zenodo/records/1234567", strings.Replace(zenodoRecordJSON,
				`{"index": 0, "is_last": true, "count": 1}`,
				`{"index": 0, "is_last": false, "count": 3}`, 1))
		},
		want:   OutcomeWarning,
		detail: "newer version",
		lines:  []int{15},
	},
	{
		name:   "the record has no files",
		rule:   "CC-REP-007",
		routes: withFiles(),
		want:   OutcomeWarning,
		detail: "has no files",
	},
	{
		name:   "the record carries a source but no PDF",
		rule:   "CC-REP-007",
		routes: withFiles("codecheck.Rmd"),
		want:   OutcomeWarning,
		detail: "no PDF in the Zenodo record: codecheck.Rmd",
	},
	{
		name:   "the certificate PDF goes by another name",
		rule:   "CC-REP-008",
		routes: withFiles("CODECHECK_certificate_2026-001.pdf", "codecheck.Rmd"),
		want:   OutcomeWarning,
		detail: "CODECHECK_certificate_2026-001.pdf, where the policy expects",
	},
	{
		name:   "codecheck.pdf is found whatever its case",
		rule:   "CC-REP-008",
		routes: withFiles("figure.pdf", "CodeCheck.PDF"),
		want:   OutcomeOK,
		detail: "CodeCheck.PDF",
	},
	{
		name:   "without a PDF there is no name to judge",
		rule:   "CC-REP-008",
		routes: withFiles("codecheck.Rmd"),
		want:   OutcomeSkipped,
		detail: "see CC-REP-007",
	},
	{
		name:   "the record carries only the PDF",
		rule:   "CC-REP-009",
		routes: withFiles("codecheck.pdf"),
		want:   OutcomeWarning,
		detail: "should carry the certificate source",
	},
	{
		name:   "a notebook is a certificate source",
		rule:   "CC-REP-009",
		routes: withFiles("codecheck.pdf", "codecheck.ipynb"),
		want:   OutcomeOK,
		detail: "codecheck.ipynb",
	},
	{
		name:   "two executable sources leave it unclear which made the certificate",
		rule:   "CC-REP-010",
		routes: withFiles("codecheck.pdf", "codecheck.Rmd", "codecheck.ipynb"),
		want:   OutcomeWarning,
		detail: "codecheck.Rmd, codecheck.ipynb: keep one",
	},
	{
		name:   "a notebook of the checked workflow is not a second certificate source",
		rule:   "CC-REP-010",
		routes: withFiles("codecheck.pdf", "codecheck.Rmd", "analysis.ipynb"),
		want:   OutcomeOK,
		detail: "codecheck.Rmd",
	},
	{
		name: "the record title does not carry the certificate identifier",
		rule: "CC-REP-004",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.JSON("/zenodo/records/1234567", strings.Replace(zenodoRecordJSON,
				"CODECHECK Certificate 2026-001", "A certificate", 1))
		},
		want:   OutcomeWarning,
		detail: "does not carry the certificate identifier",
		lines:  []int{18},
	},
	{
		name: "the record names someone else as creator",
		rule: "CC-REP-005",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.JSON("/zenodo/records/1234567", strings.Replace(zenodoRecordJSON,
				`"name": "Eglen, Stephen J."`, `"name": "Lovelace, Ada"`, 1))
		},
		want:   OutcomeWarning,
		detail: "not among the record's creators",
		lines:  []int{13},
	},
	{
		name: "the creator's ORCID is not the codechecker's",
		rule: "CC-REP-006",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.JSON("/zenodo/records/1234567", strings.Replace(zenodoRecordJSON,
				`"orcid": "0000-0001-8607-8025"`, `"orcid": "0000-0002-1825-0097"`, 1))
		},
		want:   OutcomeWarning,
		detail: "not on the record",
		lines:  []int{14},
	},
	{
		name: "the record is not there",
		rule: "CC-REP-007",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/zenodo/records/1234567", http.StatusNotFound)
		},
		want:   OutcomeSkipped,
		detail: "could not read the Zenodo record",
	},
	{
		name: "Zenodo answers something that is not JSON",
		rule: "CC-REP-004",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Text("/zenodo/records/1234567", "<html>maintenance</html>")
		},
		want:   OutcomeSkipped,
		detail: "could not read the Zenodo record",
	},

	// --- the metadata source ---
	//
	// CC-MET-005 to 008 read whichever source config/settings names, OpenAlex
	// by default, so these cases answer as OpenAlex. The Crossref path is kept
	// and still covered, by the last case here.
	{
		name: "the source has a different title",
		rule: "CC-MET-005",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.JSON("/openalex/works", strings.Replace(openAlexJSON,
				"A paper whose code runs", "A quite different paper", 1))
		},
		want:   OutcomeWarning,
		detail: "OpenAlex says",
		lines:  []int{7},
	},
	{
		name: "the source lists more authors than the file",
		rule: "CC-MET-006",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.JSON("/openalex/works", strings.Replace(openAlexJSON,
				`"authorships": [`, `"authorships": [{"author": {"display_name": "Ada Lovelace"}}, `, 1))
		},
		want:   OutcomeWarning,
		detail: "the file lists 1 author(s), OpenAlex 2",
	},
	{
		name: "the source names an author the file does not",
		rule: "CC-MET-007",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.JSON("/openalex/works", strings.Replace(openAlexJSON,
				"Josiah Carberry", "Ada Lovelace", 1))
		},
		want:   OutcomeWarning,
		detail: "Lovelace",
	},
	{
		name: "the source has an author ORCID the file lacks",
		rule: "CC-MET-008",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.JSON("/openalex/works", strings.Replace(openAlexJSON,
				"0000-0002-1825-0097", "0000-0002-1825-0098", 1))
		},
		want:   OutcomeWarning,
		detail: "ORCID(s) OpenAlex has but the file does not",
	},
	{
		name: "the source does not know the DOI",
		rule: "CC-MET-005",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.JSON("/openalex/works", `{"results": []}`)
		},
		want:   OutcomeSkipped,
		detail: "OpenAlex does not know",
	},
	{
		name: "OpenAlex having a bad day is a skip, not a finding",
		rule: "CC-MET-005",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/openalex/works", http.StatusTooManyRequests)
		},
		want:   OutcomeSkipped,
		detail: "could not ask OpenAlex",
	},
	{
		// Crossref is disabled, not deleted: a deployment can still name it,
		// and this is the case that says the code behind that word works.
		name:     "Crossref still answers when a deployment asks for it",
		rule:     "CC-MET-005",
		metadata: "crossref",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.JSON("/crossref/works/10.5555/preprint.1", strings.Replace(crossrefJSON,
				"A paper whose code runs", "A quite different paper", 1))
		},
		want:   OutcomeWarning,
		detail: "Crossref says",
	},

	// CC-MET-010 reads the DOIs OpenAlex lists for the work, which are the
	// record's own and those of its locations.
	{
		name: "OpenAlex lists a copy the file does not name",
		rule: "CC-MET-010",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.JSON("/openalex/works", strings.Replace(openAlexJSON, `"display_name": "A paper whose code runs",`,
				`"doi": "https://doi.org/10.5555/PREPRINT.1", "display_name": "A paper whose code runs",
	  "locations": [{"doi": "https://doi.org/10.5555/preprint.1v2"}, {"doi": "https://doi.org/10.9999/copy"}, {"doi": null}],`, 1))
		},
		want:   OutcomeInfo,
		detail: "https://doi.org/10.9999/copy",
	},
	{
		name: "every DOI OpenAlex lists is named by the file",
		rule: "CC-MET-010",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.JSON("/openalex/works", strings.Replace(openAlexJSON, `"display_name": "A paper whose code runs",`,
				`"doi": "https://doi.org/10.5555/preprint.1", "display_name": "A paper whose code runs",`, 1))
		},
		want: OutcomeOK,
	},
	{
		// The work's own DOI is not a copy: with no DOI to ask about there is
		// nothing to compare, and nothing is suggested.
		name: "a reference with no DOI is not compared with what OpenAlex lists",
		rule: "CC-MET-010",
		configuration: strings.Replace(stubConfig,
			`reference: "{{server}}/doi/10.5555/preprint.1"`, `reference: "{{server}}/landing/paper"`, 1),
		routes: func(s *stub) {
			s.serveEverythingWell()
		},
		want:   OutcomeSkipped,
		detail: "not a DOI",
	},
	{
		name:     "a deployment that asks Crossref has no copies to compare",
		rule:     "CC-MET-010",
		metadata: "crossref",
		routes: func(s *stub) {
			s.serveEverythingWell()
		},
		want:   OutcomeSkipped,
		detail: "OpenAlex",
	},

	// --- ORCID ---
	{
		name: "an ORCID that does not resolve",
		rule: "CC-MET-002",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/orcid/0000-0001-8607-8025/person", http.StatusNotFound)
		},
		want:   OutcomeWarning,
		detail: "ORCID(s) with no record: 0000-0001-8607-8025",
		lines:  []int{14},
	},
	{
		name: "ORCID is down, which says nothing about the identifiers",
		rule: "CC-MET-002",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/orcid/0000-0001-8607-8025/person", http.StatusServiceUnavailable)
			s.Status("/orcid/0000-0002-1825-0097/person", http.StatusServiceUnavailable)
		},
		want:   OutcomeSkipped,
		detail: "could not ask ORCID",
	},
	{
		// A pass would not be shown, and one of the two was never checked.
		name: "one ORCID could not be asked, the other resolves",
		rule: "CC-MET-002",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/orcid/0000-0001-8607-8025/person", http.StatusTooManyRequests)
		},
		want:   OutcomeSkipped,
		detail: "could not ask ORCID about 0000-0001-8607-8025",
	},
	{
		name: "one ORCID has no record, and the other could not be asked",
		rule: "CC-MET-002",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/orcid/0000-0001-8607-8025/person", http.StatusNotFound)
			s.Status("/orcid/0000-0002-1825-0097/person", http.StatusServiceUnavailable)
		},
		want:   OutcomeWarning,
		detail: "no record: 0000-0001-8607-8025; could not ask ORCID about 0000-0002-1825-0097",
		lines:  []int{14},
	},
	{
		name: "the ORCID record names someone else",
		rule: "CC-MET-003",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.JSON("/orcid/0000-0001-8607-8025/person", strings.Replace(orcidPersonJSON,
				"Eglen", "Lovelace", 1))
		},
		want:   OutcomeWarning,
		detail: "is Stephen Lovelace at ORCID",
		lines:  []int{13},
	},
	{
		name: "the ORCID record writes the family name with an accent",
		rule: "CC-MET-003",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.JSON("/orcid/0000-0001-8607-8025/person", strings.Replace(orcidPersonJSON,
				"Eglen", "Églen", 1))
		},
		want:   OutcomeOK,
		detail: "2 name(s) match",
	},
	{
		name: "no ORCID record can be read at all",
		rule: "CC-MET-003",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/orcid/0000-0001-8607-8025/person", http.StatusInternalServerError)
			s.Status("/orcid/0000-0002-1825-0097/person", http.StatusInternalServerError)
		},
		want:   OutcomeSkipped,
		detail: "no ORCID record could be read",
	},

	// --- the register ---
	{
		name: "the certificate identifier is in the register twice",
		rule: "CC-REG-001",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.register(registerRow+"2026-001,github::codecheckers/other,journal,GigaScience,43\n",
				venuesRow)
		},
		want:   OutcomeError,
		detail: "appears 2 times",
	},
	{
		name:          "the certificate number jumps too far past the year's previous one",
		rule:          "CC-REG-002",
		configuration: with("certificate", "certificate: 2026-012"),
		routes: func(s *stub) {
			s.serveEverythingWell()
			// The register stops at 2026-002, so 2026-012 jumps ten.
			s.register("Certificate,Repository,Type,Venue,Issue\n"+
				"2026-001,github::codecheckers/demo,journal,GigaScience,41\n"+
				"2026-002,github::codecheckers/demo,journal,GigaScience,42\n", venuesRow)
		},
		want:   OutcomeError,
		detail: "more than 9 past the year's previous identifier (after 2026-002)",
	},
	{
		name:          "a gap left by abandoned checks is not a jump",
		rule:          "CC-REG-002",
		configuration: with("certificate", "certificate: 2026-011"),
		routes: func(s *stub) {
			s.serveEverythingWell()
			// Nine past 2026-002, the most the R package allows too.
			s.register("Certificate,Repository,Type,Venue,Issue\n"+
				"2026-001,github::codecheckers/demo,journal,GigaScience,41\n"+
				"2026-002,github::codecheckers/demo,journal,GigaScience,42\n", venuesRow)
		},
		want:   OutcomeOK,
		detail: "follows 2026-002",
	},
	{
		name:          "the certificate is numbered in a year that has not started",
		rule:          "CC-REG-002",
		configuration: with("certificate", "certificate: 2027-001"),
		routes:        func(s *stub) { s.serveEverythingWell() },
		want:          OutcomeError,
		detail:        "2027-001 is in a future year; it is 2026",
		lines:         []int{18},
	},
	{
		name: "the Repository column has no known prefix",
		rule: "CC-REG-003",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.register("Certificate,Repository,Type,Venue,Issue\n"+
				"2026-001,https://github.com/codecheckers/demo,journal,GigaScience,42\n", venuesRow)
		},
		want:   OutcomeError,
		detail: "malformed repository specification",
	},
	{
		name: "the Type column is not one of the four",
		rule: "CC-REG-004",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.register(strings.Replace(registerRow, ",journal,", ",magazine,", 1), venuesRow)
		},
		want:   OutcomeError,
		detail: "is not one of journal",
	},
	{
		name: "the venue is not listed in venues.csv",
		rule: "CC-REG-005",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.register(registerRow, "name,longname\nSomewhere else,Somewhere else\n")
		},
		want:   OutcomeWarning,
		detail: "is not listed in venues.csv",
	},
	{
		name: "the register carries no venues.csv",
		rule: "CC-REG-005",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.register(registerRow, "")
		},
		want:   OutcomeSkipped,
		detail: "no venues.csv",
	},
	{
		name:   "the labels name the row's type and venue",
		rule:   "CC-REG-008",
		routes: func(s *stub) { s.serveEverythingWell() },
		want:   OutcomeOK,
		detail: "issue #42 is labelled 'id assigned', 'journal', 'GigaScience'",
	},
	{
		name:   "the type label disagrees with the row",
		rule:   "CC-REG-008",
		routes: withLabels("community", "GigaScience"),
		want:   OutcomeWarning,
		detail: "labelled 'community', 'GigaScience'; the row (journal, GigaScience) wants 'journal' and 'GigaScience'",
	},
	{
		name:   "two type labels",
		rule:   "CC-REG-008",
		routes: withLabels("community", "journal", "GigaScience"),
		want:   OutcomeWarning,
		detail: "wants 'journal' and 'GigaScience'",
	},
	{
		name:   "a type label that several venues carry names none of them",
		rule:   "CC-REG-008",
		routes: withLabels("journal"),
		want:   OutcomeWarning,
		detail: "labelled 'journal'; the row (journal, GigaScience) wants 'journal' and 'GigaScience'",
	},
	{
		name:   "labels naming two venues",
		rule:   "CC-REG-008",
		routes: withLabels("journal", "GigaScience", "JOSIS"),
		want:   OutcomeWarning,
		detail: "wants 'journal' and 'GigaScience'",
	},
	{
		name:   "an issue with no labels",
		rule:   "CC-REG-008",
		routes: withLabels(),
		want:   OutcomeWarning,
		detail: "labelled no labels",
	},
	{
		name:   "the type label names the only venue that carries it",
		rule:   "CC-REG-008",
		routes: withRow("community,codecheck", "community"),
		want:   OutcomeOK,
		detail: "labelled 'community'",
	},
	{
		name:   "a venue's own label wins over the type label naming the generic venue",
		rule:   "CC-REG-008",
		routes: withRow("community,codecheck NL", "community", "check-nl"),
		want:   OutcomeOK,
		detail: "labelled 'community', 'check-nl'",
	},
	{
		name:   "the generic venue's issue labelled as the specific one",
		rule:   "CC-REG-008",
		routes: withRow("community,codecheck", "community", "check-nl"),
		want:   OutcomeWarning,
		detail: "the row (community, codecheck) wants 'community'",
	},
	{
		name:   "the row's venue is wanted by its own label in venues.csv",
		rule:   "CC-REG-008",
		routes: withRow("community,codecheck NL", "community"),
		want:   OutcomeWarning,
		detail: "wants 'community' and 'check-nl'",
	},
	{
		name:   "labels are compared ignoring case",
		rule:   "CC-REG-008",
		routes: withLabels("Journal", "gigascience"),
		want:   OutcomeOK,
		detail: "labelled 'Journal', 'gigascience'",
	},
	{
		name:   "a venue venues.csv does not list wants only the type label",
		rule:   "CC-REG-008",
		routes: withRow("community,Somewhere", "community"),
		want:   OutcomeOK,
		detail: "labelled 'community'",
	},
	{
		name:   "a venue venues.csv does not list is still a row of its type",
		rule:   "CC-REG-008",
		routes: withRow("community,Somewhere", "journal"),
		want:   OutcomeWarning,
		detail: "the row (community, Somewhere) wants 'community'",
	},
	{
		name: "without venues.csv only the type label is compared",
		rule: "CC-REG-008",
		routes: func(s *stub) {
			withLabels("journal")(s)
			s.register(registerRow, "")
		},
		want:   OutcomeOK,
		detail: "labelled 'journal'",
	},
	{
		name: "GitHub rate limiting the issue read is not a finding",
		rule: "CC-REG-006",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/github/repos/codecheckers/testing/issues/42", http.StatusTooManyRequests)
		},
		want:   OutcomeSkipped,
		detail: "could not be read",
	},
	{
		name: "GitHub failing to answer leaves the labels unjudged",
		rule: "CC-REG-008",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/github/repos/codecheckers/testing/issues/42", http.StatusBadGateway)
		},
		want:   OutcomeSkipped,
		detail: "could not be read",
	},
	{
		name:   "a row without a venue is named by its type alone",
		rule:   "CC-REG-008",
		routes: withRow("journal,", "community"),
		want:   OutcomeWarning,
		detail: "labelled 'community'; the row (journal) wants 'journal'",
	},
	{
		name: "an issue that cannot be read has no labels to judge",
		rule: "CC-REG-008",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/github/repos/codecheckers/testing/issues/42", http.StatusNotFound)
		},
		want:   OutcomeWarning,
		detail: "could not be read",
	},
	{
		name:          "the certificate is not in the register yet, which is the normal case mid-check",
		rule:          "CC-REG-003",
		configuration: with("certificate", "certificate: 2026-777"),
		routes: func(s *stub) {
			s.serveEverythingWell()
		},
		want:   OutcomeSkipped,
		detail: "not in register.csv yet",
	},
	{
		name: "register.csv cannot be read",
		rule: "CC-REG-001",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/raw/codecheckers/testing/HEAD/register.csv", http.StatusNotFound)
		},
		want:   OutcomeSkipped,
		detail: "could not read the register",
	},

	// --- the checks issue ---
	{
		name: "the issue the register names is gone",
		rule: "CC-REG-006",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/github/repos/codecheckers/testing/issues/42", http.StatusNotFound)
		},
		want:   OutcomeWarning,
		detail: "could not be read",
	},
	{
		name: "the issue title does not carry the certificate identifier",
		rule: "CC-REG-007",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.JSON("/github/repos/codecheckers/testing/issues/42",
				`{"number": 42, "title": "Carberry, a paper", "state": "open"}`)
		},
		want:   OutcomeWarning,
		detail: "does not carry 2026-001",
	},
	{
		name: "a workshop's issue carries the certificate as a member of its range",
		rule: "CC-REG-007",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.JSON("/github/repos/codecheckers/testing/issues/42",
				`{"number": 42, "title": "A workshop 2026 | 2025-998/2026-000 and (2026-000 - 2026-004)", "state": "open"}`)
		},
		want:   OutcomeOK,
		detail: "A workshop",
	},
	{
		name: "an identifier inside a longer number is not the certificate",
		rule: "CC-REG-007",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.JSON("/github/repos/codecheckers/testing/issues/42",
				`{"number": 42, "title": "Carberry | 12026-0010", "state": "open"}`)
		},
		want:   OutcomeWarning,
		detail: "does not carry 2026-001",
	},
	{
		name: "the register names no issue for this certificate",
		rule: "CC-REG-006",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.register("Certificate,Repository,Type,Venue,Issue\n"+
				"2026-001,github::codecheckers/demo,journal,GigaScience,\n", venuesRow)
		},
		want:   OutcomeSkipped,
		detail: "names no checks issue",
	},
	{
		// 2020-001 predates the checks issues; the R package reads NA as
		// missing, and asking GitHub for issue NA would be a 404.
		name: "the register says NA for the issue",
		rule: "CC-REG-008",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.register(strings.Replace(registerRow, ",42\n", ",NA\n", 1), venuesRow)
		},
		want:   OutcomeSkipped,
		detail: "names no checks issue",
	},

	// --- a row proposed before it is in the register (#21) ---
	{
		name:   "a proposed row is judged before it is in the register",
		rule:   "CC-REG-003",
		routes: proposing(nil),
		want:   OutcomeOK,
		detail: "github::codecheckers/demo",
	},
	{
		name:   "a proposed row's certificate is not taken",
		rule:   "CC-REG-001",
		routes: proposing(nil),
		want:   OutcomeOK,
		detail: "2026-001 is not in register.csv yet",
	},
	{
		name: "a proposed row's certificate is already in the register",
		rule: "CC-REG-001",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.register(registerRow, venuesRow)
			row := proposedRow
			s.row = &row
		},
		want:   OutcomeError,
		detail: "2026-001 is already in register.csv",
	},
	{
		// The register's row for the same certificate names GigaScience; the
		// rules judge the row proposed, not the first one with its identifier.
		name: "a proposed row is judged, not the register's row for its certificate",
		rule: "CC-REG-005",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.register(registerRow, venuesRow)
			row := proposedRow
			row.Venue = "Somewhere else"
			s.row = &row
		},
		want:   OutcomeWarning,
		detail: "'Somewhere else' is not listed in venues.csv",
	},
	{
		name:   "a proposed row names a repository without a known prefix",
		rule:   "CC-REG-003",
		routes: proposing(func(row *RegisterRow) { row.Repository = "https://github.com/codecheckers/demo" }),
		want:   OutcomeError,
		detail: "https://github.com/codecheckers/demo",
	},
	{
		name:   "a copy in the CODECHECK organisation is where it should be",
		rule:   "CC-REG-009",
		routes: placed("github::codecheckers/demo", "GigaScience", organisationsCSV),
		want:   OutcomeOK,
		detail: "github::codecheckers/demo",
	},
	{
		name:   "an author's repository is not where the row should point",
		rule:   "CC-REG-009",
		routes: placed("github::a-made-up-author/paper", "GigaScience", organisationsCSV),
		want:   OutcomeWarning,
		detail: "github::a-made-up-author/paper is not in github::codecheckers or gitlab::cdchck",
	},
	{
		name:   "a venue's second organisation holds its checks",
		rule:   "CC-REG-009",
		routes: placed("github::agile-b/reviews|reports/08", "AGILEGIS", organisationsCSV),
		want:   OutcomeOK,
		detail: "an organisation of AGILEGIS",
	},
	{
		name:   "a venue's GitLab subgroup holds its checks",
		rule:   "CC-REG-009",
		routes: placed("gitlab::agile/reviews/paper", "AGILEGIS", organisationsCSV),
		want:   OutcomeOK,
		detail: "an organisation of AGILEGIS",
	},
	{
		name:   "one venue's organisation is not another's",
		rule:   "CC-REG-009",
		routes: placed("github::agile-a/paper", "GigaScience", organisationsCSV),
		want:   OutcomeWarning,
		detail: "is not in github::codecheckers",
	},
	{
		name:   "the warning names the venue's organisations",
		rule:   "CC-REG-009",
		routes: placed("github::a-made-up-author/paper", "AGILEGIS", organisationsCSV),
		want:   OutcomeWarning,
		detail: "github::agile-a, github::agile-b, gitlab::agile/reviews",
	},
	{
		name:   "an entry without a platform is named",
		rule:   "CC-REG-009",
		routes: placed("github::a-made-up-author/paper", "X", "name,label,organisations\nX,journal,github::x;nowhere\n"),
		want:   OutcomeWarning,
		detail: "cannot read 'nowhere'",
	},
	{
		name:   "a deposit has no organisation to be in",
		rule:   "CC-REG-009",
		routes: placed("osf::abcde", "GigaScience", organisationsCSV),
		want:   OutcomeOK,
		detail: "no organisation",
	},
	{
		name:   "without venues.csv an author's repository cannot be judged",
		rule:   "CC-REG-009",
		routes: placed("github::a-made-up-author/paper", "GigaScience", ""),
		want:   OutcomeSkipped,
		detail: "venues.csv",
	},
	{
		name:   "a venues.csv without the column allows the CODECHECK organisations only",
		rule:   "CC-REG-009",
		routes: placed("github::agile-a/paper", "JOSIS", venuesRow),
		want:   OutcomeWarning,
		detail: "is not in",
	},
	{
		name:   "a repository nobody can read is CC-REG-003's finding",
		rule:   "CC-REG-009",
		routes: placed("a-made-up-author", "GigaScience", organisationsCSV),
		want:   OutcomeSkipped,
		detail: "CC-REG-003",
	},
	{
		name:   "a proposed row has a type that is not one",
		rule:   "CC-REG-004",
		routes: proposing(func(row *RegisterRow) { row.Type = "magazine" }),
		want:   OutcomeError,
		detail: "'magazine' is not one of",
	},
	{
		name:   "a proposed row names a venue venues.csv does not list",
		rule:   "CC-REG-005",
		routes: proposing(func(row *RegisterRow) { row.Venue = "Somewhere else" }),
		want:   OutcomeWarning,
		detail: "'Somewhere else' is not listed in venues.csv",
	},
	{
		name:   "a proposed row agrees with the labels of its issue",
		rule:   "CC-REG-008",
		routes: proposing(nil),
		want:   OutcomeOK,
		detail: "issue #42 is labelled",
	},
	{
		name:   "a proposed row names a venue its issue's labels do not",
		rule:   "CC-REG-008",
		routes: proposing(func(row *RegisterRow) { row.Venue = "JOSIS" }),
		want:   OutcomeWarning,
		detail: "wants 'journal' and 'JOSIS'",
	},

	// --- the repository under check ---
	{
		name:       "a manifest file is not at the path the manifest declares",
		rule:       "CC-BUN-001",
		repository: "github::codecheckers/demo",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/raw/codecheckers/demo/HEAD/figure1.png", http.StatusNotFound)
		},
		want:   OutcomeError,
		detail: "figure1.png",
		lines:  []int{4},
	},
	{
		// Reported as absence, a rate limit would tell a codechecker their
		// manifest files are not committed.
		name:       "the repository is rate-limited, which is not a missing file",
		rule:       "CC-BUN-001",
		repository: "github::codecheckers/demo",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/raw/codecheckers/demo/HEAD/figure1.png", http.StatusTooManyRequests)
		},
		want:   OutcomeSkipped,
		detail: "429",
	},
	{
		name:       "the manifest file is only archived under codecheck/outputs, which is not where it was declared",
		rule:       "CC-BUN-001",
		repository: "github::codecheckers/demo",
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/raw/codecheckers/demo/HEAD/figure1.png", http.StatusNotFound)
			s.Text("/raw/codecheckers/demo/HEAD/codecheck/outputs/figure1.png", "PNG")
		},
		want:   OutcomeError,
		detail: "figure1.png",
	},
	{
		name:          "the repository does not answer",
		rule:          "CC-BUN-004",
		configuration: with("repository", `repository: "{{server}}/gone"`),
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/gone", http.StatusNotFound)
		},
		want:   OutcomeError,
		detail: "do not answer",
	},
	{
		// Used to pass: only a 404 counted against a repository (chekhov#11).
		name:          "a repository that could not be asked is not a pass",
		rule:          "CC-BUN-004",
		configuration: with("repository", `repository: "{{server}}/unavailable"`),
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/unavailable", http.StatusServiceUnavailable)
		},
		want:   OutcomeSkipped,
		detail: "1 of 1 could not be checked",
	},
	{
		name:          "the template's repository is not asked for",
		rule:          "CC-BUN-004",
		configuration: with("repository", `repository: "{{server}}/FIXME/FIXME"`),
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/FIXME/FIXME", http.StatusNotFound)
		},
		want:   OutcomeSkipped,
		detail: "is a placeholder",
	},

	// --- URLs taken from the file ---
	{
		name:          "the report URL is not there",
		rule:          "CC-CFG-012",
		configuration: with("report", `report: "{{server}}/missing-report"`),
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/missing-report", http.StatusNotFound)
		},
		want:   OutcomeInfo,
		detail: "answers 404",
		lines:  []int{15},
	},
	{
		name:          "the publisher blocks robots, which is not the same as a broken reference",
		rule:          "CC-MET-004",
		configuration: with("  reference", `  reference: "{{server}}/blocked"`),
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/blocked", http.StatusForbidden)
		},
		want:   OutcomeSkipped,
		detail: "blocks the check rather than failing it",
	},
	{
		name:          "the template's paper reference is not looked up",
		rule:          "CC-MET-004",
		configuration: with("  reference", `  reference: "{{server}}/doi/FIXME"`),
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/doi/FIXME", http.StatusNotFound)
		},
		want:   OutcomeSkipped,
		detail: "is a placeholder",
	},
	{
		name:          "a rate limit is a block, not a failure",
		rule:          "CC-MET-004",
		configuration: with("  reference", `  reference: "{{server}}/slow-down"`),
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/slow-down", http.StatusTooManyRequests)
		},
		want:   OutcomeSkipped,
		detail: "blocks the check rather than failing it",
	},
	{
		name:          "a further reference that does not resolve",
		rule:          "CC-MET-009",
		configuration: withReferenceOther("{{server}}/gone-reference"),
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/gone-reference", http.StatusNotFound)
		},
		want:   OutcomeWarning,
		detail: "gone-reference' answers 404",
	},
	{
		// The outage is named beside the finding, not instead of it.
		name:          "a broken reference is reported although another server is down",
		rule:          "CC-MET-009",
		configuration: withReferenceOther("{{server}}/gone-reference", "{{server}}/unavailable"),
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/gone-reference", http.StatusNotFound)
			s.Status("/unavailable", http.StatusServiceUnavailable)
		},
		want:   OutcomeWarning,
		detail: "not checked: '",
	},
	{
		// Used to pass as "1 entry(s) resolve", which read an outage as a
		// clean bill of health (chekhov#11).
		name:          "one reference down and one resolving is not a pass",
		rule:          "CC-MET-009",
		configuration: withReferenceOther("{{server}}/version-of-record", "{{server}}/unavailable"),
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Text("/version-of-record", "the version of record")
			s.Status("/unavailable", http.StatusServiceUnavailable)
		},
		want:   OutcomeSkipped,
		detail: "1 of 2 could not be checked",
	},
	{
		name:          "a reference that is not a URL is the form rule's to report",
		rule:          "CC-MET-009",
		configuration: withReferenceOther("see the supplement"),
		routes:        func(s *stub) { s.serveEverythingWell() },
		want:          OutcomeSkipped,
		detail:        "nothing to resolve",
	},
	{
		name:          "a placeholder report is not looked up",
		rule:          "CC-CFG-012",
		configuration: with("report", `report: "{{server}}/zenodo.example"`),
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/zenodo.example", http.StatusNotFound)
		},
		want:   OutcomeSkipped,
		detail: "placeholder",
	},
	{
		name:          "a server having a bad moment is not a broken reference",
		rule:          "CC-CFG-012",
		configuration: with("report", `report: "{{server}}/unavailable"`),
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Status("/unavailable", http.StatusServiceUnavailable)
		},
		want:   OutcomeSkipped,
		detail: "could not say",
	},
	{
		name:          "a further reference that resolves",
		rule:          "CC-MET-009",
		configuration: withReferenceOther("{{server}}/version-of-record"),
		routes: func(s *stub) {
			s.serveEverythingWell()
			s.Text("/version-of-record", "the version of record")
		},
		want:   OutcomeOK,
		detail: "1 entry(s) resolve",
	},
}

func TestStubbedServices(t *testing.T) {
	for _, testCase := range stubCases {
		t.Run(testCase.rule+" "+testCase.name, func(t *testing.T) {
			server := newStub(t)
			server.services.Metadata = testCase.metadata
			testCase.routes(server)

			configuration := testCase.configuration
			if configuration == "" {
				configuration = stubConfig
			}

			result := server.runFrom(t, configuration, testCase.repository, testCase.rule)
			if result.Outcome != testCase.want {
				t.Errorf("%s: outcome %q, want %q (%s)",
					testCase.rule, result.Outcome, testCase.want, result.Detail)
			}
			if !strings.Contains(result.Detail, testCase.detail) {
				t.Errorf("%s: detail %q does not contain %q",
					testCase.rule, result.Detail, testCase.detail)
			}
			if testCase.lines != nil && !slices.Equal(result.Lines, testCase.lines) {
				t.Errorf("%s: about lines %v, want %v", testCase.rule, result.Lines, testCase.lines)
			}
		})
	}
}

// A certificate in good order passes everything, against the same stubs. It is
// the control: without it, a case above could be passing because the fixture is
// broken rather than because the check works.
func TestStubbedServicesInGoodOrder(t *testing.T) {
	server := newStub(t)
	server.serveEverythingWell()
	server.services.reset()

	context := server.context(t, stubConfig, "github::codecheckers/demo")
	report, err := Run(context, "2.0", false)
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	for _, result := range report.Results {
		if _, needsService := RequiresService[result.Rule.ID]; !needsService {
			continue
		}
		switch result.Rule.ID {
		case "CC-MET-009":
			// No reference-other in this configuration, so there is nothing to
			// resolve; the rule says so rather than passing.
			continue
		}
		if result.Outcome != OutcomeOK {
			t.Errorf("%s: outcome %q, want ok (%s)",
				result.Rule.ID, result.Outcome, result.Detail)
		}
	}

	// The rules about the bundle read the repository the configuration came
	// from, so they have a verdict here too (chekhov#17).
	for _, id := range []string{"CC-BUN-001", "CC-BUN-002", "CC-BUN-003", "CC-BUN-005"} {
		if result := resultFor(t, report, id); result.Outcome != OutcomeOK {
			t.Errorf("%s: outcome %q, want ok (%s)", id, result.Outcome, result.Detail)
		}
	}
}

// Every rule that needs a service has to be exercised offline, by a stub case
// or by a cassette. A new rule with an API behind it then fails the fast suite,
// not only the weekly integration run.
func TestOfflineCoverageOfServiceRules(t *testing.T) {
	covered := map[string]bool{}
	for _, testCase := range stubCases {
		covered[testCase.rule] = true
	}
	for _, ids := range cassetteRules {
		for _, id := range ids {
			covered[id] = true
		}
	}

	for id, needs := range RequiresService {
		if !covered[id] {
			t.Errorf("%s needs %s and has no offline test: add a stub case or a cassette assertion",
				id, needs)
		}
	}
}
