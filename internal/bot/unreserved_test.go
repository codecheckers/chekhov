package bot

import (
	"os"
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

// CC-CFG-034 is in the configuration part, so `status` and `check config` say
// when the file carries another identifier than the one the check reserved.
func TestAConfigurationWithAnotherIdentifierThanReservedIsAFinding(t *testing.T) {
	server, _ := registering(t, demoIssueBody, false, "journal", "FAKE Journal")
	reserve(t, server, "1970-005")

	for _, run := range []struct {
		name command.Name
		args []string
	}{
		// Named, which is this check's own repository: its Repository line.
		{command.Status, []string{"codecheckers/demo"}},
		{command.Check, []string{"config", "codecheckers/demo"}},
	} {
		reply := answer(t, server, run.name, run.args, "")
		for _, want := range []string{"CC-CFG-034", "1970-001", "1970-005"} {
			if !strings.Contains(reply, want) {
				t.Errorf("%s does not say %q:\n%s", run.name, want, reply)
			}
		}
	}
}

func TestAConfigurationWithTheReservedIdentifierIsNotAFinding(t *testing.T) {
	server, _ := registering(t, demoIssueBody, false, "journal", "FAKE Journal")
	reserve(t, server, "1970-001")

	for _, args := range [][]string{{"codecheckers/demo"}, {"github::codecheckers/demo"}} {
		if reply := answer(t, server, command.Status, args, ""); strings.Contains(reply, "CC-CFG-034") {
			t.Errorf("status %v names the rule although the identifiers agree:\n%s", args, reply)
		}
	}
}

// A repository that is not this check's says nothing about what this check
// reserved, however its configuration is numbered.
func TestAnotherRepositoryIsNotJudgedByWhatThisCheckReserved(t *testing.T) {
	server, path := registering(t, demoIssueBody, false, "journal", "FAKE Journal")
	configuration, err := os.ReadFile("../../testdata/valid-2.0/codecheck.yml")
	if err != nil {
		t.Fatal(err)
	}
	path.stub.Bytes("/raw/codecheckers/elsewhere/HEAD/codecheck.yml", configuration)
	reserve(t, server, "1970-005")

	reply := answer(t, server, command.Check, []string{"config", "codecheckers/elsewhere"}, "")
	if strings.Contains(reply, "CC-CFG-034") && strings.Contains(reply, "1970-005") {
		t.Errorf("a repository of somebody else's was judged against this check's identifier:\n%s", reply)
	}
}

// `check config` with nothing named reads the check's own repository, the one
// its record or its Repository line names, and judges it as `status` does.
func TestCheckWithoutATargetReadsTheChecksOwnRepository(t *testing.T) {
	server, _ := registering(t, demoIssueBody, false, "journal", "FAKE Journal")
	reserve(t, server, "1970-005")

	reply := answer(t, server, command.Check, []string{"config"}, "")
	if strings.Contains(reply, "I need to be told") {
		t.Fatalf("the check's own repository was not used:\n%s", reply)
	}
	for _, want := range []string{"codecheckers/demo", "CC-CFG-034", "1970-005"} {
		if !strings.Contains(reply, want) {
			t.Errorf("the reply does not say %q:\n%s", want, reply)
		}
	}
}

// Nothing named and nothing known is still a question, not a guess.
func TestCheckWithoutATargetAndWithoutARepositoryAsks(t *testing.T) {
	server, _ := registering(t, "A check with no repository line.", false)
	if reply := answer(t, server, command.Check, []string{"config"}, ""); !strings.Contains(reply, "I need to be told what to check") {
		t.Errorf("a repository was invented:\n%s", reply)
	}
}
