package bot

import (
	"strconv"
	"strings"

	"github.com/codecheckers/chekhov/internal/check"
	"github.com/codecheckers/chekhov/internal/command"
	"github.com/codecheckers/chekhov/internal/rules"
)

// The register row of `finish`. A finished check usually has none yet, so the
// register rules judge the one `register` would propose: what would stop the
// registration is said before anybody asks for it (#76).

// placementRule is the rule about where the row's repository is.
const placementRule = "CC-REG-009"

// proposedRow is the row `register` would propose for a check.
type proposedRow struct {
	row command.Row
	// registered says the check has its row already, which is the one to judge.
	registered bool
	// err is why nobody could tell whether it has.
	err error
}

// proposing builds it from the record and the issue, as `register` does.
func (s *Server) proposing(event mention, about whatTheBotKnows, services *check.Services) proposedRow {
	proposed := proposedRow{row: s.rowFor(about, rowGiven{}, event.Issue, services)}
	certificate := proposed.row.Certificate.Value
	if certificate == "" {
		_, proposed.registered, proposed.err = services.RowOfIssue(event.Issue)
		return proposed
	}
	// The certificate's row is this check's when it names this issue, or none:
	// with another issue's the certificate is taken, for CC-REG-001 to say.
	row, found, err := services.RowOfCertificate(certificate)
	proposed.registered = found && (row.Issue == "" || row.Issue == strconv.Itoa(event.Issue))
	proposed.err = err
	return proposed
}

// judged is the row for the rules to judge in place of the register's, nil
// when there is one there or a column is missing: half a row would have its
// missing half reported as though it were wrong.
func (p proposedRow) judged() *check.RegisterRow {
	if p.registered || p.err != nil || !p.row.Complete() {
		return nil
	}
	row := registerRowOf(p.row)
	return &row
}

// findings is what `finish` says of the register entry, and whether there is
// something to put right in it.
func (p proposedRow) findings(target string, report check.Report,
	configuration check.Config, ran, pending bool, services *check.Services) (body string, attention bool) {
	findings, note := registerFailures(report), ""
	if !p.registered && p.err == nil {
		findings = append(findings, p.row.Lacking()...)
		outside, remark := p.placement(target, report, services)
		findings, note = append(findings, outside...), remark
		reserved := p.row.Certificate.Value
		if configured := strings.TrimSpace(configuration.Certificate); ran && reserved != "" && configured != reserved {
			// The rules judge no row for another certificate than the file's.
			note += command.CertificateMismatch(configured, reserved)
			if len(findings) == 0 {
				return note, true
			}
		}
	}
	switch unchecked := registerSkips(report); {
	case len(findings) > 0:
		return command.RegisterFindings(findings) + note, true
	case !ran || pending:
		// Nothing found is not a pass when the rules did not run, and while
		// metadata is pending a passing line would sit above "not finished".
		return note, false
	case len(unchecked) > 0:
		return command.RegisterUnchecked(unchecked) + note, false
	}
	return command.RegisterFindings(nil) + note, false
}

// placement is what there is to say of the proposed row's repository: advice
// where the rule has found it outside, and where the rule had no complete row
// to judge, the finding itself.
//
// The row's repository and not the target: the configuration may have been
// read from the copy the command named, while the issue still names the
// author's, which is what `register` would write.
func (p proposedRow) placement(target string, report check.Report, services *check.Services) (finding []string, note string) {
	for _, result := range report.Results {
		if result.Rule.ID != placementRule || result.Outcome == check.OutcomeSkipped {
			continue
		}
		if result.Outcome == check.OutcomeOK {
			return nil, ""
		}
		return nil, command.CopyNeeded()
	}
	repository := p.row.Repository.Value
	if repository == "" {
		repository = target
	}
	spec, err := check.ResolveTarget(repository, services)
	if err != nil {
		return nil, ""
	}
	note, outside := placed(spec, p.row.Venue.Value, services)
	if !outside {
		return nil, note
	}
	// As ruleNote: a severity comes from the rule file, never from the code.
	severity := check.OutcomeError
	if rule, err := rules.Get(placementRule, rules.Newest()); err == nil {
		severity = check.Outcome(rule.Severity)
	}
	return []string{command.RepositoryOutside(check.Symbol(severity), placementRule, spec.String())}, ""
}

// registerSkips are the register rules that could not be asked.
func registerSkips(report check.Report) []string {
	var skipped []string
	for _, result := range report.Results {
		if result.Rule.Area == registerArea && result.Outcome == check.OutcomeSkipped {
			skipped = append(skipped, result.Line())
		}
	}
	return skipped
}
