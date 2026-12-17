package suggest

import (
	"strings"
	"testing"

	"github.com/codecheckers/chekhov/internal/check"
)

func TestTermKey(t *testing.T) {
	for _, same := range [][2]string{
		{"simulations", "Simulation"}, {"databases", "database"}, {"analyses", "analysis"},
		{"machine-learning", "Machine Learning"}, {"technologies", "technology"},
		{"spatial data analyses", "spatial data analysis"}, {"boxes", "box"}, {"processes", "process"},
		{"medical images", "medical image"}, {"time series", "Time-Series"}, {"women's health", "Women's Health"},
	} {
		if termKey(same[0]) != termKey(same[1]) {
			t.Errorf("%q is %q and %q is %q, want one term", same[0], termKey(same[0]), same[1], termKey(same[1]))
		}
	}
	// The final s that is no plural, and the terms too short to have one.
	for _, kept := range []string{"statistics", "genomics", "physics", "analysis", "virus", "process", "gis", "hpc", "apis", "c++", "r", "fmri"} {
		if termKey(kept) != kept {
			t.Errorf("%q became %q", kept, termKey(kept))
		}
	}
	for _, apart := range [][2]string{
		{"contains", "containers"}, {"physical", "physics"}, {"account", "accounting"},
		{"economic", "economics"}, {"metascience", "meta-science"},
	} {
		if termKey(apart[0]) == termKey(apart[1]) {
			t.Errorf("%q and %q are two terms", apart[0], apart[1])
		}
	}
}

// What the text says is found under the spelling the lists use.
func TestFieldsMentioned(t *testing.T) {
	found := fieldsMentioned("We ran Simulations, and machine-learning on medical images.",
		[]string{"simulation", "machine learning", "medical image", "imaging", "GIS", "&"})
	if !equal(found, []string{"simulation", "machine learning", "medical image"}) {
		t.Errorf("found %v", found)
	}
}

// One term in two spellings is one term wherever terms are counted.
func TestTwoSpellingsAreOneTerm(t *testing.T) {
	people := []Codechecker{
		{Handle: "made-up-ada", Fields: terms("simulation, simulations")},
		{Handle: "made-up-bo", Fields: terms("simulations")},
		{Handle: "made-up-cy", Fields: terms("ecology")},
	}
	if vocabulary := VocabularyOf(people); len(vocabulary.Fields) != 2 {
		t.Errorf("vocabulary %v", vocabulary.Fields)
	}
	if n := frequencies(people).fields[termKey("simulation")]; n != 2 {
		t.Errorf("%d people declare it, want 2", n)
	}
	ranking := Rank(people, Evidence{Fields: []string{"simulation"}}, Excluded{}, "")
	if len(ranking.Suggested) != 2 || ranking.Suggested[0].Score != ranking.Suggested[1].Score {
		t.Fatalf("suggested %+v", ranking.Suggested)
	}
	if !ranking.Undistinguished {
		t.Error("two spellings of one term read as a difference")
	}
	if len(ranking.SharedFields) != 1 {
		t.Errorf("shared %v, want the term once", ranking.SharedFields)
	}
	// Their own spelling is what the reply shows.
	for _, suggestion := range ranking.Suggested {
		if suggestion.Handle == "made-up-bo" && suggestion.Why() != "simulations" {
			t.Errorf("why %q", suggestion.Why())
		}
	}
}

// A README mentions much the paper is not about, so what only it says counts
// half; said by anything else too, it counts once and in full.
func TestAFieldFromAWeakSourceCountsHalf(t *testing.T) {
	score := func(gather func(*Evidence)) float64 {
		var evidence Evidence
		gather(&evidence)
		ranking := Rank([]Codechecker{{Handle: "made-up-ada", Fields: terms("ecology")}}, evidence, Excluded{}, "")
		return ranking.Suggested[0].Score
	}
	strong := score(func(e *Evidence) { e.addFields("ecology") })
	weak := score(func(e *Evidence) { e.addWeakFields(fromProse, "ecology") })
	if weak != strong/2 {
		t.Errorf("weak %v, strong %v", weak, strong)
	}
	for name, both := range map[string]func(*Evidence){
		"weak first":   func(e *Evidence) { e.addWeakFields(fromProse, "ecology"); e.addFields("Ecology") },
		"strong first": func(e *Evidence) { e.addFields("ecology"); e.addWeakFields(fromProse, "ecology") },
	} {
		if got := score(both); got != strong {
			t.Errorf("%s: %v, want %v", name, got, strong)
		}
	}
}

// One package means several fields that are nearly one, and declaring all of
// them is not several matches.
func TestARowOfThePackageTableCountsOnce(t *testing.T) {
	people := []Codechecker{
		{Handle: "made-up-ada", Fields: terms("GIS, geospatial, geoinformatics")},
		{Handle: "made-up-bo", Fields: terms("geospatial")},
		{Handle: "made-up-cy", Fields: terms("GIS, ecology")},
	}
	var evidence Evidence
	evidence.addWeakFields(1, "GIS", "geospatial", "geoinformatics")
	ranking := Rank(people, evidence, Excluded{}, "")
	scores := map[string]float64{}
	for _, suggestion := range ranking.Suggested {
		scores[suggestion.Handle] = suggestion.Score
	}
	if want := rarity(1, 3) / 2; scores["made-up-ada"] != want {
		t.Errorf("ada scores %v, want the rarest of the three alone, %v", scores["made-up-ada"], want)
	}
	// A second row is a second match, and a README saying it is a source of its own.
	evidence.addWeakFields(2, "ecology")
	evidence.addWeakFields(fromProse, "geospatial")
	ranking = Rank(people, evidence, Excluded{}, "")
	for _, suggestion := range ranking.Suggested {
		scores[suggestion.Handle] = suggestion.Score
	}
	if want := (rarity(1, 3) + rarity(2, 3)) / 2; scores["made-up-ada"] != want || scores["made-up-cy"] != want {
		t.Errorf("scores %v, want %v for ada and cy", scores, want)
	}
}

func TestThePackageTable(t *testing.T) {
	table := packageTable()
	if len(table) < 100 {
		t.Fatalf("%d rows", len(table))
	}
	registries := map[string]bool{check.RegistryR: true, check.RegistryPython: true, check.RegistryJulia: true,
		check.RegistryNPM: true, check.RegistryConda: true}
	seen := map[string]bool{}
	for _, row := range table {
		if len(row.Fields) == 0 || len(row.Packages) == 0 {
			t.Errorf("an incomplete row: %+v", row)
		}
		for registry, names := range row.Packages {
			if !registries[registry] {
				t.Errorf("%q is no registry", registry)
			}
			for _, name := range names {
				for _, field := range row.Fields {
					key := check.Package{Registry: registry, Name: name}.Key() + " " + termKey(field)
					// Two spellings of one term in a row are the lists' own.
					if strings.TrimSpace(name) == "" || seen[key] && !twoSpellings(row.Fields, field) {
						t.Errorf("%s %q says %q twice", registry, name, field)
					}
					seen[key] = true
				}
			}
		}
	}
	if rows := rowsOf(check.Package{Registry: check.RegistryPython, Name: "Scikit_Learn"}); len(rows) != 1 {
		t.Errorf("scikit-learn is in %d rows", len(rows))
	}
	if rows := rowsOf(check.Package{Registry: check.RegistryPython, Name: "pangolin"}); len(rows) != 0 {
		t.Error("the PyPI pangolin is not the one virologists use")
	}
}

func twoSpellings(fields []string, field string) bool {
	n := 0
	for _, other := range fields {
		if termKey(other) == termKey(field) {
			n++
		}
	}
	return n > 1
}
