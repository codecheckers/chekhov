package check

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

// githubDemo serves a listing of codecheckers/demo, or of a directory of it,
// and the files in it.
func githubDemo(stub *stub, dir string, files map[string]string, dirs ...string) {
	var entries []string
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}
	for name, text := range files {
		entries = append(entries, fmt.Sprintf(`{"name": %q, "type": "file", "size": %d}`, name, len(text)))
		stub.Text("/raw/codecheckers/demo/HEAD/"+prefix+name, text)
	}
	slices.Sort(entries)
	for _, name := range dirs {
		entries = append(entries, fmt.Sprintf(`{"name": %q, "type": "dir"}`, name))
	}
	stub.JSON("/github/repos/codecheckers/demo/contents/"+dir, "["+strings.Join(entries, ",")+"]")
}

func evidenceOf(t *testing.T, stub *stub, spec string) RepositoryEvidence {
	t.Helper()
	parsed, err := ParseRepositorySpec(spec)
	if err != nil {
		t.Fatal(err)
	}
	evidence, err := stub.services.RepositoryEvidence(parsed)
	if err != nil {
		t.Fatalf("evidence: %v", err)
	}
	return evidence
}

func dependencyNames(evidence RepositoryEvidence) []string {
	var names []string
	for _, file := range evidence.Dependencies {
		names = append(names, file.Name)
	}
	return names
}

func TestRepositoryEvidenceReadsOnlyWhatTheListingNames(t *testing.T) {
	stub := newStub(t)
	githubDemo(stub, "", map[string]string{"readme.MD": "About ecology.", "DESCRIPTION": "Imports: vegan\n",
		"renv.lock": "{}", "data.csv": "a"}, ".binder", "results")
	githubDemo(stub, ".binder", map[string]string{"environment.yml": "dependencies:\n  - obspy\n"})

	evidence := evidenceOf(t, stub, "github::codecheckers/demo")
	if evidence.Readme == nil || evidence.Readme.Text != "About ecology." ||
		evidence.Readme.URL != "https://github.com/codecheckers/demo/blob/HEAD/readme.MD" {
		t.Errorf("readme %+v", evidence.Readme)
	}
	// The manifest, not the lock file beside it, which names what it pulls in.
	if got := dependencyNames(evidence); !slices.Equal(got, []string{"DESCRIPTION", ".binder/environment.yml"}) {
		t.Errorf("dependency files %v", got)
	}
	if evidence.Config != nil || len(evidence.Unread) != 0 {
		t.Errorf("a codecheck.yml that is not there was reported: %+v, %v", evidence.Config, evidence.Unread)
	}
	if len(evidence.FileLanguages) != 0 {
		t.Errorf("languages %v inferred where the platform counts them", evidence.FileLanguages)
	}
}

func TestRepositoryEvidenceFallsBackToTheLockFile(t *testing.T) {
	stub := newStub(t)
	// install.R often only restores the lock file, so it does not stand for it.
	githubDemo(stub, "", map[string]string{"renv.lock": "\"Package\": \"sf\"", "install.R": "renv::restore()"})
	evidence := evidenceOf(t, stub, "github::codecheckers/demo")
	if got := dependencyNames(evidence); !slices.Equal(got, []string{"install.R", "renv.lock"}) {
		t.Errorf("dependency files %v", got)
	}
	if evidence.Dependencies[0].Lock || !evidence.Dependencies[1].Lock {
		t.Errorf("which is the lock file: %+v", evidence.Dependencies)
	}
}

func TestRepositoryEvidenceNamesAFileItCouldNotRead(t *testing.T) {
	stub := newStub(t)
	githubDemo(stub, "", map[string]string{"README.md": "x", "DESCRIPTION": "Imports: vegan\n"})
	stub.Status("/raw/codecheckers/demo/HEAD/README.md", http.StatusForbidden)

	evidence := evidenceOf(t, stub, "github::codecheckers/demo")
	if len(evidence.Unread) != 1 || evidence.Unread[0].Name != "README.md" || evidence.Readme != nil {
		t.Errorf("unread %+v, readme %+v", evidence.Unread, evidence.Readme)
	}
	if len(evidence.Dependencies) != 1 {
		t.Error("one unreadable file cost the others")
	}
}

// A README can be anything. Only the start is read, and not more than that is
// downloaded: a dozen files of megabytes would not fit the deployment.
func TestRepositoryEvidenceCutsALargeFile(t *testing.T) {
	stub := newStub(t)
	githubDemo(stub, "", map[string]string{"README.md": ""})
	var sent atomic.Int64
	stub.Handle("/raw/codecheckers/demo/HEAD/README.md", func(w http.ResponseWriter, _ *http.Request) {
		chunk := []byte(strings.Repeat("é", 32<<10))
		for range 1000 {
			n, err := w.Write(chunk)
			sent.Add(int64(n))
			if err != nil {
				return
			}
		}
	})
	evidence := evidenceOf(t, stub, "github::codecheckers/demo")
	if evidence.Readme == nil || !evidence.Readme.Cut || len(evidence.Readme.Text) > evidenceLimit {
		t.Fatalf("a large file was not cut")
	}
	if sent.Load() > 32<<20 {
		t.Errorf("%d bytes were sent for the first %d", sent.Load(), evidenceLimit)
	}
}

func TestRepositoryEvidenceReadsAFewDependencyFiles(t *testing.T) {
	stub := newStub(t)
	files := map[string]string{}
	for i := range mostDependencyFiles + 3 {
		files[fmt.Sprintf("requirements-%02d.txt", i)] = "obspy\n"
	}
	githubDemo(stub, "", files)
	evidence := evidenceOf(t, stub, "github::codecheckers/demo")
	if len(evidence.Dependencies) != mostDependencyFiles || evidence.Skipped != 3 {
		t.Errorf("read %d and skipped %d", len(evidence.Dependencies), evidence.Skipped)
	}
}

// A directory is one check of a collection, and the root is the collection's.
func TestRepositoryEvidenceOfASubDirectory(t *testing.T) {
	stub := newStub(t)
	githubDemo(stub, "", map[string]string{"README.md": "The collection.", "requirements.txt": "obspy\n"})
	githubDemo(stub, "reports/7", map[string]string{"README.md": "The report.", "DESCRIPTION": "Imports: sf\n"})

	evidence := evidenceOf(t, stub, "github::codecheckers/demo|reports/7")
	if evidence.Readme == nil || evidence.Readme.Text != "The report." {
		t.Errorf("readme %+v", evidence.Readme)
	}
	if got := dependencyNames(evidence); !slices.Equal(got, []string{"reports/7/DESCRIPTION"}) {
		t.Errorf("dependency files %v", got)
	}
	if url := evidence.Dependencies[0].URL; url != "https://github.com/codecheckers/demo/blob/HEAD/reports/7/DESCRIPTION" {
		t.Errorf("url %s", url)
	}
}

// Whether a named codechecker ends the search is for the caller to say, who
// knows whether this is the repository under check or one it cites.
func TestRepositoryEvidenceReadsOnPastANamedCodechecker(t *testing.T) {
	stub := newStub(t)
	githubDemo(stub, "", map[string]string{"README.md": "x", "codecheck.yml": "codechecker:\n  - name: Made Up\n    ORCID: 0000-0002-1825-0097\n"})
	evidence := evidenceOf(t, stub, "github::codecheckers/demo")
	if evidence.Config == nil || len(evidence.Config.NamedCodecheckers()) != 1 {
		t.Fatalf("config %+v", evidence.Config)
	}
	if evidence.Readme == nil {
		t.Error("the README was not read")
	}
}

func TestNamedCodecheckersPassesOverTheTemplate(t *testing.T) {
	config := Config{Codechecker: []Person{
		{Name: "FIXME", ORCID: "0000-0002-1825-0097"},
		{Name: "Made Up", ORCID: orcidPlaceholder},
		{Name: "  "},
		{Name: "Without ORCID"},
		{ORCID: "https://orcid.org/0000-0002-1825-0097"},
	}}
	if named := config.NamedCodecheckers(); len(named) != 2 || named[0].Name != "Without ORCID" {
		t.Errorf("named %+v", named)
	}
}

func TestRepositoryEvidenceSaysWhenTheYAMLIsBroken(t *testing.T) {
	stub := newStub(t)
	githubDemo(stub, "", map[string]string{"codecheck.yml": "paper: [unclosed @made-up", "README.md": "x"})
	evidence := evidenceOf(t, stub, "github::codecheckers/demo")
	if len(evidence.Unread) != 1 || strings.Contains(evidence.Unread[0].Err.Error(), "made-up") {
		t.Errorf("unread %+v", evidence.Unread)
	}
	if evidence.Readme == nil {
		t.Error("a broken codecheck.yml cost the README")
	}
}

func TestRepositoryEvidenceOfDeposits(t *testing.T) {
	stub := newStub(t)
	stub.JSON("/osf/nodes/ab12c/files/osfstorage/", fmt.Sprintf(`{"data": [
	  {"attributes": {"name": "analysis.R", "kind": "file", "size": 10}},
	  {"attributes": {"name": "README.txt", "kind": "file", "size": 10}, "links": {"download": %q}}
	], "links": {}}`, stub.At("/osf-download/readme")))
	stub.Text("/osf-download/readme", "About ecology.")
	stub.JSON("/zenodo/records/7", fmt.Sprintf(`{"files": [{"key": "run.py", "size": 5},
	  {"key": "requirements.txt", "size": 5, "links": {"self": %q}}]}`, stub.At("/zenodo-download/requirements")))
	stub.Text("/zenodo-download/requirements", "obspy\n")

	osf := evidenceOf(t, stub, "osf::ab12c")
	if !slices.Equal(osf.FileLanguages, []string{"R"}) || osf.Readme == nil || osf.Readme.URL != "https://osf.io/ab12c/" {
		t.Errorf("osf %v, %+v", osf.FileLanguages, osf.Readme)
	}
	zenodo := evidenceOf(t, stub, "zenodo::7")
	if !slices.Equal(zenodo.FileLanguages, []string{"Python"}) || len(zenodo.Dependencies) != 1 {
		t.Errorf("zenodo %v, %+v", zenodo.FileLanguages, zenodo.Dependencies)
	}
}

// Files are read at once, and a GitLab bundle remembers which branch answered:
// go test -race is what this one is for.
func TestRepositoryEvidenceOfGitLab(t *testing.T) {
	stub := newStub(t)
	stub.JSON("/gitlab/api/v4/projects/cdchck/demo/repository/tree", `[{"name": "README.md", "type": "blob"},
	  {"name": "requirements.txt", "type": "blob"}, {"name": "setup.py", "type": "blob"}]`)
	for _, name := range []string{"README.md", "requirements.txt", "setup.py"} {
		stub.Text("/gitlab/cdchck/demo/-/raw/master/"+name, "obspy\n")
	}
	evidence := evidenceOf(t, stub, "gitlab::cdchck/demo")
	if evidence.Readme == nil || len(evidence.Dependencies) != 2 {
		t.Errorf("evidence %+v", evidence)
	}
}

// An empty repository has no listing, which GitHub answers with a 404.
func TestRepositoryEvidenceOfNothing(t *testing.T) {
	stub := newStub(t)
	if evidence := evidenceOf(t, stub, "github::codecheckers/empty"); evidence.Readme != nil {
		t.Errorf("evidence %+v", evidence)
	}
	if _, err := stub.services.RepositoryEvidence(RepositorySpec{Type: "zenodo", Path: "9"}); err == nil {
		t.Error("a record that is not there was read as empty")
	}
	if _, err := stub.services.RepositoryEvidence(RepositorySpec{Type: "github", Path: "codecheckers/empty", SubPath: "x"}); err == nil {
		t.Error("a directory that is not there was read as empty")
	}
	var offline *Services
	if _, err := offline.RepositoryEvidence(RepositorySpec{Type: "github", Path: "a/b"}); err == nil {
		t.Error("an offline bot read a repository")
	}
}

func TestTags(t *testing.T) {
	stub := newStub(t)
	stub.JSON("/github/repos/codecheckers/demo", `{"topics": ["machine-learning", "r"]}`)
	stub.JSON("/gitlab/api/v4/projects/cdchck/demo", `{"topics": ["ecology"]}`)
	stub.JSON("/osf/nodes/ab12c/", `{"data": {"attributes": {"tags": ["psychology"]}}}`)
	stub.JSON("/zenodo/records/7", `{"metadata": {"keywords": ["remote sensing"]}}`)
	stub.JSON("/zenodo/records/8", `{"metadata": {"keywords": "one, word"}}`)
	for spec, want := range map[string][]string{
		"github::codecheckers/demo": {"machine-learning", "r"}, "gitlab::cdchck/demo": {"ecology"},
		"osf::ab12c": {"psychology"}, "zenodo::7": {"remote sensing"}, "zenodo::8": nil,
	} {
		parsed, _ := ParseRepositorySpec(spec)
		tags, err := stub.services.Tags(parsed)
		if err != nil || !slices.Equal(tags, want) {
			t.Errorf("%s: %v, %v, want %v", spec, tags, err, want)
		}
		if stub.services.TagsURL(parsed) == "" {
			t.Errorf("%s: no address for its tags", spec)
		}
	}
	stub.Status("/github/repos/codecheckers/demo2", http.StatusForbidden)
	if _, err := stub.services.Tags(RepositorySpec{Type: "github", Path: "codecheckers/demo2"}); err == nil {
		t.Error("a 403 was read as no tags")
	}
}

// The knitted README.html comes first in the alphabet and is mostly scripts.
func TestRepositoryEvidencePrefersAReadmeInText(t *testing.T) {
	for want, others := range map[string][]string{
		"README.md":  {"README.html", "README.docx", "README"},
		"README.Rmd": {"README.html", "README.pdf"},
		"readme":     {"README.html"},
		"README.rst": {"README.de"},
	} {
		stub := newStub(t)
		files := map[string]string{want: "About ecology."}
		for _, other := range others {
			files[other] = "x"
		}
		githubDemo(stub, "", files)
		if evidence := evidenceOf(t, stub, "github::codecheckers/demo"); evidence.Readme == nil || evidence.Readme.Name != want {
			t.Errorf("read %+v, want %s", evidence.Readme, want)
		}
	}
	stub := newStub(t)
	githubDemo(stub, "", map[string]string{"README.pdf": "x"})
	if evidence := evidenceOf(t, stub, "github::codecheckers/demo"); evidence.Readme != nil {
		t.Error("a PDF was read as text")
	}
}

// The branch is whatever the project calls it, and HEAD is always that.
func TestAGitLabFileIsReadFromADefaultBranchOfAnyName(t *testing.T) {
	stub := newStub(t)
	stub.Text("/gitlab/cdchck/demo/-/raw/HEAD/README.md", "About ecology.")
	raw, err := bundleFor(RepositorySpec{Type: "gitlab", Path: "cdchck/demo"}, stub.services).Read("README.md")
	if err != nil || string(raw) != "About ecology." {
		t.Errorf("read %q, %v", raw, err)
	}
}

// The DOI goes into a reply, and the file is somebody else's.
func TestPaperDOIIsOnlyADOI(t *testing.T) {
	for reference, want := range map[string]string{
		"https://doi.org/10.1016/S0140-6736(20)30183-5": "10.1016/S0140-6736(20)30183-5",
		"10.1234/[open](https://example.invalid)x":      "",
		"10.1234/(www.example.invalid":                  "",
		"https://doi.org/10.5281/zenodo.FIXME":          "",
		"https://example.invalid/article-without-a-doi": "",
	} {
		if got := (Config{Paper: Paper{Reference: reference}}).PaperDOI(); got != want {
			t.Errorf("%q: %q, want %q", reference, got, want)
		}
	}
}
