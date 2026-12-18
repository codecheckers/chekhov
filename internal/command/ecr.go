package command

import (
	"fmt"
	"strings"

	"github.com/codecheckers/chekhov/internal/registration"
)

// The replies to `ecr confirm`: an editor recording where an early-career
// date comes from.

// ECRConfirmUsage is the command as it is written, for a reply to offer.
var ECRConfirmUsage = fmt.Sprintf("`%s %s [<YYYY-MM|open|expired>] <source link>`", Bot, ECRConfirm)

// ECRUsage answers `ecr confirm` that cannot be read.
func ECRUsage() string {
	return ECRConfirmUsage + " - the link is what you checked the date against. Without a date, " +
		"the one in the row is kept.\n"
}

// ECRRefused says why nothing was recorded.
func ECRRefused(findings []registration.Finding) string {
	var out strings.Builder
	out.WriteString("I have recorded nothing:\n\n")
	writeFindings(&out, findings)
	return out.String()
}

// ECRConfirmed is what was recorded, as the two cells of the row.
func ECRConfirmed(login string, ecr registration.ECR) string {
	return fmt.Sprintf("✔ Checked for %s: `ecr_until` %s, `ecr_checked` %s.\n",
		Code("@"+login), Code(ecr.Until), Code(ecr.Checked))
}

// ECRByHand follows ECRConfirmed where the bot may not write the row, on a
// registration or a pull request.
func ECRByHand() string {
	return "\nI do not write to that row myself: please put the two values in it.\n"
}

// ECRLater follows ECRConfirmed where the bot writes the row, but not yet.
func ECRLater() string {
	return "\nI have recorded it, and I will write it to the pull request at a later look at the registration.\n"
}

// ECRWritten follows ECRConfirmed on the bot's pull request, once its branch
// has the values.
func ECRWritten() string {
	return "\nThe row in this pull request has them.\n"
}

// ECRNotWritten follows ECRConfirmed where writing the bot's branch failed.
func ECRNotWritten() string {
	return "\nI have recorded it, but the pull request does not have it: comment `" + Bot + " " +
		string(IncludeCheck) + "` on the registration before merging.\n"
}

// ECRRecordedFor opens the record on the registration, when the date was
// confirmed on the pull request.
func ECRRecordedFor(editor string, pull int) string {
	return fmt.Sprintf("Confirmed by %s on #%d.\n\n", mention(editor), pull)
}

// ECRNotRemembered refuses on a deployment that signs no records: the next
// look at the registration would undo what it wrote.
func ECRNotRemembered() string {
	return "I have recorded nothing: I have no key to sign a record with, so I would forget it. " +
		"Please write the two cells by hand.\n"
}

// ECRShareLink refuses a share link as a source.
func ECRShareLink() string {
	return "I have recorded nothing: that is a share link, which lets anybody who reads it into the record, " +
		"and the source is public. Please delete your comment, revoke the link, and give a public page.\n"
}

// ECRNotTheirs refuses a registration whose row is for somebody else.
func ECRNotTheirs(issue int) string {
	return fmt.Sprintf("I have recorded nothing: the row in #%d names somebody else than the person "+
		"registering.\n", issue)
}

// ECROtherRegistration refuses a row whose registration issue is for somebody
// else.
func ECROtherRegistration(issue int, login string) string {
	return fmt.Sprintf("I have recorded nothing: #%d, which the row names, is not for %s.\n",
		issue, Code("@"+login))
}

// ECRPullNotOpen refuses a pull request that is merged or closed.
func ECRPullNotOpen() string {
	return "I have recorded nothing: this pull request is not open. Run it on the registration issue.\n"
}

// ECRNoRow answers `ecr confirm` where there is no one row to say it of.
func ECRNoRow(rows int) string {
	if rows > 1 {
		return fmt.Sprintf("This pull request has %d new or changed rows of `codecheckers.csv`, and I "+
			"confirm one person at a time: please run it on their registration issue, or write the two "+
			"cells by hand.\n", rows)
	}
	return "I see no row to confirm: run it on a registration issue with a row, or on a pull request " +
		"that adds or changes one row of `codecheckers.csv`.\n"
}
