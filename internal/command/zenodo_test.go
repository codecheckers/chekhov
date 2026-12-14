package command

import (
	"strings"
	"testing"
)

// `status` says what `check zenodo` would, in one line.
func TestAuditLine(t *testing.T) {
	passing := AuditItem{What: "title", Status: "pass"}
	failing := AuditItem{What: "publisher", Status: "fail"}
	unchecked := AuditItem{What: "language", Status: "skip"}
	for name, test := range map[string]struct {
		audit Audit
		want  []string
	}{
		"in good order": {
			Audit{Policy: []AuditItem{passing}},
			[]string{"✔ ", "is published on Zenodo", "follows the curation policy"},
		},
		"items to fix": {
			Audit{Policy: []AuditItem{passing, failing}},
			[]string{"✖ ", "is published on Zenodo", "1 of 2 curation policy items need attention", "check zenodo"},
		},
		"a rule to fix": {
			Audit{Policy: []AuditItem{passing}, Rules: []RuleLine{{ID: "CC-REP-004"}}},
			[]string{"✖ ", "but 1 register rule needs attention", "check zenodo"},
		},
		"rules to fix": {
			Audit{Policy: []AuditItem{passing}, Rules: []RuleLine{{ID: "CC-REP-004"}, {ID: "CC-REP-005"}}},
			[]string{"but 2 register rules need attention"},
		},
		"items and a rule to fix": {
			Audit{Policy: []AuditItem{passing, failing}, Rules: []RuleLine{{ID: "CC-REP-004"}}},
			[]string{"but 1 of 2 curation policy items and 1 register rule need attention"},
		},
		"not all checked": {
			Audit{Policy: []AuditItem{passing, unchecked}},
			[]string{"… ", "1 of 2 items not checked"},
		},
		"a draft": {
			Audit{Draft: true, Policy: []AuditItem{passing}},
			[]string{"… ", "an unpublished draft on Zenodo"},
		},
		"unreadable": {
			Audit{Problem: "I could not read the record: 404"},
			[]string{"… ", "I could not read the record: 404"},
		},
	} {
		test.audit.Record = "10.5281/zenodo.1234567"
		line := AuditLine(test.audit)
		for _, want := range append(test.want, "`10.5281/zenodo.1234567`") {
			if !strings.Contains(line, want) {
				t.Errorf("%s: the line does not say %q: %s", name, want, line)
			}
		}
		if strings.Count(line, "\n") != 1 || !strings.HasSuffix(line, "\n") {
			t.Errorf("%s: not one line: %q", name, line)
		}
	}
}
