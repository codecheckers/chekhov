package bot

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/codecheckers/chekhov/internal/command"
	"github.com/codecheckers/chekhov/internal/followup"
	"github.com/codecheckers/chekhov/internal/github"
)

// `invite` on a check (#68).

// inviting is a bot on the register that can open registrations on the lists,
// with a check whose thread mentions the newcomer in an editor's comment, as
// `assign @… as codechecker` does.
func inviting(t *testing.T) (*Server, *organisation, *listsThread) {
	t.Helper()
	server, replies := organised(t)
	lists := &listsThread{}
	server.Lists = lists
	stubbed, _, _, _ := listsServer(t)
	server.Services, server.Settings.Chekhov.Lists.Files = stubbed.Services, stubbed.Settings.Chekhov.Lists.Files
	replies.thread = append(replies.thread, github.Comment{ID: 50, Author: "nuest",
		Body: "@chekhovbot assign @a-made-up-newcomer as codechecker"})
	return server, replies, lists
}

// The record the reply left, of the kind asked for, if any.
func recordOn(t *testing.T, server *Server, replies *organisation, kind string) (followup.Record, bool) {
	t.Helper()
	for i := len(replies.thread) - 1; i >= 0; i-- {
		record, err := followup.Parse(replies.thread[i].Body, "codecheckers/testing-dev-register#1", server.signer())
		if err == nil && record.Kind == kind {
			return record, true
		}
	}
	return followup.Record{}, false
}

// Somebody outside the organisation whom the check has mentioned: their
// registration opens, telling them an invitation is to come, and the owners
// are asked for it - mentioned, as `assign` mentions them - with a record that
// asks for no role.
func TestInviteOpensARegistrationAndAsksTheOwners(t *testing.T) {
	server, replies, lists := inviting(t)

	reply := acted(t, server, "@chekhovbot invite @a-made-up-newcomer")

	says(t, reply, "I have opened "+testLists+"#21 for `@a-made-up-newcomer`", "@an-owner",
		"please invite `@a-made-up-newcomer` to the organisation", "codecheckers/codecheckers")
	saysNot(t, reply, "@a-made-up-newcomer,", "the assigned codechecker of this check")
	if len(lists.opened) != 1 || !strings.Contains(lists.opened[0], "@a-made-up-newcomer, welcome") ||
		!strings.Contains(lists.opened[0], "https://github.com/orgs/codecheckers/invitation") {
		t.Errorf("opened %q", lists.opened)
	}
	record, ok := recordOn(t, server, replies, followup.KindOrganisation)
	if !ok || record.Subject != "a-made-up-newcomer" || record.Role != "" || record.Team != "codecheckers" {
		t.Errorf("the record of the ask: %+v, %v", record, ok)
	}
}

// An owner who runs `invite` can send the invitation themselves, so they are
// the one asked, and the other owners are not notified (register#243); the
// record keeps who asked, so that the sweep reminds them alone too.
func TestInviteByAnOwnerAsksOnlyThem(t *testing.T) {
	server, replies, _ := inviting(t)
	replies.owners = []string{"an-owner", "nuest", "another-owner"}

	reply := acted(t, server, "@chekhovbot invite @a-made-up-newcomer")

	says(t, reply, "@nuest — please invite `@a-made-up-newcomer` to the organisation",
		"and asks you again if they still have not")
	saysNot(t, reply, "@an-owner", "@another-owner", "asks the owners again")
	record, ok := recordOn(t, server, replies, followup.KindOrganisation)
	if !ok || record.By != "nuest" {
		t.Errorf("the record of the ask: %+v, %v, want it by nuest", record, ok)
	}
}

// Nobody the check has brought in: a mistyped handle would notify a stranger,
// so nothing opens and nobody is asked. The command's own mention of them
// does not count.
func TestInviteRefusesSomebodyNotInTheThread(t *testing.T) {
	server, replies, lists := inviting(t)
	replies.thread = nil

	reply := acted(t, server, "@chekhovbot invite @a-made-up-newcomer")

	says(t, reply, "has not taken part in this issue, so I have opened no registration")
	saysNot(t, reply, "@an-owner")
	if len(lists.opened) != 0 {
		t.Errorf("opened %q", lists.opened)
	}
	// Backticks notify nobody, so a handle written in them is no part in it.
	replies.thread = []github.Comment{{ID: 50, Author: "nuest", Body: "is `@a-made-up-newcomer` right?"}}
	says(t, acted(t, server, "@chekhovbot invite @a-made-up-newcomer"), "has not taken part in this issue")
	// Nor is the same command, refused before: posting it again changes
	// nothing about who the issue has brought in.
	replies.thread = []github.Comment{{ID: 51, Author: "nuest", Body: "@chekhovbot invite @a-made-up-newcomer"}}
	says(t, acted(t, server, "@chekhovbot invite @a-made-up-newcomer"), "has not taken part in this issue")
	if len(lists.opened) != 0 {
		t.Errorf("opened %q", lists.opened)
	}
}

// The owners are asked once for one person: an ask on the check already,
// `assign`'s, is reminded by the sweep; an invitation out is the person's to
// accept. A member needs neither.
func TestInviteAsksTheOwnersOnlyWhenNobodyHas(t *testing.T) {
	server, replies, _ := inviting(t)
	asked(t, server, replies, "a-made-up-newcomer", time.Hour)
	reply := acted(t, server, "@chekhovbot invite @a-made-up-newcomer")
	says(t, reply, "I asked on this check already for `@a-made-up-newcomer` to be invited")
	saysNot(t, reply, "@an-owner")

	server, replies, _ = inviting(t)
	replies.invitations = map[string]github.Invitation{"a-made-up-newcomer": {State: "pending"}}
	reply = acted(t, server, "@chekhovbot invite @a-made-up-newcomer")
	says(t, reply, "has been invited to `codecheckers` already")
	saysNot(t, reply, "@an-owner")

	server, replies, lists := inviting(t)
	replies.members["a-made-up-newcomer"] = true
	reply = acted(t, server, "@chekhovbot invite @a-made-up-newcomer")
	says(t, reply, "I have opened "+testLists+"#21")
	saysNot(t, reply, "@an-owner", "not in the `codecheckers` organisation")
	if len(lists.opened) != 1 || strings.Contains(lists.opened[0], "/invitation") {
		t.Errorf("opened %q", lists.opened)
	}
	// In the organisation already, so in the team now, as somebody outside
	// is put there the night they join.
	if !slices.Equal(replies.added, []string{"a-made-up-newcomer"}) ||
		!slices.Equal(replies.addedTo, []string{"codecheckers"}) {
		t.Errorf("added %v to %v, want the newcomer to codecheckers", replies.added, replies.addedTo)
	}
}

// A handle GitHub has no person for is refused before anything is opened.
func TestInviteRefusesAHandleWithNoAccount(t *testing.T) {
	server, replies, lists := inviting(t)
	server.Replies = &withAccounts{organisation: replies}
	reply := server.answer(context.Background(), mention{Repository: server.Settings.TargetRepository(), Issue: 1,
		Author: "nuest"}, command.Command{Name: command.Invite, Args: []string{"@a-made-up-newcomer"}}).body
	says(t, reply, "There is no GitHub account")
	if len(lists.opened) != 0 {
		t.Errorf("opened %q", lists.opened)
	}
}

// withAccounts is a reply path that knows nobody's account.
type withAccounts struct{ *organisation }

func (withAccounts) PersonAccount(_ context.Context, handle string) (string, error) {
	return "", errors.New("there is no GitHub account `@" + handle + "`")
}

// Once somebody an `invite` asked for joins, the sweep puts them in the team
// and records no role: the ask wanted none.
func TestTheSweepFinishesAnInviteWithTheTeamOnly(t *testing.T) {
	server, replies, _ := inviting(t)
	acted(t, server, "@chekhovbot invite @a-made-up-newcomer")
	replies.members["a-made-up-newcomer"] = true

	server.nudge(context.Background())

	says(t, replies.last(), "has joined", "codecheckers/codecheckers", "already has a registration")
	saysNot(t, replies.last(), "They are now the")
	if len(replies.added) != 1 || len(replies.assigned) != 0 {
		t.Errorf("added %v, assigned %v", replies.added, replies.assigned)
	}
}

// An `invite`'s ask, whose team cannot be done when they join: the join and
// the registration are said once, as they are for `assign`'s (#69).
func TestTheSweepSaysAnInviteOnceWhileTheTeamCannotBeDone(t *testing.T) {
	server, replies, lists := inviting(t)
	askedFor(t, server, replies, "a-made-up-newcomer", "", 24*time.Hour, false)
	replies.members["a-made-up-newcomer"] = true
	replies.pending["a-made-up-newcomer"] = true

	server.nudge(context.Background())
	says(t, replies.last(), "has joined", "has not accepted yet")
	saysNot(t, replies.last(), "They are now the")
	opened, before := len(lists.opened), replies.count()
	server.nudge(context.Background())
	if replies.count() != before {
		t.Errorf("the next sweep posted %q", replies.last())
	}
	if len(lists.opened) != opened {
		t.Errorf("the sweep opened %q, want nothing more opened", lists.opened[opened:])
	}
}

// An invitation out and nobody asking on the check: nobody is asked, and the
// record is left all the same, so that the sweep puts them in the team once
// they accept - which the reply promises.
func TestInviteForSomebodyInvitedLeavesTheSweepARecord(t *testing.T) {
	server, replies, _ := inviting(t)
	replies.invitations = map[string]github.Invitation{"a-made-up-newcomer": {State: "pending"}}
	reply := acted(t, server, "@chekhovbot invite @a-made-up-newcomer")
	saysNot(t, reply, "@an-owner")
	if record, ok := recordOn(t, server, replies, followup.KindOrganisation); !ok || record.Role != "" {
		t.Errorf("the record for the sweep: %+v, %v", record, ok)
	}
}

// An ask that has reminded the owners as often as it will is over: its last
// reminder offers `invite` to start it again, and `invite` does.
func TestInviteStartsAnExhaustedAskOver(t *testing.T) {
	server, replies, _ := inviting(t)
	block, err := followup.Render(followup.Record{Kind: followup.KindOrganisation,
		Check: "codecheckers/testing-dev-register#1", Subject: "a-made-up-newcomer", Team: "codecheckers",
		Reminders: mostReminders + 1, Asked: time.Now().UTC().Format(time.RFC3339)}, server.signer())
	if err != nil {
		t.Fatal(err)
	}
	replies.onTheIssue(block + "I will not ask again")
	says(t, acted(t, server, "@chekhovbot invite @a-made-up-newcomer"), "@an-owner", "please invite")
}

// A thread that could not be read is said to be that, not a misspelling.
func TestInviteSaysWhenTheThreadCouldNotBeRead(t *testing.T) {
	server, replies, lists := inviting(t)
	replies.issuesErr = errors.New("GitHub answered 502")
	reply := acted(t, server, "@chekhovbot invite @a-made-up-newcomer")
	says(t, reply, "I could not read who has taken part in this issue")
	saysNot(t, reply, "check the spelling")
	if len(lists.opened) != 0 {
		t.Errorf("opened %q", lists.opened)
	}
}

// An `assign`'s ask that has run out promised a role: `invite` starting it
// over keeps it, or the sweep would add them to the team and forget the check
// they were assigned to.
func TestInviteStartingAnAssignsAskOverKeepsTheRole(t *testing.T) {
	server, replies, _ := inviting(t)
	block, err := followup.Render(followup.Record{Kind: followup.KindOrganisation,
		Check: "codecheckers/testing-dev-register#1", Subject: "a-made-up-newcomer", Team: "codecheckers",
		Role: string(command.RoleAssignedCodechecker), Reminders: mostReminders + 1,
		Asked: time.Now().UTC().Format(time.RFC3339)}, server.signer())
	if err != nil {
		t.Fatal(err)
	}
	replies.onTheIssue(block + "I will not ask again")

	says(t, acted(t, server, "@chekhovbot invite @a-made-up-newcomer"), "@an-owner", "please invite")
	if record, ok := recordOn(t, server, replies, followup.KindOrganisation); !ok ||
		record.Role != string(command.RoleAssignedCodechecker) || record.Reminders != 0 {
		t.Errorf("the new ask: %+v, %v", record, ok)
	}
}

// `invite` asked the owners already, so `assign` after it does not notify
// them a second time for one person; its record carries the role, which the
// sweep gives once they join.
func TestAssignAfterInviteDoesNotAskTheOwnersAgain(t *testing.T) {
	server, replies, _ := inviting(t)
	// The invite's ask has reminded the owners twice: the assign takes it
	// over, and the count with it - and who asked, so that the reminders
	// reach whom the invite's ask reached (register#243).
	block, err := followup.Render(followup.Record{Kind: followup.KindOrganisation,
		Check: "codecheckers/testing-dev-register#1", Subject: "a-made-up-newcomer", Team: "codecheckers",
		Reminders: 2, By: "an-owner", Asked: time.Now().UTC().Format(time.RFC3339)}, server.signer())
	if err != nil {
		t.Fatal(err)
	}
	replies.onTheIssue(block + "asked twice already")

	reply := acted(t, server, "@chekhovbot assign @a-made-up-newcomer as codechecker")
	says(t, reply, "I asked on this check already for `@a-made-up-newcomer` to be invited", "Once they have joined, I make them the")
	saysNot(t, reply, "@an-owner", "@another-owner")
	if record, ok := recordOn(t, server, replies, followup.KindOrganisation); !ok ||
		record.Role != string(command.RoleAssignedCodechecker) || record.Reminders != 2 || record.By != "an-owner" {
		t.Errorf("the record for the sweep: %+v, %v", record, ok)
	}
}

// invitedWithEditor is `invite` on a check whose handling editor is nuest.
func invitedWithEditor(t *testing.T) (*Server, *organisation, *listsThread) {
	t.Helper()
	server, replies, lists := inviting(t)
	says(t, acted(t, server, "@chekhovbot assign @nuest as handling editor"), "handling editor")
	return server, replies, lists
}

// A registration opened from a check names the check, and is assigned to its
// handling editor, so that somebody looks after it; the reply says both.
func TestInviteAssignsTheRegistrationToTheHandlingEditor(t *testing.T) {
	server, _, lists := invitedWithEditor(t)

	reply := acted(t, server, "@chekhovbot invite @a-made-up-newcomer")

	if len(lists.opened) != 1 || !strings.Contains(lists.opened[0],
		"You were invited on codecheckers/testing-dev-register#1, the check") {
		t.Errorf("opened %q", lists.opened)
	}
	if !slices.Equal(lists.assigned, []string{"#21 nuest"}) {
		t.Errorf("assigned %q, want #21 to nuest", lists.assigned)
	}
	says(t, reply, testLists+"#21 is assigned to `@nuest`, the handling editor of this check")
}

// No handling editor, or a record that does not verify: nobody to assign, and
// the registration opens all the same, naming the check.
func TestInviteAssignsNobodyWithoutAHandlingEditor(t *testing.T) {
	server, _, lists := inviting(t)
	reply := acted(t, server, "@chekhovbot invite @a-made-up-newcomer")
	if len(lists.assigned) != 0 || len(lists.opened) != 1 ||
		!strings.Contains(lists.opened[0], "invited on codecheckers/testing-dev-register#1") {
		t.Errorf("assigned %q, opened %q", lists.assigned, lists.opened)
	}
	saysNot(t, reply, "is assigned to")

	// What a collaborator's edit of the record produces.
	server, _, lists = invitedWithEditor(t)
	records := server.Checks.Comments.(*issueComments)
	if len(records.comments) != 1 || !strings.Contains(records.comments[0].Body, "nuest") {
		t.Fatalf("found no record of the check naming the handling editor: %+v", records.comments)
	}
	records.comments[0].Body = strings.Replace(records.comments[0].Body, "nuest", "a-made-up-editor", 1)
	reply = acted(t, server, "@chekhovbot invite @a-made-up-newcomer")
	if len(lists.assigned) != 0 {
		t.Errorf("assigned %q from a record that does not verify", lists.assigned)
	}
	says(t, reply, "I have opened "+testLists+"#21", "so I have assigned nobody to "+testLists+"#21",
		"edited after I wrote it", "record accept")
}

// An existing registration is assigned too, when it is open and nobody is
// assigned; one somebody looks after already, or a closed one, is left alone.
func TestInviteAssignsAnExistingRegistrationNobodyLooksAfter(t *testing.T) {
	for _, tc := range []struct {
		name  string
		issue github.Issue
		want  []string
	}{
		{"open, nobody assigned", github.Issue{Number: 4}, []string{"#4 nuest"}},
		{"assigned already", github.Issue{Number: 4, Assignees: []string{"a-codechecker"}}, nil},
		{"closed", github.Issue{Number: 4, Closed: true}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server, _, lists := invitedWithEditor(t)
			tc.issue.Author = "a-made-up-newcomer"
			lists.issues = []github.Issue{tc.issue}
			reply := acted(t, server, "@chekhovbot invite @a-made-up-newcomer")
			says(t, reply, "already has a registration, "+testLists+"#4")
			if !slices.Equal(lists.assigned, tc.want) || len(lists.opened) != 0 {
				t.Errorf("assigned %q, want %q; opened %q", lists.assigned, tc.want, lists.opened)
			}
		})
	}
}

// An assignment GitHub refuses, or takes and leaves out, is said; the
// registration is open all the same.
func TestInviteSaysWhenTheRegistrationCouldNotBeAssigned(t *testing.T) {
	server, _, lists := invitedWithEditor(t)
	lists.assignErr = errors.New("GitHub answered 422")
	reply := acted(t, server, "@chekhovbot invite @a-made-up-newcomer")
	says(t, reply, "I have opened "+testLists+"#21", "I could not assign "+testLists+"#21 to `@nuest`", "422")

	server, _, lists = invitedWithEditor(t)
	lists.ignore = true
	reply = acted(t, server, "@chekhovbot invite @a-made-up-newcomer")
	says(t, reply, "I have opened "+testLists+"#21", "I could not assign", "left them out")
}
