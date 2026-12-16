package bot

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/codecheckers/chekhov/internal/command"
)

// `finish` judges the row `register` would propose, so that what stops the
// registration is known before anybody asks for it (#76).

// proposable is a check whose row is complete and passes every register rule.
func proposable(t *testing.T) (*Server, *workflow) {
	t.Helper()
	server, path, _ := placing(t, demoIssueBody, "journal", "FAKE Journal")
	reserve(t, server, "1970-001")
	server.Services.GitHub = path.stub.URL + "/github"
	serveIssue(path, server, "Baetzel et al | 1970-001", "journal", "FAKE Journal")
	return server, path
}

// serveIssue is the checks issue as the register rules read it.
func serveIssue(path *workflow, server *Server, title string, labels ...string) {
	var named []string
	for _, label := range labels {
		named = append(named, fmt.Sprintf(`{"name": %q}`, label))
	}
	path.stub.JSON("/github/repos/"+server.Settings.TargetRepository()+"/issues/1",
		fmt.Sprintf(`{"number": 1, "title": %q, "state": "open", "labels": [%s]}`, title, strings.Join(named, ",")))
}

func finishes(t *testing.T, server *Server, says []string, not ...string) {
	t.Helper()
	reply := answer(t, server, command.Finish, []string{"github::codecheckers/demo"}, "")
	for _, want := range says {
		if !strings.Contains(reply, want) {
			t.Errorf("the reply does not say %q:\n%s", want, reply)
		}
	}
	for _, unwanted := range not {
		if strings.Contains(reply, unwanted) {
			t.Errorf("the reply says %q:\n%s", unwanted, reply)
		}
	}
}

func TestFinishPassesARowThatWouldPass(t *testing.T) {
	server, _ := proposable(t)
	finishes(t, server, []string{"(`CC-REG`) pass", "Nothing is left pending"}, "needs attention first", "could not")
}

func TestFinishJudgesTheRowBeforeItExists(t *testing.T) {
	server, path := proposable(t)
	serveIssue(path, server, "Baetzel et al", "community")
	finishes(t, server, []string{"needs attention first", "CC-REG-007", "CC-REG-008"}, "(`CC-REG`) pass", "Nothing is left pending")
}

// The certificate is in the register for another check: this one's is taken.
func TestFinishFindsTheCertificateTaken(t *testing.T) {
	server, path := proposable(t)
	path.stub.Text("/raw/"+server.Settings.TargetRepository()+"/HEAD/register.csv",
		"Certificate,Repository,Type,Venue,Issue\n1970-001,github::codecheckers/other,journal,FAKE Journal,7\n")
	finishes(t, server, []string{"needs attention first", "1970-001 is already in register.csv"})
}

func TestFinishLeavesTheChecksOwnRowAlone(t *testing.T) {
	server, path := proposable(t)
	path.stub.Text("/raw/"+server.Settings.TargetRepository()+"/HEAD/register.csv",
		"Certificate,Repository,Type,Venue,Issue\n1970-001,github::codecheckers/demo,journal,FAKE Journal,1\n")
	finishes(t, server, []string{"(`CC-REG`) pass"}, "already in register.csv")
}

// The rule says what is wrong with the author's repository, and the reply
// what to do about it.
func TestFinishSaysHowToReplaceTheAuthorsRepository(t *testing.T) {
	server, _ := proposable(t)
	answer(t, server, command.RepositorySet, []string{authorsRepository}, "")
	finishes(t, server, []string{"CC-REG-009", "is not in github::codecheckers", "repository set github::codecheckers/"},
		"the row would name")
}

// A column `register` could not fill is named, with how to fill it.
func TestFinishNamesWhatTheRowLacks(t *testing.T) {
	server, _, _ := placing(t, demoIssueBody)
	finishes(t, server, []string{"needs attention first", "Certificate: ", "certificate set", "Venue: ", "venue set"},
		"(`CC-REG`) pass", "Repository: ")
}

func TestFinishSaysTheCertificatesDiffer(t *testing.T) {
	server, _ := proposable(t)
	reserve(t, server, "1970-002")
	finishes(t, server, []string{"1970-001", "this check reserved `1970-002`"}, "(`CC-REG`) pass", "Nothing is left pending")
}

// A rule that could not be asked has not passed.
func TestFinishNamesTheRulesItCouldNotAsk(t *testing.T) {
	server, path := proposable(t)
	path.stub.Status("/github/repos/"+server.Settings.TargetRepository()+"/issues/1", http.StatusBadGateway)
	finishes(t, server, []string{"could not be checked", "CC-REG-006"}, "(`CC-REG`) pass", "needs attention first")
}

// A registered certificate has its row, whatever the issue still says and
// whether or not the configuration can be read.
func TestFinishSpeaksOfNoOtherRowOnceRegistered(t *testing.T) {
	server, path := proposable(t)
	path.issues[0].Body = "**Repository**: https://github.com/a-made-up-author/paper\n"
	path.stub.Text("/raw/"+server.Settings.TargetRepository()+"/HEAD/register.csv",
		"Certificate,Repository,Type,Venue,Issue\n1970-001,github::codecheckers/demo,journal,FAKE Journal,1\n")
	path.stub.Status("/raw/codecheckers/demo/HEAD/codecheck.yml", http.StatusBadGateway)
	finishes(t, server, nil, "a-made-up-author", "needs attention first")
}

// Without the register nobody knows whether there is a row already.
func TestFinishWithoutTheRegister(t *testing.T) {
	server, path := proposable(t)
	path.stub.Status("/raw/"+server.Settings.TargetRepository()+"/HEAD/register.csv", http.StatusBadGateway)
	finishes(t, server, []string{"could not be checked"}, "(`CC-REG`) pass", "needs attention first")
}
