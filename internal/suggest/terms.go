package suggest

import (
	"regexp"
	"slices"
	"strings"
)

// When two ways of writing a field are one field.
//
// A person declares "simulation" and an abstract says "simulations". Only the
// plural is undone, by the few English rules that are safe on a whole word. A
// real stemmer finds more and is wrong more often: Porter's makes "physical"
// physics and "contains" containers. Everything that compares fields does it
// through termKey, so that a term found is also a term that scores; languages
// are names, and are compared as they are written.

// termKey is what every spelling of one field has in common.
func termKey(term string) string {
	if words := termWords(term); len(words) > 0 {
		return strings.Join(words, " ")
	}
	// Nothing here but letters this does not read. It is still a term of its own.
	return strings.ToLower(strings.TrimSpace(term))
}

// termWords are the words of a text in the form termKey compares.
func termWords(text string) []string {
	words := strings.Fields(strings.ReplaceAll(normaliseWords(text), "-", " "))
	for i, word := range words {
		words[i] = singular(word)
	}
	return words
}

var (
	// longEnough is a word that can lose its ending and still be one. Shorter
	// ones are names and abbreviations: GIS, APIs, HPC.
	longEnough = regexp.MustCompile(`^[a-z]{5,}$`)
	// notPlural ends in an s that belongs to the word: process, virus,
	// analysis, statistics.
	notPlural = regexp.MustCompile(`(ss|us|is|ics)$`)
	// esPlural takes -es where English cannot say -s: boxes, processes.
	esPlural = regexp.MustCompile(`(ss|x|z|ch|sh)es$`)
)

func singular(word string) string {
	switch {
	case !longEnough.MatchString(word) || !strings.HasSuffix(word, "s") || notPlural.MatchString(word):
		return word
	case strings.HasSuffix(word, "yses"):
		return strings.TrimSuffix(word, "es") + "is"
	case strings.HasSuffix(word, "ies"):
		return strings.TrimSuffix(word, "ies") + "y"
	case esPlural.MatchString(word):
		return strings.TrimSuffix(word, "es")
	default:
		return strings.TrimSuffix(word, "s")
	}
}

// containsTerm is contains for fields.
func containsTerm(list []string, want string) bool {
	key := termKey(want)
	return slices.ContainsFunc(list, func(term string) bool { return termKey(term) == key })
}

// distinctTerms is Distinct for fields.
func distinctTerms(terms []string) []string {
	return addTo(nil, terms, containsTerm)
}

// fieldsMentioned finds the declared fields a piece of prose uses, in the
// spelling of the lists.
func fieldsMentioned(text string, vocabulary []string) []string {
	return mentionedAs(text, vocabulary, func(text string) string {
		return " " + strings.Join(termWords(text), " ") + " "
	})
}
