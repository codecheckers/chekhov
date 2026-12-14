package bot

import (
	"strings"
	"testing"

	"github.com/codecheckers/chekhov/internal/command"
)

// A certificate identifier in use but not reserved can be handed to another
// check, so the commands about a check say when one is missing
// (codecheckers/register#231).

const (
	// The two forms of the note: one names what codecheck.yml says, the other
	// has nothing to name.
	unreservedNamed = "`codecheck.yml` says `1970-001`, but this check has not reserved it"
	unreservedBare  = "This check has reserved no certificate identifier"
)

func expectNote(t *testing.T, reply, note string) {
	t.Helper()
	for _, form := range []string{unreservedNamed, unreservedBare} {
		if got := strings.Contains(reply, form); got != (form == note) {
			t.Errorf("says %q: %t, want %t:\n%s", form, got, form == note, reply)
		}
	}
}

// What codecheck.yml names is offered for reserving, by the commands that set
// up or look over a check.
func TestAConfiguredButUnreservedCertificateIsSaid(t *testing.T) {
	for _, run := range []struct {
		name command.Name
		args []string
	}{
		{command.RepositorySet, []string{"codecheckers/demo"}},
		{command.VenueSet, []string{"journal", "FAKE", "Journal"}},
		{command.CheckRegister, nil},
		{command.Status, nil},
		{command.CheckZenodo, nil},
	} {
		t.Run(string(run.name), func(t *testing.T) {
			server, _ := registering(t, demoIssueBody, false, "journal", "FAKE Journal")
			reply := answer(t, server, run.name, run.args, "")
			expectNote(t, reply, unreservedNamed)
			if !strings.Contains(reply, "`@chekhovbot certificate set 1970-001`") {
				t.Errorf("the command to reserve it is not given:\n%s", reply)
			}
		})
	}
}

// Once reserved there is nothing to say: in the record, or as the identifier
// in the title of an issue labelled `id assigned`, which is what `certificate
// next` counts.
func TestAReservedCertificateIsNotWarnedAbout(t *testing.T) {
	server, _ := registering(t, demoIssueBody, false, "journal")
	reserve(t, server, "1970-001")
	expectNote(t, answer(t, server, command.Status, nil, ""), "")

	server, path := registering(t, demoIssueBody, false, "journal", "id assigned")
	path.issues[0].Title = "Somebody | 1970-001"
	expectNote(t, answer(t, server, command.Status, nil, ""), "")
}

// A check waiting in the queue has no identifier, and that is as it should be:
// without a codecheck.yml naming one and without a codechecker, only
// `check register`, which needs it, says so.
func TestAQueuedCheckIsNotWarnedAbout(t *testing.T) {
	server, _ := registering(t, "no repository here", false, "journal")
	expectNote(t, answer(t, server, command.VenueSet, []string{"journal", "FAKE", "Journal"}, ""), "")
	expectNote(t, answer(t, server, command.CheckRegister, nil, ""), unreservedBare)

	assignCodechecker(t, server, "a-codechecker")
	expectNote(t, answer(t, server, command.VenueSet, []string{"journal", "FAKE", "Journal"}, ""), unreservedBare)
}

// A closed check is over.
func TestAClosedCheckIsNotWarnedAboutItsCertificate(t *testing.T) {
	server, path := registering(t, demoIssueBody, false, "journal")
	path.issues[0].Closed = true
	expectNote(t, answer(t, server, command.Status, nil, ""), "")
}

// Somebody the owners are asked to invite is a codechecker on the way, as on
// codecheckers/register#231: the check is under way, by that reply and by the
// ones after it.
func TestAPendingCodecheckerCountsAsUnderWay(t *testing.T) {
	server, _ := organised(t)

	expectNote(t, acted(t, server, "@chekhovbot assign @a-made-up-newcomer as codechecker"), unreservedBare)
	expectNote(t, acted(t, server, "@chekhovbot repository set codecheckers/demo"), unreservedBare)
}
