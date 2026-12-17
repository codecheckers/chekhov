package suggest

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/codecheckers/chekhov/internal/check"
)

// listed is a list of n people who declare nothing.
func listed(n int) []Codechecker {
	var people []Codechecker
	for i := range n {
		people = append(people, Codechecker{Handle: fmt.Sprintf("made-up-%d", i)})
	}
	return people
}

// Drawn often enough that somebody who could be drawn and must not be, would
// have been.
func TestDrawLeavesOutWhoMayNotBeSuggested(t *testing.T) {
	people := listed(10)
	people[3].Institutional = true
	people[4].ORCID = "0000-0000-0000-0005"
	already := []Suggestion{{Codechecker: people[0]}}
	authors := []check.WorkAuthor{{ORCID: people[4].ORCID}}
	excluded := Excluded{Authors: []string{people[1].Handle}, OnThisCheck: []string{people[5].Handle},
		OpenChecks: map[string]int{people[2].Handle: 1}}

	seen := map[string]bool{}
	for range 200 {
		drawn := handlesOf(Draw(people, authors, excluded, already, 3))
		if len(drawn) != 3 {
			t.Fatalf("drew %v, want three", drawn)
		}
		if distinct := slices.Compact(slices.Sorted(slices.Values(drawn))); len(distinct) != 3 {
			t.Fatalf("drew somebody twice: %v", drawn)
		}
		for _, handle := range drawn {
			seen[handle] = true
		}
	}
	for i, person := range people {
		if may := i > 5; seen[person.Handle] != may {
			t.Errorf("%s drawn: %v, want %v", person.Handle, seen[person.Handle], may)
		}
	}
}

func TestDrawTakesWhoeverThereIs(t *testing.T) {
	if drawn := Draw(listed(2), nil, Excluded{}, nil, 5); len(drawn) != 2 {
		t.Errorf("drew %v of two", handlesOf(drawn))
	}
	if drawn := Draw(nil, nil, Excluded{}, nil, 5); len(drawn) != 0 {
		t.Errorf("drew %v of nobody", handlesOf(drawn))
	}
}

func TestFewestChecksFirst(t *testing.T) {
	person := func(handle, registration string, activity *check.Activity) Suggestion {
		return Suggestion{Codechecker: Codechecker{Handle: handle, Registration: registration}, Activity: activity}
	}
	people := []Suggestion{
		person("unknown", "99", nil),
		person("many", "50", &check.Activity{Checks: 12, LastCheck: time.Unix(0, 0)}),
		person("founder", "", &check.Activity{}),
		person("ninth", "9", &check.Activity{Works: 3}),
		person("hundredth", "100", &check.Activity{}),
		person("one", "8", &check.Activity{Checks: 1}),
	}
	FewestChecksFirst(people)
	want := []string{"hundredth", "ninth", "founder", "one", "many", "unknown"}
	if got := handlesOf(people); !slices.Equal(got, want) {
		t.Errorf("order %v, want %v", got, want)
	}
}
