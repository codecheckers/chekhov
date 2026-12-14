package bot

import (
	"context"
	"slices"
	"strings"

	"github.com/codecheckers/chekhov/internal/check"
	"github.com/codecheckers/chekhov/internal/command"
	"github.com/codecheckers/chekhov/internal/followup"
)

// Saying that a check has no certificate identifier reserved, in the commands
// the registry marks WarnsUnreserved (codecheckers/register#231).
//
// A warning and never a refusal: those commands are how a check is prepared,
// before it starts, and reserving stays an editor's `certificate set` - the
// bot takes no number from a file the codechecker wrote.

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
	if s.Checks == nil || event.Issue <= 0 {
		return ""
	}
	reading, err := s.checks(event).Read(ctx, event.Repository, event.Issue)
	if err != nil || reading.Tampered != nil {
		return ""
	}
	issue, err := s.issue(ctx, event)
	if err != nil || issue.Closed || s.heldCertificate(reading.Record, issue.Title, issue.Labels) != "" {
		return ""
	}

	// The check's own repository, never one the command names: the note is
	// about what this check has reserved.
	target := s.targetFor(nil, reading.Record, services)
	if target == "" {
		target = repositoryLine(whatTheBotKnows{issue: issue, labelsRead: true}, services).Value
	}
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
	if configured == "" && !row && reading.Record.AssignedCodechecker == "" &&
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
