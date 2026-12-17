package check

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
)

// What a repository is written in.
//
// The first thing an editor wants to know about a repository under check is
// whether they can find somebody who can run it, and that is a question about
// languages. GitHub and GitLab both count the bytes per language for a
// repository and will say so without a token; OSF and Zenodo hold a deposit of
// files and know nothing about what is in them.
//
// This is the seed of codecheckers/chekhov#8, which reports the languages, the
// licence and the size of the repository under check. `codecheckers suggest`
// needs the languages before #8 lands, so they are written here, once, for
// both to use.

// ErrNoLanguages is a source that cannot answer the question at all, as
// opposed to one that could not be reached. An archive deposit has no language
// statistics, and never will.
var ErrNoLanguages = errors.New("this kind of repository does not report languages")

// Languages are the languages of a repository, most bytes first.
//
// A repository that answers nothing is not an error: an empty repository, or
// one holding only data, has no languages, and that is worth reporting as it
// is.
func (s *Services) Languages(spec RepositorySpec) ([]string, error) {
	if !s.Enabled() {
		return nil, fmt.Errorf("reading the languages of %s needs the external services", spec)
	}

	url := s.LanguagesURL(spec)
	if url == "" {
		return nil, fmt.Errorf("%s: %w", spec, ErrNoLanguages)
	}

	// Both APIs answer an object of language to share, the shares being bytes
	// on GitHub and percentages on GitLab. Which of the two does not matter:
	// only the order does.
	shares := map[string]float64{}
	var err error
	if spec.Type == "github" {
		// The GitHub API wants its own Accept header, and takes the token.
		err = s.github(url, &shares)
	} else {
		err = s.getJSON(url, nil, &shares)
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the languages of %s: %w", spec, err)
	}

	maps.DeleteFunc(shares, func(language string, _ float64) bool { return strings.TrimSpace(language) == "" })
	return largestFirst(shares), nil
}

// LanguagesURL is where Languages asks, empty for a source that counts none.
func (s *Services) LanguagesURL(spec RepositorySpec) string {
	if !spec.isForge() {
		return ""
	}
	return s.TagsURL(spec) + "/languages"
}

// fileLanguages are the languages of scripts by extension, named as GitHub
// names them, for a deposit nobody counts the languages of. A .qmd and an
// .ipynb can hold others, and mostly do not. codecheckers/chekhov#58 has what
// is left to do.
var fileLanguages = map[string]string{
	".r": "R", ".rmd": "R", ".rnw": "R", ".qmd": "R", ".rproj": "R", ".py": "Python", ".ipynb": "Python",
	".jl": "Julia", ".m": "MATLAB", ".mlx": "MATLAB", ".do": "Stata", ".ado": "Stata", ".sas": "SAS", ".sps": "SPSS",
	".c": "C", ".cpp": "C++", ".cc": "C++", ".cxx": "C++", ".java": "Java", ".scala": "Scala",
	".f": "Fortran", ".f90": "Fortran", ".f95": "Fortran", ".f03": "Fortran",
	".js": "JavaScript", ".ts": "TypeScript", ".go": "Go", ".rs": "Rust", ".pl": "Perl",
	".rb": "Ruby", ".sh": "Shell", ".hs": "Haskell", ".php": "PHP", ".sql": "SQL",
	".nlogo": "NetLogo", ".nf": "Nextflow", ".smk": "Snakemake",
}

// languagesOfFiles infers the languages of one directory from the names of
// its files, most bytes first. Names without a size count for nothing but
// being there.
func languagesOfFiles(entries []BundleEntry) []string {
	shares := map[string]int64{}
	for _, entry := range entries {
		language := fileLanguages[strings.ToLower(path.Ext(entry.Name))]
		if entry.IsDir || language == "" {
			continue
		}
		shares[language] += max(entry.Size, 0)
	}
	return largestFirst(shares)
}

// largestFirst are the languages with the largest share first, and the
// alphabet between equals.
func largestFirst[N int64 | float64](shares map[string]N) []string {
	return slices.SortedFunc(maps.Keys(shares), func(a, b string) int {
		return cmp.Or(cmp.Compare(shares[b], shares[a]), cmp.Compare(a, b))
	})
}
