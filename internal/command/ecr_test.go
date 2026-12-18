package command

import (
	"slices"
	"strings"
	"testing"

	"github.com/codecheckers/chekhov/internal/registration"
)

func TestEcrConfirmKeepsTheLinkAsWritten(t *testing.T) {
	parsed, ok := Parse("@chekhovbot ecr confirm 2029-04 https://example.invalid/CV_Made_Up.pdf.")
	if !ok || parsed.Name != ECRConfirm ||
		!slices.Equal(parsed.Args, []string{"2029-04", "https://example.invalid/CV_Made_Up.pdf"}) {
		t.Errorf("parsed = %+v", parsed)
	}
}

// Somebody who plans no PhD is not an early career researcher, and would
// otherwise write `open`.
func TestTheTemplateSaysWhatToWriteWithoutAPhDPlanned(t *testing.T) {
	if !strings.Contains(columnHelp, `"expired" if you do not plan a PhD`) {
		t.Errorf("the help:\n%s", columnHelp)
	}
}

// A check of every row does not call them new, nor ask anything of a merge.
func TestACheckOfEveryRowDoesNotCallThemNew(t *testing.T) {
	good := ListsReport([]registration.FileReport{{Every: true, Rows: []registration.RowReport{{}, {}}}})
	bad := ListsReport([]registration.FileReport{{Every: true, Findings: []registration.Finding{
		{Outcome: registration.Failed, Text: "made up"}}}})
	for _, report := range []string{good, bad} {
		if strings.Contains(report, "new or changed") || strings.Contains(report, "merged") {
			t.Errorf("report:\n%s", report)
		}
	}
	if !strings.Contains(good, "All 2 rows") {
		t.Errorf("report:\n%s", good)
	}
}
