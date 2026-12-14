package bot

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/codecheckers/chekhov/internal/command"
	"github.com/codecheckers/chekhov/internal/people"
)

// shareSecret stands for a share link's token in a command.
const shareSecret = "s3cr3t-t0ken"

// auditing is readying with testdata/valid-2.0's record on Zenodo: published,
// at the report DOI, and in the curation policy's good order but for the
// publisher.
func auditing(t *testing.T) *Server {
	t.Helper()
	server, stub := readyingWith(t, demoIssueBody, "https://doi.org/10.5555/preprint.1")
	server.Services.Zenodo = stub.URL + "/zenodo"
	record := `{"id": "1234567", "pids": {"doi": {"identifier": "10.5281/zenodo.1234567"}},
	  "parent": {"communities": {"ids": ["505e49f2-de4f-4905-9666-36c7303e497d"]}},
	  "versions": {"index": 1, "is_latest": true},
	  "files": {"entries": {"codecheck.pdf": {"key": "codecheck.pdf"}}},
	  "metadata": {"title": "CODECHECK Certificate 1970-001", "publisher": "Zenodo"}}`
	stub.Handle("/zenodo/records/1234567", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("token") && r.URL.Query().Get("token") != shareSecret {
			http.Error(w, "invalid token", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(record))
	})
	return server
}

// Without an argument, the record is the report of the check's codecheck.yml,
// and the reply says which codecheck.yml that was.
func TestCheckZenodoAuditsTheReport(t *testing.T) {
	reply := answer(t, auditing(t), command.CheckZenodo, nil, "")
	for _, want := range []string{
		"✖ **The Zenodo record does not follow the curation policy yet**",
		"Audited `10.5281/zenodo.1234567`",
		"the `codecheck.yml` of `github::codecheckers/demo`, named by the issue's Repository line",
		"- ✖ publisher: Zenodo, where the policy asks for `CODECHECK Community on Zenodo`",
		"- ✔ title: CODECHECK Certificate 1970-001",
		"- ✔ the codecheck.yml's report: names this record",
		"**The other register rules on the record**",
	} {
		if !strings.Contains(reply, want) {
			t.Errorf("the reply does not say %q:\n%s", want, reply)
		}
	}
	if strings.Contains(reply, "share link") {
		t.Errorf("the reply speaks of a share link nobody gave:\n%s", reply)
	}
}

// A share link is used and never repeated, and the reply says that anyone who
// can read the issue can use it.
func TestCheckZenodoNeverRepeatsTheToken(t *testing.T) {
	server := auditing(t)
	for _, argument := range []string{
		"https://zenodo.org/records/1234567?token=" + shareSecret,
		"https://zenodo.org/records/7654321?token=" + shareSecret,
		"https://zenodo.org/communities/codecheck?token=" + shareSecret,
	} {
		reply := answer(t, server, command.CheckZenodo, []string{argument}, "")
		if strings.Contains(reply, shareSecret) {
			t.Errorf("%s: the reply repeats the token:\n%s", argument, reply)
		}
	}
	reply := answer(t, server, command.CheckZenodo, []string{"https://zenodo.org/records/1234567?token=" + shareSecret}, "")
	if !strings.Contains(reply, "read with its share link") || !strings.Contains(reply, "anyone who can read this issue can use it") {
		t.Errorf("the reply does not say it used the link, or does not ask for it to be deleted:\n%s", reply)
	}
}

// deleting is a reply path that deletes comments, or fails to with err.
type deleting struct {
	Poster
	deleted []int64
	err     error
}

func (d *deleting) DeleteComment(_ context.Context, _ string, comment int64) error {
	if d.err != nil {
		return d.err
	}
	d.deleted = append(d.deleted, comment)
	return nil
}

// The comment with a share link is deleted, not edited, wherever in it the
// link is and whatever else is wrong with the command; where it cannot be
// deleted, the reply says so, and never why in GitHub's words.
func TestCheckZenodoDeletesTheShareLink(t *testing.T) {
	link := "https://zenodo.org/records/1234567?token=" + shareSecret
	ask := func(server *Server, comment int64, body string, args ...string) string {
		return server.answer(context.Background(), mention{
			Repository: server.Settings.TargetRepository(), Issue: 1, Author: "nuest", Comment: comment, Body: body,
		}, command.Command{Name: command.CheckZenodo, Args: args}).body
	}
	server := auditing(t)
	replies := &deleting{Poster: server.Replies}
	server.Replies = replies

	for name, c := range map[string]struct {
		body string
		args []string
	}{
		"the argument":       {"", []string{link}},
		"a refused argument": {"", []string{"https://zenodo.org/records/1234567/files/codecheck.pdf?token=" + shareSecret}},
		"the line below":     {"@chekhovbot check zenodo 10.5281/zenodo.1234567\n" + link, []string{"10.5281/zenodo.1234567"}},
	} {
		replies.deleted = nil
		reply := ask(server, 42, c.body, c.args...)
		if !slices.Equal(replies.deleted, []int64{42}) {
			t.Errorf("%s: deleted %v, want the comment that asked, 42", name, replies.deleted)
		}
		if !strings.Contains(reply, "I deleted the comment that asked") || !strings.Contains(reply, "GitHub had already sent it") ||
			strings.Contains(reply, shareSecret) {
			t.Errorf("%s: the reply does not say it deleted the comment, or repeats the token:\n%s", name, reply)
		}
	}

	replies.deleted, replies.err = nil, errors.New("deleting comment 42 on codecheckers/register: GitHub answered 403")
	reply := ask(server, 42, "", link)
	if !strings.Contains(reply, "✖ I could not delete the comment that asked. The share link in it") || strings.Contains(reply, "403") {
		t.Errorf("the reply does not say the comment could not be deleted, or quotes GitHub:\n%s", reply)
	}
	replies.err = nil
	if reply := ask(server, 0, "", link); len(replies.deleted) > 0 || !strings.Contains(reply, "the issue's description") {
		t.Errorf("deleted %v for a link in the description:\n%s", replies.deleted, reply)
	}
	if reply := ask(server, 42, "", "10.5281/zenodo.1234567"); len(replies.deleted) > 0 || strings.Contains(reply, "share link") {
		t.Errorf("deleted %v without a share link:\n%s", replies.deleted, reply)
	}
}

// `status` audits the record the codecheck.yml names and says the outcome in
// one line, so that a published certificate is not missed (register#228).
func TestStatusSummarisesTheCertificateRecord(t *testing.T) {
	reply := answer(t, auditing(t), command.Status, []string{"github::codecheckers/demo"}, "")
	want := "✖ **Certificate record**: `10.5281/zenodo.1234567` is published on Zenodo"
	if !strings.Contains(reply, want) {
		t.Errorf("the reply does not say %q:\n%s", want, reply)
	}
	if strings.Contains(reply, "- ✖ publisher") {
		t.Errorf("status repeats the whole audit:\n%s", reply)
	}
}

// passingRecord is testdata/valid-2.0's record with nothing left to fix.
const passingRecord = `{"id": "1234567", "pids": {"doi": {"identifier": "10.5281/zenodo.1234567"}},
  "parent": {"communities": {"ids": ["505e49f2-de4f-4905-9666-36c7303e497d"]}},
  "versions": {"index": 1, "is_latest": true},
  "files": {"entries": {"codecheck.pdf": {"key": "codecheck.pdf"}, "codecheck.Rmd": {"key": "codecheck.Rmd"}}},
  "metadata": {"title": "CODECHECK Certificate 1970-001", "description": "<p>Reproduced.</p>",
    "publisher": "CODECHECK Community on Zenodo", "resource_type": {"id": "publication-report"},
    "languages": [{"id": "eng"}], "rights": [{"id": "cc-by-4.0"}],
    "creators": [{"person_or_org": {"name": "Eglen, S.",
      "identifiers": [{"identifier": "0000-0001-8607-8025", "scheme": "orcid"}]}}],
    "related_identifiers": [
      {"identifier": "10.5555/preprint.1", "scheme": "doi", "relation_type": {"id": "reviews"}},
      {"identifier": "https://github.com/codecheckers/demo", "scheme": "url", "relation_type": {"id": "isderivedfrom"}}],
    "identifiers": [
      {"identifier": "http://cdchck.science/register/certs/1970-001", "scheme": "url"},
      {"identifier": "cdchck.science/register/certs/1970-001", "scheme": "other"}]}}`

// finished is a check with nothing left to do but register it: the record
// given, the manifest's files, the identifier reserved, and register.csv
// holding the rows given.
func finished(t *testing.T, record, rows string) (*Server, *workflow) {
	t.Helper()
	server, stub := readyingWith(t, demoIssueBody, "https://doi.org/10.5555/preprint.1")
	server.Services.Zenodo = stub.URL + "/zenodo"
	stub.JSON("/zenodo/records/1234567", record)
	stub.Text("/raw/codecheckers/demo/HEAD/figure1.png", "figure")
	stub.Text("/raw/codecheckers/demo/HEAD/results/table1.csv", "a,b")
	stub.Text("/raw/"+server.Settings.TargetRepository()+"/HEAD/register.csv",
		"Certificate,Repository,Type,Venue,Issue\n"+rows)
	_, err := server.Checks.Update(context.Background(), server.Settings.TargetRepository(), 1,
		func(record people.Record) (people.Record, error) {
			record.Repository, record.Certificate = "github::codecheckers/demo", "1970-001"
			return record, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	return server, server.Replies.(*workflow)
}

// When nothing is left to do, `status` names the two commands that register
// the check, and it does not when anything is, or cannot be told.
func TestStatusRecommendsRegisteringAFinishedCheck(t *testing.T) {
	const next = "**Ready for the register**"
	status := func(server *Server, args ...string) string {
		return answer(t, server, command.Status, args, "")
	}
	server, _ := finished(t, passingRecord, "")
	reply := status(server)
	for _, want := range []string{"✔ **Certificate record**", next,
		"`@chekhovbot check register`", "`@chekhovbot register`"} {
		if !strings.Contains(reply, want) {
			t.Errorf("the reply does not say %q:\n%s", want, reply)
		}
	}
	if reply := status(server, "github::codecheckers/demo"); strings.Contains(reply, next) {
		t.Errorf("a named repository was taken for the check's:\n%s", reply)
	}

	// `register` takes the identifier from the record alone, so one that is
	// only in the title is not ready for it.
	titled, path := finished(t, passingRecord, "")
	path.issues[0].Title = "Carberry | 1970-001"
	path.issues[0].Labels = []string{titled.Settings.IDAssignedLabel()}
	reserve(t, titled, "")
	if reply := status(titled); strings.Contains(reply, next) {
		t.Errorf("an identifier in the title alone was taken for the record's:\n%s", reply)
	}

	for name, spoil := range map[string]struct {
		record, rows string
		closed       bool
	}{
		"a record to fix": {record: strings.Replace(passingRecord, "CODECHECK Community on Zenodo", "Zenodo", 1)},
		"a row already":   {record: passingRecord, rows: "1970-001,github::codecheckers/demo,journal,FAKE Journal,1\n"},
		"a closed issue":  {record: passingRecord, closed: true},
	} {
		server, path := finished(t, spoil.record, spoil.rows)
		path.issues[0].Closed = spoil.closed
		if reply := status(server); strings.Contains(reply, next) {
			t.Errorf("%s: the reply recommends registering:\n%s", name, reply)
		}
	}
}
