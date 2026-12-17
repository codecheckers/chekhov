package bot

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/codecheckers/chekhov/internal/command"
	"github.com/codecheckers/chekhov/internal/github"
	"github.com/codecheckers/chekhov/internal/registration"
)

// Pull requests on the codechecker lists: one comment saying what the new and
// changed rows still need, rewritten on every push.
//
// Nobody asks for it, so the gate has no say, and there is nothing to gate:
// the files are read as data and the answer is the same whoever pushed. The
// bot's own pull requests are answered too - `include` puts up a row whose
// early-career date an editor still has to source.

// listsCheckMarker opens the bot's comment, and is how it is found again.
const listsCheckMarker = "<!-- chekhov:lists-check -->"

// PullReading is the part of the lists' reply path that reads a pull request
// and keeps a comment on it up to date.
type PullReading interface {
	PullRequestFiles(ctx context.Context, repository string, number int, paths []string) (github.PullChange, error)
	Comments(ctx context.Context, repository string, issue int) ([]github.Comment, error)
	EditReply(ctx context.Context, repository string, comment int64, body string) error
}

var _ PullReading = (*github.Client)(nil)

// pullChanged takes a delivery about a pull request, which only the lists
// have anything to say about.
func (s *Server) pullChanged(w http.ResponseWriter, event mention) {
	reader, ok := s.Lists.(PullReading)
	if !ok || !s.onLists(event) || event.Issue <= 0 {
		s.Logger.Warn("a pull request was not looked at", "repository", event.Repository, "issue", event.Issue,
			"reason", "not a pull request on lists I read")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.WriteHeader(http.StatusAccepted)
	go s.checkListPull(reader, event)
}

// checkListPull reads the lists as the pull request has them and says what
// its rows need. One at a time for each pull request, each reading its head
// afresh: two pushes in a row end in one comment, about the newer.
func (s *Server) checkListPull(reader PullReading, event mention) {
	defer func() {
		if s.done != nil {
			s.done <- struct{}{}
		}
	}()
	defer s.recoverBackground(fmt.Sprintf("Checking the pull request %s panicked.", event.check()))
	lock, _ := s.pulls.LoadOrStore(event.Issue, &sync.Mutex{})
	one := lock.(*sync.Mutex)
	one.Lock()
	defer one.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	err := s.commentOnListPull(ctx, reader, event)
	if err == nil {
		return
	}
	s.Logger.Error("a pull request on the lists was not checked", "repository", event.Repository,
		"issue", event.Issue, "error", err)
	// An earlier verdict must not read as one about this push.
	ctx, cancel = commentContext(ctx)
	defer cancel()
	own, unread := s.ownListsComment(ctx, reader, event)
	if unread == nil && own != 0 {
		unread = reader.EditReply(ctx, event.Repository, own, listsCheckMarker+"\n"+command.ListsPullUnread(whyNot(err)))
	}
	if unread != nil {
		s.Logger.Error("an earlier verdict on a pull request stays", "repository", event.Repository,
			"issue", event.Issue, "error", unread)
	}
}

func (s *Server) commentOnListPull(ctx context.Context, reader PullReading, event mention) error {
	change, err := reader.PullRequestFiles(ctx, event.Repository, event.Issue, registration.ListNames)
	if err != nil {
		return err
	}
	if !change.Open {
		return nil
	}
	services := s.Services.Fresh()
	reports := registration.CheckLists(ctx, change.Head, change.Base,
		registration.ListWorld{ORCID: services.ORCIDProfile, Login: services.GitHubLogin})

	// The lookups may have used up the time; saying what they found may not.
	ctx, cancel := commentContext(ctx)
	defer cancel()
	own, err := s.ownListsComment(ctx, reader, event)
	if err != nil {
		return err
	}
	// Without an earlier comment there is nothing to say of a pull request that
	// touches no list - a list wrong on the default branch already is not its
	// doing - or no row. With one, it is rewritten whatever is left.
	if own == 0 && (maps.Equal(change.Head, change.Base) ||
		registration.CheckedRows(reports) == 0 && registration.Passes(reports)) {
		return nil
	}
	// The marker goes on after defusing, which would otherwise escape it.
	body := listsCheckMarker + "\n" + command.Defuse(command.ListsPullComment(reports))
	if own != 0 {
		return reader.EditReply(ctx, event.Repository, own, body)
	}
	_, err = s.Lists.Comment(ctx, event.Repository, event.Issue, body)
	return err
}

// commentContext is time of its own for the comment.
func commentContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
}

// ownListsComment is the bot's comment about the rows on a pull request, 0 for
// none yet.
func (s *Server) ownListsComment(ctx context.Context, reader PullReading, event mention) (int64, error) {
	comments, err := reader.Comments(ctx, event.Repository, event.Issue)
	if err != nil {
		return 0, err
	}
	for _, comment := range comments {
		if strings.EqualFold(comment.Author, s.Settings.BotUser()) && strings.HasPrefix(comment.Body, listsCheckMarker) {
			return comment.ID, nil
		}
	}
	return 0, nil
}
