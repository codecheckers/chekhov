package registration

import (
	"slices"
	"strings"
	"time"
)

// An editor's word on an early-career date (`ecr confirm`): the one way, a
// hand edit aside, that `ecr_checked` is filled in. The bot never writes it
// on its own.

// ECR is the two early-career columns of a row.
type ECR struct{ Until, Checked string }

// NewECR is a date an editor has checked against a source today, or what is
// wrong with it: the rules a row of the list is held to.
func NewECR(until, source string, now time.Time) (ECR, []Finding) {
	source = strings.Trim(source, "<>`")
	ecr := ECR{Until: until, Checked: now.UTC().Format("2006-01") + ";" + source}
	var wrong Finding
	switch {
	case until == "" || until == "NA":
		wrong = failed("`ecr_until` is `NA`: say what you found, the month as `YYYY-MM`, `open` or `expired`.")
	case !ecrUntil.MatchString(until):
		wrong = failed("The `ecr_until` given, %s, is none of a month as `YYYY-MM`, `open` or `expired`.", code(until))
	case !ecrChecked.MatchString(ecr.Checked):
		wrong = failed("%s is not a link: the source starts with `http://` or `https://`.", code(source))
	default:
		if problems := ecrForm(Row{ECRUntil: until, ECRChecked: ecr.Checked}); len(problems) > 0 {
			return ECR{}, strict(problems)
		}
		return ecr, nil
	}
	return ECR{}, []Finding{wrong}
}

// Confirm puts an editor's date into the report, in place of what the
// registrant wrote and of whatever was said about that.
func (r *Report) Confirm(ecr ECR) {
	if r.Row == (Row{}) {
		return
	}
	r.Row.ECRUntil, r.Row.ECRChecked = ecr.Until, ecr.Checked
	r.Findings = slices.DeleteFunc(r.Findings, Finding.AboutECR)
	if r.WroteECRUntil != "" && r.WroteECRUntil != ecr.Until {
		r.Findings = append(r.Findings, aboutECR([]Finding{finding(Warning, "`ecr_until` is %s, which an editor "+
			"confirmed; the row says %s. An editor changes it with `ecr confirm`.",
			code(ecr.Until), code(r.WroteECRUntil))})...)
	}
}

// AboutECR reports whether a finding is about the early-career columns.
func (f Finding) AboutECR() bool { return f.ecr }

// aboutECR marks findings as being about the early-career columns.
func aboutECR(findings []Finding) []Finding {
	for i := range findings {
		findings[i].ecr = true
	}
	return findings
}
