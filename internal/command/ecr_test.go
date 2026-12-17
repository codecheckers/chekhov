package command

import (
	"slices"
	"testing"
)

func TestEcrConfirmKeepsTheLinkAsWritten(t *testing.T) {
	parsed, ok := Parse("@chekhovbot ecr confirm 2029-04 https://example.invalid/CV_Made_Up.pdf.")
	if !ok || parsed.Name != ECRConfirm ||
		!slices.Equal(parsed.Args, []string{"2029-04", "https://example.invalid/CV_Made_Up.pdf"}) {
		t.Errorf("parsed = %+v", parsed)
	}
}
