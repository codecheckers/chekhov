package registration

import (
	"context"
	"strings"
	"testing"
	"time"
)

var checkedOn = time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)

func TestAnEditorsDateIsStampedWithTheMonthAndItsSource(t *testing.T) {
	ecr, problems := NewECR("expired", "<https://example.invalid/cv>", checkedOn)
	if len(problems) != 0 || ecr != (ECR{Until: "expired", Checked: "2026-12;https://example.invalid/cv"}) {
		t.Errorf("ecr = %+v, problems = %q", ecr, texts(problems))
	}
}

func TestADateThatWouldNotPassIsNotRecorded(t *testing.T) {
	for name, c := range map[string]struct{ until, source, want string }{
		"unknown":     {"NA", "https://example.invalid/cv", "what you found"},
		"no date":     {"2029-4", "https://example.invalid/cv", "`ecr_until`"},
		"no link":     {"open", "DN", "not a link"},
		"too far off": {"2040-01", "https://example.invalid/cv", "more than eight years"},
	} {
		ecr, problems := NewECR(c.until, c.source, checkedOn)
		if ecr != (ECR{}) || !strings.Contains(texts(problems), c.want) {
			t.Errorf("%s: ecr = %+v, problems = %q", name, ecr, texts(problems))
		}
	}
}

// A confirmed date stands for what the registrant wrote, and for whatever was
// wrong with that.
func TestAConfirmedDateReplacesTheRegistrants(t *testing.T) {
	row := strings.Replace(validRow, "expired,2026-11;https://orcid.org/0000-0002-1825-0097", "soon,NA", 1)
	report := Check(context.Background(), filed(t, row), world())
	if report.Complete() {
		t.Fatalf("`soon` passed: %q", texts(report.Findings))
	}
	report.Confirm(ECR{Until: "open", Checked: "2026-12;https://example.invalid/cv"})
	if !report.Complete() || report.Row.ECRUntil != "open" || report.Row.ECRChecked != "2026-12;https://example.invalid/cv" {
		t.Errorf("row = %+v, findings = %q", report.Row, texts(report.Findings))
	}
}
