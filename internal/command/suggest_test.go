package command

import (
	"strings"
	"testing"
	"time"

	"github.com/codecheckers/chekhov/internal/check"
)

// What to suggest is the subject of the command, and the parser reads it: the
// form the command used to have, `suggest codecheckers`, and the singular
// somebody will write, both name the same entry, and whatever follows them is
// a hint.
func TestCodecheckersSuggestIsReadHoweverItIsWritten(t *testing.T) {
	for _, written := range []string{"codecheckers suggest", "Codecheckers Suggest", "suggest codecheckers",
		"suggest Codecheckers", "SUGGEST CODECHECKERS", "suggest codechecker"} {
		parsed, _ := Parse("@chekhovbot " + written + " owner/repo 10.1000/fake")
		if parsed.Name != CodecheckersSuggest {
			t.Errorf("%q parsed as %q", written, parsed.Name)
		}
		if strings.Join(parsed.Args, " ") != "owner/repo 10.1000/fake" {
			t.Errorf("%q: hints %v, want the words after it", written, parsed.Args)
		}
	}
	// `suggest` alone, or with anything that is not codecheckers, is no
	// command, and is answered with the one that is.
	for _, written := range []string{"suggest", "suggest venues"} {
		parsed, _ := Parse("@chekhovbot " + written)
		if parsed.Name != Unknown {
			t.Fatalf("%q parsed as %q, want it unknown", written, parsed.Name)
		}
		if reply := UnknownReply(parsed, Roles{}.With(RoleEditor)); !strings.Contains(reply, "`@chekhovbot codecheckers suggest`") {
			t.Errorf("%q is not pointed at codecheckers suggest:\n%s", written, reply)
		}
	}
}

// The longest phrase wins, so a subcommand of a subcommand is its own command
// and anything else after `suggest` is still what to match on.
func TestCodecheckersSuggestHasSubcommands(t *testing.T) {
	for written, want := range map[string]Command{
		"codecheckers suggest match owner/repo": {Name: CodecheckersMatch, Args: []string{"owner/repo"}},
		"codecheckers suggest random":           {Name: CodecheckersRandom},
		"Codecheckers Suggest Random.":          {Name: CodecheckersRandom},
		"suggest codecheckers random":           {Name: CodecheckersRandom},
		"suggest codecheckers match 10.1/x":     {Name: CodecheckersMatch, Args: []string{"10.1/x"}},
		"codecheckers suggest":                  {Name: CodecheckersSuggest},
		// Words after "random" are a subject that begins with it.
		"codecheckers suggest random forests in R": {Name: CodecheckersSuggest, Args: []string{"random", "forests", "in", "R"}},
		// A repository, DOI or certificate after it is not: it names the check.
		"codecheckers suggest random 10.1234/abc": {Name: CodecheckersRandom, Args: []string{"10.1234/abc"}},
		"codecheckers suggest random owner/repo":  {Name: CodecheckersRandom, Args: []string{"owner/repo"}},
		"codecheckers suggest random 1970-001":    {Name: CodecheckersRandom, Args: []string{"1970-001"}},
		"codecheckers suggest spatial statistics": {Name: CodecheckersSuggest, Args: []string{"spatial", "statistics"}},
	} {
		parsed, _ := Parse(Bot + " " + written)
		if parsed.Name != want.Name || strings.Join(parsed.Args, " ") != strings.Join(want.Args, " ") {
			t.Errorf("%q parsed as %q with %v, want %q with %v", written, parsed.Name, parsed.Args, want.Name, want.Args)
		}
	}
}

func TestBodyText(t *testing.T) {
	cases := []struct{ name, comment, want string }{
		{name: "the prose under the command", comment: "@chekhovbot suggest codecheckers\n\nAn abstract.",
			want: "An abstract."},
		{name: "a comment that is only a command", comment: "@chekhovbot suggest codecheckers"},
		{name: "a leading blank line goes with the command line",
			comment: "\n@chekhovbot suggest codecheckers\nAn abstract.\n", want: "An abstract."},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := BodyText(testCase.comment); got != testCase.want {
				t.Errorf("BodyText = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestCodecheckerListsReplyLinksRatherThanCopies(t *testing.T) {
	reply := CodecheckerListsReply([]CodecheckerList{
		{Page: "https://example.invalid/codecheckers.csv", Count: 12},
		{Page: "https://example.invalid/institutional.csv", Count: -1},
		{Page: "https://example.invalid/agile.csv", Problem: "answered 404"},
	})
	for _, want := range []string{
		"[codecheckers.csv](https://example.invalid/codecheckers.csv) — 12 entries",
		"[institutional.csv](https://example.invalid/institutional.csv)\n",
		"could not read it: answered 404",
	} {
		if !strings.Contains(reply, want) {
			t.Errorf("the reply does not say %q:\n%s", want, reply)
		}
	}
}

func TestSuggestionsReplyWithNobodyToSuggest(t *testing.T) {
	reply := SuggestionsReply(Suggestions{Considered: 3, Languages: []string{"Fortran"}})
	if !strings.Contains(reply, "No codechecker to suggest") {
		t.Errorf("reply:\n%s", reply)
	}
	if !strings.Contains(reply, "Matched on languages `Fortran`") {
		t.Errorf("the reply does not say what it matched on:\n%s", reply)
	}
}

func TestSuggestionsReplyProtectsTheTable(t *testing.T) {
	reply := SuggestionsReply(Suggestions{Considered: 1, Candidates: []Candidate{
		{Handle: "a-codechecker", Name: "A | Codechecker @a-made-up-somebody", Why: "R | Python"},
	}})
	if strings.Contains(reply, "\\\\|") {
		t.Errorf("a pipe is escaped twice, which renders as a backslash and a broken row:\n%s", reply)
	}
	if !strings.Contains(reply, `\|`) {
		t.Errorf("a pipe in a name is not escaped, so it ends the row:\n%s", reply)
	}
	if strings.Contains(reply, "@a-made-up-somebody") {
		t.Errorf("a name out of the lists mentions an account:\n%s", reply)
	}
}

func TestSuggestionsReplyLinksTheRegistration(t *testing.T) {
	reply := SuggestionsReply(Suggestions{
		Considered: 2, ListsRepository: "a-made-up-org/lists",
		Candidates: []Candidate{
			{Handle: "a-codechecker", Name: "A", Why: "R", Registration: "92"},
			{Handle: "a-newcomer", Name: "B", Why: "R"},
		}})
	for _, want := range []string{
		"| Handle | Codechecker | Declares | Checks | Last check | Works | Registration |",
		`| [🔗](https://redirect.github.com/a-made-up-org/lists/issues/92 "registration issue 92") |`,
		"| R | ? | ? | ? | - |",
	} {
		if !strings.Contains(reply, want) {
			t.Errorf("the reply lacks %q:\n%s", want, reply)
		}
	}
}

// Nothing done and not known are different answers about a person.
func TestSuggestionsReplyTellsNothingDoneFromNotKnown(t *testing.T) {
	reply := SuggestionsReply(Suggestions{Considered: 3, Candidates: []Candidate{
		{Handle: "a-codechecker", Why: "R", Activity: &check.Activity{Checks: 3, Works: 1,
			LastCheck: time.Date(1970, 3, 1, 0, 0, 0, 0, time.UTC)}},
		{Handle: "a-made-up-newcomer", Why: "Go", Activity: &check.Activity{}},
		{Handle: "a-made-up-stranger", Why: "Perl"},
	}})
	for _, want := range []string{"| R | 3 | 1970-03-01 | 1 |", "| Go | 0 | - | 0 |", "| Perl | ? | ? | ? |",
		"from the register"} {
		if !strings.Contains(reply, want) {
			t.Errorf("the reply lacks %q:\n%s", want, reply)
		}
	}
}

// A random pick is marked beside the handle, and the line above the table
// says what the mark means.
func TestSuggestionsReplySaysWhichAreRandom(t *testing.T) {
	match := Candidate{Handle: "a-codechecker", Why: "R"}
	picked := Candidate{Handle: "a-made-up-newcomer", Why: "Perl"}
	undeclared := Candidate{Handle: "a-made-up-stranger"}

	both := SuggestionsReply(Suggestions{Considered: 9, Matched: 4, Sorted: true,
		Candidates: []Candidate{match}, Random: []Candidate{picked, undeclared}})
	for _, want := range []string{"1 of 4 matching codecheckers and 2 random ones (🎲), of 9 listed", "fewest checks first",
		"| `@a-codechecker` |  | R |", "| `@a-made-up-newcomer` 🎲 |  | Perl |", "| `@a-made-up-stranger` 🎲 |  | - |"} {
		if !strings.Contains(both, want) {
			t.Errorf("the combined reply lacks %q:\n%s", want, both)
		}
	}

	random := SuggestionsReply(Suggestions{Considered: 9, Sorted: true, Random: []Candidate{picked, undeclared}})
	if !strings.Contains(random, "2 random codecheckers (🎲), of 9 listed") ||
		!strings.Contains(random, "| `@a-made-up-newcomer` 🎲 |  | Perl |") {
		t.Errorf("the random reply reads:\n%s", random)
	}

	// Random people under what nobody matched must not read as its matches.
	unmatched := SuggestionsReply(Suggestions{Considered: 9, Sorted: true, Random: []Candidate{picked}, Languages: []string{"Fortran"}})
	if strings.Contains(unmatched, "Matched on") || !strings.Contains(unmatched, "Nobody available matches languages `Fortran`.") {
		t.Errorf("random picks read as matches:\n%s", unmatched)
	}

	if matches := SuggestionsReply(Suggestions{Considered: 9, Matched: 1, Candidates: []Candidate{match}}); !strings.Contains(matches,
		"1 matching codechecker, of 9 listed:") {
		t.Errorf("the matches read:\n%s", matches)
	}
}

// Below the table an editor sees what to act on; how the answer came about is
// folded away, with the address of everything that was read.
func TestSuggestionsReplyFoldsTheDetails(t *testing.T) {
	full := Suggestions{Considered: 9, Matched: 2, Undistinguished: true,
		Candidates: []Candidate{{Handle: "a-codechecker", Why: "R"}},
		Languages:  []string{"R"},
		LeftOut:    []LeftOut{{Handle: "a-busy-codechecker", Why: "has an open check"}},
		Read: []Source{{What: "the text of the comment"},
			{What: "OpenAlex, for 10.1234/a|@b", URL: "https://api.openalex.org/works?filter=doi:10.1234%2Fa"}},
		NotChecked: []string{"Authors are not excluded."},
		Unread:     []string{"10.1234/fake: 404"},
	}
	reply := SuggestionsReply(full)
	before, rest, found := strings.Cut(reply, "\n\n<details>\n<summary>Details</summary>\n\n")
	details, after, closed := strings.Cut(rest, "\n\n</details>\n")
	if !found || !closed || strings.TrimSpace(after) != "" {
		t.Fatalf("the details are not folded at the end:\n%s", reply)
	}
	for _, want := range []string{"share the same terms", "Authors are not excluded.", "Could not read 10.1234/fake"} {
		if !strings.Contains(before, want) {
			t.Errorf("%q is hidden or missing:\n%s", want, reply)
		}
	}
	for _, want := range []string{"from the register", "in backticks", "Matched on languages `R`.", "Left out: `@a-busy-codechecker`",
		"- the text of the comment\n", "<https://api.openalex.org/works?filter=doi:10.1234%2Fa>"} {
		if !strings.Contains(details, want) {
			t.Errorf("the details lack %q:\n%s", want, reply)
		}
	}
	if strings.Contains(reply, "@b") {
		t.Errorf("a source mentions somebody:\n%s", reply)
	}

	// With no table there is nothing for them to be below.
	full.Candidates = nil
	if reply := SuggestionsReply(full); strings.Contains(reply, "<details>") || !strings.Contains(reply, "Matched on") {
		t.Errorf("without people the reply reads:\n%s", reply)
	}
}
