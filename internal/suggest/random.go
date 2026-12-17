package suggest

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"

	"github.com/codecheckers/chekhov/internal/check"
)

// Picking at random.
//
// A match is found by what somebody declares, so whoever declares little or
// something rare is never at the top. A few people picked at random beside the
// matches are how they are seen at all.

// AlsoRandom is how many random picks stand beside the matches.
const AlsoRandom = 3

// Draw picks up to n people at random, anew each time, who could take the
// check: nobody suggested already, nobody a match could not be either, and
// nobody from the institutional list - being assigned to a check that is not
// the institution's is warned about, so a random pick must not lead there.
func Draw(codecheckers []Codechecker, authors []check.WorkAuthor, excluded Excluded,
	already []Suggestion, n int) []Suggestion {
	out := ruledOut(codecheckers, authors, excluded)
	for _, suggestion := range already {
		out[suggestion.Handle] = "suggested already"
	}
	var drawn []Suggestion
	for _, i := range rand.Perm(len(codecheckers)) {
		candidate := codecheckers[i]
		if len(drawn) == n {
			break
		}
		if out[candidate.Handle] == "" && !candidate.Institutional {
			// What they declare stands where a match says what is shared.
			drawn = append(drawn, Suggestion{Codechecker: candidate, Languages: candidate.Languages})
		}
	}
	return drawn
}

// FewestChecksFirst sorts people by how many checks they have conducted, and
// those with as many by how recently they registered, newest first. Not known
// is not none, so whoever the register could not be asked about comes last.
//
// The list has no date of a registration, but the number of its issue counts
// up with time. The founders have none, and are the oldest.
func FewestChecksFirst(people []Suggestion) {
	checks := func(person Suggestion) int {
		if person.Activity == nil {
			return math.MaxInt
		}
		return person.Activity.Checks
	}
	registered := func(person Suggestion) int {
		number, _ := strconv.Atoi(person.Registration)
		return number
	}
	slices.SortStableFunc(people, func(a, b Suggestion) int {
		return cmp.Or(cmp.Compare(checks(a), checks(b)), cmp.Compare(registered(b), registered(a)))
	})
}
