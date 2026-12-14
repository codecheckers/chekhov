package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/codecheckers/chekhov/internal/check"
	"github.com/codecheckers/chekhov/internal/command"
	"github.com/codecheckers/chekhov/internal/github"
	"github.com/codecheckers/chekhov/internal/people"
	"github.com/codecheckers/chekhov/internal/rules"
)

// `certificate next` and `certificate set` (#20).
//
// An identifier is claimed in two places: a row of register.csv once the
// certificate is published, and before that the title of an issue labelled
// `id assigned`. Either alone misses identifiers - register.csv the checks in
// progress, the issues every identifier given out before the label existed -
// so both are read, the way the launch-pad reads the issues and an editor
// reads both.

// Claims is what `certificate next` needs of GitHub: every issue, to see
// which identifiers are claimed. Reading only, so the command line preview
// can answer it too.
type Claims interface {
	AllIssues(ctx context.Context, repository string) ([]github.Issue, error)
}

// Reserving is what `certificate set` needs on top: the two writes that put
// an identifier on this check where people and the launch-pad look. A reply
// path without them - the preview - reads the claims and reserves nothing.
type Reserving interface {
	Claims
	AddLabel(ctx context.Context, repository string, issue int, label string) error
	SetTitle(ctx context.Context, repository string, issue int, title string) error
}

var _ Reserving = (*github.Client)(nil)

// certificate says which identifier this check holds, from its record: the
// line `roles` shows among the roles, as a command of its own (#56).
func (s *Server) certificate(ctx context.Context, event mention, parsed command.Command) string {
	if len(parsed.Args) > 0 {
		return usage(command.Certificate)
	}
	if reply, ok := s.noCheck(event, "the certificate of a check"); !ok {
		return reply
	}
	reading, err := s.checks(event).Read(ctx, event.Repository, event.Issue)
	if err != nil {
		return fmt.Sprintf("I could not read the record of this check: %s\n", err)
	}
	return command.CertificateReply(reading.Record.Holders().Certificate, provenanceOf(reading))
}

// usage is the answer to a command given words it does not take, from the
// registry, so that it cannot drift from the listing.
func usage(name command.Name) string { return usageOf(name) + "\n" }

// usageOf is the same without the line's end, for a reply that says more
// about the words it wants.
func usageOf(name command.Name) string {
	definition, _ := command.Lookup(string(name))
	return fmt.Sprintf("Usage: `%s %s`", command.Bot, definition.Usage)
}

// nextCertificate says which identifier comes next.
func (s *Server) nextCertificate(ctx context.Context, parsed command.Command, services *check.Services) string {
	if len(parsed.Args) > 0 {
		return usage(command.CertificateNext)
	}
	claims, issues, err := s.claims(ctx, services)
	if err != nil {
		return err.Error() + "\n"
	}
	label := s.Settings.IDAssignedLabel()
	next, highest, found := check.NextCertificate(services.Today().Year(), claims)
	return command.NextCertificateReply(next, claimed(highest, found), label, unlabelled(issues, label))
}

// setCertificate reserves an identifier for this check: in the record, in the
// title, and with the label.
func (s *Server) setCertificate(ctx context.Context, event mention, parsed command.Command,
	services *check.Services) string {
	if reply, ok := s.noCheck(event, "a certificate identifier"); !ok {
		return reply
	}
	id, anyway, err := setArguments(parsed.Args)
	if err != nil {
		return fmt.Sprintf("%s\n\n%s", err, usage(command.CertificateSet))
	}

	// From reading the claims to writing this check's, nobody else may
	// reserve: two editors a few seconds apart would otherwise both be handed
	// the same next number. Update's lock covers one issue, and this is about
	// all of them. One deployment answers one register, so an in-process lock
	// is the whole of the problem, as it is for the record.
	s.reserving.Lock()
	defer s.reserving.Unlock()

	writer, ok := s.Replies.(Reserving)
	if !ok {
		return "I cannot change an issue from here, so I reserve nothing: " +
			"ask me on the checks issue.\n"
	}
	claims, issues, err := s.claims(ctx, services)
	if err != nil {
		return err.Error() + "\n"
	}

	// This check's own title does not take its identifier from it: setting
	// the identifier it already has is not a conflict, and a change is
	// measured against everybody else's.
	var this github.Issue
	for _, issue := range issues {
		if issue.Number == event.Issue {
			this = issue
			break
		}
	}
	if this.Number == 0 {
		// Not a check of this register at all - a pull request, or an issue
		// opened since the list was read. The title is about to be rewritten
		// from it, so an empty one is not a title to start from.
		return fmt.Sprintf("I could not find #%d among the issues of the register.\n", event.Issue)
	}
	others := make([]check.Claim, 0, len(claims))
	for _, claim := range claims {
		if claim.Issue != event.Issue {
			others = append(others, claim)
		}
	}

	// What this check holds already: the record, or before the bot kept one,
	// a labelled title. Without an identifier the command keeps it - it is
	// how an editor has the bot record a number given by hand, or put back a
	// label somebody removed - rather than moving the check to a new one.
	reading, err := s.checks(event).Read(ctx, event.Repository, event.Issue)
	if err != nil {
		return fmt.Sprintf("I could not read the record of this check: %s\n", err)
	}
	held := s.heldCertificate(reading.Record, this.Title, this.Labels)
	label := s.Settings.IDAssignedLabel()
	if id == "" {
		id = held
	}
	year := services.Today().Year()
	if id == "" {
		id, _, _ = check.NextCertificate(year, others)
	}
	if claim, taken := check.CertificateTaken(id, others); taken {
		return command.CertificateTakenReply(*claimed(claim, true), ruleNote("CC-REG-001"))
	}
	set := command.CertificateReserved{ID: id, Label: label}
	// The sequence is asked about once, when the number is chosen; the one the
	// check already holds is not a new decision.
	if id != held {
		// A year that has not started is never a gap somebody meant, so there
		// is no `anyway` for it.
		if check.CertificateInFuture(id, year) {
			return command.CertificateFutureReply(id, year, ruleNote("CC-REG-002"))
		}
		if previous, gap, found := check.CertificateJump(id, others); gap > check.MaxCertificateJump {
			jump := command.JumpSentence(gap, claimed(previous, found))
			if !anyway {
				return command.CertificateJumpReply(id, jump, ruleNote("CC-REG-002"))
			}
			set.Forced = jump
		}
	}

	_, err = s.checks(event).Update(ctx, event.Repository, event.Issue,
		func(record people.Record) (people.Record, error) {
			if record.Certificate == id {
				return record, people.ErrUnchanged
			}
			set.Previous, record.Certificate = record.Certificate, id
			return record, nil
		})
	switch {
	case errors.Is(err, people.ErrUnchanged):
		// Nothing to record, but the title and the label are still put right:
		// somebody may have edited one away since.
		set.Unchanged = true
	case errors.Is(err, people.ErrTampered):
		return tamperedReply(err)
	case err != nil:
		return command.NotDone("record the identifier", whyNot(err)) + "\n"
	}
	if set.Previous == "" && !set.Unchanged {
		// Set by hand before the bot kept a record: the title is where it was.
		if titled, ok := check.TitleCertificate(this.Title); ok && titled != id {
			set.Previous = titled
		}
	}

	s.putOnIssue(ctx, writer, event, this, &set)
	return command.CertificateReservedReply(set, event.Author, time.Now())
}

// putOnIssue writes the identifier into the title and adds the label, where
// either is missing. A failure is reported as not done rather than undoing
// the record, which is what the bot reads; the title and the label are for
// people and the launch-pad, and anybody can put them right - and it is said
// in the same words the workflow commands use, through labelFailure.
func (s *Server) putOnIssue(ctx context.Context, writer Reserving, event mention,
	this github.Issue, set *command.CertificateReserved) {
	if title := check.TitleWithCertificate(this.Title, set.ID); title != this.Title {
		if err := writer.SetTitle(ctx, event.Repository, event.Issue, title); err != nil {
			s.Logger.Warn("the identifier could not be put in the title", "repository", event.Repository, "issue", event.Issue, "error", err)
			set.TitleWhy = whyNot(err)
		} else {
			set.Title = title
		}
	}
	if !command.HasLabel(this.Labels, set.Label) {
		err := writer.AddLabel(ctx, event.Repository, event.Issue, set.Label)
		set.LabelWhy = s.labelFailure(err, event, set.Label, true)
		set.Labelled = set.LabelWhy == ""
	}
}

// claims reads every identifier the register and its issues hold, and the
// issues themselves. Either source unread is a refusal, never a guess: an
// identifier proposed from half the claims is how two checks get one.
func (s *Server) claims(ctx context.Context, services *check.Services) ([]check.Claim, []github.Issue, error) {
	label := s.Settings.IDAssignedLabel()
	if label == "" {
		return nil, nil, errors.New("The settings name no `labels.id_assigned`, so I cannot tell " +
			"which issues hold an identifier.")
	}
	register, ok := s.Replies.(Claims)
	if !ok {
		return nil, nil, errors.New("I cannot read the issues of the register here, " +
			"and `register.csv` alone does not know the identifiers reserved on checks in progress.")
	}
	claims, err := services.Certificates()
	if err != nil {
		return nil, nil, fmt.Errorf(
			"I could not read `register.csv`, so I cannot tell which identifiers are taken: %w", err)
	}
	issues, err := register.AllIssues(ctx, s.Settings.TargetRepository())
	if err != nil {
		return nil, nil, fmt.Errorf(
			"I could not read the issues, so I cannot tell which identifiers are taken: %w", err)
	}
	for _, issue := range issues {
		if !command.HasLabel(issue.Labels, label) {
			continue
		}
		for _, id := range check.TitleCertificates(issue.Title) {
			claims = append(claims, check.Claim{ID: id, Issue: issue.Number})
		}
	}
	return claims, issues, nil
}

// unlabelled is the open issues whose titles carry identifiers that were not
// counted, for want of the label.
func unlabelled(issues []github.Issue, label string) []command.Unlabelled {
	var found []command.Unlabelled
	for _, issue := range issues {
		if issue.Closed || command.HasLabel(issue.Labels, label) {
			continue
		}
		if ids := check.TitleMentions(issue.Title); len(ids) > 0 {
			found = append(found, command.Unlabelled{Issue: issue.Number, IDs: ids})
		}
	}
	return found
}

// setArguments reads `[YYYY-NNN] [anyway]`.
func setArguments(args []string) (id string, anyway bool, err error) {
	for _, arg := range args {
		switch {
		case strings.EqualFold(arg, "anyway") && !anyway:
			anyway = true
		case check.IsCertificateID(arg) && id == "":
			id = arg
		default:
			return "", false, fmt.Errorf("%s is not a certificate identifier of the form YYYY-NNN.",
				command.Code(arg))
		}
	}
	return id, anyway, nil
}

// claimed is a claim as a reply names it, nil when there is none.
func claimed(claim check.Claim, found bool) *command.Held {
	if !found {
		return nil
	}
	return &command.Held{ID: claim.ID, Issue: claim.Issue}
}

// ruleNote names a rule a refusal is about, with the symbol of its severity
// and its description, from the newest catalogue: a severity comes from the
// rule file, never from the code.
func ruleNote(id string) string {
	rule, err := rules.Get(id, rules.Newest())
	if err != nil {
		return command.RuleNote(check.Symbol(check.OutcomeError), id, "")
	}
	return command.RuleNote(check.Symbol(check.Outcome(rule.Severity)), id, rule.Description)
}

// heldCertificate is the identifier a check holds, empty when it holds none:
// the record's, or else the one in the title of an issue labelled `id
// assigned`, which is how one given out by hand is claimed.
func (s *Server) heldCertificate(record people.Record, title string, labels []string) string {
	if record.Certificate != "" {
		return record.Certificate
	}
	if titled, ok := check.TitleCertificate(title); ok && command.HasLabel(labels, s.Settings.IDAssignedLabel()) {
		return titled
	}
	return ""
}
