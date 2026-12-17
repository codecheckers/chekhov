package bot

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/codecheckers/chekhov/internal/check"
	"github.com/codecheckers/chekhov/internal/command"
	"github.com/codecheckers/chekhov/internal/github"
	"github.com/codecheckers/chekhov/internal/suggest"
	"github.com/codecheckers/chekhov/internal/testserver"
)

// The lists a suggesting bot reads, and the issues it reads them against.

const (
	listPath        = "/lists/codecheckers.csv"
	institutionPath = "/lists/institutional-codecheckers.csv"
)

// listing wires a server to a stub register: two codechecker lists, and the
// languages of one repository.
func listing(t *testing.T, server *Server) *testserver.Server {
	t.Helper()
	stub := testserver.New(t)
	stub.Text(listPath, "name,handle,ORCID,contact,fields,languages,ecr_until,ecr_checked,fediverse\n"+
		"A Codechecker,@a-codechecker,0000-0000-0000-0001,see ORCID page,geospatial data analysis,"+
		"\"R, Python\",NA,NA,\n"+
		"Busy Codechecker,@a-busy-codechecker,0000-0000-0000-0002,b@example.invalid,bioinformatics,"+
		"R,NA,NA,\n")
	stub.Text(institutionPath, "name,handle,ORCID,institution,fediverse\n"+
		"An Institutional Codechecker,@an-institutional-codechecker,NA,FAKE University,\n")
	stub.JSON("/github/repos/codecheckers/demo/languages", `{"R": 900}`)

	server.Settings.Chekhov.Env.CodecheckerLists = []string{stub.At(listPath), stub.At(institutionPath)}
	server.Settings.Chekhov.Env.Persons = stub.At("/persons/{orcid}/")
	server.Services = &check.Services{Access: check.Access{
		HTTP:     stub.Client(),
		Register: server.Settings.TargetRepository(),
		GitHub:   stub.URL + "/github",
		Crossref: stub.URL + "/crossref",
		OpenAlex: stub.URL + "/openalex",
	}}
	return stub
}

// answer runs one command as an editor on issue 1 of the target register.
func answer(t *testing.T, server *Server, name command.Name, args []string, body string) string {
	t.Helper()
	return server.answer(context.Background(), mention{
		Repository: server.Settings.TargetRepository(), Issue: 1, Author: "nuest", Body: body,
	}, command.Command{Name: name, Args: args}).body
}

func TestCodecheckersPointsAtTheLists(t *testing.T) {
	server, _ := testServer(t)
	listing(t, server)

	reply := answer(t, server, command.ListCodecheckers, nil, "")
	for _, want := range []string{"codecheckers.csv", "2 entries", "institutional-codecheckers.csv", "1 entry"} {
		if !strings.Contains(reply, want) {
			t.Errorf("the reply does not say %q:\n%s", want, reply)
		}
	}
	if strings.Contains(reply, "A Codechecker") {
		t.Errorf("the reply copies the list instead of linking it:\n%s", reply)
	}
}

func TestCodecheckersSaysWhichListItCouldNotRead(t *testing.T) {
	server, _ := testServer(t)
	stub := listing(t, server)
	stub.Remove(institutionPath)

	reply := answer(t, server, command.ListCodecheckers, nil, "")
	if !strings.Contains(reply, "could not read it") {
		t.Errorf("a list that answered 404 should be named as such:\n%s", reply)
	}
}

func TestSuggestRanksFromARepository(t *testing.T) {
	server, _ := testServer(t)
	listing(t, server)

	reply := answer(t, server, command.CodecheckersSuggest,
		[]string{"codecheckers/demo"}, "")
	if !strings.Contains(reply, "`@a-codechecker`") {
		t.Errorf("the codechecker who declares R is not suggested:\n%s", reply)
	}
	if !strings.Contains(reply, "github::codecheckers/demo") {
		t.Errorf("the reply does not say what it read:\n%s", reply)
	}
	assertNobodyIsMentioned(t, reply)
}

func TestSuggestReadsAPastedAbstract(t *testing.T) {
	server, _ := testServer(t)
	listing(t, server)

	reply := answer(t, server, command.CodecheckersSuggest, nil,
		"@chekhovbot suggest codecheckers\n\nWe analysed the data in R; the work is "+
			"geospatial data analysis.\n")
	if !strings.Contains(reply, "`@a-codechecker`") {
		t.Errorf("the abstract was not read:\n%s", reply)
	}
	if !strings.Contains(reply, "the text of the comment") {
		t.Errorf("the reply does not say the comment was what it read:\n%s", reply)
	}
}

func TestSuggestLeavesOutAnAuthorOfTheCheck(t *testing.T) {
	server, _ := testServer(t)
	listing(t, server)
	if reply := answer(t, server, command.Assign,
		[]string{"a-codechecker", "as", "author"}, ""); !strings.Contains(reply, "author") {
		t.Fatalf("the author could not be recorded: %s", reply)
	}

	reply := answer(t, server, command.CodecheckersSuggest,
		[]string{"codecheckers/demo"}, "")
	if !strings.Contains(reply, "Left out: `@a-codechecker` (author of the paper)") {
		t.Errorf("an author of the paper is still suggested:\n%s", reply)
	}
	assertNobodyIsMentioned(t, reply)
}

func TestSuggestSaysWhenItHasNothingToGoOn(t *testing.T) {
	server, _ := testServer(t)
	listing(t, server)

	reply := answer(t, server, command.CodecheckersSuggest, nil, "")
	if !strings.Contains(reply, "Nothing to match on") {
		t.Errorf("a suggestion out of nothing is an arbitrary list of people:\n%s", reply)
	}
}

func TestSuggestSaysWhatItCouldNotCheck(t *testing.T) {
	server, _ := testServer(t)
	listing(t, server)

	// No issue: the command line preview, where this check's roles and the
	// register's open issues are both out of reach.
	reply := server.answer(context.Background(), mention{Author: "nuest"},
		command.Command{Name: command.CodecheckersSuggest, Args: []string{"codecheckers/demo"}}).body
	if !strings.Contains(reply, "No check here") {
		t.Errorf("the reply does not say which exclusions it could not apply:\n%s", reply)
	}
	if !strings.Contains(reply, "who is busy") {
		t.Errorf("the reply does not say it could not read the open issues:\n%s", reply)
	}
}

func TestSuggestLeavesOutSomebodyWithAnOpenCheck(t *testing.T) {
	server, replies := testServer(t)
	listing(t, server)
	server.Replies = &issueReader{recorder: replies, issues: []github.Issue{
		{Number: 1, Title: "This check"},
		{Number: 2, Title: "Another check", Assignees: []string{"a-busy-codechecker"}},
	}}

	reply := answer(t, server, command.CodecheckersSuggest,
		[]string{"codecheckers/demo"}, "")
	if !strings.Contains(reply, "Left out: `@a-busy-codechecker` (has an open check)") {
		t.Errorf("somebody with an open check is still suggested:\n%s", reply)
	}
	if !strings.Contains(reply, "`@a-codechecker`") {
		t.Errorf("the codechecker who is free is not suggested:\n%s", reply)
	}
}

func TestSuggestIsForEditors(t *testing.T) {
	server, _ := testServer(t)
	listing(t, server)

	reply := server.answer(context.Background(), mention{
		Repository: server.Settings.TargetRepository(), Issue: 1, Author: "a-made-up-stranger",
	}, command.Command{Name: command.CodecheckersSuggest}).body
	if !strings.Contains(reply, "is for editors") {
		t.Errorf("a stranger was answered:\n%s", reply)
	}
}

func TestSuggestRefusesWhatItCannotSuggest(t *testing.T) {
	server, _ := testServer(t)
	listing(t, server)

	parsed, _ := command.Parse("@chekhovbot suggest venues")
	reply := server.answer(context.Background(), mention{
		Repository: server.Settings.TargetRepository(), Issue: 1, Author: "nuest",
	}, parsed).body
	if !strings.Contains(reply, "`@chekhovbot codecheckers suggest`") {
		t.Errorf("reply %q", reply)
	}
}

// A handle in a code span renders as text; anywhere else it notifies whoever
// owns it. Asking who could check a paper must notify nobody, so the check is
// for a handle outside the backticks.
var handleInText = regexp.MustCompile(`@[A-Za-z0-9-]+`)

func assertNobodyIsMentioned(t *testing.T, reply string) {
	t.Helper()
	for _, found := range notified(reply) {
		t.Errorf("the reply mentions %q, which notifies its owner:\n%s", found, reply)
	}
}

// notified are the handles a reply notifies, at sign and all, in order.
func notified(reply string) []string {
	var found []string
	for _, line := range strings.Split(reply, "\n") {
		// Odd pieces are inside a code span, even pieces outside one.
		for i, piece := range strings.Split(line, "`") {
			if i%2 == 0 {
				found = append(found, handleInText.FindAllString(piece, -1)...)
			}
		}
	}
	return found
}

// issueReader is a reply path that can also read the register's issues.
type issueReader struct {
	*recorder
	issues []github.Issue
	// reads counts what left for the register, so that a test can assert one
	// command costs one read of its issue.
	reads int
}

func (r *issueReader) Issue(_ context.Context, _ string, number int) (github.Issue, error) {
	r.reads++
	for _, issue := range r.issues {
		if issue.Number == number {
			return issue, nil
		}
	}
	return github.Issue{}, nil
}

func (r *issueReader) OpenIssues(context.Context, string) ([]github.Issue, error) {
	return r.issues, nil
}

// An edited roles record names nobody: whoever edited it could have deleted
// the author line of the paper they wrote, and being suggested to check their
// own paper would be the prize for doing so.
func TestSuggestDoesNotTrustAnEditedRecord(t *testing.T) {
	server, _ := testServer(t)
	listing(t, server)
	if reply := answer(t, server, command.Assign,
		[]string{"a-codechecker", "as", "author"}, ""); !strings.Contains(reply, "author") {
		t.Fatalf("the author could not be recorded: %s", reply)
	}

	// Somebody with write access edits the bot's own comment.
	store := server.Checks.Comments.(*issueComments)
	store.comments[0].Body = strings.Replace(store.comments[0].Body, "a-codechecker", "a-made-up-stranger", 1)

	reply := answer(t, server, command.CodecheckersSuggest,
		[]string{"codecheckers/demo"}, "")
	if strings.Contains(reply, "Left out: `@a-codechecker` (author of the paper)") {
		t.Errorf("an edited record was trusted:\n%s", reply)
	}
	if !strings.Contains(reply, "Authors are not excluded: the record of this check was edited") {
		t.Errorf("the reply does not say the record could not be trusted:\n%s", reply)
	}
}

// A metadata source names thirty things a paper is about; the reply names the
// handful that decided the answer, not the gathering.
func TestSuggestReportsWhatDecidedTheAnswer(t *testing.T) {
	server, _ := testServer(t)
	stub := listing(t, server)
	stub.JSON("/openalex/works", `{"results": [{
	  "display_name": "A paper", "primary_topic": {"field": {"display_name": "Neuroscience"}},
	  "keywords": [{"display_name": "Melanopsin", "score": 0.9}],
	  "concepts": [{"display_name": "Luminance", "score": 0.8},
	    {"display_name": "Radiance", "score": 0.8}],
	  "abstract_inverted_index": {"Written": [0], "in": [1], "R": [2]}}]}`)

	reply := answer(t, server, command.CodecheckersSuggest,
		[]string{"codecheckers", "10.1000/fake"}, "")
	if !strings.Contains(reply, "Matched on languages `R`") {
		t.Errorf("the reply does not name what was shared:\n%s", reply)
	}
	for _, unwanted := range []string{"Melanopsin", "Luminance", "Radiance"} {
		if strings.Contains(reply, unwanted) {
			t.Errorf("the reply names %q, which nobody declares and which decided nothing:\n%s",
				unwanted, reply)
		}
	}
}

// A source that would not answer is the reply, not "nothing to go on": that
// sends the editor looking for a better command rather than for the outage.
func TestSuggestSaysWhenTheOnlySourceFailed(t *testing.T) {
	server, _ := testServer(t)
	stub := listing(t, server)
	stub.Status("/openalex/works", http.StatusTooManyRequests)

	reply := answer(t, server, command.CodecheckersSuggest,
		[]string{"codecheckers", "10.1000/fake"}, "")
	if !strings.Contains(reply, "Could not read") || !strings.Contains(reply, "OpenAlex") {
		t.Errorf("the reply hides why it has nothing:\n%s", reply)
	}
	if strings.Contains(reply, "Nothing to match on") {
		t.Errorf("a failed source is not the editor writing a bad command:\n%s", reply)
	}
}

// When one source failed and another simply had nothing, the reply says both:
// "I could not read the DOI" without "I read the repository" leaves the editor
// unable to tell which of the two came back empty.
func TestSuggestSaysWhatItReadEvenWhenItFoundNothing(t *testing.T) {
	server, _ := testServer(t)
	stub := listing(t, server)
	// The repository is read and uses a language nobody on the lists declares;
	// the DOI will not answer at all.
	stub.JSON("/github/repos/codecheckers/demo/languages", `{"Fortran": 900}`)
	stub.Status("/openalex/works", http.StatusTooManyRequests)

	reply := answer(t, server, command.CodecheckersSuggest,
		[]string{"codecheckers", "codecheckers/demo", "10.1000/fake"}, "")
	if !strings.Contains(reply, "github::codecheckers/demo") {
		t.Errorf("the reply does not say the repository was read:\n%s", reply)
	}
	if !strings.Contains(reply, "Could not read") {
		t.Errorf("the reply does not say the DOI failed:\n%s", reply)
	}
}

func TestSuggestLinksTheRegistrationTheListRecords(t *testing.T) {
	server, _ := testServer(t)
	stub := listing(t, server)
	stub.Text(listPath, "name,handle,ORCID,contact,fields,languages,ecr_until,ecr_checked,fediverse,registration\n"+
		"A Codechecker,@a-codechecker,0000-0000-0000-0001,see ORCID page,geospatial data analysis,"+
		"\"R, Python\",NA,NA,,92\n")

	reply := answer(t, server, command.CodecheckersSuggest, []string{"codecheckers/demo"}, "")
	want := "/issues/92 "
	if !strings.Contains(reply, want) {
		t.Errorf("the registration in the list is not linked (%q):\n%s", want, reply)
	}
}

// The figures are the register's, and say nothing about the order: the
// shortlist is what it was before they were there.
func TestMatchShowsWhatTheRegisterSaysAboutAPerson(t *testing.T) {
	server, _ := testServer(t)
	stub := listing(t, server)
	before := answer(t, server, command.CodecheckersMatch, []string{"codecheckers/demo"}, "")
	if !strings.Contains(before, "| R | 0 | - | 0 |") {
		t.Errorf("somebody without a page is not shown with nothing done:\n%s", before)
	}

	stub.JSON("/persons/0000-0000-0000-0002/register.json",
		`[{"Certificate ID": "1970-001", "Work reference": "a", "Check date": "1970-03-01", "Role": "codechecker"},
		  {"Certificate ID": "1970-002", "Work reference": "b", "Check date": "1970-06-01", "Role": "author"}]`)
	server.Services = server.Services.Fresh()
	after := answer(t, server, command.CodecheckersMatch, []string{"codecheckers/demo"}, "")
	if !strings.Contains(after, "| R | 1 | 1970-03-01 | 1 |") {
		t.Errorf("the register's figures are not shown:\n%s", after)
	}
	freeFirst := func(reply string) bool {
		return strings.Index(reply, "`@a-codechecker`") < strings.Index(reply, "`@a-busy-codechecker`")
	}
	if freeFirst(before) != freeFirst(after) {
		t.Errorf("the figures changed the order:\n%s\n%s", before, after)
	}
	assertNobodyIsMentioned(t, after)
}

// Only the people shown are asked about: the lists are long, and the register
// has a page for each.
func TestSuggestAsksOnlyAboutThePeopleShown(t *testing.T) {
	server, _ := testServer(t)
	stub := listing(t, server)
	var asked atomic.Int32
	rows := "name,handle,ORCID,fields,languages\n"
	for i := 1; i <= suggest.Most+suggest.AlsoRandom+2; i++ {
		orcid := fmt.Sprintf("0000-0000-0000-01%02d", i)
		rows += fmt.Sprintf("Codechecker %d,@a-made-up-codechecker-%d,%s,,R\n", i, i, orcid)
		stub.Handle("/persons/"+orcid+"/register.json", func(w http.ResponseWriter, _ *http.Request) {
			asked.Add(1)
			w.Write([]byte("[]"))
		})
	}
	stub.Text(listPath, rows)

	for name, want := range map[command.Name]int32{
		command.CodecheckersMatch:   suggest.Most,
		command.CodecheckersRandom:  suggest.Most,
		command.CodecheckersSuggest: suggest.Most + suggest.AlsoRandom,
	} {
		asked.Store(0)
		answer(t, server, name, []string{"codecheckers/demo"}, "")
		if got := asked.Load(); got != want {
			t.Errorf("%s: %d person pages were read, want %d", name, got, want)
		}
	}
}

func TestSuggestSurvivesAPersonPageThatWillNotAnswer(t *testing.T) {
	server, _ := testServer(t)
	stub := listing(t, server)
	stub.Status("/persons/0000-0000-0000-0001/register.json", http.StatusInternalServerError)

	reply := answer(t, server, command.CodecheckersSuggest, []string{"codecheckers/demo"}, "")
	for _, want := range []string{"`@a-codechecker` | A Codechecker | R | ? | ? | ? |",
		"Could not read the register's page of `@a-codechecker`"} {
		if !strings.Contains(reply, want) {
			t.Errorf("the reply lacks %q:\n%s", want, reply)
		}
	}
	assertNobodyIsMentioned(t, reply)
}

// shown are the handles in a reply's table, in order.
func shown(reply string) []string {
	var handles []string
	for _, row := range regexp.MustCompile("(?m)^\\| `@([^`]+)`").FindAllStringSubmatch(reply, -1) {
		handles = append(handles, row[1])
	}
	return handles
}

// A crowd is two people who declare R, one who has many checks and the older
// registration, and three who declare something else.
func crowd(t *testing.T, server *Server) *testserver.Server {
	t.Helper()
	stub := listing(t, server)
	stub.Text(listPath, "name,handle,ORCID,fields,languages,registration\n"+
		"Many,@a-made-up-regular,0000-0000-0000-0001,,\"R, Python\",50\n"+
		"Few,@a-codechecker,0000-0000-0000-0002,,R,40\n"+
		"Perl,@a-made-up-perl,0000-0000-0000-0003,,Perl,7\n"+
		"Julia,@a-made-up-julia,0000-0000-0000-0004,,Julia,20\n"+
		"Go,@a-made-up-go,0000-0000-0000-0005,,Go,100\n")
	stub.JSON("/persons/0000-0000-0000-0001/register.json",
		`[{"Certificate ID": "1970-001", "Role": "codechecker"}, {"Certificate ID": "1970-002", "Role": "codechecker"}]`)
	stub.JSON("/persons/0000-0000-0000-0005/register.json", `[{"Certificate ID": "1970-003", "Role": "codechecker"}]`)
	return stub
}

// The default is both lists in one table, matches first, and each part by
// fewest checks and then the newest registration.
func TestSuggestCombinesMatchesAndRandomPicks(t *testing.T) {
	server, _ := testServer(t)
	stub := crowd(t, server)
	stub.JSON("/github/repos/codecheckers/demo/languages", `{"R": 900, "Python": 100}`)

	reply := answer(t, server, command.CodecheckersSuggest, []string{"codecheckers/demo"}, "")
	want := []string{"a-codechecker", "a-made-up-regular", "a-made-up-julia", "a-made-up-perl", "a-made-up-go"}
	if got := shown(reply); !slices.Equal(got, want) {
		t.Errorf("shown %v, want %v:\n%s", got, want, reply)
	}
	if strings.Count(reply, "` 🎲 |") != 3 {
		t.Errorf("the reply does not say which are random:\n%s", reply)
	}
	assertNobodyIsMentioned(t, reply)

	// `match` is the fit alone, whoever has done how much.
	if got := shown(answer(t, server, command.CodecheckersMatch, []string{"codecheckers/demo"}, "")); !slices.Equal(got,
		[]string{"a-made-up-regular", "a-codechecker"}) {
		t.Errorf("match shows %v", got)
	}
}

func TestRandomNeedsNothingToMatchOn(t *testing.T) {
	server, replies := testServer(t)
	crowd(t, server)
	server.Replies = &issueReader{recorder: replies, issues: []github.Issue{
		{Number: 1, Title: "This check"},
		{Number: 2, Title: "Another check", Assignees: []string{"a-made-up-go"}},
	}}
	if reply := answer(t, server, command.Assign, []string{"a-codechecker", "as", "author"}, ""); !strings.Contains(reply, "author") {
		t.Fatalf("the author could not be recorded: %s", reply)
	}

	reply := answer(t, server, command.CodecheckersRandom, nil, "")
	want := []string{"a-made-up-julia", "a-made-up-perl", "a-made-up-regular"}
	if got := shown(reply); !slices.Equal(got, want) {
		t.Errorf("shown %v, want %v:\n%s", got, want, reply)
	}
	for _, unwanted := range []string{"Nothing to match on", "Matched on"} {
		if strings.Contains(reply, unwanted) {
			t.Errorf("a random pick says %q:\n%s", unwanted, reply)
		}
	}
	assertNobodyIsMentioned(t, reply)
}

// With nothing to match on there are still random picks, and the reply says
// what was missing; `match` has nothing but that to say.
func TestSuggestWithNothingToMatchOnStillPicks(t *testing.T) {
	server, _ := testServer(t)
	crowd(t, server)
	reply := answer(t, server, command.CodecheckersSuggest, nil, "")
	if len(shown(reply)) != suggest.AlsoRandom || !strings.Contains(reply, "Nothing to match on") {
		t.Errorf("reply:\n%s", reply)
	}
	reply = answer(t, server, command.CodecheckersMatch, nil, "")
	if len(shown(reply)) != 0 || !strings.Contains(reply, "Nothing to match on") {
		t.Errorf("reply:\n%s", reply)
	}
}

// What follows `suggest` is what to match on, so no word there is a typo of a
// command, however close: `math` is a subject.
func TestSuggestTakesNoWordForATypo(t *testing.T) {
	server, _ := testServer(t)
	crowd(t, server)
	for _, prose := range []string{"math", "checks", "patch clamp in R"} {
		parsed, _ := command.Parse("@chekhovbot codecheckers suggest " + prose)
		if reply := answer(t, server, parsed.Name, parsed.Args, ""); len(shown(reply)) == 0 {
			t.Errorf("%q was taken for a typo:\n%s", prose, reply)
		}
	}
}

// The help page says how many, and the registry cannot read it from here.
func TestTheSummariesSayHowMany(t *testing.T) {
	for name, want := range map[command.Name][]int{
		command.CodecheckersSuggest: {suggest.Most, suggest.AlsoRandom},
		command.CodecheckersRandom:  {suggest.Most},
	} {
		definition, _ := command.Lookup(string(name))
		for _, number := range want {
			if !strings.Contains(definition.Summary, fmt.Sprintf(" %d ", number)) {
				t.Errorf("%s does not say %d: %s", name, number, definition.Summary)
			}
		}
	}
}

// The paper is named in the check's issue, and its author must not be drawn
// because the editor also wrote something else in the comment.
func TestRandomPicksLeaveOutTheAuthorsTheIssueNames(t *testing.T) {
	for name, body := range map[command.Name]string{
		command.CodecheckersRandom:  "@chekhovbot codecheckers suggest random\nThanks!",
		command.CodecheckersSuggest: "@chekhovbot codecheckers suggest\nIt is in Fortran.",
	} {
		server, replies := testServer(t)
		stub := crowd(t, server)
		stub.JSON("/openalex/works", `{"results": [{"display_name": "A paper", "authorships": [
			{"author": {"display_name": "Perl", "orcid": "https://orcid.org/0000-0000-0000-0003"}}]}]}`)
		server.Replies = &issueReader{recorder: replies, issues: []github.Issue{
			{Number: 1, Title: "This check", Body: "https://doi.org/10.1234/fake"}}}
		for range 20 {
			reply := answer(t, server, name, nil, body)
			if len(shown(reply)) == 0 || slices.Contains(shown(reply), "a-made-up-perl") {
				t.Fatalf("%s shows the author, or nobody:\n%s", name, reply)
			}
		}
	}
}

// Every list, repository and record that decided the answer is named with its
// address - but not the address this deployment identifies itself with.
func TestSuggestListsWhatItRead(t *testing.T) {
	server, replies := testServer(t)
	stub := crowd(t, server)
	server.Services.Mailto = "bot@example.invalid"
	stub.JSON("/github/repos/codecheckers/demo/languages", `{"R": 900}`)
	stub.JSON("/openalex/works", `{"results": [{"display_name": "A paper"}]}`)
	server.Settings.Chekhov.Env.Persons = stub.At("/persons/{orcid}/")
	server.Replies = &issueReader{recorder: replies, issues: []github.Issue{
		{Number: 1, Title: "This check", Body: "https://doi.org/10.1234/fake"}}}

	reply := answer(t, server, command.CodecheckersSuggest, []string{"codecheckers/demo"}, "")
	for _, want := range []string{stub.At(listPath), stub.At(institutionPath), "https://github.com/codecheckers/demo",
		stub.At("/github/repos/codecheckers/demo/languages"), stub.At("/openalex/works?filter=doi:10.1234%2Ffake"), stub.At("/persons/0000-0000-0000-0001/")} {
		if !strings.Contains(reply, "<"+want+">") {
			t.Errorf("the reply does not name %s:\n%s", want, reply)
		}
	}
	// Nobody's page is named that is not there.
	if strings.Contains(reply, stub.At("/persons/0000-0000-0000-0002/")) {
		t.Errorf("the reply names a page that answered 404:\n%s", reply)
	}
	if strings.Contains(reply, "mailto") || strings.Contains(reply, "example.invalid") {
		t.Errorf("the reply publishes the bot's address:\n%s", reply)
	}
	assertNobodyIsMentioned(t, reply)
}

// A codecheck.yml that names its codechecker has answered the question, and
// the editor is sent there rather than handed other people.
func TestSuggestStopsWhenTheConfigurationNamesACodechecker(t *testing.T) {
	const person = "  - name: \"@made-up-somebody <!-- x\"\n    ORCID: "
	for _, testCase := range []struct{ name, codechecker, want string }{
		{"on the lists", person + "0000-0000-0000-0001\n", "`@chekhovbot assign @a-codechecker as codechecker`"},
		{"not on the lists", person + "0000-0002-1825-0097\n", "0000-0002-1825-0097"},
		{"without an ORCID", "  - name: Somebody\n", "without an ORCID"},
	} {
		for _, name := range []command.Name{command.CodecheckersSuggest, command.CodecheckersMatch, command.CodecheckersRandom} {
			t.Run(testCase.name+", "+string(name), func(t *testing.T) {
				server, _ := testServer(t)
				stub := listing(t, server)
				server.Services.RawContent = stub.At("/raw")
				stub.JSON("/github/repos/codecheckers/demo/contents/", `[{"name": "codecheck.yml", "type": "file", "size": 9}]`)
				stub.Text("/raw/codecheckers/demo/HEAD/codecheck.yml", "codechecker:\n"+testCase.codechecker)

				reply := answer(t, server, name, []string{"codecheckers/demo"}, "")
				for _, want := range []string{testCase.want, "https://github.com/codecheckers/demo/blob/HEAD/codecheck.yml", "as codechecker`"} {
					if !strings.Contains(reply, want) {
						t.Errorf("the reply lacks %q:\n%s", want, reply)
					}
				}
				for _, unwanted := range []string{"a-busy-codechecker", "made-up-somebody", "| Handle |"} {
					if strings.Contains(reply, unwanted) {
						t.Errorf("the reply holds %q:\n%s", unwanted, reply)
					}
				}
				assertNobodyIsMentioned(t, reply)
			})
		}
	}
}

// Everything a repository holds is somebody else's text.
func TestSuggestRepeatsNothingFromARepository(t *testing.T) {
	server, _ := testServer(t)
	stub := listing(t, server)
	server.Services.RawContent = stub.At("/raw")
	const hostile = "@made-up-somebody https://zenodo.org/records/1?token=made-up-token"
	stub.JSON("/github/repos/codecheckers/demo", `{"topics": ["@made-up-somebody"]}`)
	stub.JSON("/github/repos/codecheckers/demo/contents/", `[{"name": "README.md", "type": "file", "size": 9},
	  {"name": "requirements.txt", "type": "file", "size": 9},
	  {"name": "Dockerfile.@made-up-somebody", "type": "file", "size": 9}]`)
	stub.JSON("/github/repos/codecheckers/demo/languages", `{"Fortran": 1}`)
	stub.Text("/raw/codecheckers/demo/HEAD/README.md", hostile)
	stub.Text("/raw/codecheckers/demo/HEAD/requirements.txt", hostile)
	stub.Text("/raw/codecheckers/demo/HEAD/Dockerfile.@made-up-somebody", "FROM "+hostile)

	reply := answer(t, server, command.CodecheckersMatch, []string{"codecheckers/demo"}, "")
	assertNobodyIsMentioned(t, reply)
	if strings.Contains(reply, "made-up-token") {
		t.Errorf("the reply repeats a share link:\n%s", reply)
	}
	if !strings.Contains(reply, "README.md") {
		t.Errorf("the reply does not say what it read:\n%s", reply)
	}
}

// A repository was given and read. Asking for one again would send the editor
// in a circle.
func TestSuggestSaysWhenARepositorySaysNothing(t *testing.T) {
	for _, name := range []command.Name{command.CodecheckersSuggest, command.CodecheckersMatch} {
		server, _ := testServer(t)
		stub := listing(t, server)
		stub.JSON("/github/repos/codecheckers/demo/languages", `{}`)
		reply := answer(t, server, name, []string{"codecheckers/demo"}, "")
		if strings.Contains(reply, "Please provide a repository") {
			t.Errorf("%s asks for a repository it was given:\n%s", name, reply)
		}
		if !strings.Contains(reply, "names no language or field that a codechecker declares") {
			t.Errorf("%s does not say why nobody matches:\n%s", name, reply)
		}
		if !strings.Contains(reply, "github::codecheckers/demo") {
			t.Errorf("%s does not say what it read:\n%s", name, reply)
		}
	}
}

// "Not on the lists" is a claim about every list, and one did not answer.
func TestSuggestNamesAListItCouldNotLookAPersonUpIn(t *testing.T) {
	server, _ := testServer(t)
	stub := listing(t, server)
	server.Services.RawContent = stub.At("/raw")
	stub.Status(institutionPath, http.StatusInternalServerError)
	stub.JSON("/github/repos/codecheckers/demo/contents/", `[{"name": "codecheck.yml", "type": "file", "size": 9}]`)
	stub.Text("/raw/codecheckers/demo/HEAD/codecheck.yml", "codechecker:\n  - ORCID: 0000-0002-1825-0097\n")

	reply := answer(t, server, command.CodecheckersSuggest, []string{"codecheckers/demo"}, "")
	if strings.Contains(reply, "not on the codechecker lists") || !strings.Contains(reply, "Could not read the list at") {
		t.Errorf("the reply hides that a list could not be read:\n%s", reply)
	}
}
