package check

import (
	"strings"
	"testing"
)

// CC-CFG-032 and CC-CFG-033, the two rules about the entries of
// paper.reference-other that read nothing but the file.

func otherEntries(reference string, entries ...string) Context {
	yaml := "---\npaper:\n"
	if reference != "" {
		yaml += "  reference: " + reference + "\n"
	}
	if entries != nil {
		yaml += "  reference-other:\n"
		for _, entry := range entries {
			yaml += "    - " + entry + "\n"
		}
	}
	return FromBytes([]byte(yaml))
}

func TestReferenceOtherPrefersDOI(t *testing.T) {
	cases := []struct {
		name    string
		context Context
		want    Status
		detail  string
	}{
		{"every entry a DOI", otherEntries("https://doi.org/10.1/a",
			"https://doi.org/10.1/b", "doi:10.1/c", "http://dx.doi.org/10.1/D"), StatusPass, ""},
		{"a web page is not a DOI", otherEntries("https://doi.org/10.1/a",
			"https://doi.org/10.1/b", "https://arxiv.org/abs/2001.10641"), StatusFail,
			"https://arxiv.org/abs/2001.10641"},
		// What is not a URL at all is CC-CFG-030's to report.
		{"free text is the form rule's", otherEntries("https://doi.org/10.1/a", "see the appendix"), StatusPass, ""},
		{"no reference-other", otherEntries("https://doi.org/10.1/a"), StatusSkip, "no reference-other sequence"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := referenceOtherPrefersDOI(c.context)
			if got.Status != c.want || !strings.Contains(got.Detail, c.detail) {
				t.Errorf("%s %q, want %s mentioning %q", got.Status, got.Detail, c.want, c.detail)
			}
		})
	}
}

func TestReferenceOtherIsNotTheReference(t *testing.T) {
	cases := []struct {
		name    string
		context Context
		want    Status
		detail  string
	}{
		{"distinct entries", otherEntries("https://doi.org/10.1/a",
			"https://doi.org/10.1/b", "https://doi.org/10.1/c"), StatusPass, ""},
		{"an entry repeats the reference, in another spelling", otherEntries("https://doi.org/10.1/A",
			"doi:10.1/a"), StatusFail, "doi:10.1/a"},
		{"an entry repeats another", otherEntries("https://doi.org/10.1/a",
			"https://doi.org/10.1/b", "https://dx.doi.org/10.1/B"), StatusFail, "https://dx.doi.org/10.1/B"},
		{"a repeated web address", otherEntries("https://doi.org/10.1/a",
			"https://example.org/x", "https://example.org/x"), StatusFail, "https://example.org/x"},
		// What is not an entry at all is CC-CFG-030's to report.
		{"blank entries are not repeats of each other", otherEntries("https://doi.org/10.1/a", `""`, `""`), StatusPass, ""},
		{"no reference-other", otherEntries("https://doi.org/10.1/a"), StatusSkip, "no reference-other sequence"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := referenceOtherNotReference(c.context)
			if got.Status != c.want || !strings.Contains(got.Detail, c.detail) {
				t.Errorf("%s %q, want %s mentioning %q", got.Status, got.Detail, c.want, c.detail)
			}
		})
	}
}

// The DOIs a metadata source lists for the work that the file does not name,
// compared as DOIs and not as text: the case, the spelling of the prefix and a
// trailing version do not make a different copy.
func TestMissingReferenceOtherDOIs(t *testing.T) {
	got := missingReferenceOther(
		[]string{"https://doi.org/10.1001/A", "https://doi.org/10.1001/b.v2", "https://doi.org/10.2002/c",
			"https://doi.org/10.2002/C", "https://doi.org/10.3003/d"},
		"https://doi.org/10.1001/a", []string{"doi:10.1001/B", "https://example.org/no-doi", "https://doi.org/10.3003/d"})
	if want := "https://doi.org/10.2002/c"; len(got) != 1 || got[0] != want {
		t.Errorf("missing %q, want only %q", got, want)
	}
}
