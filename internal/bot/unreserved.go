package bot

import (
	"context"
	"slices"
	"strings"

	"github.com/codecheckers/chekhov/internal/check"
	"github.com/codecheckers/chekhov/internal/command"
	"github.com/codecheckers/chekhov/internal/followup"
	"github.com/codecheckers/chekhov/internal/github"
	"github.com/codecheckers/chekhov/internal/people"
)

// Saying that a check has no certificate identifier reserved, in the commands
// the registry marks WarnsUnreserved (codecheckers/register#231).
//
// A warning and never a refusal: those commands are how a check is prepared,
// before it starts, and reserving stays an editor's `certificate set` - the
// bot takes no number from a file the codechecker wrote.

// ownCheck is the record and the issue of the check a command is about, and
// whether both could be read and trusted: no store, an unreadable or edited
// record and an unreadable issue are all a no, because nothing can be said
// about a check that cannot be seen.
func (s *Server) ownCheck(ctx context.Context, event mention) (people.Record, github.Issue, bool) {
	if s.Checks == nil || event.Issue <= 0 {
		return people.Record{}, github.Issue{}, false
	}
	reading, err := s.checks(event).Read(ctx, event.Repository, event.Issue)
	if err != nil || reading.Tampered != nil {
		return people.Record{}, github.Issue{}, false
	}
	issue, err := s.issue(ctx, event)
	return reading.Record, issue, err == nil
}

// unreservedNote is the warning, empty when there is nothing to say: the check
// has its identifier or is closed, nothing yet asks for one, or the record or
// the issue could not be read, which is not the same as nothing reserved.
//
// Something asks for one when `codecheck.yml` already names it, when the
// command builds the register row, or when the check is under way - it has a
// codechecker, or one is being invited. A check waiting in the queue has
// neither and is left alone.
//
// follow is what the command's own reply leaves outstanding, which is not in
// the thread yet.
func (s *Server) unreservedNote(ctx context.Context, event mention, parsed command.Command,
	follow *followup.Record, services *check.Services) string {
	record, issue, ok := s.ownCheck(ctx, event)
	if !ok || issue.Closed || s.heldCertificate(record, issue.Title, issue.Labels) != "" {
		return ""
	}

	// The check's own repository, never one the command names: the note is
	// about what this check has reserved.
	target := s.ownRepository(record, issue, services)
	configured := ""
	if target != "" {
		// A configuration that cannot be read names nothing: the commands
		// that are about reading it say why.
		if read, err := s.read(target, services); err == nil {
			if id := strings.TrimSpace(read.Config.Certificate); check.IsCertificateID(id) {
				configured = id
			}
		}
	}

	row := parsed.Name == command.CheckRegister || parsed.Name == command.Register
	if configured == "" && !row && record.AssignedCodechecker == "" &&
		!s.codecheckerAsked(ctx, event, follow) {
		return ""
	}
	return command.UnreservedNote(configured)
}

// codecheckerAsked is whether the owners are being asked to invite this
// check's codechecker.
func (s *Server) codecheckerAsked(ctx context.Context, event mention, follow *followup.Record) bool {
	var asked []followup.Record
	if reader, ok := s.Replies.(Reader); ok {
		asked = s.threadOf(ctx, reader, event).outstanding()
	}
	if follow != nil {
		asked = append(asked, *follow)
	}
	return slices.ContainsFunc(asked, func(record followup.Record) bool {
		return record.Kind == followup.KindOrganisation &&
			record.Role == string(command.RoleAssignedCodechecker)
	})
}

// ownRepository is the repository this check's configuration is read from: the
// one an editor recorded for it, or else the Repository line of its issue.
// Never one a command names, which need not be this check's.
func (s *Server) ownRepository(record people.Record, issue github.Issue, services *check.Services) string {
	if target := s.targetFor(nil, record, services); target != "" {
		return target
	}
	return repositoryLine(whatTheBotKnows{issue: issue, labelsRead: true}, services).Value
}

// readFor reads a configuration for a command about a check, and tells the
// rules which identifier the check has reserved when the configuration is the
// check's own: what CC-CFG-034 compares the file with. The identifier of a
// repository that is not this check's is not something this check reserved.
func (s *Server) readFor(ctx context.Context, event mention, target string,
	services *check.Services) (check.Context, error) {
	configuration, err := s.read(target, services)
	if err != nil {
		return configuration, err
	}
	if record, issue, ok := s.ownCheck(ctx, event); ok {
		if own := s.ownRepository(record, issue, services); own != "" && sameRepository(own, target, services) {
			configuration.Reserved = s.heldCertificate(record, issue.Title, issue.Labels)
		}
	}
	return configuration, nil
}

// sameRepository is whether two targets, however they were written, name one
// repository and one directory in it.
func sameRepository(a, b string, services *check.Services) bool {
	first, err := check.ResolveTarget(a, services)
	if err != nil {
		return false
	}
	second, err := check.ResolveTarget(b, services)
	return err == nil && strings.EqualFold(first.String(), second.String())
}
