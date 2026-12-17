package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const listsHeader = "name,handle,ORCID,contact,fields,languages,ecr_until,ecr_checked,fediverse,registration\n"

// listsDir is a checkout of the lists with the rows given in codecheckers.csv
// and the other two empty.
func listsDir(t *testing.T, rows string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{
		"codecheckers.csv":               listsHeader + rows,
		"institutional-codecheckers.csv": "name,handle,ORCID,institution,fediverse\n",
		"agile-codecheckers.csv":         "name,handle,ORCID,fediverse\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const listedRow = `Josiah Carberry,@a-made-up-registrant,0000-0002-1825-0097,see ORCID page,psychoceramics,"R, Python",expired,2026-11;https://orcid.org/0000-0002-1825-0097,,12` + "\n"

func TestListsCheckPassesAGoodRow(t *testing.T) {
	services, server := stubServices(t)
	server.JSON("/github/users/"+madeUp, `{"login": "`+madeUp+`"}`)
	var out bytes.Buffer
	if err := checkListsIn(context.Background(), services, listsDir(t, listedRow), listsDir(t, ""), &out); err != nil {
		t.Errorf("%v:\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "everything the list needs") {
		t.Errorf("the answer:\n%s", out.String())
	}
}

func TestListsCheckFailsAndNamesTheRow(t *testing.T) {
	services, server := stubServices(t)
	server.JSON("/github/users/"+madeUp, `{"login": "`+madeUp+`"}`)
	bad := strings.Replace(listedRow, "2026-11;https://orcid.org/0000-0002-1825-0097", "NA", 1)
	var out bytes.Buffer
	if err := checkListsIn(context.Background(), services, listsDir(t, bad), listsDir(t, ""), &out); err == nil {
		t.Errorf("a row without its ECR source passed:\n%s", out.String())
	}
	for _, want := range []string{"`codecheckers.csv`, line 2", "`@" + madeUp + "`", "✖", "`ecr_checked` is `NA`"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the answer does not say %q:\n%s", want, out.String())
		}
	}
}

func TestListsCheckSaysWhenNoRowChanged(t *testing.T) {
	services, _ := stubServices(t)
	var out bytes.Buffer
	if err := checkListsIn(context.Background(), services, listsDir(t, listedRow), listsDir(t, listedRow), &out); err != nil {
		t.Errorf("%v:\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "No row") {
		t.Errorf("the answer:\n%s", out.String())
	}
}

func TestListsCheckTakesCheckAndADirectory(t *testing.T) {
	for _, args := range [][]string{{"lists"}, {"lists", "open"}, {"lists", "check"},
		{"lists", "check", "a", "b"}, {"lists", "check", "--base"}, {"lists", "check", t.TempDir()}} {
		if err := run(args, &bytes.Buffer{}); err == nil {
			t.Errorf("%q was accepted", args)
		}
	}
}

// A pull request chooses what the files are: a link to somewhere else on the
// runner is not read, since what is wrong with a header is quoted.
func TestListsCheckReadsNoLinks(t *testing.T) {
	dir := listsDir(t, "")
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte("made-up-secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	list := filepath.Join(dir, "codecheckers.csv")
	if err := os.Remove(list); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, list); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := run([]string{"lists", "check", dir}, &out)
	if err == nil || strings.Contains(out.String()+err.Error(), "made-up-secret") {
		t.Errorf("err = %v, out = %s", err, out.String())
	}
}

func TestListsCheckRefusesABaseThatIsNotThere(t *testing.T) {
	var out bytes.Buffer
	err := run([]string{"lists", "check", "--base", filepath.Join(t.TempDir(), "gone"), listsDir(t, "")}, &out)
	if err == nil || !strings.Contains(err.Error(), "gone") {
		t.Errorf("err = %v, out = %s", err, out.String())
	}
}
