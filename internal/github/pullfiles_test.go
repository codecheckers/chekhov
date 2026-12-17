package github

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// The files of a pull request are read at its head and where its branch left
// the base, so that what the default branch gained since is no change of its.
func TestAPullRequestsFilesAreReadAtItsHeadAndItsMergeBase(t *testing.T) {
	files := map[string]string{
		"old-base/codecheckers.csv":   "name\n",
		"head/codecheckers.csv":       "name\nMade Up\n",
		"head/agile-codecheckers.csv": "name\n",
	}
	const repository = "codecheckers/testing-dev-register"
	client := stub(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("%s %s: reading only", r.Method, r.URL.Path)
		}
		switch path := strings.TrimPrefix(r.URL.Path, "/repos/"+repository); {
		case path == "/pulls/5":
			fmt.Fprint(w, `{"state": "open", "user": {"login": "chekhovbot"}, "head": {"sha": "head", "ref": "codechecker-made-up", "repo": {"full_name": "codecheckers/testing-dev-register"}}, "base": {"sha": "newer-base"}}`)
		case path == "/compare/newer-base...head":
			if r.URL.Query().Get("page") != "2" {
				t.Errorf("%s: the first page carries every changed file", r.URL.RawQuery)
			}
			fmt.Fprint(w, `{"merge_base_commit": {"sha": "old-base"}}`)
		case strings.HasPrefix(path, "/contents/"):
			text, ok := files[r.URL.Query().Get("ref")+"/"+strings.TrimPrefix(path, "/contents/")]
			if !ok {
				http.NotFound(w, r)
				return
			}
			fmt.Fprintf(w, `{"encoding": "base64", "content": %q}`, base64.StdEncoding.EncodeToString([]byte(text)))
		default:
			http.NotFound(w, r)
		}
	})

	change, err := client.PullRequestFiles(context.Background(), repository, 5,
		[]string{"codecheckers.csv", "agile-codecheckers.csv"})
	if err != nil {
		t.Fatal(err)
	}
	if !change.Open || change.Author != "chekhovbot" || change.Branch != "codechecker-made-up" {
		t.Errorf("change = %+v", change)
	}
	if change.Head["codecheckers.csv"] != "name\nMade Up\n" || change.Base["codecheckers.csv"] != "name\n" {
		t.Errorf("head = %q, base = %q", change.Head, change.Base)
	}
	if _, was := change.Base["agile-codecheckers.csv"]; was {
		t.Error("a file the base has not is in it")
	}
	if _, err := client.PullRequestFiles(context.Background(), "codecheckers/elsewhere", 5, nil); err == nil {
		t.Error("another repository was read")
	}
}
