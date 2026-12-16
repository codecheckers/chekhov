package command

import (
	"fmt"
	"strings"
	"time"
)

// The register row a check would get, as `check register` shows it (#21).

// RegisterHeading is the first line of the staged reply to `check register`.
const RegisterHeading = "The register row for this check"

// A RowField is one column of the row: its value and where that came from, or
// why there is none and how to give one.
type RowField struct {
	Value string
	// From says where the value came from, as the end of "from ...": "the
	// record", "the label `check-nl`".
	From string
	// Missing says why there is no value, and what would give it one.
	Missing string
}

// A Row is the register row as far as it could be built.
type Row struct {
	Certificate, Repository, Type, Venue, Issue RowField
}

// Complete reports whether every column has a value.
func (r Row) Complete() bool {
	for _, field := range r.fields() {
		if field.Value == "" {
			return false
		}
	}
	return true
}

func (r Row) fields() []RowField {
	return []RowField{r.Certificate, r.Repository, r.Type, r.Venue, r.Issue}
}

// RowTable shows the row, each column with where it came from, so a value
// read off a label is seen to be one before it is in a pull request.
func RowTable(row Row) string {
	return fieldTable(0, row.fields())
}

// fieldTable shows some of the columns, from the one at index first on: the
// row as a whole, or the part of it a command is about.
func fieldTable(first int, fields []RowField) string {
	var table strings.Builder
	table.WriteString("| Column | Value | From |\n|---|---|---|\n")
	for i, field := range fields {
		value, from := "—", field.Missing
		if field.Value != "" {
			value, from = Code(field.Value), field.From
		}
		// A repository with a sub-directory is written with a pipe, which
		// would end the cell, code span or not.
		fmt.Fprintf(&table, "| %s | %s | %s |\n", rowColumns[first+i], escapePipes(value), escapePipes(from))
	}
	return table.String()
}

// Lacking are the columns without a value, each with why and how to give one,
// as RegisterFindings lists them: `register` opens no pull request without.
func (r Row) Lacking() []string {
	var lacking []string
	for i, field := range r.fields() {
		if field.Value == "" {
			lacking = append(lacking, fmt.Sprintf("✖ %s: %s", rowColumns[i], field.Missing))
		}
	}
	return lacking
}

// rowColumns are the columns of register.csv a row fills, in Row's order.
var rowColumns = []string{"Certificate", "Repository", "Type", "Venue", "Issue"}

// Where the columns a read command shows begin, in rowColumns and Row.fields.
const (
	columnRepository = 1
	columnType       = 2
)

// VenueReply is the reply to `venue`: the Type and Venue the row would get,
// each with where it came from, and a warning for what would keep the row from
// being right - a column nothing sets, a venue `venues.csv` does not list
// (`CC-REG-005`), or a `venues.csv` that could not be read to say.
func VenueReply(row Row, unlisted bool, readErr error) string {
	var out strings.Builder
	out.WriteString("The type and venue of this check's register row:\n\n")
	out.WriteString(fieldTable(columnType, []RowField{row.Type, row.Venue}))
	warned := false
	warn := func(format string, args ...any) {
		warned = true
		fmt.Fprintf(&out, "\n⚠ "+format+"\n", args...)
	}
	for i, field := range []RowField{row.Type, row.Venue} {
		if field.Value == "" {
			warn("The row has no %s: %s.", strings.ToLower(rowColumns[columnType+i]), field.Missing)
		}
	}
	switch {
	case row.Venue.Value == "":
	case readErr != nil:
		warn("I could not read `venues.csv`, so I cannot say whether %s is spelled as it lists it: %s",
			Code(row.Venue.Value), readErr)
	case unlisted:
		warn("%s is not in `venues.csv`, which `CC-REG-005` will warn about until it is added there.",
			Code(row.Venue.Value))
	}
	if !warned {
		out.WriteString("\n✔ The type and venue are set, and `venues.csv` lists the venue.\n")
	}
	return out.String()
}

// RepositoryReply is the reply to `repository`: which repository the row
// names and where that came from, or why there is none.
func RepositoryReply(row Row) string {
	var out strings.Builder
	out.WriteString("The repository of this check's register row:\n\n")
	out.WriteString(fieldTable(columnRepository, []RowField{row.Repository}))
	if row.Repository.Value == "" {
		fmt.Fprintf(&out, "\n⚠ The row has no repository: %s.\n", row.Repository.Missing)
	} else {
		out.WriteString("\n✔ The row names a repository.\n")
	}
	return out.String()
}

// RowIncomplete is the reply when a column could not be filled: the row as
// far as it goes, and nothing run, because rules judging half a row would
// report the missing half as though it were the finding.
func RowIncomplete(row Row) string {
	return fmt.Sprintf("%s\n%s\n\nI have run no rules: a row with a column missing is not one to judge.\n",
		RegisterHeading, RowTable(row))
}

// CertificateMismatch is the stage that refuses to judge a row whose
// certificate is not the one the configuration carries: the register would
// name one identifier and point at a `codecheck.yml` that says another.
func CertificateMismatch(configured, reserved string) string {
	return fmt.Sprintf("\n✖ The `codecheck.yml` says certificate %s, and this check reserved %s, "+
		"so I have not run the register rules: put the reserved identifier in the configuration, "+
		"or `%s certificate set` the one it carries.\n",
		certificateOrNone(configured), Code(reserved), Bot)
}

// RowSet is the reply to `repository set` and `venue set`: what the record now
// says of the row, and that the rest is still read from the issue.
func RowSet(holders Holders, by string) string {
	return fmt.Sprintf("✔ Recorded for the register row, as %s asked.\n%s\n"+
		"A column not set here is read from the issue when the row is built: "+
		"`%s check register` shows it.\n", mention(by), RowLine(holders), Bot)
}

// NoPullRequest is the last stage of `register` when an earlier one stopped
// it.
func NoPullRequest() string {
	return "\n✖ I have opened no pull request: the row needs what is above put right first. " +
		"A warning does not stop it; an error, or a configuration I could not read or that carries " +
		"another certificate, does.\n"
}

// PullRequestTitle is the pull request's title and the commit's subject.
func PullRequestTitle(certificate string) string {
	return "add " + certificate
}

// CommitMessage is the commit's, which closes the checks issue when the pull
// request is merged.
func CommitMessage(certificate string, issue int) string {
	return fmt.Sprintf("%s, closes #%d", PullRequestTitle(certificate), issue)
}

// PullRequestBody is what the pull request says: the row, the checks issue it
// closes, and who asked - in a code span, so that nobody is notified.
func PullRequestBody(row Row, issue int, by string) string {
	return fmt.Sprintf("Adds the register row for #%d, as %s asked with `%s register`.\n\n%s\n"+
		"An editor reviews and merges it; I merge nothing. Merging closes #%d.\n",
		issue, mention(by), Bot, RowTable(row), issue)
}

// PullRequestOpened is the reply once the pull request is there, and the
// record of who asked for it. updated says it was there already, unchanged
// that it already proposed exactly this and nothing was written.
//
// The pull request is named by its number alone: it is in the repository the
// checks issue is in, so GitHub links `#N` and shows its title on hover, and
// the URL beside it only said the same thing twice.
func PullRequestOpened(number int, updated, unchanged bool, by string, when time.Time) string {
	did := "Opened the pull request adding this row"
	switch {
	case unchanged:
		did = "The pull request already proposes this row, so I have changed nothing"
	case updated:
		did = "Brought up to date the pull request adding this row"
	}
	return fmt.Sprintf("\n✔ %s: #%d.\n", did, number) + entry("asked", by, when)
}

// PullRequestFailed is the reply when GitHub would not take a write, and why
// - which says whether asking again can help. What GitHub said is in the log,
// which is no place for a thread.
func PullRequestFailed(why Failure) string { return "\n" + pullRequestNotDone(why) + "\n" }

func pullRequestNotDone(why Failure) string { return NotDone("open the pull request", why.Why()) }

// AlreadyRegistered is the refusal for a certificate the register file has a
// row for already, found on the default branch at the moment of writing.
func AlreadyRegistered(certificate string) string {
	return fmt.Sprintf("\n✖ `register.csv` already has a row for %s, so I have opened no pull request. "+
		"`%s check certificate %s` runs the rules on it.\n", Code(certificate), Bot, certificate)
}

// BranchNotOurs is the refusal when the branch the bot would write has
// somebody else's commits on it: an editor's fix that a reset would throw
// away. The branch is the one the writer named, so the two cannot disagree.
func BranchNotOurs(branch string) string { return "\n✖ " + branchNotOurs(branch) + "\n" }

func branchNotOurs(branch string) string {
	return fmt.Sprintf("The branch `%s` has commits that are not mine, so I have left it "+
		"alone and opened no pull request: finish or delete that branch, and ask me again.", branch)
}
