package bot

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/codecheckers/chekhov/internal/followup"
	"github.com/codecheckers/chekhov/internal/github"
)

// `ecr confirm`, an editor recording the source of an early-career date.

const ecrSource = "https://example.invalid/cv"

// confirming is the lists with a registration's thread and a pull request.
type confirming struct {
	*listsThread
	change github.PullChange
}

func (c *confirming) PullRequestFiles(context.Context, string, int, []string) (github.PullChange, error) {
	return c.change, nil
}

func (c *confirming) EditReply(context.Context, string, int64, string) error { return nil }

func ecrServer(t *testing.T) (*Server, *confirming) {
	t.Helper()
	server, _, _ := including(t)
	lists := &confirming{listsThread: &listsThread{body: "```csv\n" + registrationRow + "\n```\n"}}
	server.Lists = lists
	return server, lists
}

// commented is a comment on the registration #7, and what was posted last.
func commented(t *testing.T, server *Server, lists *confirming, comment, by string) string {
	t.Helper()
	eventType, payload := registrationEvent(testLists, registrationRow, comment, by, "registration")
	if code := deliverEvent(t, server, eventType, payload); code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", code)
	}
	return lists.last()
}

func confirmedToday(t *testing.T) string {
	t.Helper()
	return time.Now().UTC().Format("2006-01") + ";" + ecrSource
}

func TestEcrConfirmIsKeptAndIncludeWritesIt(t *testing.T) {
	server, lists := ecrServer(t)
	reply := commented(t, server, lists, "@chekhovbot ecr confirm "+ecrSource, "nuest")
	says(t, reply, "`ecr_until` `expired`", "`ecr_checked` `"+confirmedToday(t)+"`")
	record, err := followup.Parse(reply, testLists+"#7", server.signer())
	if err != nil || record.Kind != followup.KindECR || record.ECRChecked != confirmedToday(t) || !record.Settled ||
		record.By != "nuest" {
		t.Fatalf("record = %+v, %v", record, err)
	}

	commented(t, server, lists, "@chekhovbot include", "nuest")
	if len(lists.proposed) != 1 {
		t.Fatalf("proposed %d rows:\n%s", len(lists.proposed), lists.last())
	}
	row := lists.proposed[0].Row
	if row["ecr_checked"] != confirmedToday(t) || row["ecr_until"] != "expired" {
		t.Errorf("row = %q", row)
	}
}

// `include` alone never writes the source: an editor does.
func TestIncludeAloneLeavesEcrCheckedAlone(t *testing.T) {
	server, lists := ecrServer(t)
	commented(t, server, lists, "@chekhovbot include", "nuest")
	if len(lists.proposed) != 1 || lists.proposed[0].Row["ecr_checked"] != "NA" {
		t.Errorf("proposed = %+v", lists.proposed)
	}
}

func TestEcrConfirmRecordsNothingItCannotStandBy(t *testing.T) {
	for name, c := range map[string]struct{ comment, by, want string }{
		"the registrant":  {"@chekhovbot ecr confirm " + ecrSource, madeUpRegistrar, "editor"},
		"no link":         {"@chekhovbot ecr confirm DN", "nuest", "not a link"},
		"nothing":         {"@chekhovbot ecr confirm", "nuest", "<source link>"},
		"too many words":  {"@chekhovbot ecr confirm open " + ecrSource + " please", "nuest", "<source link>"},
		"a date too late": {"@chekhovbot ecr confirm 2050-01 " + ecrSource, "nuest", "eight years"},
	} {
		server, lists := ecrServer(t)
		reply := commented(t, server, lists, c.comment, c.by)
		if !strings.Contains(reply, c.want) {
			t.Errorf("%s: want %q in:\n%s", name, c.want, reply)
		}
		if _, err := followup.Parse(reply, testLists+"#7", server.signer()); err == nil {
			t.Errorf("%s: a record was left:\n%s", name, reply)
		}
	}
}

// onPull is a comment on pull request #122.
func onPull(t *testing.T, server *Server, comment string) {
	t.Helper()
	eventType, payload := registrationEvent(testLists, registrationRow, comment, "nuest")
	issue := payload["issue"].(map[string]any)
	issue["number"], issue["pull_request"], issue["body"] = 122, map[string]any{}, "Adds a row."
	issue["user"] = map[string]string{"login": "chekhovbot"}
	if code := deliverEvent(t, server, eventType, payload); code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", code)
	}
}

func pullOf(author, branch string) github.PullChange {
	return github.PullChange{Open: true, Author: author, Branch: branch,
		Head: map[string]string{"codecheckers.csv": listHeader + registrationRow + ",7\n"},
		Base: map[string]string{"codecheckers.csv": listHeader}}
}

// On the bot's own pull request the date is recorded where the row comes from,
// the registration, and the branch brought up to date.
func TestEcrConfirmOnTheBotsPullRequest(t *testing.T) {
	server, lists := ecrServer(t)
	lists.change = pullOf("chekhovbot", "codechecker-"+madeUpRegistrar)
	lists.pending = 122
	onPull(t, server, "@chekhovbot ecr confirm "+ecrSource)

	if on := lists.on(7); !strings.Contains(on, confirmedToday(t)) {
		t.Errorf("nothing on the registration:\n%s", on)
	} else if record, err := followup.Parse(on, testLists+"#7", server.signer()); err != nil || record.Kind != followup.KindECR {
		t.Errorf("record = %+v, %v", record, err)
	}
	if len(lists.proposed) != 1 || lists.proposed[0].Row["ecr_checked"] != confirmedToday(t) {
		t.Errorf("proposed = %+v", lists.proposed)
	}
	says(t, lists.on(122), "`ecr_checked` `"+confirmedToday(t)+"`")
}

func TestEcrConfirmOnSomebodyElsesPullRequestSaysWhatToWrite(t *testing.T) {
	server, lists := ecrServer(t)
	lists.change = pullOf("a-made-up-other-person", "")
	onPull(t, server, "@chekhovbot ecr confirm open "+ecrSource)

	says(t, lists.on(122), "`ecr_until` `open`", "I do not write to")
	if len(lists.proposed) != 0 || lists.count() != 1 {
		t.Errorf("proposed %d, posted %d", len(lists.proposed), lists.count())
	}
}

// The source goes into a public row and a record: a share link would give its
// secret to whoever reads either.
func TestEcrConfirmTakesNoShareLink(t *testing.T) {
	link := "https://zenodo.org/records/1?token=eyJmade.up-secret"
	server, lists := ecrServer(t)
	reply := commented(t, server, lists, "@chekhovbot ecr confirm "+link, "nuest")
	says(t, reply, "share link", "delete your comment")
	if _, err := followup.Parse(reply, testLists+"#7", server.signer()); err == nil || strings.Contains(reply, "made.up") {
		t.Errorf("kept or quoted:\n%s", reply)
	}
	lists.change = pullOf("a-made-up-other-person", "")
	onPull(t, server, "@chekhovbot ecr confirm "+link)
	says(t, lists.on(122), "share link")
}

// Where the row could not be written, the editor is asked to write it.
func TestEcrConfirmSaysWhenTheRowStillHasToBeWritten(t *testing.T) {
	server, lists := ecrServer(t)
	lists.pending, lists.refuse = 122, github.ErrBranchNotOurs
	commented(t, server, lists, "@chekhovbot ecr confirm "+ecrSource, "nuest")
	if !strings.Contains(lists.last(), "please put the two values") {
		t.Errorf("the last reply:\n%s", lists.last())
	}
	lists.change = pullOf("chekhovbot", "codechecker-"+madeUpRegistrar)
	onPull(t, server, "@chekhovbot ecr confirm "+ecrSource)
	says(t, lists.on(122), "commits that are not mine", "please put the two values")
}

// Without a date, it is the row's that stands, not an earlier confirmation's.
func TestEcrConfirmWithoutADateTakesTheRegistrants(t *testing.T) {
	server, lists := ecrServer(t)
	commented(t, server, lists, "@chekhovbot ecr confirm open "+ecrSource, "nuest")
	says(t, commented(t, server, lists, "@chekhovbot ecr confirm "+ecrSource, "nuest"), "`ecr_until` `expired`")
}

// A row naming somebody else is nobody's date to confirm, and reaches no pull
// request of theirs.
func TestEcrConfirmRefusesARowThatIsNotTheRegistrants(t *testing.T) {
	server, lists := ecrServer(t)
	lists.pending = 122
	row := strings.Replace(registrationRow, "@"+madeUpRegistrar, "@a-made-up-other-person", 1)
	eventType, payload := registrationEvent(testLists, row, "@chekhovbot ecr confirm "+ecrSource, "nuest", "registration")
	deliverEvent(t, server, eventType, payload)
	says(t, lists.last(), "recorded nothing")
	if len(lists.proposed) != 0 || len(lists.drafted) != 0 {
		t.Errorf("proposed %d, drafted %q", len(lists.proposed), lists.drafted)
	}
}

// Kept first: a row written without its record would be written back.
func TestEcrConfirmWritesNoRowItCouldNotRecord(t *testing.T) {
	server, lists := ecrServer(t)
	lists.pending, lists.err = 122, errors.New("made-up outage")
	eventType, payload := registrationEvent(testLists, registrationRow, "@chekhovbot ecr confirm "+ecrSource, "nuest", "registration")
	deliverEvent(t, server, eventType, payload)
	if len(lists.proposed) != 0 {
		t.Errorf("proposed %+v", lists.proposed)
	}
}

func TestEcrConfirmOnAPullRequestSaysWhatIsInTheWay(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*github.PullChange)
		want   string
	}{
		"closed":  {func(p *github.PullChange) { p.Open = false }, "not open"},
		"not CSV": {func(p *github.PullChange) { p.Head["codecheckers.csv"] += `x, "y",z` + "\n" }, "as CSV"},
		"wrong issue": {func(p *github.PullChange) {
			p.Head["codecheckers.csv"] = strings.Replace(p.Head["codecheckers.csv"], "@"+madeUpRegistrar, "@a-made-up-other-person", 1)
			p.Branch = "codechecker-a-made-up-other-person"
		}, "is not for"},
	} {
		server, lists := ecrServer(t)
		lists.change = pullOf("chekhovbot", "codechecker-"+madeUpRegistrar)
		c.change(&lists.change)
		onPull(t, server, "@chekhovbot ecr confirm "+ecrSource)
		if !strings.Contains(lists.on(122), c.want) || len(lists.proposed) != 0 {
			t.Errorf("%s: proposed %d, said:\n%s", name, len(lists.proposed), lists.on(122))
		}
	}
}

// A draft the bot will write to later is not one to commit to: a commit of
// somebody else's would stop it being the bot's.
func TestEcrConfirmOnADraftDoesNotAskForTheRowByHand(t *testing.T) {
	server, lists := ecrServer(t)
	lists.pending = 122
	row := strings.Replace(registrationRow, "see ORCID page", "", 1)
	eventType, payload := registrationEvent(testLists, row, "@chekhovbot ecr confirm "+ecrSource, "nuest", "registration")
	deliverEvent(t, server, eventType, payload)
	says(t, lists.last(), "I will write it")
	if strings.Contains(lists.last(), "please put the two values") {
		t.Errorf("asked for by hand:\n%s", lists.last())
	}
}

// A record that was edited is not read, and going on without it would put the
// registrant's cells back over the editor's.
func TestIncludeDoesNotGoOnPastAConfirmationItCannotRead(t *testing.T) {
	server, lists := ecrServer(t)
	reply := commented(t, server, lists, "@chekhovbot ecr confirm "+ecrSource, "nuest")
	lists.thread[len(lists.thread)-1].Body = strings.Replace(reply, ecrSource, ecrSource+"-edited", 1)
	commented(t, server, lists, "@chekhovbot include", "nuest")
	if len(lists.proposed) != 0 {
		t.Errorf("proposed %+v", lists.proposed)
	}
}

func TestAReplySaysWhenTheDateIsTheEditorsAndNotTheRows(t *testing.T) {
	server, lists := ecrServer(t)
	commented(t, server, lists, "@chekhovbot ecr confirm open "+ecrSource, "nuest")
	says(t, commented(t, server, lists, "@chekhovbot include check", "nuest"), "an editor confirmed", "`expired`")
}

// A damaged record is not one to be stuck behind: a new confirmation is taken,
// and stands.
func TestANewConfirmationReplacesOneThatCannotBeRead(t *testing.T) {
	server, lists := ecrServer(t)
	reply := commented(t, server, lists, "@chekhovbot ecr confirm "+ecrSource, "nuest")
	lists.thread[len(lists.thread)-1].Body = strings.Replace(reply, ecrSource, ecrSource+"-edited", 1)
	says(t, commented(t, server, lists, "@chekhovbot ecr confirm open "+ecrSource, "nuest"), "✔ Checked")
	commented(t, server, lists, "@chekhovbot include", "nuest")
	if len(lists.proposed) != 1 || lists.proposed[0].Row["ecr_until"] != "open" {
		t.Errorf("proposed %+v:\n%s", lists.proposed, lists.last())
	}
}

// The older of two is not what stands when the newer cannot be read.
func TestANewerConfirmationThatCannotBeReadIsNotPassedOver(t *testing.T) {
	server, lists := ecrServer(t)
	commented(t, server, lists, "@chekhovbot ecr confirm "+ecrSource, "nuest")
	reply := commented(t, server, lists, "@chekhovbot ecr confirm open "+ecrSource, "nuest")
	lists.thread[len(lists.thread)-1].Body = strings.Replace(reply, ecrSource, ecrSource+"-edited", 1)
	commented(t, server, lists, "@chekhovbot include", "nuest")
	if len(lists.proposed) != 0 {
		t.Errorf("proposed %+v", lists.proposed)
	}
}

// A branch that could not be written is not one to promise a later write of.
func TestEcrConfirmSaysWhenTheBranchCouldNotBeWritten(t *testing.T) {
	server, lists := ecrServer(t)
	lists.pending, lists.refuse = 122, errors.New("made-up outage")
	reply := commented(t, server, lists, "@chekhovbot ecr confirm "+ecrSource, "nuest")
	says(t, reply, "before merging", "include check")
	if strings.Contains(reply, "at a later look") {
		t.Errorf("promised:\n%s", reply)
	}
}

// On a pull request the reply is to an editor, whose row it is not.
func TestEcrConfirmOnAPullRequestDoesNotCallTheRowYours(t *testing.T) {
	for name, refuse := range map[string]error{"written": nil, "failed": errors.New("made-up outage")} {
		server, lists := ecrServer(t)
		lists.change = pullOf("chekhovbot", "codechecker-"+madeUpRegistrar)
		lists.pending, lists.refuse = 122, refuse
		onPull(t, server, "@chekhovbot ecr confirm "+ecrSource)
		reply := lists.on(122)
		if strings.Contains(reply, "your ") || !strings.Contains(reply, "pull request") {
			t.Errorf("%s:\n%s", name, reply)
		}
	}
}
