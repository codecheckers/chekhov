package suggest

import (
	_ "embed"
	"sync"

	"gopkg.in/yaml.v3"

	"github.com/codecheckers/chekhov/internal/check"
)

// What a package says about a paper: geopandas in a requirements.txt is the
// only hint a repository without a README gives that it is about places.
//
// The table is curated by hand. CRAN's task views name ggplot2 under Spatial,
// and PyPI's classifiers stop at "Scientific/Engineering". A package is in it
// only when it is used for hardly anything else, which is why numpy and
// snakemake are not.

// A packageRow is a set of fields that are nearly one, and the packages that
// mean them, by registry.
type packageRow struct {
	Fields   []string            `yaml:"fields"`
	Packages map[string][]string `yaml:",inline"`
}

//go:embed packages.yml
var packagesFile []byte

var packageTable = sync.OnceValue(func() []packageRow {
	var table []packageRow
	if err := yaml.Unmarshal(packagesFile, &table); err != nil {
		// It is built in, and the tests read it.
		panic("packages.yml: " + err.Error())
	}
	return table
})

var packageRows = sync.OnceValue(func() map[string][]int {
	rows := map[string][]int{}
	for i, row := range packageTable() {
		for registry, names := range row.Packages {
			for _, name := range names {
				key := check.Package{Registry: registry, Name: name}.Key()
				rows[key] = append(rows[key], i)
			}
		}
	}
	return rows
})

// rowsOf is where in the table a package is.
func rowsOf(found check.Package) []int { return packageRows()[found.Key()] }
