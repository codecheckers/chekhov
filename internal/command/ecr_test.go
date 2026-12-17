package command

import (
	"slices"
	"strings"
	"testing"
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
