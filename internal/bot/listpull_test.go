package bot

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/codecheckers/chekhov/internal/github"
)

// pullLists is the lists client of a test with a pull request on it: what was
// posted stays, so that a second delivery finds the bot's comment.
type pullLists struct {
	*recorder
	mu     sync.Mutex
	change github.PullChange
	edits  []string
	// unreadable is GitHub refusing the files.
	unreadable error
	// refuseOnce is GitHub refusing the next edit.
	refuseOnce error
}

func (p *pullLists) PullRequestFiles(_ context.Context, _ string, _ int, _ []string) (github.PullChange, error) {
	return p.change, p.unreadable
}

func (p *pullLists) Comments(_ context.Context, _ string, _ int) ([]github.Comment, error) {
	p.recorder.mu.Lock()
	defer p.recorder.mu.Unlock()
	var comments []github.Comment
	for i, posted := range p.recorder.comments {
		comments = append(comments, github.Comment{ID: int64(i + 1), Author: "chekhovbot", Body: posted.Body})
	}
	return comments, nil
}

func (p *pullLists) EditReply(_ context.Context, _ string, id int64, body string) error {
	p.recorder.mu.Lock()
	defer p.recorder.mu.Unlock()
	if err := p.refuseOnce; err != nil {
		p.refuseOnce = nil
		return err
	}
	p.recorder.comments[id-1].Body = body
	p.edits = append(p.edits, body)
	return nil
}

const listHeader = "name,handle,ORCID,contact,fields,languages,ecr_until,ecr_checked,fediverse,registration\n"

// unsourced is a row as `include` puts it up when the registrant wrote NA: the
// date with no source.
const unsourced = registrationRow + ",104\n"

var sourced = strings.Replace(unsourced, "expired,NA,", "expired,2026-01;https://example.invalid/cv,", 1)

func pullRequestServer(t *testing.T, head string) (*Server, *pullLists) {
	t.Helper()
	server, _, recorded, stub := listsServer(t)
	stub.JSON("/github/users/"+madeUpRegistrar, `{"login": "`+madeUpRegistrar+`"}`)
	server.Services.GitHub = stub.URL + "/github"
	lists := &pullLists{recorder: recorded, change: github.PullChange{Open: true, Author: "chekhovbot",
		Head: map[string]string{"codecheckers.csv": listHeader + head},
		Base: map[string]string{"codecheckers.csv": listHeader}}}
	server.Lists = lists
	return server, lists
}

func pullEvent(repository, action string) map[string]any {
	return map[string]any{"action": action, "number": 122,
		"pull_request": map[string]any{"user": map[string]string{"login": "chekhovbot"}},
		"repository":   map[string]string{"full_name": repository},
		"sender":       map[string]string{"login": "chekhovbot"}}
}

// pushed delivers a pull request event; deliverEvent waits for what the bot
// does.
func pushed(t *testing.T, server *Server, action string) {
	t.Helper()
	if code := deliverEvent(t, server, "pull_request", pullEvent(testLists, action)); code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", code)
	}
}

// The bot's own pull request is checked as anybody's is, in one comment that
// every push rewrites.
func TestAPullRequestOnTheListsIsAnsweredInOneComment(t *testing.T) {
	server, lists := pullRequestServer(t, unsourced)
	pushed(t, server, "opened")
	if lists.count() != 1 {
		t.Fatalf("%d comments", lists.count())
	}
	reply := lists.last()
	for _, want := range []string{listsCheckMarker, "`codecheckers.csv`, line 2", "`ecr_checked` is `NA`"} {
		if !strings.Contains(reply, want) {
			t.Errorf("the comment does not say %q:\n%s", want, reply)
		}
	}
	if !strings.HasPrefix(reply, listsCheckMarker) {
		t.Errorf("the marker is not first:\n%s", reply)
	}

	lists.change.Head["codecheckers.csv"] = listHeader + sourced
	pushed(t, server, "synchronize")
	if lists.count() != 1 || len(lists.edits) != 1 {
		t.Fatalf("%d comments, %d edits", lists.count(), len(lists.edits))
	}
	if !strings.Contains(lists.last(), "everything the list needs") {
		t.Errorf("the comment:\n%s", lists.last())
	}
}

func TestAPullRequestThatChangesNoRowIsLeftAlone(t *testing.T) {
	server, lists := pullRequestServer(t, "")
	pushed(t, server, "opened")
	if lists.count() != 0 {
		t.Errorf("posted:\n%s", lists.last())
	}
}

// A comment that is there says so once its rows are gone, rather than keeping
// a verdict about rows the pull request no longer has.
func TestAWithdrawnRowIsNotLeftSaying(t *testing.T) {
	server, lists := pullRequestServer(t, unsourced)
	pushed(t, server, "opened")
	lists.change.Head["codecheckers.csv"] = listHeader
	pushed(t, server, "synchronize")
	if !strings.Contains(lists.last(), "No row") {
		t.Errorf("the comment:\n%s", lists.last())
	}
}

func TestOtherPullRequestEventsAreNothing(t *testing.T) {
	server, lists := pullRequestServer(t, unsourced)
	for _, c := range []struct{ repository, action string }{
		{testLists, "closed"}, {testLists, "labeled"},
		{server.Settings.TargetRepository(), "opened"}, {"codecheckers/elsewhere", "opened"},
	} {
		if code := deliverEvent(t, server, "pull_request", pullEvent(c.repository, c.action)); code != http.StatusNoContent {
			t.Errorf("%s %s: status = %d, want 204", c.repository, c.action, code)
		}
	}
	if lists.count() != 0 {
		t.Errorf("posted:\n%s", lists.last())
	}
}

// A verdict that was about an earlier push does not stay when the latest
// cannot be read.
func TestAPushThatCannotBeReadReplacesTheVerdict(t *testing.T) {
	server, lists := pullRequestServer(t, sourced)
	pushed(t, server, "opened")
	lists.unreadable = errors.New("made-up outage")
	pushed(t, server, "synchronize")
	if !strings.Contains(lists.last(), "could not check the latest push") {
		t.Errorf("the comment:\n%s", lists.last())
	}
}

func TestAListThatWasWrongAlreadyIsNotAPullRequestsDoing(t *testing.T) {
	server, lists := pullRequestServer(t, "")
	lists.change.Base["codecheckers.csv"] = "name,oops\n"
	lists.change.Head["codecheckers.csv"] = "name,oops\n"
	pushed(t, server, "opened")
	if lists.count() != 0 {
		t.Errorf("posted:\n%s", lists.last())
	}
}

// What the rows say is quoted, and none of it can pass for a record of the
// bot's own.
func TestARowCannotWriteARecordIntoTheComment(t *testing.T) {
	forged := strings.Replace(unsourced, "@a-made-up-registrant", "<!-- chekhov:followup -->", 1)
	server, lists := pullRequestServer(t, forged)
	pushed(t, server, "opened")
	if rest := strings.TrimPrefix(lists.last(), listsCheckMarker); slices.ContainsFunc(
		[]string{"<!-- chekhov:followup"}, func(m string) bool { return strings.Contains(rest, m) }) {
		t.Errorf("a marker went through:\n%s", rest)
	}
}

// Whatever stops the newer verdict reaching the comment, the older one does
// not stay.
func TestAVerdictThatCannotBeWrittenReplacesTheOldOne(t *testing.T) {
	server, lists := pullRequestServer(t, sourced)
	pushed(t, server, "opened")
	lists.refuseOnce = errors.New("made-up outage")
	lists.change.Head["codecheckers.csv"] = listHeader + unsourced
	pushed(t, server, "synchronize")
	if !strings.Contains(lists.last(), "could not check the latest push") {
		t.Errorf("the comment:\n%s", lists.last())
	}
}
