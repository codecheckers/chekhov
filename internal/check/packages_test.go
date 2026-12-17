package check

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// One file of each format the suggestion reads, with what it declares and the
// lines that only look like a package.
func TestPackagesOfADependencyFile(t *testing.T) {
	cases := []struct {
		file, text string
		languages  string
		packages   string
	}{
		{"DESCRIPTION", "Package: demo\nTitle: Uses lme4 in prose\nDepends:\n    R (>= 4.1),\n    sf\nImports: terra (>= 1.0), dplyr\nRemotes: made-up/gstat\nLicense: MIT\n",
			"R", "R/sf R/terra R/dplyr R/gstat"},
		{"renv.lock", "{\n  \"Packages\": {\n    \"sf\": {\n      \"Package\": \"sf\",\n      \"Version\": \"1.0\"\n    }\n  }\n}\n",
			"R", "R/sf"},
		{"install.R", "# install.packages(\"commented\")\ninstall.packages(c(\"sf\", 'mice'))\nremotes::install_github(\"made-up/stylo\")\noptions(repos = \"https://cran.example.invalid\")\n",
			"R", "R/sf R/mice R/stylo"},
		{"requirements-dev.txt", "# geopandas\nscikit-learn==1.2\nnumpy>=1.0  # pandas\nobspy\nxarray[io]>=1\n-r other.txt\ngit+https://example.invalid/x.git\n",
			"Python", "Python/scikit-learn Python/numpy Python/obspy Python/xarray"},
		{"pyproject.toml", "[build-system]\nrequires = [\"setuptools\"]\n[project]\nname = \"demo\"\ndependencies = [\n  \"mne[hdf5]>=1\",\n  \"nilearn\",\n]\nkeywords = [\"engineering\"]\n[project.optional-dependencies]\ntest = [\"pytest\"]\n[tool.poetry.dependencies]\npython = \"^3.11\"\nastropy = \"^6\"\n[tool.ruff]\nselect = [\"E\"]\n",
			"Python", "Python/mne Python/nilearn Python/pytest Python/astropy"},
		{"setup.py", "setup(name='demo',\n  install_requires=['mesa', \"simpy>=4\"],\n  keywords=['models'])\n",
			"Python", "Python/mesa Python/simpy"},
		{"setup.cfg", "[metadata]\nname = demo\n[options]\ninstall_requires =\n    mesa\n    # a comment\n\n    simpy>=4\npackages = find:\n",
			"Python", "Python/mesa Python/simpy"},
		{"Pipfile", "[[source]]\nurl = \"https://pypi.org/simple\"\n[packages]\nspacy = \"*\"\n[requires]\npython_version = \"3.11\"\n",
			"Python", "Python/spacy"},
		{"Pipfile.lock", "{\n    \"_meta\": {\n        \"hash\": {\n        }\n    },\n    \"default\": {\n        \"spacy\": {\n            \"hashes\": []\n        }\n    }\n}\n",
			"Python", "Python/spacy"},
		{"poetry.lock", "[[package]]\nname = \"spacy\"\nversion = \"3\"\n", "Python", "Python/spacy"},
		{"uv.lock", "[[package]]\nname = \"spacy\"\nversion = \"3\"\n", "Python", "Python/spacy"},
		{"environment.yml", "name: demo\nchannels:\n  - bioconda\ndependencies:\n  - r-base=4.1\n  - r-sf\n  - bioconductor-deseq2\n  - conda-forge::samtools=1.9\n  - pip:\n    - scanpy==1.9\n",
			"R Python", "R/sf R/deseq2 Python/samtools conda/samtools Python/scanpy"},
		{"Project.toml", "name = \"Demo\"\n[deps]\nAgents = \"46ada45e-f475-11e8-01d0-f70cc89e6671\"\n[compat]\njulia = \"1.9\"\n",
			"Julia", "Julia/Agents"},
		{"Manifest.toml", "[[deps.Agents]]\nversion = \"5\"\n", "Julia", "Julia/Agents"},
		{"package.json", "{\"name\": \"demo\", \"dependencies\": {\"jspsych\": \"7\"}, \"devDependencies\": {\"@turf/turf\": \"6\"}, \"scripts\": {\"build\": \"x\"}}",
			"JavaScript", "npm/jspsych npm/@turf/turf"},
		{"Dockerfile", "FROM --platform=linux/amd64 rocker/r-ver:4.2\nRUN pip install scanpy\n", "R", ""},
		{"Dockerfile.gpu", "FROM docker.io/library/python:3.11-slim AS base\n", "Python", ""},
		{"Containerfile", "FROM ubuntu:22.04\n", "", ""},
		{"demo.def", "Bootstrap: docker\nFrom: julia:1.9\n", "Julia", ""},
		{"Snakefile", "rule all:\n  input: 'scanpy'\n", "Snakemake", ""},
		{"nextflow.config", "process.container = 'x'\n", "Nextflow", ""},
	}
	for _, testCase := range cases {
		t.Run(testCase.file, func(t *testing.T) {
			kind := dependencyKindOf(testCase.file)
			if kind == nil {
				t.Fatalf("%s is not read", testCase.file)
			}
			languages, packages := kind.read(testCase.text)
			if got := strings.Join(languages, " "); got != testCase.languages {
				t.Errorf("languages %q, want %q", got, testCase.languages)
			}
			var names []string
			for _, found := range packages {
				names = append(names, found.Registry+"/"+found.Name)
			}
			if got := strings.Join(names, " "); got != testCase.packages {
				t.Errorf("packages %q, want %q", got, testCase.packages)
			}
		})
	}
	for _, name := range []string{"README.md", "codecheck.yml", "script.R", "my-requirements.csv", "DESCRIPTION.md", "Makefile"} {
		if dependencyKindOf(name) != nil {
			t.Errorf("%s is read as a dependency file", name)
		}
	}
}

// A file cut short is read as far as it goes, whatever its format.
func TestADependencyFileCutShortDoesNotPanic(t *testing.T) {
	for _, text := range []string{"", "{", "[", "[project]\ndependencies = [\"a", "dependencies:\n  -", "FROM", "{\"dependencies\": {\"a\": "} {
		for _, kind := range dependencyKinds {
			kind.read(text)
		}
	}
}

// Case never separates two packages of one registry, and on PyPI neither do
// the dash, the dot and the underscore.
func TestPackageKey(t *testing.T) {
	if (Package{RegistryPython, "Inspect_AI"}).Key() != (Package{RegistryPython, "inspect-ai"}).Key() {
		t.Error("PyPI names that are one package have two keys")
	}
	if (Package{RegistryR, "data.table"}).Key() == (Package{RegistryR, "data-table"}).Key() {
		t.Error("R names were compared the way PyPI's are")
	}
	if (Package{RegistryPython, "pangolin"}).Key() == (Package{RegistryConda, "pangolin"}).Key() {
		t.Error("one name in two registries is two packages")
	}
}

func TestLanguagesOfFileNames(t *testing.T) {
	got := languagesOfFiles([]BundleEntry{
		{Name: "small.py", Size: 10}, {Name: "big.R", Size: 500}, {Name: "more.Rmd", Size: 500}, {Name: "more.ipynb", Size: 20},
		{Name: "unsized.do", Size: SizeUnknown}, {Name: "data.csv", Size: 9000},
		{Name: "scripts.R", IsDir: true, Size: SizeUnknown}, {Name: "renv.lock", Size: 1},
	})
	if !slices.Equal(got, []string{"R", "Python", "Stata"}) {
		t.Errorf("languages %v, want the most bytes first and no data file", got)
	}
}

// The files are somebody else's, and parsed without a timeout: one written to
// be awkward must not keep the deployment's half a CPU busy.
func TestAnAwkwardDependencyFileIsReadInNoTime(t *testing.T) {
	for file, text := range map[string]string{
		"pyproject.toml": "[dependency-groups]\n" + strings.Repeat("a=[]\n", evidenceLimit/5),
		"setup.py":       strings.Repeat("install_requires=[\n", evidenceLimit/19),
		"install.R":      strings.Repeat("install.packages(\n", evidenceLimit/18),
	} {
		unclosed := strings.ReplaceAll(text, "]", "")
		for _, written := range []string{text, unclosed} {
			start := time.Now()
			dependencyKindOf(file).read(written)
			if took := time.Since(start); took > 2*time.Second {
				t.Errorf("%s took %s", file, took)
			}
		}
	}
}

// An array that never closes is read as far as it goes.
func TestPackagesOfAnUnclosedBracket(t *testing.T) {
	_, packages := dependencyKindOf("pyproject.toml").read(
		"[dependency-groups]\na = [\"mne\"]\nb = [\"obspy\",\n  \"mesa\"]\nc = [\"simpy\"\n")
	if len(packages) != 4 {
		t.Errorf("packages %v", packages)
	}
}
