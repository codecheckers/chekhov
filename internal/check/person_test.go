package check

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestActivityCountsWhatThePersonDid(t *testing.T) {
	march := time.Date(1970, 3, 1, 0, 0, 0, 0, time.UTC)
	const check1 = `{"Certificate ID": "1970-001", "Work reference": "https://doi.org/10.5555/a", "Check date": "1970-03-01", "Role": "codechecker"}`
	const check2 = `{"Certificate ID": "1970-002", "Work reference": "https://doi.org/10.5555/b", "Check date": "1970-02-01", "Role": "codechecker"}`
	const work = `{"Certificate ID": "1970-003", "Work reference": "https://doi.org/10.5555/c", "Check date": "1970-06-01", "Role": "author"}`

	for _, c := range []struct {
		name, page string
		want       Activity
	}{
		{"the last check is not the last row", "[" + check1 + "," + check2 + "]",
			Activity{Checks: 2, LastCheck: march}},
		{"a later work does not move the last check", "[" + check1 + "," + work + "]",
			Activity{Checks: 1, Works: 1, LastCheck: march}},
		{"only an author has no last check", "[" + work + "]", Activity{Works: 1}},
		// The register lists 2020-013 twice for one of its authors.
		{"a row listed twice is one", "[" + work + "," + work + "," + check1 + "," + check1 + "]",
			Activity{Checks: 1, Works: 1, LastCheck: march}},
		{"one work checked twice is one work", "[" + work + "," +
			strings.Replace(work, "1970-003", "1970-004", 1) + "]", Activity{Works: 1}},
		{"one work however its DOI is written", "[" + work + "," +
			strings.Replace(work, "https://doi.org/10.5555/c", "http://dx.doi.org/10.5555/C", 1) + "]", Activity{Works: 1}},
		{"works without a reference are told apart by certificate",
			`[{"Certificate ID": "1970-001", "Role": "author"}, {"Certificate ID": "1970-002", "Role": "author"}]`,
			Activity{Works: 2}},
		{"a date that is not one is no date",
			`[{"Certificate ID": "1970-001", "Check date": "soon @somewhere", "Role": "codechecker"}]`,
			Activity{Checks: 1}},
		{"nothing listed", "[]", Activity{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			server := newStub(t)
			server.JSON("/persons/a/register.json", c.page)
			got := server.services.Activities(server.At("/persons/a/"))[0]
			if got.Err != nil || got.Activity == nil {
				t.Fatalf("not read: %+v", got)
			}
			if *got.Activity != c.want {
				t.Errorf("activity %+v, want %+v", *got.Activity, c.want)
			}
		})
	}
}

// No page is somebody not on the register yet, which is an answer; a page
// that could not be read is not, and must not be shown as a zero.
func TestActivitiesTellNothingFromUnknown(t *testing.T) {
	server := newStub(t)
	server.Status("/persons/down/register.json", http.StatusInternalServerError)
	server.JSON("/persons/broken/register.json", `<!DOCTYPE html>`)
	server.JSON("/persons/last/register.json", `[{"Certificate ID": "1970-001", "Role": "codechecker"}]`)

	got := server.services.Activities(server.At("/persons/absent/"), server.At("/persons/down/"),
		server.At("/persons/broken/"), "", server.At("/persons/last/"))
	if len(got) != 5 {
		t.Fatalf("%d answers for five pages", len(got))
	}
	if got[0].Err != nil || got[0].Activity == nil || *got[0].Activity != (Activity{}) {
		t.Errorf("no page: %+v, want nothing done", got[0])
	}
	for _, i := range []int{1, 2} {
		if got[i].Err == nil || got[i].Activity != nil {
			t.Errorf("page %d: %+v, want an error and no activity", i, got[i])
		}
	}
	if got[3].Err != nil || got[3].Activity != nil {
		t.Errorf("nothing to ask: %+v, want unknown without an error", got[3])
	}
	if got[4].Activity == nil || got[4].Activity.Checks != 1 {
		t.Errorf("the answers are not in the order asked: %+v", got[4])
	}
}
