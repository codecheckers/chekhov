package bot

import (
	"net/http"
	"strings"
	"testing"

	"github.com/codecheckers/chekhov/internal/check"
	"github.com/codecheckers/chekhov/internal/command"
)

// Where the repository of a check is (#76): the author's while the check is
// set up, a copy in an organisation by the time it is registered.

const authorsRepository = "github::a-made-up-author/paper"

// placing is registering with a venue that has organisations of its own.
func placing(t *testing.T, body string, labels ...string) (*Server, *workflow, string) {
	t.Helper()
	server, path := registering(t, body, false, labels...)
	venues := "/raw/" + server.Settings.TargetRepository() + "/HEAD/venues.csv"
	path.stub.Text(venues, "name,longname,label,organisations\n"+
		"FAKE Journal,FAKE Journal,journal,\n"+
		"FAKE Conference,FAKE Conference,conference,github::org-a;gitlab::group/sub\n")
	return server, path, venues
}

// The author's repository is recorded, and what is needed later is said now.
func TestSetRepositoryTakesTheAuthors(t *testing.T) {
	server, _, _ := placing(t, "")
	reply := answer(t, server, command.RepositorySet, []string{authorsRepository}, "")
	for _, want := range []string{"✔ Recorded", "author's repository", "repository set github::codecheckers/"} {
		if !strings.Contains(reply, want) {
			t.Errorf("the reply does not say %q:\n%s", want, reply)
		}
	}
}

func TestSetRepositoryIsQuietAboutACopy(t *testing.T) {
	server, _, _ := placing(t, "")
	for _, repository := range []string{"github::codecheckers/demo", "gitlab::cdchck/a/demo", "osf::abcde"} {
		if reply := answer(t, server, command.RepositorySet, []string{repository}, ""); strings.Contains(reply, "author's") {
			t.Errorf("%s was taken for an author's:\n%s", repository, reply)
		}
	}
}

// An organisation of a venue is right for that venue: silently when the
// record names it, by name when no venue is recorded yet.
func TestSetRepositoryKnowsTheVenuesOrganisations(t *testing.T) {
	server, _, _ := placing(t, "")
	reply := answer(t, server, command.RepositorySet, []string{"github::org-a/paper"}, "")
	if !strings.Contains(reply, "`FAKE Conference`") || strings.Contains(reply, "author's") {
		t.Errorf("the venue it would be right for is not named:\n%s", reply)
	}

	answer(t, server, command.VenueSet, []string{"conference", "FAKE", "Conference"}, "")
	reply = answer(t, server, command.RepositorySet, []string{"gitlab::group/sub/paper"}, "")
	if strings.Contains(reply, "author's") || strings.Contains(reply, "ℹ") {
		t.Errorf("a repository of the recorded venue was remarked on:\n%s", reply)
	}
}

// Not checked is said, and stops nothing.
func TestSetRepositoryWithoutTheList(t *testing.T) {
	server, path, venues := placing(t, "")
	path.stub.Status(venues, http.StatusBadGateway)
	reply := answer(t, server, command.RepositorySet, []string{authorsRepository}, "")
	if !strings.Contains(reply, "✔ Recorded") || !strings.Contains(reply, "could not check") {
		t.Errorf("the reply does not record it and say it was not checked:\n%s", reply)
	}
}

// Only the first command downloads the list.
func TestSetRepositoryUsesTheListInHand(t *testing.T) {
	server, path, venues := placing(t, "")
	server.Services.Organisations = &check.Organisations{}
	answer(t, server, command.RepositorySet, []string{authorsRepository}, "")
	path.stub.Status(venues, http.StatusBadGateway)
	reply := answer(t, server, command.RepositorySet, []string{"github::org-a/paper"}, "")
	if !strings.Contains(reply, "`FAKE Conference`") {
		t.Errorf("the second command did not answer from the cache:\n%s", reply)
	}
}

// `check register` warns, and a warning does not stop `register`.
func TestCheckRegisterWarnsAboutTheAuthorsRepository(t *testing.T) {
	server, path, _ := placing(t, "**Repository**: https://github.com/a-made-up-author/paper\n", "journal", "FAKE Journal")
	serveDemoAs(t, path, "a-made-up-author/paper")
	reserve(t, server, "1970-001")
	reply := answer(t, server, command.CheckRegister, nil, "")
	if !strings.Contains(reply, "CC-REG-009") || !strings.Contains(reply, "is not in github::codecheckers") {
		t.Errorf("the rule did not warn:\n%s", reply)
	}
}

// `finish` judges the repository the row would name, which the issue still
// says is the author's, although the configuration was read from the copy.
func TestFinishWarnsAboutTheAuthorsRepository(t *testing.T) {
	server, _, _ := placing(t, "**Repository**: https://github.com/a-made-up-author/paper\n", "journal", "FAKE Journal")
	reply := answer(t, server, command.Finish, []string{"github::codecheckers/demo"}, "")
	for _, want := range []string{"The register entry needs attention first", authorsRepository, "repository set github::codecheckers/"} {
		if !strings.Contains(reply, want) {
			t.Errorf("the reply does not say %q:\n%s", want, reply)
		}
	}
	if strings.Contains(reply, "(`CC-REG`) pass") {
		t.Errorf("the register rules pass and need attention at once:\n%s", reply)
	}
}

// And says so when there is no configuration to read there, which is what an
// author's repository usually looks like.
func TestFinishWarnsWithoutAConfiguration(t *testing.T) {
	server, _, _ := placing(t, "", "journal", "FAKE Journal")
	reply := answer(t, server, command.Finish, []string{authorsRepository}, "")
	if !strings.Contains(reply, "repository set github::codecheckers/") {
		t.Errorf("the reply does not say where the repository should be:\n%s", reply)
	}
}

func TestFinishIsQuietAboutACopy(t *testing.T) {
	server, _, _ := placing(t, demoIssueBody, "journal", "FAKE Journal")
	reply := answer(t, server, command.Finish, []string{"github::codecheckers/demo"}, "")
	if strings.Contains(reply, "repository set") {
		t.Errorf("a copy was remarked on:\n%s", reply)
	}
}

// Once the certificate is registered the rule judges its row, and the finding
// is not made twice.
func TestFinishLeavesARegisteredRowToTheRule(t *testing.T) {
	server, path, _ := placing(t, "**Repository**: https://github.com/a-made-up-author/paper\n", "journal", "FAKE Journal")
	path.stub.Text("/raw/"+server.Settings.TargetRepository()+"/HEAD/register.csv",
		"Certificate,Repository,Type,Venue,Issue\n1970-001,"+authorsRepository+",journal,FAKE Journal,1\n")
	reply := answer(t, server, command.Finish, []string{"github::codecheckers/demo"}, "")
	if !strings.Contains(reply, "CC-REG-009") || strings.Contains(reply, "repository set") {
		t.Errorf("want the rule's finding alone:\n%s", reply)
	}
}

// Without a venue an organisation of some venue is a note, not a finding.
func TestFinishWithoutAVenueNamesTheVenues(t *testing.T) {
	server, _, _ := placing(t, "**Repository**: https://github.com/org-a/paper\n")
	reply := answer(t, server, command.Finish, []string{"github::codecheckers/demo"}, "")
	if !strings.Contains(reply, "`FAKE Conference`") || strings.Contains(reply, "The row would name") {
		t.Errorf("want the venue named and no finding:\n%s", reply)
	}
}

// A link to a project in a venue's GitLab subgroup is where it should be.
func TestSetRepositoryReadsALinkIntoASubgroup(t *testing.T) {
	server, _, _ := placing(t, "")
	answer(t, server, command.VenueSet, []string{"conference", "FAKE", "Conference"}, "")
	reply := answer(t, server, command.RepositorySet, []string{"https://gitlab.com/group/sub/paper"}, "")
	if !strings.Contains(reply, "`gitlab::group/sub/paper`") || strings.Contains(reply, "author's") {
		t.Errorf("the link was not read as the venue's:\n%s", reply)
	}
}
