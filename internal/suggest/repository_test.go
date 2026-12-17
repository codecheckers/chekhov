package suggest

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/codecheckers/chekhov/internal/command"
)

const demoPeople = "name,handle,ORCID,fields,languages\n" +
	"Ada,@made-up-ada,0000-0000-0000-0001,\"ecology, machine learning, containers, tensorflow\",\"R, Make, Go\"\n" +
	"Bo,@made-up-bo,0000-0000-0000-0002,\"GIS, seismology\",\"Python, Rcpp\"\n"

// demo serves codecheckers/demo with these files.
func (w *world) demo(files map[string]string) {
	w.Text(listPath, demoPeople)
	w.services.RawContent = w.At("/raw")
	w.JSON("/github/repos/codecheckers/demo/languages", `{}`)
	var entries []string
	for name, text := range files {
		entries = append(entries, fmt.Sprintf(`{"name": %q, "type": "file", "size": %d}`, name, len(text)))
		w.Text("/raw/codecheckers/demo/HEAD/"+name, text)
	}
	slices.Sort(entries)
	w.JSON("/github/repos/codecheckers/demo/contents/", "["+strings.Join(entries, ",")+"]")
}

func (w *world) gather() Evidence {
	codecheckers, _ := Load(w.services, w.settings)
	return Gather(w.services, VocabularyOf(codecheckers), Hints([]string{"codecheckers/demo"}, ""))
}

func hasSource(evidence Evidence, what string) bool {
	return slices.ContainsFunc(evidence.Sources, func(s command.Source) bool {
		return strings.Contains(s.What, what) && s.URL != ""
	})
}

func TestGatherReadsTheREADMEForFieldsOnly(t *testing.T) {
	world := newWorld(t)
	world.demo(map[string]string{"README.md": "# Ecology\nMake sure you go to the folder.\n" +
		"![GIS](https://example.invalid/badge.svg) [here](https://example.invalid/seismology)\n" +
		"<!-- GIS --> <img alt=\"seismology\"> `GIS`\n```r\nlibrary(seismology)\n```\n" +
		"See https://doi.org/10.1000/somebody-else and https://github.com/codecheckers/other\n"})

	evidence := world.gather()
	if !equal(evidence.Fields, []string{"ecology"}) || len(evidence.Languages) != 0 {
		t.Errorf("fields %v, languages %v", evidence.Fields, evidence.Languages)
	}
	if !hasSource(evidence, "README.md") {
		t.Errorf("sources %v do not name the README", evidence.Sources)
	}
	if len(evidence.Unread) != 0 {
		t.Errorf("a link in the README was followed: %v", evidence.Unread)
	}
}

func TestGatherReadsDependencyFiles(t *testing.T) {
	world := newWorld(t)
	world.demo(map[string]string{
		"requirements.txt": "obspy\ntensorflow\nmade-up-package\n",
		"DESCRIPTION":      "Imports: sf, Rcpp\n",
		"Dockerfile":       "FROM rocker/r-ver\n",
	})
	evidence := world.gather()
	for _, want := range []string{"R", "Python", "Rcpp"} {
		if !contains(evidence.Languages, want) {
			t.Errorf("languages %v lack %s", evidence.Languages, want)
		}
	}
	for _, want := range []string{"seismology", "GIS", "tensorflow", "machine learning"} {
		if !contains(evidence.Fields, want) {
			t.Errorf("fields %v lack %s", evidence.Fields, want)
		}
	}
	// What nobody declares is not evidence, and a Dockerfile says little
	// about a paper.
	for _, unwanted := range []string{"made-up-package", "geospatial", "containers"} {
		if contains(evidence.Fields, unwanted) {
			t.Errorf("fields %v name %s", evidence.Fields, unwanted)
		}
	}
	for _, file := range []string{"requirements.txt", "DESCRIPTION", "Dockerfile"} {
		if !hasSource(evidence, file) {
			t.Errorf("sources %v do not name %s", evidence.Sources, file)
		}
	}
}

func TestGatherReadsTags(t *testing.T) {
	world := newWorld(t)
	world.demo(nil)
	world.JSON("/github/repos/codecheckers/demo", `{"topics": ["machine-learning", "r", "go-to", "@made-up-tag"]}`)
	evidence := world.gather()
	if !equal(evidence.Fields, []string{"machine learning"}) || !equal(evidence.Languages, []string{"R"}) {
		t.Errorf("fields %v, languages %v", evidence.Fields, evidence.Languages)
	}
	if !hasSource(evidence, "tags of") {
		t.Errorf("sources %v", evidence.Sources)
	}
}

func TestGatherReadsTheConfiguration(t *testing.T) {
	world := newWorld(t)
	world.demo(map[string]string{"codecheck.yml": "paper:\n  title: Ecology in R\n  authors:\n" +
		"    - name: Ada\n      ORCID: 0000-0000-0000-0001\n  reference: https://doi.org/10.1000/fake\n" +
		"codechecker:\n  - name: FIXME\n    ORCID: 0000-0000-0000-0000\n"})
	world.JSON("/openalex/works", `{"results": [{"display_name": "A paper", "keywords": [{"display_name": "Seismology", "score": 0.9}]}]}`)

	evidence := world.gather()
	if len(evidence.Named) != 0 {
		t.Fatalf("the template's codechecker stopped the suggestion: %+v", evidence.Named)
	}
	if !contains(evidence.Fields, "ecology") || !contains(evidence.Fields, "seismology") || !contains(evidence.Languages, "R") {
		t.Errorf("fields %v, languages %v", evidence.Fields, evidence.Languages)
	}
	codecheckers, _ := Load(world.services, world.settings)
	if out := ruledOut(codecheckers, evidence.Authors, Excluded{}); out["made-up-ada"] == "" {
		t.Errorf("an author the codecheck.yml names may be suggested: %v", out)
	}
	if !hasSource(evidence, "codecheck.yml") {
		t.Errorf("sources %v", evidence.Sources)
	}
}

func TestGatherStopsAtANamedCodechecker(t *testing.T) {
	world := newWorld(t)
	world.demo(map[string]string{"README.md": "Ecology", "codecheck.yml": "codechecker:\n  - name: Bo\n    ORCID: 0000-0000-0000-0002\n"})
	evidence := world.gather()
	if len(evidence.Named) != 1 || !strings.HasSuffix(evidence.NamedIn.URL, "/codecheck.yml") {
		t.Errorf("named %+v in %+v", evidence.Named, evidence.NamedIn)
	}
}

func TestGatherInfersTheLanguagesOfADeposit(t *testing.T) {
	world := newWorld(t)
	world.Text(listPath, demoPeople)
	world.services.Zenodo = world.At("/zenodo")
	world.JSON("/zenodo/records/7", `{"files": [{"key": "run.R", "size": 5}], "metadata": {"keywords": ["Ecology"]}}`)
	codecheckers, _ := Load(world.services, world.settings)
	evidence := Gather(world.services, VocabularyOf(codecheckers), Hints([]string{"zenodo::7"}, ""))
	if !equal(evidence.Languages, []string{"R"}) || !equal(evidence.Fields, []string{"ecology"}) {
		t.Errorf("languages %v, fields %v", evidence.Languages, evidence.Fields)
	}
	if !hasSource(evidence, "inferred from file names") || len(evidence.Unread) != 0 {
		t.Errorf("sources %v, unread %v", evidence.Sources, evidence.Unread)
	}
}

// Whatever a repository holds was written by somebody: a file name is the one
// piece of it the reply repeats.
func TestGatherDoesNotRepeatAMentionFromARepository(t *testing.T) {
	world := newWorld(t)
	const name = "Dockerfile.@made-up-somebody"
	world.demo(map[string]string{name: "FROM x", "README.md": "@made-up-somebody"})
	world.Status("/raw/codecheckers/demo/HEAD/"+name, http.StatusForbidden)
	evidence := world.gather()
	if len(evidence.Unread) != 1 || strings.Contains(evidence.Unread[0], "@") {
		t.Errorf("unread %v", evidence.Unread)
	}
}

// Only the repository under check can say that its codechecker is found. One
// that a pasted text cites is another check's, and so is a second one in the
// issue.
func TestGatherStopsOnlyAtTheRepositoryUnderCheck(t *testing.T) {
	const finished = "codechecker:\n  - name: Bo\n    ORCID: 0000-0000-0000-0002\n"
	const link = "See https://github.com/codecheckers/demo for the code."
	for _, testCase := range []struct {
		name  string
		hint  Hint
		stops bool
	}{
		{"named in the command", Hint{Kind: "repository", Value: "codecheckers/demo"}, true},
		{"the first in the issue", Hint{Kind: "text", Value: link, From: "this check's issue, #1", IsThisCheck: true}, true},
		{"the second in the issue", Hint{Kind: "text", Value: "https://github.com/codecheckers/first " + link, IsThisCheck: true}, false},
		{"in a pasted text", Hint{Kind: "text", Value: link}, false},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			world := newWorld(t)
			world.demo(map[string]string{"README.md": "Ecology", "codecheck.yml": finished})
			world.JSON("/github/repos/codecheckers/first/languages", `{}`)
			codecheckers, _ := Load(world.services, world.settings)
			evidence := Gather(world.services, VocabularyOf(codecheckers), []Hint{testCase.hint})
			if stops := len(evidence.Named) > 0; stops != testCase.stops {
				t.Errorf("stopped %v, want %v", stops, testCase.stops)
			}
			if !testCase.stops && !contains(evidence.Fields, "ecology") {
				t.Errorf("the rest of the repository was not read: %v", evidence.Fields)
			}
		})
	}
}

// A lock file names everything the packages pull in, Rcpp under sf included:
// what it says of the paper is the package table's, and no language.
func TestGatherTakesOnlyPackagesFromALockFile(t *testing.T) {
	world := newWorld(t)
	world.demo(map[string]string{"renv.lock": `"Package": "sf", "Package": "Rcpp", "Package": "obspy"`})
	evidence := world.gather()
	if len(evidence.Languages) != 0 {
		t.Errorf("languages %v from a lock file", evidence.Languages)
	}
	if !equal(evidence.Fields, []string{"GIS"}) {
		t.Errorf("fields %v, want the package table's only", evidence.Fields)
	}
}
