package bot

import (
	"cmp"
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/codecheckers/chekhov/internal/command"
	"github.com/codecheckers/chekhov/internal/followup"
	"github.com/codecheckers/chekhov/internal/registration"
)

// `ecr confirm`: an editor records where an early-career date comes from.
//
// It is kept where the row comes from, in a signed record on the registration
// issue, so that the next `include` or sweep writes it rather than undoing it
// - and not only on the pull request's branch, which is written from the
// registration every time.

// confirmedECR is what an editor confirmed on a registration, if anybody has.
// An error when the issue could not be read: going on would put the
// registrant's own cells back over an editor's.
func (s *Server) confirmedECR(ctx context.Context, event mention, login string) (registration.ECR, bool, error) {
	reader, err := s.listsReader()
	if err != nil || login == "" {
		// A reply path that reads no comments has no `ecr confirm` to read.
		return registration.ECR{}, false, nil
	}
	thread := s.threadOf(ctx, reader, event)
	if thread.newest == nil && len(thread.unread) > 0 {
		return registration.ECR{}, false, errors.New(thread.unread[0])
	}
	record, found := thread.newestAbout(followup.Record{Kind: followup.KindECR, Subject: strings.ToLower(login)})
	// A confirmation written after the last readable one, and unreadable,
	// is not none: going on would undo it. `ecr confirm` itself goes on, and
	// its record is then the last one.
	if !event.confirming {
		if err := s.unreadableConfirmation(event, thread); err != nil {
			return registration.ECR{}, false, err
		}
	}
	return registration.ECR{Until: record.ECRUntil, Checked: record.ECRChecked}, found, nil
}

// unreadableConfirmation is why the last confirmation on the thread cannot be
// read, nil when it can or there is none.
func (s *Server) unreadableConfirmation(event mention, thread issueThread) error {
	var unreadable error
	for _, comment := range thread.comments {
		if !strings.EqualFold(comment.Author, s.Settings.BotUser()) || !strings.Contains(comment.Body, followup.KindECR) {
			continue
		}
		switch _, err := followup.Parse(comment.Body, event.check(), s.signer()); err {
		case followup.ErrNoRecord:
		default:
			unreadable = err
		}
	}
	return unreadable
}

// confirmECR is `ecr confirm [<date>] <source link>`, on a registration or a
// pull request.
func (s *Server) confirmECR(ctx context.Context, event mention, parsed command.Command) answered {
	var until, source string
	switch len(parsed.Args) {
	case 1:
		source = parsed.Args[0]
	case 2:
		until, source = parsed.Args[0], parsed.Args[1]
	default:
		return said(command.ECRUsage())
	}
	// The source goes into a public row and a record, and a share link's
	// secret into both.
	if command.HoldsShareLink(source) {
		return said(command.ECRShareLink())
	}
	event.confirming = true
	switch {
	case event.PullRequest:
		return s.confirmOnPull(ctx, event, until, source)
	case !s.isRegistration(event):
		return said(command.ECRNoRow(0))
	}
	report, _, unread := s.checkRegistration(ctx, event)
	if unread != "" {
		return said(unread)
	}
	switch {
	case report.Row == (registration.Row{}):
		return said(command.ECRNoRow(0))
	case report.NotTheirs:
		return said(command.ECRNotTheirs(event.Issue))
	}
	ecr, record, refusal := s.newECR(event, report.Row.Login(), cmp.Or(until, report.WroteECRUntil), source)
	if refusal != "" {
		return said(refusal)
	}
	step, err := s.keepECR(ctx, event, report, ecr,
		answered{body: command.ECRConfirmed(report.Row.Login(), ecr), follow: record})
	if err != nil {
		return answered{}
	}
	out := paragraphs(step.line)
	// A row there already, or one somebody else writes: the values are the
	// editor's to put there. A pull request of the bot's gets them later, and
	// without one `include` writes them.
	switch {
	case step.holds:
	case step.theirs || report.Listed():
		out += command.ECRByHand()
	case step.failed:
		out += command.ECRNotWritten()
	case step.found:
		out += command.ECRLater()
	}
	return said(out)
}

// keepECR posts the record of a confirmation on the registration on is, and
// then brings the row's pull request up to date. In that order: a branch
// written without the record would be written back.
func (s *Server) keepECR(ctx context.Context, on mention, report registration.Report, ecr registration.ECR,
	record answered) (rowStep, error) {
	if _, err := s.post(ctx, on, record); err != nil {
		s.Logger.Warn("could not record an early-career date", "repository", on.Repository, "issue", on.Issue, "error", err)
		return rowStep{}, err
	}
	report.Confirm(ecr)
	return s.keepRowInStep(ctx, on, report), nil
}

// newECR is the confirmation and the record that keeps it on the registration
// event is on, or the reply saying why there is neither.
func (s *Server) newECR(event mention, login, until, source string) (registration.ECR, *followup.Record, string) {
	ecr, problems := registration.NewECR(until, source, time.Now())
	if len(problems) > 0 {
		return ecr, nil, command.ECRRefused(problems)
	}
	record := s.followUp(event, followup.Record{Kind: followup.KindECR, Subject: strings.ToLower(login),
		By: command.Handle(event.Author), ECRUntil: ecr.Until, ECRChecked: ecr.Checked, Settled: true})
	if record == nil {
		return ecr, nil, command.ECRNotRemembered()
	}
	return ecr, record, ""
}

// confirmOnPull confirms the date of the one row a pull request adds or
// changes. On the bot's own pull request it is recorded on the registration
// the row names and the branch brought up to date; anywhere else the bot
// writes nothing, and says what to write.
func (s *Server) confirmOnPull(ctx context.Context, event mention, until, source string) answered {
	reader, ok := s.Lists.(PullReading)
	if !ok {
		return said(command.NotFromHere("read a pull request"))
	}
	file := registration.RegistrationList
	change, err := reader.PullRequestFiles(ctx, event.Repository, event.Issue, []string{file})
	if err != nil {
		s.Logger.Warn("could not read a pull request", "repository", event.Repository, "issue", event.Issue, "error", err)
		return said(command.NotDone("read this pull request", whyNot(err)))
	}
	if !change.Open {
		return said(command.ECRPullNotOpen())
	}
	rows, err := registration.ChangedRows(file, change.Head[file], change.Base[file])
	switch {
	case err != nil:
		return said(command.NotDone("read `"+file+"` of this pull request as CSV", err.Error()))
	case len(rows) != 1:
		return said(command.ECRNoRow(len(rows)))
	}
	login := strings.TrimPrefix(strings.TrimSpace(rows[0]["handle"]), "@")
	// The date in the row stands when the command names none.
	until = cmp.Or(until, rows[0]["ecr_until"])
	number, err := strconv.Atoi(rows[0][registration.RegistrationColumn])
	ours := strings.EqualFold(change.Author, s.Settings.BotUser()) &&
		strings.EqualFold(change.Branch, "codechecker-"+login)
	if !ours || err != nil || number <= 0 {
		ecr, problems := registration.NewECR(until, source, time.Now())
		if len(problems) > 0 {
			return said(command.ECRRefused(problems))
		}
		return said(command.ECRConfirmed(login, ecr) + command.ECRByHand())
	}

	listsIssues, err := s.listsReader()
	if err != nil {
		return said(command.RegistrationUnread(whyNot(err)))
	}
	issue, err := listsIssues.Issue(ctx, event.Repository, number)
	if err != nil {
		return said(command.RegistrationUnread(whyNot(err)))
	}
	on := mention{Repository: event.Repository, Issue: number, Author: event.Author,
		IssueAuthor: issue.Author, IssueBody: issue.Body, confirming: true}
	report, _, unread := s.checkRegistration(ctx, on)
	if unread != "" {
		return said(unread)
	}
	// The row names the issue, and the issue has to name the row's person.
	if report.NotTheirs || !strings.EqualFold(report.Row.Login(), login) {
		return said(command.ECROtherRegistration(number, login))
	}
	ecr, record, refusal := s.newECR(on, login, until, source)
	if refusal != "" {
		return said(refusal)
	}
	step, err := s.keepECR(ctx, on, report, ecr, answered{
		body:   command.ECRRecordedFor(command.Handle(event.Author), event.Issue) + command.ECRConfirmed(login, ecr),
		follow: record})
	if err != nil {
		return said(command.NotDone("record it on the registration, so I have changed nothing", whyNot(err)))
	}
	// What became of the row, in words for the editor: step.line is written
	// for the registrant.
	reply := command.ECRConfirmed(login, ecr)
	switch {
	case step.holds:
		reply += command.ECRWritten()
	case step.theirs || report.Listed():
		// Why it is somebody else's: commits on the branch, say.
		if step.theirs && step.line != "" {
			reply += "\n" + step.line + "\n"
		}
		reply += command.ECRByHand()
	case step.failed:
		reply += command.ECRNotWritten()
	default:
		reply += command.ECRLater()
	}
	return said(reply)
}
