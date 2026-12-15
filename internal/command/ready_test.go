package command

import (
	"strings"
	"testing"
)

// A requirement the author guide answers links it on its own line, so that a
// reader of the missing file does not have to find the footer
// (register#204).
func TestReadyReplyLinksTheGuideOnTheLineThatNeedsIt(t *testing.T) {
	reply := ReadyReply(Readiness{Target: "github::a/b", Requirements: []Requirement{
		{What: "a codecheck.yml with a manifest", Detail: "no codecheck.yml", Fix: "add one", Guide: true},
		{What: "a README", Detail: "no README", Fix: "add one"},
	}})
	var linked, plain string
	for _, line := range strings.Split(reply, "\n") {
		switch {
		case strings.Contains(line, "a codecheck.yml"):
			linked = line
		case strings.Contains(line, "a README"):
			plain = line
		}
	}
	if !strings.Contains(linked, "**To do**: add one ([author instructions]("+authorGuide+"))") {
		t.Errorf("the missing file's line does not link the guide:\n%s", reply)
	}
	if strings.Contains(plain, "author instructions") {
		t.Errorf("a line the guide does not answer links it:\n%s", reply)
	}
}
