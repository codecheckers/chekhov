package command

import (
	"fmt"
	"slices"
	"strings"

	"github.com/codecheckers/chekhov/internal/registration"
)

// ListsPullComment is the report as the comment on a pull request carries it.
func ListsPullComment(reports []registration.FileReport) string {
	return ListsReport(reports) + "\nI look again on every push to this pull request.\n"
}

// ListsPullUnread replaces the comment when a push could not be looked at.
func ListsPullUnread(why string) string {
	return "… I could not check the latest push to this pull request: " + why + ". Push again, or see the " +
		"check of the repository.\n"
}

// ListsReport says what the new and changed rows of the codechecker lists
// need: the job summary of the check in the lists' own repository.
func ListsReport(reports []registration.FileReport) string {
	rows := registration.CheckedRows(reports)
	early := false
	var out strings.Builder
	every := slices.ContainsFunc(reports, func(r registration.FileReport) bool { return r.Every })
	switch passes := registration.Passes(reports); {
	case passes && every:
		fmt.Fprintf(&out, "✔ **All %d rows have everything the lists need.**\n", rows)
	case every:
		out.WriteString("✖ **The codechecker lists need this:**\n")
	case passes && rows == 0:
		out.WriteString("✔ No row of the codechecker lists is new or changed.\n")
	case passes && rows == 1:
		out.WriteString("✔ **The new or changed row has everything the list needs.**\n")
	case passes:
		fmt.Fprintf(&out, "✔ **The %d new or changed rows have everything the lists need.**\n", rows)
	default:
		out.WriteString("✖ **The codechecker lists need this before the change is merged:**\n")
	}
	for _, report := range reports {
		if len(report.Findings) > 0 {
			fmt.Fprintf(&out, "\n### %s\n\n", Code(report.File))
			writeFindings(&out, report.Findings)
		}
		for _, row := range report.Rows {
			if len(row.Findings) == 0 {
				continue
			}
			fmt.Fprintf(&out, "\n### %s, line %d", Code(report.File), row.Line)
			if row.Handle != "" {
				fmt.Fprintf(&out, ", %s", Code(row.Handle))
			}
			out.WriteString("\n\n")
			writeFindings(&out, row.Findings)
			early = early || slices.ContainsFunc(row.Findings, func(f registration.Finding) bool {
				return f.AboutECR() && f.Blocks()
			})
		}
	}
	if early {
		fmt.Fprintf(&out, "\nAn editor who has checked an early-career date can record it with a comment "+
			"on the pull request: %s\n", ECRConfirmUsage)
	}
	return out.String()
}
