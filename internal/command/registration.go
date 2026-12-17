package command

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/codecheckers/chekhov/internal/registration"
)

// The replies on the codechecker lists, where people register (#49).
//
// They are read by the registrant, on their own issue: there is no private
// place on a public issue for a note to the editors, so nothing here is a
// draft or a hint for somebody else. Anything personal - a first name, an
// event in common, an answer to a question - is the handling editor's own
// comment. And nothing here quotes a contact: an address is somebody's to
// publish, and the runbook's rule is to link the page that carries it rather
// than repeat it.

// RegistrationReply is what a registration still needs. First says it is the
// answer to the issue being opened, which thanks them for it.
//
// inComment says the row is read from the registrant's comment, on a
// registration the bot opened, rather than from the first post.
//
// pull is what became of the pull request adding the row, if one is open: a
// line of its own under the verdict, empty for nothing to say.
func RegistrationReply(report registration.Report, first, inComment bool, pull string) string {
	var out strings.Builder
	if first {
		out.WriteString("Thanks for your interest in becoming a codechecker! :heart:\n\n")
	}

	var rest []registration.Finding
	for _, finding := range report.Findings {
		if !finding.Blocks() {
			rest = append(rest, finding)
		}
	}

	if report.Complete() {
		next := "to the list and to the team"
		if report.InTeam {
			next = "to the list"
		}
		fmt.Fprintf(&out, "✔ **Your registration has everything the list needs.** "+
			"An editor will add you %s.\n", next)
	} else {
		out.WriteString("**Before you can be listed, your registration needs this:**\n\n")
		writeFindings(&out, report.Blocking())
		fmt.Fprintf(&out, "\n%s\n", askAgain(inComment))
	}
	if pull != "" {
		fmt.Fprintf(&out, "\n%s\n", pull)
	}
	if len(rest) > 0 {
		out.WriteString("\n")
		// Below the request to edit and look again, a list reads as more to
		// fix, so it says it is not; a complete row has nothing above it to
		// be mistaken for.
		if !report.Complete() {
			out.WriteString("Nothing below holds you up:\n\n")
		}
		writeFindings(&out, rest)
	}
	return out.String()
}

// SurveyReminder asks, once, for the template's optional questions left
// unanswered, naming those and no others: somebody who answered two is not
// told they answered none. Not a finding: it holds nothing up, and only the
// answer to the issue being opened says it - a later check does not ask
// again. Empty when nothing is left unanswered.
func SurveyReminder(unanswered []registration.SurveyQuestion) string {
	topics := make([]string, len(unanswered))
	for i, question := range unanswered {
		topics[i] = question.Topic
	}
	switch len(topics) {
	case 0:
		return ""
	case 1:
		return "One more thing, entirely optional: the short question at the end of your first post - " +
			topics[0] + " - is still unanswered. We would love to read your answer! It helps us " + surveyWhy + "it" +
			surveyWhen
	}
	last := len(topics) - 1
	listed := strings.Join(topics[:last], ", ") + " and " + topics[last]
	if len(topics) > 2 {
		listed = strings.Join(topics[:last], ", ") + ", and " + topics[last]
	}
	return fmt.Sprintf("One more thing, entirely optional: the %s short questions at the end of your first post - "+
		"%s - are still unanswered. We would love to read your answers! They help us %sthem%s",
		[]string{"two", "three"}[len(topics)-2], listed, surveyWhy, surveyWhen)
}

// surveyWhy and surveyWhen are the reminder's own words, whichever questions
// it names.
const (
	surveyWhy = "grow the initiative, and to understand your background and intentions, so that our " +
		"collaboration works well for you. You can add "
	surveyWhen = " to the first post whenever you like.\n"
)

func writeFindings(out *strings.Builder, findings []registration.Finding) {
	for _, finding := range findings {
		fmt.Fprintf(out, "- %s %s\n", finding.Outcome, finding.Text)
	}
}

// NotARegistrationReply answers `include check` on an issue of the lists that
// does not carry the registration label.
func NotARegistrationReply(label string) string {
	return fmt.Sprintf("This issue is not a registration: it does not carry the %s label. "+
		"To register as a codechecker, please open an issue with the registration template.\n", Code(label))
}

// OnListsReply answers a command of the register asked on the lists: there
// the bot answers a registration and nothing else. What it does answer is
// listed from the registry, with where and who for.
func OnListsReply(lists, register string) string {
	var out strings.Builder
	fmt.Fprintf(&out, "On %s the following commands are supported:\n\n", Code(lists))
	for _, definition := range registry {
		if definition.Lists && !definition.Hidden {
			fmt.Fprintf(&out, "- `%s %s`, in %s, for %s\n", Bot, definition.Usage, definition.Where(), definition.Who())
		}
	}
	// A blank line, or GitHub makes the sentence part of the last item.
	fmt.Fprintf(&out, "\nAll other commands are for the checks on %s.\n", Code(register))
	return out.String()
}

// ListsCommandReply answers a command of the lists asked on the register.
func ListsCommandReply(asked Name, lists string) string {
	if lists == "" {
		return fmt.Sprintf("`%s %s` is for a registration as a codechecker, and this deployment "+
			"does not work on the codechecker lists.\n", Bot, asked)
	}
	definition, _ := Lookup(string(asked))
	return fmt.Sprintf("`%s %s` is for %s on %s, where people register as "+
		"codecheckers.\n", Bot, asked, definition.Where(), Code(lists))
}

// The replies to `include`, on the registration issue (#49). The registrant
// reads them too, so they are written to both: what the editor asked for,
// what the bot did, and what is still somebody else's to do.

// IncludeHeading opens the reply to `include`.
func IncludeHeading(handle string) string {
	return fmt.Sprintf("**Including %s as a codechecker**\n\n", mention(handle))
}

// IncludeIncomplete refuses `include` for a registration that still needs
// something: the same findings the registrant was given, and nothing written.
func IncludeIncomplete(report registration.Report, inComment bool) string {
	var out strings.Builder
	out.WriteString("I have not included anybody: the registration still needs this.\n\n")
	writeFindings(&out, report.Blocking())
	fmt.Fprintf(&out, "\n%s Then `%s %s` includes them.\n", askAgain(inComment), Bot, Include)
	return out.String()
}

// IncludeWarnings are a registration's warnings, as items of the reply to
// `include`: nothing that holds it up, and something the editor merging the
// row should know - another list, the institutional team.
func IncludeWarnings(report registration.Report) string {
	var warnings []registration.Finding
	for _, finding := range report.Findings {
		if finding.Outcome == registration.Warning {
			warnings = append(warnings, finding)
		}
	}
	var out strings.Builder
	writeFindings(&out, warnings)
	return out.String()
}

// ListPullRequestTitle is the title of the pull request adding somebody to
// the list. Their name, not their handle: a handle in a title reads as a
// mention, and the handle is in the row.
func ListPullRequestTitle(name, file string) string {
	return fmt.Sprintf("Add %s to %s", name, file)
}

// ListCommitMessage is the commit adding the row.
func ListCommitMessage(login, file string, issue int) string {
	return fmt.Sprintf("add %s to %s, registered in #%d", login, file, issue)
}

// ListCellTitle, ListCellMessage and ListCellBody are the pull request that
// records the registration issue of somebody the list has a row for already,
// whose cell for it is empty.
func ListCellTitle(name, file string) string {
	return fmt.Sprintf("Record the registration of %s in %s", name, file)
}

func ListCellMessage(login, file string, issue int) string {
	return fmt.Sprintf("record the registration of %s in %s, registered in #%d", login, file, issue)
}

func ListCellBody(handle, file string, issue int, by string) string {
	return fmt.Sprintf("%s has a row in `%s` with no registration issue; this fills it in with #%d, "+
		"as %s asked with `%s %s`. Nothing else in the file changes.\n\n"+
		"An editor reviews and merges it; I merge nothing.\n",
		mention(handle), file, issue, mention(by), Bot, Include)
}

// ListCellOpened is that pull request, opened or brought up to date.
func ListCellOpened(file string, number int, unchanged bool) string {
	did := "Opened the pull request recording this registration in"
	if unchanged {
		did = "The pull request already records this registration in"
	}
	return Item(fmt.Sprintf("✔ %s `%s`: #%d. An editor merges it.", did, file, number))
}

// ListPullRequestBody says where the row came from and who asked. It shows
// no row: the diff does, and a contact is never repeated anywhere else.
func ListPullRequestBody(handle, file string, issue int, by string) string {
	return fmt.Sprintf("Adds %s to `%s`, from the registration in #%d, as %s asked with `%s %s`.\n\n"+
		"An editor reviews and merges it; I merge nothing.\n",
		mention(handle), file, issue, mention(by), Bot, Include)
}

// ListPullRequestOpened is the pull request adding the row, opened or brought
// up to date.
func ListPullRequestOpened(file string, number int, updated, unchanged bool) string {
	did := "Opened the pull request adding the row to"
	switch {
	case unchanged:
		did = "The pull request already adds this row to"
	case updated:
		did = "Brought up to date the pull request adding the row to"
	}
	return Item(fmt.Sprintf("✔ %s `%s`: #%d. An editor merges it.", did, file, number))
}

// ListPullRequestBySomebody is a pull request already open to add the row,
// opened by somebody else - by hand, on a branch of their own - or with their
// commits on the bot's branch: the one to merge, and no second one opened.
func ListPullRequestBySomebody(file string, number int, by string) string {
	who := "somebody else"
	if by != "" {
		who = mention(by)
	}
	return Item(fmt.Sprintf("✔ #%d, by %s, already adds the row to `%s`, so I have opened no second "+
		"pull request. An editor merges it.", number, who, file))
}

// ListBranchWorkedOn is the bot's branch with somebody else's commits on it
// and its pull request open: theirs to finish, and left alone.
func ListBranchWorkedOn(branch string, number int) string {
	return Item(fmt.Sprintf("… #%d, on `%s`, has commits that are not mine, so I have left it alone: "+
		"whoever is working on it finishes it, and an editor merges it.", number, branch))
}

// ReviewRequested says who was asked to review the pull request. In
// backticks: GitHub's own review request is what notifies them.
//
// configured says the reviewers are the ones the settings name rather than
// the organisation's owners, which is said, as OutsideReply says it.
func ReviewRequested(number int, reviewers []string, configured bool) string {
	whose := ""
	if configured {
		whose = " - the people this deployment is configured to ask, not the organisation's owners"
	}
	return Item(fmt.Sprintf("✔ Asked %s to review #%d before it is merged%s.", mentions(reviewers), number, whose))
}

// NoReviewer is a pull request with nobody to review it but the registrant.
func NoReviewer(number int) string {
	return Item(fmt.Sprintf("… The only one I could ask to review #%d is the registrant, who cannot confirm "+
		"their own row, so I have asked nobody: another editor reviews it.", number))
}

// AlreadyListed is somebody the list has a row for already: their pull
// request merged, or the row there before. Not a failure of `include`, which
// goes on to the organisation.
func AlreadyListed(handle, file string) string {
	return Item(fmt.Sprintf("✔ `%s` has a row for %s, so there is no pull request to open.",
		file, mention(handle)))
}

// TeamNotManaged is a codecheckers team the bot may not add to, or none.
func TeamNotManaged(organisation, team string) string {
	if team == "" {
		return Item("… No codecheckers team is configured, so the team is left to an editor.")
	}
	return Item(fmt.Sprintf("… I am not set up to put anybody in `%s/%s`, so the team is left to an editor.",
		organisation, team))
}

// IncludeTakesNoArguments refuses `include` with anything after it: it
// includes the person who opened the registration, and a mistyped
// `include check` must not open a pull request and notify the owners.
func IncludeTakesNoArguments() string {
	return fmt.Sprintf("`%s %s` takes nothing after it: it includes the person who opened this "+
		"registration. `%s %s` says what the registration still needs.\n", Bot, Include, Bot, IncludeCheck)
}

// ListBranchNotOurs is BranchNotOurs as an item of the reply to `include`.
func ListBranchNotOurs(branch string) string { return Item("✖ " + branchNotOurs(branch)) }

// ListPullRequestFailed is PullRequestFailed as an item.
func ListPullRequestFailed(why Failure) string { return Item(pullRequestNotDone(why)) }

// Item is one line of a reply made of a list: what was done, or not.
func Item(text string) string { return "- " + text + "\n" }

// NotFromHere is something a reply path cannot do - the command line
// preview, a test - said rather than pretended.
func NotFromHere(what string) string { return Item("… I cannot " + what + " from here.") }

// IncludeInTeam says the person is in the team already: nothing to do there.
func IncludeInTeam(handle, organisation, team string) string {
	return Item(fmt.Sprintf("✔ %s is in `%s/%s` already.", mention(handle), organisation, team))
}

// IncludeOwner notes somebody who is an owner of the organisation: more than
// a codechecker needs, which may well be meant, and is not the bot's to
// change either way.
func IncludeOwner(handle, organisation string) string {
	return Item(fmt.Sprintf("ℹ %s is an owner of `%s`, which is more than a codechecker needs; "+
		"that role is the owners' to change, not mine.", mention(handle), organisation))
}

// IncludeInvited says an invitation is out and not yet accepted: the owners
// have done their half, and the rest waits for the registrant.
func IncludeInvited(handle, organisation, team string) string {
	return Item(fmt.Sprintf("… %s has been invited to `%s` and has not accepted yet. I look every night, "+
		"and put them in `%s/%s` once they have; `%s %s` does it sooner.",
		mention(handle), organisation, organisation, team, Bot, Include))
}

// IncludeUnknown is an organisation that could not be asked about them.
func IncludeUnknown(handle, organisation, why string) string {
	return Item(NotDone(fmt.Sprintf("read whether %s is in `%s`", mention(handle), organisation), why))
}

// IncludeOutsideReply says somebody the organisation shows neither as a
// member nor as invited needs an invitation, and asks the editor who ran
// `include` - an owner, or `include` would have been refused - to send it.
//
// The editor is the one person notified, not the other owners: `include` is
// the editor's errand. An empty editor is a record from before the record
// said who ran it: nobody is notified, and the owners are named in
// backticks.
func IncludeOutsideReply(request OutsideRequest, editor string) string {
	var out strings.Builder
	out.WriteString(Item(fmt.Sprintf("✖ %s is not in the `%s` organisation, and I see no invitation for them.",
		mention(request.Handle), request.Organisation)))
	// An invitation out would have been seen: GitHub shows the bot a pending
	// one (#49), so this asks only when there is none.
	invite := fmt.Sprintf("invite `@%s` to the organisation, as a member", request.Handle)
	if editor != "" {
		fmt.Fprintf(&out, "\n%s — please %s.", notifying([]string{editor}), invite)
	} else {
		fmt.Fprintf(&out, "\nAn owner has to %s%s.", invite, request.named())
	}
	fmt.Fprintf(&out, " I look every night, and put them in `%s/%s` once they have accepted.\n",
		request.Organisation, request.Team)
	out.WriteString(request.whereToInvite())
	if editor == "" && request.Configured && len(request.Owners) > 0 {
		// Said only under a list it describes: a reader must not take the
		// people named for the organisation's owners when, in a test, they
		// are not.
		out.WriteString("\n*This deployment is configured to name the people above rather than " +
			"the organisation's owners.*\n")
	}
	return out.String()
}

// named is the owners, in backticks so that nobody is notified, or why they
// cannot be named.
func (request OutsideRequest) named() string {
	switch {
	case request.Unreadable != "":
		return fmt.Sprintf("; I could not read who the owners are: %s", oneLine(request.Unreadable))
	case len(request.Owners) == 0:
		return "; I could not find one"
	}
	owners := make([]string, len(request.Owners))
	for i, owner := range request.Owners {
		owners[i] = "@" + owner
	}
	return ": " + codeListUpTo(owners, mostOwnersMentioned)
}

// IncludeNotAnOwner refuses `include` from an editor who is not an owner,
// for somebody outside the organisation with no invitation: the command
// would end in an invitation only an owner can send, so it is an owner's to
// run, and nothing is done - no pull request, no record - rather than half
// of it. Nobody is notified; the editor asked, and is answered. why is set
// when the editor's role could not be read, so that whether they are an
// owner could not be told - and asking again may.
func IncludeNotAnOwner(handle, organisation, why string) string {
	reply := fmt.Sprintf("`%s %s` is for an owner of `%s` while %s is not in the organisation and has no "+
		"invitation: only an owner can invite them. I have done nothing.\n",
		Bot, Include, organisation, mention(handle))
	if why != "" {
		reply += fmt.Sprintf("\nI could not read whether you are an owner: %s. `%s %s` asks again.\n",
			strings.TrimSuffix(oneLine(why), "."), Bot, Include)
	}
	return reply
}

// The sweep's side of `include` (#49): what it says while the inclusion is
// not finished, and the welcome once it is.

// StillWaiting reminds the owners of an ask, `assign`'s or `include`'s.
func StillWaiting(since string, ask string) string {
	return fmt.Sprintf("Still waiting, %s on.\n\n%s", since, ask)
}

// LastAsk is the last reminder to the owners the sweep posts by itself, and
// the command that asks once more.
func LastAsk(since, handle string, times int, rerun string) string {
	return fmt.Sprintf("Still waiting, %s on. I have asked %d times now, so this is the last time I will "+
		"ask by myself: %s is still not in the organisation, and `%s` asks once more.\n",
		since, times, mention(handle), rerun)
}

// InvitationWaiting tells the registrant, on their own issue - which notifies
// them without a mention - that the invitation is there to accept.
func InvitationWaiting(organisation string) string {
	return fmt.Sprintf("The invitation to the `%s` organisation is waiting for you: you can accept it at "+
		"https://github.com/orgs/%s/invitation. Once you have, I put you in the team and welcome you here.\n",
		organisation, organisation)
}

// NoRowPullRequest says a registrant is in the team and not on the list, and
// no pull request is open to put them there.
func NoRowPullRequest(handle, file string) string {
	return fmt.Sprintf("%s is in the team, and not on `%s`: no pull request is open to add the row - it "+
		"could not be opened, or was closed without being merged. `%s %s` opens it again.\n",
		mention(handle), file, Bot, Include)
}

// RowPullRequestWaits says the bot's own pull request adding the row is a
// draft, which GitHub will not merge, until the registration has what the
// list needs (#49).
func RowPullRequestWaits(number int) string {
	return fmt.Sprintf("#%d, the pull request adding your row, is a draft until this is fixed, so that it "+
		"is not merged as it is.", number)
}

// RowPullRequestBySomebodyWaits says the pull request adding the row, opened
// by somebody else, waits too - and is left as it is, because it is theirs.
func RowPullRequestBySomebodyWaits(number int, by string) string {
	return fmt.Sprintf("#%d, the pull request adding your row, waits until this is fixed; %s opened it, so "+
		"I have left it as it is.", number, mention(by))
}

// RowPullRequestReadyAgain says the bot's own pull request has the row as
// the registration has it now, and is no longer a draft.
func RowPullRequestReadyAgain(number int) string {
	return fmt.Sprintf("#%d, the pull request adding your row, has it as your registration has it now, and "+
		"is ready for an editor's review again.", number)
}

// RowPullRequestUpdated says the bot's own pull request was brought up to
// date with an edit to the row.
func RowPullRequestUpdated(number int) string {
	return fmt.Sprintf("#%d, the pull request adding your row, now has it as your registration has it.", number)
}

// RowPullRequestDrafted is said on the pull request when the bot makes it a
// draft: why, and when it stops being one. It names nobody and quotes no
// row: the registration's own answer says what is missing.
func RowPullRequestDrafted(issue int) string {
	return fmt.Sprintf("I have made this a draft: the registration in #%d needs something before the row can "+
		"be listed, and my latest answer there says what. Once a check of the registration finds nothing "+
		"holding it up, I bring the row here up to date and make this ready for review again.", issue)
}

// RowPullRequestReady is said on the pull request when the bot makes it ready
// for review again.
func RowPullRequestReady(issue int) string {
	return fmt.Sprintf("Ready for review again: the registration in #%d has what the list needs now, and the "+
		"row here is as the registration has it.", issue)
}

// NoRowPullRequestBlocked is NoRowPullRequest for a registration that needs
// something first: `include` would refuse it, so the note says what is
// missing and how to have it looked at again, rather than pointing at a
// command that would not work (codecheckers/codecheckers#98).
func NoRowPullRequestBlocked(report registration.Report, inComment bool, handle, file string) string {
	var out strings.Builder
	fmt.Fprintf(&out, "%s is in the team, and not on `%s`: no pull request is open to add the row, and the "+
		"registration needs this first:\n\n", mention(handle), file)
	writeFindings(&out, report.Blocking())
	fmt.Fprintf(&out, "\n%s Then an editor's `%s %s` opens the pull request again.\n", askAgain(inComment), Bot,
		Include)
	return out.String()
}

// IncludeTeamNote is what putting a joined registrant in the team said, while
// the row is still to be merged.
func IncludeTeamNote(note string) string {
	return note + "\n\nThe pull request adding the row is what is left; I welcome you here once it is merged.\n"
}

// Welcome is the end of a registration: in the team, on the list. The wording
// is not-a-bot.md's in codecheckers/codecheckers, the snippet the editors
// posted by hand, with its second sentence saying what is now so rather than
// what the editor did. Fixed text, as everything on a registration is: what
// is personal is the handling editor's own comment.
func Welcome(organisation, team, lists, file, closing string) string {
	return fmt.Sprintf("You are in [the team](https://github.com/orgs/%s/teams/%s) and on "+
		"[the list](https://github.com/%s/blob/HEAD/%s). Welcome! :heart:\n\n"+
		"We will get in touch when we have a paper matching your expertise, which strongly depends on "+
		"the ongoing conversations with journals and publishers - we'll keep you posted. Until then, feel "+
		"free to keep an eye open for interesting preprints in your domain, which you can introduce to a "+
		"[community CODECHECK](https://codecheck.org.uk/guide/community-workflow). If you're engaged as "+
		"reviewer, why not suggest a CODECHECK with your next review? If you are editor at a journal, "+
		"we'd be happy to chat with you about establishing CODECHECKs there! :muscle:\n%s",
		organisation, team, lists, file, closing)
}

// askAgain is how to have the row looked at again: edit the first post, or -
// on a registration the bot opened, whose first post is the bot's - comment.
func askAgain(inComment bool) string {
	if inComment {
		return "Please comment here with " + rowInComment + ", for me to look again."
	}
	return fmt.Sprintf("Please edit the row in the first post of this issue, and then comment "+
		"`%s %s` for me to look again.", Bot, IncludeCheck)
}

// rowInComment is how a row comes on a registration the bot opened, said the
// same way wherever it is asked for.
var rowInComment = fmt.Sprintf("`%s %s` on its first line and your row below it, in a `csv` code block",
	Bot, IncludeCheck)

// RegistrationNotOpened is a registration GitHub would not open.
func RegistrationNotOpened(login, why string) string {
	return Item(NotDone("open a registration for "+mention(login), why))
}

// RegistrationUnread is a registration whose row could not be read.
func RegistrationUnread(why string) string {
	return NotDone("read this registration", why) + "\n"
}

// RegistrationTitle names a registration the bot opened. The login without
// its @: a title is no place for a mention.
func RegistrationTitle(login string) string {
	return "Registration as a codechecker: " + login
}

// RegistrationInvite is the first post of a registration the bot opens for
// somebody: what the list needs and what each column is for, in the
// registration template's own words. It names them so that they are
// notified - the one person who has to act on it, and whom an editor or an
// owner just brought in. outsideOf is the organisation they have not joined
// yet, empty for a member: an invitation is still to come, and to accept,
// which GitHub sends by email (#68). from is the check it was opened from,
// as owner/repo#N, empty for one an editor opened on the lists: written out,
// not in backticks, so that GitHub links the two issues both ways.
func RegistrationInvite(login, file, outsideOf, from string) string {
	welcome := "welcome to CODECHECK! :heart:"
	if from != "" {
		welcome += fmt.Sprintf(" You were invited on %s, the check this registration comes from.", from)
	}
	body := fmt.Sprintf("%s, %s To be listed in `%s`, please answer here with a "+
		"comment, %s:\n\n```csv\n%s\n```\n\n"+
		"What each column is for:\n\n%s\n"+
		"I check the row and say what it still needs, and an editor then includes you. If something in it "+
		"changes, comment again the same way.\n",
		notifying([]string{login}), welcome, file, rowInComment, templateRow, columnHelp)
	if outsideOf != "" {
		body += fmt.Sprintf("\nYou are not in the `%s` organisation yet: an owner invites you, and GitHub sends "+
			"the invitation by email. Please accept it at https://github.com/orgs/%s/invitation when it comes; "+
			"I put you in the team once you have joined.\n", outsideOf, outsideOf)
	}
	return body
}

// templateRow and columnHelp are the registration template's, from
// codecheckers/codecheckers, so that a registration asks the same whichever
// way it was opened. The template keeps the help in an HTML comment, where a
// handle renders as nothing; here it is prose, so its example handles are in
// backticks - `@user` and `@christina` are real accounts, and were notified by
// every registration the bot opened before - and the example account is
// CODECHECK's own rather than a made-up person's.
const templateRow = `name,@GitHub-handle,ORCID ID (not url),contact (or "see ORCID page" - ONLY IF your profile has a public email),"fields","languages",ecr_until (YYYY-MM, or open/expired/NA),ecr_checked (<current month>;<source URL>, or NA),fediverse (@user@instance, optional)`

const columnHelp = `- ORCID is needed for the checks anyway, and we hope this will have updated contact information in the future
- Contact is important if your ORCID does not have an email, e.g., institutional or personal website or ideally just an email that will work for a long time
- Fields/domains of expertise is a lower case list of stuff you have experience with, which may help us to increase the chance of you being familiar with a workflow/tool you shall check
- Programming language(s) and experience levels, e.g., "R (intermediate)", "nomic data analysis with MatLab", "spatial data analysis with Python (basic)"; don't worry about experience level too much, anyone should be able to check any workflow given proper documentation; we acknowledge that a CODECHECK can be conducted more efficiently if there is some familiarity with the used tools
- ecr_until records until when you are an early career researcher (ECR), i.e., within 8 years of the award of your PhD and not yet transitioned to an independent researcher. Please put the month 8 years after your PhD was awarded as YYYY-MM, e.g. "2029-04" if you got your PhD in April 2021. Write "open" if you do not have a PhD yet but are working on one or plan to, "expired" if you do not plan a PhD, or have one but are not sure when the 8 years ran out, and "NA" if you'd rather not say. Career breaks such as parental leave extend the window - just say so below and we will adjust the date.
- ecr_checked is where that information comes from, as "<current month>;<URL>". If the PhD date is on your ORCID profile, use that, e.g. "2026-08;https://orcid.org/0000-0001-0002-0003". Otherwise just write "NA" and we will fill in the link to this issue.
- fediverse is optional: your Mastodon or other fediverse account as ` + "`@user@instance`" + `, e.g. ` + "`@codecheck@fediscience.org`" + `, the CODECHECK account. We use it to mention you when we announce a CODECHECK you worked on. Leave it empty if you prefer.
`

// RegistrationFor is the bot's first comment on a registration it opened,
// which carries the record of who it is for.
func RegistrationFor(login string) string {
	return fmt.Sprintf("This registration is for %s: I read the row from their comments.\n", mention(login))
}

// RegistrationOpened says a registration was opened for somebody, as an item
// of the reply that asked for it or of the one saying they joined.
func RegistrationOpened(lists string, number int, login string) string {
	return Item(fmt.Sprintf("✔ I have opened %s#%d for %s to register on the codechecker list.",
		lists, number, mention(login)))
}

// RegistrationAssigned is what became of making the check's handling editor
// the assignee of the registration opened from it: set, or not set and why.
// The registration stands either way.
func RegistrationAssigned(lists string, number int, editor string, set bool, why string) string {
	if set {
		return Item(fmt.Sprintf("✔ %s#%d is assigned to %s, the handling editor of this check.",
			lists, number, mention(editor)))
	}
	return Item(NotDone(fmt.Sprintf("assign %s#%d to %s, the handling editor of this check",
		lists, number, mention(editor)), why))
}

// RegistrationEditorUnread is a registration nobody was assigned to because
// the check's handling editor could not be read from a record that verifies:
// said, so that it does not read as a check with no handling editor.
func RegistrationEditorUnread(lists string, number int, why string) string {
	return Item(NotDone(fmt.Sprintf("tell who the handling editor of this check is, so I have assigned "+
		"nobody to %s#%d", lists, number), why))
}

// RecordEdited is why the record of a check decides nothing: somebody edited
// it after the bot wrote it.
const RecordEdited = "the record of this check was edited after I wrote it; an editor can adopt it with `" + Bot + " " +
	string(RecordAccept) + "`"

// RegistrationExists is somebody who has a registration already, opened by
// them or by the bot: never a second one.
func RegistrationExists(lists string, number int, login string) string {
	return Item(fmt.Sprintf("✔ %s already has a registration, %s#%d, so I have opened no second one.",
		mention(login), lists, number))
}

// RegistrationNotNeeded is somebody on the list already.
func RegistrationNotNeeded(login, file string) string {
	return Item(fmt.Sprintf("✔ %s is on `%s` already, so there is no registration to open.", mention(login), file))
}

// InviteNotInThread refuses to open a registration for somebody outside the
// organisation who has not taken part in the issue: the registration
// notifies them, and a mistyped handle is a stranger. Somebody named here
// before - an `assign` that asked the owners, a comment - has been notified
// once already, so asking for their row reaches nobody new (#68).
func InviteNotInThread(login, organisation string) string {
	return fmt.Sprintf("%s is not in the `%s` organisation and has not taken part in this issue, so I have "+
		"opened no registration: it notifies them, and a mistyped handle would notify a stranger. Mention them "+
		"here first, or check the spelling.\n", mention(login), organisation)
}

// InviteNoAccount refuses a handle GitHub has no person's account for.
func InviteNoAccount(why string) string {
	return Item(NotDone("open a registration", why))
}

// InviteUsage is `invite` or `include open` without one handle after it.
func InviteUsage(name Name) string {
	return fmt.Sprintf("`%s %s @handle` opens a registration on the codechecker list for one person.\n", Bot, name)
}

// InviteHeading starts the reply to `invite`.
func InviteHeading(login string) string {
	return fmt.Sprintf("Registering %s as a codechecker:\n\n", mention(login))
}

// InviteInvited says an invitation to the organisation is out already.
func InviteInvited(login, organisation string) string {
	return Item(fmt.Sprintf("✔ %s has been invited to `%s` already, and has not accepted yet. I put them in "+
		"the team once they have.", mention(login), organisation))
}

// InviteAskedAlready says an earlier ask on this check is still waiting for
// the owners, who are not notified a second time for it.
func InviteAskedAlready(login string) string {
	// Not "the owners": an owner who asked was asked alone (register#243).
	return Item(fmt.Sprintf("… I asked on this check already for %s to be invited, and I remind whoever I "+
		"asked while they have not.", mention(login)))
}

// InviteLater says, on the lists, that the invitation is `include`'s: it
// asks for it once the row is complete.
func InviteLater(login, organisation string) string {
	return Item(fmt.Sprintf("… %s is not in `%s` yet: `%s %s` asks for the invitation once their row is "+
		"complete.", mention(login), organisation, Bot, Include))
}

// Mentions reports whether a comment mentions a handle so that GitHub
// notified them: written with its @, outside code, where backticks keep it
// quiet. Case does not matter, as it does not to GitHub.
func Mentions(body, handle string) bool {
	handle = Handle(handle)
	if handle == "" {
		return false
	}
	for _, found := range mentioned(withoutCode(body)) {
		if strings.EqualFold(found, handle) {
			return true
		}
	}
	return false
}

// mentioned is every handle a text mentions. What follows a handle is looked
// at rather than matched, so that it can start the next mention: in
// "@aa @bb" the space ends one and begins the other. Nothing a handle could
// go on with may follow, and no slash, which makes it a team.
func mentioned(text string) []string {
	var handles []string
	for _, at := range mentionShape.FindAllStringSubmatchIndex(text, -1) {
		end := at[3]
		if end < len(text) && strings.ContainsRune("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-/", rune(text[end])) {
			continue
		}
		handles = append(handles, text[at[2]:at[3]])
	}
	return handles
}

// mentionShape is an @handle as GitHub links it: not inside a word or an
// address. What may follow it is mentioned's to judge.
var mentionShape = regexp.MustCompile("(?:^|[^A-Za-z0-9_.@/`-])@(" + handlePattern + ")")

// htmlComment is a part of a comment that renders as nothing, and notifies
// nobody.
var htmlComment = regexp.MustCompile("(?s)<!--.*?-->")

// codeSpan is inline code, where a handle notifies nobody.
var codeSpan = regexp.MustCompile("`[^`\n]*`")

// withoutCode is a comment's prose: code blocks, fenced or indented, by the
// rules Split reads them with, code spans and HTML comments left out.
func withoutCode(body string) string {
	var prose []string
	fence := ""
	for _, line := range strings.Split(htmlComment.ReplaceAllString(body, " "), "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case fence == "" && fenceMarker(trimmed) != "":
			fence = fenceMarker(trimmed)
		case fence != "" && strings.HasPrefix(trimmed, fence):
			fence = ""
		case fence == "" && !indentedCode(line):
			prose = append(prose, codeSpan.ReplaceAllString(line, " "))
		}
	}
	return strings.Join(prose, "\n")
}

// RowAsked reminds somebody, once, that their registration waits for their
// row. On the issue they were named on, which notifies them without a second
// mention.
func RowAsked() string {
	return "This registration is still waiting for your row: a comment with " + rowInComment +
		", as the first post says. I will not ask again.\n"
}

// ReadyToInclude tells the editors that a registration is complete and that
// nobody has included it. It notifies them, as the queue nudge does - the
// editors team, or in development the people the settings name.
func ReadyToInclude(editors []string, configured bool, login string) string {
	var out strings.Builder
	fmt.Fprintf(&out, "%s, this registration of %s has had everything the list needs for two days, and nobody "+
		"has included it: `%s %s` opens the pull request and checks the organisation.\n",
		notifying(editors), mention(login), Bot, Include)
	if configured {
		out.WriteString("\n*This deployment is configured to tell the people above rather than " +
			"the editors team, so the editors have not been notified.*\n")
	}
	return out.String()
}

// PullRequestWaiting reminds the owners of the pull request adding a row,
// open and unmerged. It notifies them: merging it is theirs, or an editor's
// they ask.
func PullRequestWaiting(owners []string, configured bool, number int, since string) string {
	var out strings.Builder
	who := ""
	if len(owners) > 0 {
		who = notifying(owners) + ", "
	}
	fmt.Fprintf(&out, "%s#%d has waited %s to be reviewed and merged: it adds this registration's row to the "+
		"list, and I merge nothing.\n", who, number, since)
	if configured {
		out.WriteString("\n*This deployment is configured to ask the people above rather than " +
			"the organisation's owners, so the owners have not been notified.*\n")
	}
	return out.String()
}
