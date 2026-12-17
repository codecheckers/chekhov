package bot

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"os"
	"runtime/debug"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/codecheckers/chekhov/config"
	"github.com/codecheckers/chekhov/internal/announce"
	"github.com/codecheckers/chekhov/internal/check"
	"github.com/codecheckers/chekhov/internal/command"
	"github.com/codecheckers/chekhov/internal/followup"
	"github.com/codecheckers/chekhov/internal/github"
	"github.com/codecheckers/chekhov/internal/logbook"
	"github.com/codecheckers/chekhov/internal/mastodon"
	"github.com/codecheckers/chekhov/internal/people"
	"github.com/codecheckers/chekhov/internal/rules"
	"github.com/codecheckers/chekhov/internal/safe"
)

// commandTimeout bounds one command. GitHub gives a webhook 10 seconds to be
// answered, which is why the work happens after the answer; a check that asks
// Crossref and Zenodo can take a minute, and one that hangs must not pile up.
const commandTimeout = 5 * time.Minute

// timeoutFor is how long one command may take. `check links` asks every link
// around a check, with no cap on how many, and says so in the thread while it
// works - so it gets longer than a command that answers in one go, and a link
// it did not reach in that time is reported as not checked.
func timeoutFor(parsed command.Command) time.Duration {
	if parsed.Name == command.Check {
		if part, _ := checkArguments(parsed); part == check.AboutLinks {
			return linksTimeout
		}
	}
	return commandTimeout
}

// reportTimeout bounds the apology for a panic and its report on the admin
// issue. They wait in the same queue as every other write, so the bound has to
// outlast a queue held by a rate limit - two minutes at most, see httpretry -
// or the one report of a panic would be the write that is dropped.
const reportTimeout = 3 * time.Minute

// Poster is the part of the reply path the bot needs, so a test can watch what
// would be posted without a server.
type Poster interface {
	Comment(ctx context.Context, repository string, issue int, body string) (int64, error)
}

// Assigner is the part of the reply path that keeps the issue's assignee in
// step with the assigned codechecker. A Poster that cannot assign - the test
// recorder, or a preview - simply does not, and the reply says so.
type Assigner interface {
	Assign(ctx context.Context, repository string, issue int, handle string) ([]string, error)
	Unassign(ctx context.Context, repository string, issue int, handle string) error
}

// Toots is the part of the Mastodon client announcing and following need, so
// a test can watch what would be tooted, followed or listed without an
// instance.
type Toots interface {
	Post(ctx context.Context, status mastodon.Status) (mastodon.Posted, error)
	PostDirect(ctx context.Context, text, idempotencyKey string) (mastodon.Posted, error)
	UploadMedia(ctx context.Context, name, mimeType string, content []byte, description string) (string, error)
	RecentStatuses(ctx context.Context, limit int) ([]mastodon.Posted, error)
	Limits(ctx context.Context) (mastodon.Limits, error)
	VerifyAccount(ctx context.Context) error
	ResolveAccount(ctx context.Context, handle string) (mastodon.Account, error)
	Relationships(ctx context.Context, accountIDs []string) ([]mastodon.Relationship, error)
	Follow(ctx context.Context, accountID string) error
	Collections(ctx context.Context) ([]mastodon.Collection, error)
	GetCollection(ctx context.Context, id string) (mastodon.Collection, error)
	CreateCollection(ctx context.Context, name, description string) (mastodon.Collection, error)
	AddCollectionItem(ctx context.Context, collectionID, accountID string) (mastodon.CollectionItem, error)
	RemoveCollectionItem(ctx context.Context, collectionID, itemID string) error
}

// Server is the whole bot: one webhook endpoint, one health endpoint, no state.
type Server struct {
	Settings *config.Settings
	Secret   string
	Replies  Poster
	// Lists is where the bot answers on the codechecker lists, a client that
	// writes there and nowhere else; nil when this deployment does not work
	// on them, and then nothing there is answered. See lists.go.
	Lists      Poster
	Deployment command.Deployment
	Logger     *slog.Logger

	// Services lets the check command reach Crossref, ORCID, Zenodo and the
	// register. Nil keeps the bot offline, which is how the tests run it.
	Services *check.Services

	// Toots is where announcements are posted. Nil means announcing is
	// switched off for this deployment: the preview still works, confirm
	// does not.
	Toots Toots

	// Teams is who holds the standing roles, as the organisation maintains
	// them. Nil means nobody does: a deployment that cannot read the teams
	// refuses the editor commands rather than opening them to everyone.
	Teams *people.Teams

	// Log is what the bot has logged recently, and logSink where an error is
	// reported: the private log repository (#73). Both nil when the
	// deployment has none, and then the log is the platform's alone.
	Log     *logbook.Buffer
	logSink *fatalSink
	// logWriting is held by `log` from finding a standing issue to writing
	// on it, and logIssues is what it found, by title; see logcommand.go.
	logWriting sync.Mutex
	logIssues  map[string]github.Issue

	// Checks is the per-check roles, kept in each issue's own bot-owned
	// comment. Nil means the bot cannot read or record them, and says so
	// rather than pretending a check has none.
	Checks *people.Checks

	// turningAway holds who is being told they may not ask, from the look
	// whether they were told to the telling; see turnAway.
	turningAway sync.Map

	// LocalPaths allows a command to name a file on this machine. It is off
	// for a deployment on purpose: a path in a comment is written by anyone on
	// the internet, and the bot's disk is none of their business. The command
	// line preview turns it on, because there the path is the user's own.
	LocalPaths bool

	// sweeps is what the nightly walk of the register has found in this
	// process, for GET /nudges. In memory on purpose: a bot with no database
	// restarts its ticker with itself, and the endpoint says so.
	sweeps *sweeps

	// sweeping is held by the walk of the register, so that the nightly one
	// and an editor's `nudge` cannot both act on the same record.
	sweeping sync.Mutex

	// reserving is held by `certificate set` from reading which identifiers
	// are claimed to writing this check's, so two at once cannot pick one.
	reserving sync.Mutex

	// role is the account's role on the register as the startup check found
	// it, for /healthz in development. See checkRole.
	role roleState

	// done is closed when a background command finishes, for the tests.
	done chan struct{}

	// pulls holds a lock for each pull request being checked, so that two
	// pushes to one end in one comment.
	pulls sync.Map

	// reporting counts the reports of a panic still being posted on the
	// admin issue, for the tests.
	reporting sync.WaitGroup
}

// New builds a server from the settings and a reply path.
func New(settings *config.Settings, secret string, replies Poster, deployment command.Deployment) *Server {
	return &Server{
		Settings:   settings,
		Secret:     secret,
		Replies:    replies,
		Deployment: deployment,
		Logger:     slog.Default(),
		sweeps:     &sweeps{started: time.Now().UTC()},
	}
}

// Handler is the bot's HTTP surface.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /dispatch", s.dispatch)
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /nudges", s.nudgeState)
	mux.HandleFunc("GET "+command.HelpPath, s.help)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://github.com/codecheckers/chekhov", http.StatusFound)
	})
	return mux
}

// help serves the commands as a web page.
func (s *Server) help(w http.ResponseWriter, _ *http.Request) {
	page, err := command.HelpPage(s.Deployment)
	if err != nil {
		s.Logger.Error("the help page could not be rendered", "error", err)
		http.Error(w, "the help page could not be rendered", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(page)
}

// dispatch receives a webhook delivery.
//
// The order matters: verify, then read. A delivery that is not signed by the
// secret is not the bot's business, and its body is not parsed at all.
func (s *Server) dispatch(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		http.Error(w, "could not read the delivery", http.StatusBadRequest)
		return
	}

	if err := verifySignature(s.Secret, r.Header.Get("X-Hub-Signature-256"), body); err != nil {
		s.Logger.Warn("a delivery was refused", "delivery", r.Header.Get("X-GitHub-Delivery"), "error", err)
		http.Error(w, "signature check failed", http.StatusUnauthorized)
		return
	}

	eventType := r.Header.Get("X-GitHub-Event")
	event, handled, err := parseEvent(eventType, body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !handled {
		// Not an error: GitHub sends a ping on setup, and whatever else the
		// webhook is subscribed to.
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if event.PullChanged {
		s.pullChanged(w, event)
		return
	}

	if reason := s.refuse(event); reason != "" {
		s.Logger.Warn("a delivery was not acted on", "reason", reason,
			"repository", event.Repository, "issue", event.Issue, "author", event.Author)
		w.WriteHeader(http.StatusNoContent)
		return
	}

	commands := command.Split(event.Body)
	if len(commands) == 0 && s.registrationOpened(event) {
		// A registration is answered unasked, as the first reply to it.
		commands = []command.Command{{Name: command.IncludeCheck, Body: event.Body}}
	}
	if len(commands) == 0 {
		// The common case on a busy issue, and it has to stay cheap and silent.
		w.WriteHeader(http.StatusNoContent)
		return
	}

	// Answer now, work afterwards.
	w.WriteHeader(http.StatusAccepted)
	go s.actEach(event, commands)
}

// actEach runs the commands of one comment, each with the lines under it as
// its body, and each answered in its own reply.
//
// One after another, never side by side: two `assign`s in one comment both
// rewrite the record of the check, and run at once the second would write
// over what the first had just written (register#244). A panic in one is
// caught by act, and the next still runs. At most command.MostCommands, and
// the rest are named in a reply posted before the first is run.
func (s *Server) actEach(event mention, commands []command.Command) {
	// act guards each command; this guards what comes before them, which runs
	// on the goroutine dispatch started and would otherwise end the process.
	defer s.recoverBackground(fmt.Sprintf("Reading a comment on %s panicked before any command was run.", event.check()))
	// A share link first, once for the whole comment: whoever asks, it is
	// deleted, and it is usable until the comment is gone - so not after the
	// questions of who may ask, nor after commands that take minutes, and also
	// when its `check zenodo` is past the most that are run.
	event.linkDealt = s.dealWithShareLink(event, commands)
	// Then once for the comment, before anything it asks is looked at: one
	// answer to somebody turned away, however many commands they gave.
	if !s.admit(event) {
		if s.done != nil {
			s.done <- struct{}{}
		}
		return
	}
	commands, notRun := command.Capped(commands)
	if notRun != "" {
		if event.linkDealt != nil && zenodoAmong(commands) < 0 {
			// No reply of its own is coming to say what became of the link.
			notRun += command.ShareLinkNote(*event.linkDealt)
		}
		ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
		if _, err := s.post(ctx, event, said(notRun)); err != nil {
			s.Logger.Error("the note on commands not run could not be posted", "repository", event.Repository, "issue", event.Issue, "error", err)
		}
		cancel()
	}
	for _, parsed := range commands {
		one := event
		one.Body, one.CommentBody = parsed.Body, event.Body
		s.act(one, parsed)
	}
}

// refuse says why a delivery is not acted on, or returns an empty string.
func (s *Server) refuse(event mention) string {
	switch {
	case s.posterFor(event.Repository) == nil:
		// A misconfigured webhook must not reach the production register.
		return fmt.Sprintf("this bot works on %s", s.worksOn())
	case strings.EqualFold(event.Author, s.Settings.BotUser()):
		// Otherwise a reply is a comment, and a comment gets a reply.
		return "the comment is the bot's own"
	case event.Issue <= 0:
		return "the event names no issue"
	default:
		return ""
	}
}

// act runs one command and posts the answer.
//
// A panic here is a bug in one command, not a reason to take down every other
// command in flight: without recover, Go crashes the whole process, and a
// deployment shared by every codechecker loses whatever else was running.
// A kill from the platform's own memory limit is a different thing entirely -
// an OS signal ends the process before any Go code, recover included, runs -
// and no amount of recovering here changes that; see docs/deployment.md ->
// Memory and codecheckers/chekhov#32. A panic that is caught is reported on
// the admin issue, #38.
func (s *Server) act(event mention, parsed command.Command) {
	defer func() {
		if s.done != nil {
			s.done <- struct{}{}
		}
	}()
	defer s.recoverCommand(event, parsed)

	ctx, cancel := context.WithTimeout(context.Background(), timeoutFor(parsed))
	defer cancel()

	started := time.Now()
	result := s.answer(ctx, event, parsed)
	id, err := s.post(ctx, event, result)
	if err != nil {
		s.Logger.Error("the answer could not be posted", "command", parsed.Name,
			"repository", event.Repository, "issue", event.Issue, "error", err)
		return
	}
	if id == 0 {
		return
	}
	s.Logger.Info("answered", "command", parsed.Name, "repository", event.Repository, "issue", event.Issue,
		"author", event.Author, "comment", id, "took", time.Since(started))
}

// post is how everything the bot says goes out, whether a command asked for it
// or the nightly sweep did.
//
// Everything it says may quote somebody: a command it did not understand, a
// report built from a stranger's codecheck.yml, a toot composed from a
// published record. The records the bot keeps live in comments it wrote, so
// nothing it posts may look like one. Defusing here rather than in each reply
// makes that structural instead of something every new reply has to remember -
// and the record, when there is one, goes on afterwards, by the one piece of
// code that knows it is writing the bot's own rather than quoting somebody's.
//
// A reply whose record cannot be written is not posted at all: posting it
// would say the thing is in hand and leave nothing to chase it with.
func (s *Server) post(ctx context.Context, event mention, result answered) (int64, error) {
	body, err := s.bodyOf(result)
	if err != nil || body == "" {
		return 0, err
	}
	// A staged reply may already be on the issue, and then the last word
	// rewrites it rather than following it with a second comment saying the
	// same thing. The reply itself knows which; see progress.go.
	if result.to != nil {
		// Written first, then asked which comment it went in: write is what
		// sets that on the first post, and Go does not order the two operands
		// of a return against each other.
		err := result.to.write(ctx, body)
		return result.to.comment, err
	}
	return s.posterFor(event.Repository).Comment(ctx, event.Repository, event.Issue, body)
}

// bodyOf is what actually goes on the issue: the reply defused, with the
// follow-up record in front of it when there is one.
//
// One function, because there are now two ways a body reaches GitHub - posted
// and rewritten - and the rule that nothing the bot posts may look like a
// record must not be something each of them remembers.
func (s *Server) bodyOf(result answered) (string, error) {
	body := command.Defuse(result.body)
	if body == "" {
		return "", nil
	}
	if result.follow != nil {
		// The record goes on after the reply was defused, and may keep what
		// somebody wrote: no share link's secret in there either.
		record := *result.follow
		record.Note = command.WithoutShareTokens(record.Note)
		block, err := followup.Render(record, s.signer())
		if err != nil {
			return "", fmt.Errorf("the follow-up could not be written, so nothing would chase it: %w", err)
		}
		body = block + body
	}
	return body, nil
}

// signer is the key the bot signs its records with, nil when it has none -
// a deployment without one writes records nothing will trust later, which is
// the same bargain the record of a check makes.
func (s *Server) signer() *people.Signer {
	if s.Checks == nil {
		return nil
	}
	return s.Checks.Signer
}

// recoverCommand catches a panic from one command, so it costs that command's
// answer rather than the process. It logs the full trace, tries to leave a
// word on the issue, and reports the trace on the admin issue; any of these
// can fail without making things worse - and must not panic in turn, or
// reporting the first panic costs the process the second one was meant to
// save.
func (s *Server) recoverCommand(event mention, parsed command.Command) {
	r := recover()
	if r == nil {
		return
	}

	// The report first - logged at once, posted on the admin issue on a
	// goroutine of its own - and then the apology, with its own guard and
	// deadline, so that neither costs the other. The issue goes on the record
	// only on the register: the log repository quotes the records about it,
	// and the lists number their issues too. On the admin issue itself the
	// report is the answer, trace and all.
	onRegister := event.Repository == s.Settings.TargetRepository()
	issue := 0
	if onRegister {
		issue = event.Issue
	}
	s.reportRecovered(r, fmt.Sprintf("`%s %s` panicked on %s, asked by `@%s`.",
		command.Bot, parsed.Name, event.check(), event.Author), issue)
	if onRegister && event.Issue == s.Settings.AdminIssue() {
		return
	}
	s.survive("apologising for the panic", func() {
		ctx, cancel := context.WithTimeout(context.Background(), reportTimeout)
		defer cancel()
		_, _ = s.posterFor(event.Repository).Comment(ctx, event.Repository, event.Issue,
			command.PanicApology(parsed.Name))
	})
}

// Three deferred recovers, and what they share. recoverCommand catches a panic
// from work done for somebody, and apologises to them; recoverBackground
// catches one from work done on a timer, which has nobody to apologise to;
// aside catches one from a goroutine a command started, which recoverCommand
// cannot see. All three hand what they caught to reportRecovered, which logs
// it - and so reports it in the log repository - and posts it on the admin
// issue. survive below is the one exception, and deliberately so: it guards
// the apology and the report themselves, where reporting again would be the
// second panic costing what the first did not; it is safe.Recover, which only
// logs. Goroutines outside this package - in internal/check and
// internal/announce - have no Server, and recover through safe.Go, which logs
// too. See codecheckers/chekhov#38, #50 and #73.

// reportRecovered logs a panic with its trace and reports it on the admin
// issue. It takes the stack itself: a deferred function runs on top of the
// frames that panicked, so what it reads is the trace its caller would have
// passed it. This is the last frame there is, so nothing in it may panic in
// turn - reporting the first panic would cost the process the second one was
// meant to save.
//
// issue is the issue of the command that panicked, 0 for none: the report in
// the log repository quotes what was logged about that issue before the
// panic. The record carries a report id too, which is how the admin issue
// learns which issue in the log repository the report went to.
func (s *Server) reportRecovered(r any, headline string, issue int) {
	defer func() { recover() }()
	trace := string(debug.Stack())
	report := fmt.Sprintf("%016x", rand.Uint64())
	attrs := []any{"what", headline, "panic", r, "stack", trace, reportKey, report}
	if issue > 0 {
		attrs = append(attrs, "repository", s.Settings.TargetRepository(), "issue", issue)
	}
	s.Logger.Error("panicked", attrs...)
	// The admin issue on a goroutine of its own: it waits for the report in
	// the log repository to link it, and whatever panicked - a command's
	// answer, a step of it, the sweep's timer - must not wait for that.
	s.reporting.Add(1)
	go func() {
		defer s.reporting.Done()
		defer safe.Recover("reporting a panic on the admin issue", nil)
		s.reportPanic(headline, r, trace, report)
	}()
}

// linkWait is how long the admin issue waits for the report in the log
// repository, to link it: the report waits its turn in the write queue,
// three seconds apart, behind whatever else is being written.
const linkWait = 30 * time.Second

// recoverBackground is deferred by a goroutine that runs on a timer rather
// than for somebody - the nightly sweep, the team load at startup. There is no
// issue to apologise on, so the admin issue is the only place anyone hears of
// it; what the panic costs is that run and not the process. It is deferred
// directly, because recover only works in the function the panicking one
// deferred.
func (s *Server) recoverBackground(headline string) {
	if r := recover(); r != nil {
		s.reportRecovered(r, headline, 0)
	}
}

// aside runs one of a command's own goroutines, so that a panic in it costs
// the answer rather than the process. recoverCommand cannot catch one: it is
// deferred on the goroutine answering the command, and this runs on another.
// What it catches becomes the error the caller already reports, so the person
// who asked is told that step failed rather than that it found nothing.
//
// The caller's own wait group, because the answer waits for these whatever
// they came to. See codecheckers/chekhov#50.
func (s *Server) aside(wg *sync.WaitGroup, what string, failed *error, f func() error) {
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer func() {
			if r := recover(); r != nil {
				// The caller's own sentence says what it could not do, so
				// this says only that it panicked.
				*failed = safe.ErrPanicked
				s.reportRecovered(r, "A command panicked "+what+".", 0)
			}
		}()
		*failed = f()
	}()
}

// survive runs f, and logs a panic from it rather than passing it on.
func (s *Server) survive(what string, f func()) {
	defer safe.Recover(what, nil)
	f()
}

// maxPanicValue is how much of a panic value the report quotes. A value can
// wrap a whole response body, and the comment is cut at GitHub's limit from
// the end - which would cut the trace, the part worth having.
const maxPanicValue = 4000

// reportPanic posts a panic and its trace on the admin issue, if there is one,
// which is how somebody hears of it without watching the logs. See
// docs/deployment.md -> Watching it, and codecheckers/chekhov#38.
func (s *Server) reportPanic(headline string, r any, trace, report string) {
	admin := mention{Repository: s.Settings.TargetRepository(), Issue: s.Settings.AdminIssue()}
	if admin.Issue == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), reportTimeout)
	defer cancel()
	// The panic value can quote whatever a command was given, so it goes in
	// an indented code block with the trace, which nothing in it can end and
	// where neither a handle nor markdown does anything; post defuses the rest.
	// A carriage return ends a line in markdown as well, so it is indented too.
	value := fmt.Sprint(r)
	if len(value) > maxPanicValue {
		value = strings.ToValidUTF8(value[:maxPanicValue], "") + " … (cut)"
	}
	// The trace names the build's paths, its packages and its line numbers,
	// and in production the target repository is the public register - so it
	// is development's, as every other fact about the machine is, and the log
	// is where production keeps it. The panic value is the finding either
	// way: it is what a command was given, which is on the issue already.
	details, note := value, "\nThe stack trace is in the deployment's log.\n"
	if s.Deployment.Development() {
		details, note = value+"\n\n"+trace, ""
	}
	// With a private log repository, the details go there and nowhere else:
	// the panic value is what a command was given, but the register is public
	// and the log repository is where somebody who may see it looks (#73).
	// The note links the issue the report went to, and says where else to
	// look when it went nowhere. Not once the sink has found the repository
	// public, which it may find out while this waits - asked again after the
	// wait: then nothing went there, and the admin issue says what it always
	// did.
	if s.logSink != nil && !s.logSink.Counts().Refused {
		waiting, stop := context.WithTimeout(ctx, linkWait)
		issue := s.logSink.IssueFor(waiting, report)
		stop()
		if !s.logSink.Counts().Refused {
			details, note = "", command.PanicLoggedNote(s.Settings.LogRepository(), issue)
		}
	}
	body := headline + "\n\n" + note
	if details = strings.TrimRight(details, "\r\n"); details != "" {
		indent := strings.NewReplacer("\r\n", "\n    ", "\r", "\n    ", "\n", "\n    ")
		body = headline + "\n\n    " + indent.Replace(details) + "\n" + note
	}
	if _, err := s.post(ctx, admin, said(body)); err != nil {
		s.Logger.Error("the panic could not be reported on the admin issue",
			"repository", admin.Repository, "issue", admin.Issue, "error", err)
	}
}

// answer produces the reply to one command.
// answered is what a command produced: the body to post, and what the reply
// left outstanding, if anything.
//
// The follow-up travels beside the body rather than inside it because
// command.Defuse escapes "<!--" in everything the bot posts - so that nothing
// it quotes can look like a record - and a marker written into a body would be
// neutralised on the way out. act defuses the body and then writes the record,
// which is the one place that may. See internal/followup.
type answered struct {
	body   string
	follow *followup.Record
	// to is where a staged reply is already being written, nil for the
	// ordinary case. The final body goes to the same comment instead of
	// following it: one comment, not two. See progress.go.
	to *reply
}

// said is an answer with nothing outstanding, which is almost all of them.
func said(body string) answered { return answered{body: body} }

// It decides which roles a command needs and no more: that the author may task
// the bot at all is the gate's, asked once per comment by whoever calls this -
// actEach and Preview. A new way in has to ask it too; see gate.go.
func (s *Server) answer(ctx context.Context, event mention, parsed command.Command) answered {
	// The lists have commands of their own and no check: nothing below
	// applies there. See lists.go.
	if s.onLists(event) {
		return s.answerOnLists(ctx, event, parsed)
	}
	// And the other way round: a command of the lists means nothing on the
	// register, whoever asks, and is pointed there. The registry says which.
	if definition, found := command.Lookup(string(parsed.Name)); found && definition.Lists {
		return said(command.ListsCommandReply(parsed.Name, s.Settings.ListsRepository()))
	}
	// Afresh, and once: within one command the issue cannot change under the
	// bot, and three parts of a command want it - and as many want its
	// comments, the first of them before the command is even allowed to run.
	event.read = s.issueOnce(ctx, event)
	event.comments = s.commentsOnce(event)

	roles := s.standingRoles(ctx, event)
	definition, found := command.Lookup(string(parsed.Name))
	// The per-check roles cost a read of the issue's comments, so they are
	// resolved only for a command that is gated on one. Nothing else - hello,
	// version, a check - is about who somebody is on this check.
	//
	// The same goes for a command that begins others, when the reply offers
	// one gated on them - under the bare name, or as the hint for a typo -
	// so that `check strt` is answered with `start` for the assigned
	// codechecker, whose command it is. A `check` of a repository offers
	// nothing and still reads no record.
	meant, mistyped := misspelt(parsed)
	offers := len(parsed.Args) == 0 || mistyped
	if found && (definition.NeedsCheckRoles() || offers && command.ChildrenNeedCheckRoles(parsed.Name)) {
		roles = s.checkRoles(ctx, event, roles)
	}

	if found && !definition.Permits(roles) {
		return said(definition.Refusal())
	}

	// A second word after a command that begins others may be one of them,
	// mistyped: `certificate nxt`. Asked here, once, for every such command.
	if mistyped {
		return said(mistypedReply(parsed, meant, roles))
	}

	// Every command reads the world afresh. A deployment keeps one Services for
	// its whole life, and a response cached for it would answer a check, or
	// compose an announcement, from what was published hours ago.
	services := s.Services.Fresh()

	answer := s.run(ctx, event, parsed, roles, services)
	if len(parsed.Args) == 0 {
		answer.body += command.MoreUnder(parsed.Name, command.Children(string(parsed.Name), roles))
	}
	// A command whose subject is the state of the check says so when the
	// labels no longer describe it - after it has answered, so that what it
	// just did is part of what is looked at, and in one place, so that a
	// reply carries the note at most once, and only a line pointing at it
	// when the bot's last word already said it. The registry says which
	// commands those are; see internal/command/labels.go.
	if found && definition.WarnsUnreserved {
		answer.body = withNote(answer.body, s.unreservedNote(ctx, event, parsed, answer.follow, services))
	}
	if found && definition.AboutTheCheck {
		note := s.labelNote(ctx, event, services)
		if s.justSaid(ctx, event, note, answer.to) {
			note = command.LabelNoteSaid
		}
		answer.body = withNote(answer.body, note)
	}
	return answer
}

// run is the command itself: one case per entry in the registry.
func (s *Server) run(ctx context.Context, event mention, parsed command.Command,
	roles command.Roles, services *check.Services) answered {
	switch parsed.Name {
	case command.Commands:
		return said(s.Deployment.CommandsReply(roles))
	case command.Hello:
		return said(s.Deployment.HelloReply())
	case command.Thanks:
		return said(command.ThanksReply(rand.IntN))
	case command.Goodbye:
		return said(command.GoodbyeReply())
	case command.Version:
		return said(s.version())
	case command.Log:
		return said(s.writeLog(ctx, event, false))
	case command.LogSweep:
		return said(s.writeLog(ctx, event, true))
	case command.Panic:
		// The value is the bot's own words, never the comment's: what it
		// shows on the admin issue and in the log repository is known.
		panic(fmt.Sprintf("a panic asked for by an editor on %s, to test the error reports (#73)", event.check()))
	case command.Check:
		return s.check(ctx, event, parsed, services)
	case command.CheckReady:
		return s.checkReady(ctx, event, parsed, services)
	case command.CheckZenodo:
		return s.checkZenodo(ctx, event, parsed, services)
	case command.Start:
		return s.checkStart(ctx, event, parsed, services)
	case command.Status:
		return s.status(ctx, event, parsed, services)
	case command.Finish:
		return s.checkFinish(ctx, event, parsed, services)
	case command.Rules:
		return said(s.rules(services))
	case command.Nudge:
		return said(s.nudged(ctx))
	case command.Remind:
		return s.remind(ctx, event, parsed, roles)
	case command.Announce:
		return said(s.announce(ctx, parsed, services))
	case command.Follow:
		return said(s.follow(ctx, parsed, services))
	case command.TeamsRefresh:
		return said(s.refresh(ctx, parsed))
	case command.Assign:
		return s.assign(ctx, event, parsed)
	case command.Invite:
		return s.invite(ctx, event, parsed, false)
	case command.Remove:
		return said(s.remove(ctx, event, parsed))
	case command.ListRoles:
		return said(s.listRoles(ctx, event, roles))
	case command.ListCodecheckers:
		return said(s.codecheckers(services))
	case command.CodecheckersSuggest, command.CodecheckersMatch, command.CodecheckersRandom:
		return said(s.suggestCodecheckers(ctx, event, parsed, services))
	case command.RecordAccept:
		return said(s.accept(ctx, event, parsed))
	case command.Allowlist:
		return said(s.listAllowed(ctx, event, parsed))
	case command.AllowlistAdd:
		return said(s.allow(ctx, event, parsed))
	case command.AllowlistRemove:
		return said(s.disallow(ctx, event, parsed))
	case command.Certificate:
		return said(s.certificate(ctx, event, parsed))
	case command.CertificateNext:
		return said(s.nextCertificate(ctx, parsed, services))
	case command.CertificateSet:
		return said(s.setCertificate(ctx, event, parsed, services))
	case command.Repository:
		return said(s.repository(ctx, event, parsed, services))
	case command.Venue:
		return said(s.venue(ctx, event, parsed, services))
	case command.RepositorySet:
		return said(s.setRepository(ctx, event, parsed, services))
	case command.VenueSet:
		return said(s.setVenue(ctx, event, parsed, services))
	case command.CheckRegister, command.Register:
		return s.registerRow(ctx, event, parsed, services, parsed.Name == command.Register)
	default:
		return said(command.UnknownReply(parsed, roles))
	}
}

// misspelt finds the command a parent's first argument was meant to be, when
// it is a near miss for one: the registry knows the vocabulary, and saying so
// is the whole point of having the registry answer for it.
//
// A word `check` reads as a part of the catalogue - `check certificate`,
// `check repository` - is an argument, not a typo, however close it is to a
// command of its own.
func misspelt(parsed command.Command) (command.Name, bool) {
	if len(parsed.Args) == 0 || !command.IsParent(parsed.Name) {
		return "", false
	}
	if parsed.Name == command.Check && check.IsWord(parsed.Args[0]) {
		return "", false
	}
	if definition, _ := command.Lookup(string(parsed.Name)); definition.TakesProse {
		return "", false
	}
	return command.SuggestSub(parsed.Name, parsed.Args[0])
}

// mistypedReply answers a mistyped subcommand. A command the asker may not run
// is not suggested, as it is not listed - it is absent, not offered - but the
// typo is still not run as though it were an argument.
func mistypedReply(parsed command.Command, meant command.Name, roles command.Roles) string {
	reply := fmt.Sprintf("I do not know `%s %s %s`.", command.Bot, parsed.Name, parsed.Args[0])
	if definition, _ := command.Lookup(string(meant)); definition.Permits(roles) {
		return fmt.Sprintf("%s Did you mean `%s %s`?\n", reply, command.Bot, meant)
	}
	return fmt.Sprintf("%s\n\nType `%s commands` for the list.\n", reply, command.Bot)
}

// TeamsFor is the membership cache, wired the one way. The deployment and the
// command line preview both go through it, so that what a preview answers
// cannot drift from what would be posted.
func TeamsFor(settings *config.Settings, reader people.Reader, logger *slog.Logger) *people.Teams {
	return &people.Teams{
		Reader:       reader,
		Organisation: settings.TeamOrganisation(),
		Logger:       logger,
	}
}

// teamStates is what the cache holds, in the terms a reply speaks: the reply
// bodies know nothing about how membership is fetched.
func teamStates(states []people.State) []command.TeamState {
	reply := make([]command.TeamState, 0, len(states))
	for _, state := range states {
		shown := command.TeamState{Team: state.Team, Members: state.Members,
			Read: state.Fetched, Previous: state.Previous}
		if state.Err != nil {
			shown.Problem = state.Err.Error()
		}
		reply = append(reply, shown)
	}
	return reply
}

// teamState is how old each membership list is, for /healthz in development.
// A cache that stopped refreshing looks exactly like one that is working,
// until somebody is refused.
func (s *Server) teamState() map[string]any {
	now := time.Now()
	state := map[string]any{}
	for _, team := range s.Teams.States(s.Settings.Teams()...) {
		entry := map[string]any{"members": team.Members, "read": "never"}
		if !team.Fetched.IsZero() {
			entry["read"] = team.Fetched.UTC().Format(time.RFC3339)
			entry["age_seconds"] = int(now.Sub(team.Fetched).Seconds())
		}
		if team.Err != nil {
			entry["error"] = team.Err.Error()
		}
		state[team.Team] = entry
	}
	return state
}

// rolesOf is everything the person writing the comment is, on this check.
//
// The standing roles come from the organisation's teams, read through the
// cache, which fails closed: a team that cannot be read has no members, so the
// commands that need it refuse rather than open.
//
// The per-check roles - the assigned codechecker, the authors - are a property
// of this issue and are read from it, which is why this takes the whole
// mention. That store is the next part of codecheckers/chekhov#18; until it
// exists, an editor is an editor and everybody else is whatever the teams say.
func (s *Server) standingRoles(ctx context.Context, event mention) command.Roles {
	var roles command.Roles
	for _, standing := range []command.Role{command.RoleEditor, command.RoleCodechecker} {
		if s.Teams.Has(ctx, s.team(standing), event.Author) {
			roles = roles.With(standing)
		}
	}
	return roles
}

// checkRoles adds what this check gave the author to what the organisation
// already says they are.
//
// A record that cannot be read is not a reason to refuse everything: the
// standing roles still stand, and the command that needs the record says what
// went wrong when it reads it for itself.
func (s *Server) checkRoles(ctx context.Context, event mention, roles command.Roles) command.Roles {
	if event.Issue <= 0 || s.Checks == nil {
		return roles
	}
	record, err := s.trustedRecord(ctx, event)
	if err != nil {
		// The command that needs the record says so.
		s.Logger.Warn("the roles of this check could not be trusted",
			"repository", event.Repository, "issue", event.Issue, "error", err)
		return roles
	}
	for _, role := range record.RolesOf(event.Author) {
		roles = roles.With(role)
	}
	return roles
}

// trustedRecord is the record of a check as far as it may decide anything:
// one that cannot be read, or that somebody edited, grants nothing, since what
// it names may be theirs rather than an editor's.
func (s *Server) trustedRecord(ctx context.Context, event mention) (people.Record, error) {
	reading, err := s.checks(event).Read(ctx, event.Repository, event.Issue)
	if err := errors.Join(err, reading.Tampered); err != nil {
		return people.Record{}, err
	}
	return reading.Record, nil
}

// assign gives somebody a role on this check, and records it in the issue.
func (s *Server) assign(ctx context.Context, event mention, parsed command.Command) answered {
	handle, role, team, err := command.ParseAssignment(parsed.Args)
	if reply, ok := s.recordCommand(event, "the roles of a check", err); !ok {
		return said(reply)
	}
	// An editor may name the team themselves, in either direction; the bot
	// works it out from the check when they do not. Refused here rather than
	// at the request, so that the reply can say what may be named.
	if team != "" {
		// Handed on in the settings' own spelling: the guard at the request
		// compares exactly, so "Codecheckers" accepted here would be refused
		// there, after the role had been recorded.
		canonical, ok := s.Settings.ManagedTeam(team)
		if !ok {
			return said(command.UnmanagedTeamReply(team, s.Settings.ManagedTeams()))
		}
		team = canonical
	}

	// A role a check gives out may still need the person to be something
	// already: only an editor can be the handling editor.
	if required, needs := role.Requires(); needs && !s.Teams.Has(ctx, s.team(required), handle) {
		return said(fmt.Sprintf("`@%s` is not one of the %s, so I cannot make them the %s of this check.\n",
			handle, required.Description(), role))
	}

	// Somebody outside the organisation can hold no role but the author's, and
	// only an owner can invite them in - so the role is not recorded and the
	// owners are asked instead. A question that could not be answered records
	// the role and touches no team; see Server.membership.
	inside, known := s.membership(ctx, handle)
	outside := known && !inside
	if outside && role.NeedsMembership() {
		// Nobody is invited for a role this check cannot give them: an author
		// is on the record without being a member. A record that cannot be
		// trusted says nothing here, and is refused when the role is recorded.
		if record, err := s.trustedRecord(ctx, event); err == nil {
			if _, _, err := record.Grant(role, handle); err != nil && !errors.Is(err, people.ErrUnchanged) {
				return said(recordFailure("the role", err))
			}
		}
		// Where they will end up, worked out once: the reply promises it and
		// the record carries it. The ask carries that record, so that the
		// nightly sweep can finish the job once they have joined.
		destination := s.destination(ctx, event, role, team)
		follow := s.outstanding(event, handle, role, destination)
		if prior, running := s.newestAsk(ctx, event, handle); running && prior.Role == "" {
			// An `invite` asked the owners for them already: they are not
			// notified twice for one person, and the record now carries the
			// role, so that the sweep gives it once they join (#68). It
			// takes over the ask's reminders as well, so the owners are
			// reminded as often as one ask reminds them, not afresh.
			if follow != nil {
				// Who asked stays who asked, so that the reminders reach
				// whom the ask reached (register#243).
				follow.Reminders, follow.Asked, follow.By = prior.Reminders, prior.Asked, prior.By
			}
			return answered{body: command.AssignAskedAlready(handle, role, s.Settings.TeamOrganisation()),
				follow: follow}
		}
		return answered{body: s.outsideReply(ctx, event.Author, handle, role, destination), follow: follow}
	}

	var ended *followup.Record
	if outside {
		// The role lets them ask the bot here, so a mistyped handle that
		// names nobody is caught, as `allowlist add` does.
		if err := s.noAccount(ctx, handle); err != nil {
			return said(command.NotDone(fmt.Sprintf("make them the %s of this check", role), whyNot(err)) + "\n")
		}
		ended = s.endedAsk(ctx, event, handle, role)
	}

	replaced := ""
	_, err = s.checks(event).Update(ctx, event.Repository, event.Issue, func(record people.Record) (people.Record, error) {
		var err error
		record, replaced, err = record.Grant(role, handle)
		return record, err
	})
	switch {
	case errors.Is(err, people.ErrUnchanged):
		// The role was already theirs, which is not the same as there being
		// nothing to do: an editor re-running the command to move somebody
		// into another team means the team, and saying "already" and stopping
		// would silently ignore what they asked for.
		reply := fmt.Sprintf("`@%s` is already the %s of this check.\n", handle, role)
		if role == command.RoleAssignedCodechecker {
			// A codechecker recorded before `assign` took the label off, or
			// a label put back by hand: asking again is how it comes off.
			reply = withNote(reply, s.queueLabel(ctx, event, handle))
		}
		return answered{body: withNote(reply, s.teamNote(ctx, event, handle, role, team, inside)), follow: ended}
	case errors.Is(err, people.ErrTampered):
		return said(tamperedReply(err))
	case err != nil:
		return said(recordFailure("the role", err))
	}

	// The assigned codechecker is also the issue's assignee, so that the role
	// is visible where people look for it rather than only in a comment.
	onTheIssue := ""
	if role == command.RoleAssignedCodechecker {
		onTheIssue = s.codecheckerRecorded(ctx, event, handle, replaced)
	}
	return answered{body: withNote(command.AssignedReply(role, handle, replaced, onTheIssue, event.Author, time.Now()),
		s.teamNote(ctx, event, handle, role, team, inside)), follow: ended}
}

// endedAsk settles an ask to the owners that recording this role leaves
// without a purpose: one for the role itself, since before 0.58.3 an author
// was asked in too (register#204), or for a role that conflicts with it. Nil
// when there is none; `invite`'s ask, for no role, still stands.
func (s *Server) endedAsk(ctx context.Context, event mention, handle string, role command.Role) *followup.Record {
	prior, _ := s.newestAsk(ctx, event, handle)
	wanted := command.Role(prior.Role)
	if _, _, conflicts := (command.Roles{role}).Conflict(wanted); wanted != role && !conflicts {
		return nil
	}
	prior.Settled = true
	return s.followUp(event, prior)
}

// remove takes a role away again.
func (s *Server) remove(ctx context.Context, event mention, parsed command.Command) string {
	handle, role, _, err := command.ParseAssignment(parsed.Args)
	if reply, ok := s.recordCommand(event, "the roles of a check", err); !ok {
		return reply
	}

	_, err = s.checks(event).Update(ctx, event.Repository, event.Issue, func(record people.Record) (people.Record, error) {
		updated, held := record.Revoke(role, handle)
		if !held {
			return record, people.ErrUnchanged
		}
		return updated, nil
	})
	return recordChanged(err, "the removal", func(changed bool) string {
		onTheIssue := ""
		if changed && role == command.RoleAssignedCodechecker {
			unassigned := ""
			if why := s.unassign(ctx, event, handle); why != "" {
				unassigned = command.UnassignFailed(handle, why)
			}
			// Nobody is doing it now, so it is back in the queue.
			onTheIssue = paragraphs(unassigned, s.queueLabel(ctx, event, ""))
		}
		return command.RemovedReply(role, handle, changed, onTheIssue, event.Author, time.Now())
	})
}

// recordChanged is the answer to a change of the record that takes something
// away or adds to a list: reply says what happened, or that there was nothing
// to do.
func recordChanged(err error, what string, reply func(changed bool) string) string {
	switch {
	case errors.Is(err, people.ErrUnchanged):
		return reply(false)
	case errors.Is(err, people.ErrTampered):
		return tamperedReply(err)
	case err != nil:
		return recordFailure(what, err)
	}
	return reply(true)
}

// recordCommand is the two things every command that changes the record needs
// before it starts: somewhere to keep what it changes, which what names, and
// arguments that made sense.
func (s *Server) recordCommand(event mention, what string, err error) (string, bool) {
	if reply, ok := s.noCheck(event, what); !ok {
		return reply, false
	}
	if err != nil {
		return fmt.Sprintf("%s\n", err), false
	}
	return "", true
}

// listRoles says who holds which role on this check.
func (s *Server) listRoles(ctx context.Context, event mention, roles command.Roles) string {
	if reply, ok := s.noCheck(event, "the roles of a check"); !ok {
		return reply
	}
	reading, err := s.checks(event).Read(ctx, event.Repository, event.Issue)
	if err != nil {
		return fmt.Sprintf("I could not read the roles of this check: %s\n", err)
	}
	for _, role := range reading.Record.RolesOf(event.Author) {
		roles = roles.With(role)
	}
	// Shown even when the record cannot be trusted: hiding what it says helps
	// nobody, and this reply is where an editor finds out it was edited.
	return command.RolesReply(reading.Record.Holders(), command.Teams{
		Editors:      s.Settings.EditorsTeam(),
		Codecheckers: s.Settings.CodecheckersTeam(),
	}, roles, provenanceOf(reading))
}

// accept adopts a record the bot did not write, so that work can go on.
func (s *Server) accept(ctx context.Context, event mention, parsed command.Command) string {
	if reply, ok := s.noCheck(event, "the record of a check"); !ok {
		return reply
	}
	// `accept roles`, from before the record held anything else, is an alias
	// in the registry, so anything still after the command is a mistake.
	if len(parsed.Args) > 0 {
		return usage(command.RecordAccept)
	}

	reading, err := s.checks(event).Accept(ctx, event.Repository, event.Issue, event.Author, time.Now())
	switch {
	case errors.Is(err, people.ErrUnchanged):
		return "This record is the one I wrote, so there is nothing to adopt.\n"
	case err != nil:
		return command.NotDone("adopt the record of this check", whyNot(err)) + "\n"
	}
	return command.AcceptedReply(reading.Record.Holders(), event.Author, reading.Signed(), time.Now())
}

// provenanceOf is what a reply says about where a record came from.
func provenanceOf(reading people.Reading) command.Provenance {
	told := command.Provenance{
		Unsigned:   reading.Unsigned,
		AcceptedBy: reading.AcceptedBy, AcceptedAt: reading.AcceptedAt,
	}
	told.Why = people.Why(reading.Tampered)
	return told
}

// tamperedReply says what the bot will not do, and how to get past it.
func tamperedReply(err error) string {
	return command.TamperedNote(people.Why(err))
}

// noCheck refuses the commands that are about one check when there is no
// check to be about: the command line preview has no issue, and a deployment
// without a store cannot record anything.
//
// what is what the command reads or records - "the roles of a check", "a
// certificate identifier" - for the refusal to name.
func (s *Server) noCheck(event mention, what string) (string, bool) {
	switch {
	case event.Issue <= 0:
		return "That belongs to a check: ask me on a checks issue.\n", false
	case s.Checks == nil:
		return fmt.Sprintf("I cannot read or record %s here.\n", what), false
	default:
		return "", true
	}
}

// team is the GitHub team a standing role comes from.
func (s *Server) team(role command.Role) string {
	switch role {
	case command.RoleEditor:
		return s.Settings.EditorsTeam()
	case command.RoleCodechecker:
		return s.Settings.CodecheckersTeam()
	default:
		return ""
	}
}

// codecheckerRecorded is what the issue owes a codechecker the record has just
// gained: they become its assignee, and the check leaves the queue. One place,
// for both ways a codechecker is recorded - `assign`, and the sweep finishing
// an `assign` that waited for them to join - so that neither half is forgotten.
// What comes back is the reply's lines about the issue, either of which may be
// missing.
func (s *Server) codecheckerRecorded(ctx context.Context, event mention, handle, replaced string) string {
	return paragraphs(s.assignee(ctx, event, handle, replaced), s.queueLabel(ctx, event, handle))
}

// paragraphs are a reply's lines about one thing, each its own paragraph,
// leaving out the ones with nothing to say.
func paragraphs(lines ...string) string {
	var kept []string
	for _, line := range lines {
		if line != "" {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n\n")
}

// assignee keeps the issue's assignee in step with the assigned codechecker,
// and returns what the reply says about it: set, not set and why, or nothing.
//
// A failure is logged and reported rather than undoing the assignment: the
// record is the roles, and the assignee is a convenience on top of it. It is
// reported because on codecheckers/register#238 it was not, and the reply
// read as though the issue had been assigned.
func (s *Server) assignee(ctx context.Context, event mention, handle, replaced string) string {
	assigner, ok := s.Replies.(Assigner)
	if !ok {
		return ""
	}
	// Assign before unassigning: a failure between the two would otherwise
	// leave the issue with nobody assigned at all, which is worse than the
	// state the command started from.
	why := s.assignOn(ctx, assigner, event.Repository, event.Issue, handle)
	note := command.AssigneeNote(handle, why == "", why)
	if replaced != "" {
		if why := s.unassign(ctx, event, replaced); why != "" {
			note = paragraphs(note, command.UnassignFailed(replaced, why))
		}
	}
	return note
}

// assignOn makes somebody an assignee of an issue, and says why not when they
// are not one afterwards: GitHub's refusal, or its taking the request and
// leaving them out - which a reply that only looked for an error missed on
// codecheckers/register#238. Empty when they are assigned.
func (s *Server) assignOn(ctx context.Context, assigner assigning, repository string, issue int, handle string) string {
	assigned, err := assigner.Assign(ctx, repository, issue, handle)
	if err != nil {
		s.Logger.Warn("could not assign an issue", "repository", repository, "issue", issue,
			"handle", handle, "error", err)
		return whyNot(err)
	}
	if !slices.ContainsFunc(assigned, func(who string) bool { return strings.EqualFold(who, handle) }) {
		return command.AssigneeIgnored
	}
	return ""
}

// assigning is the half of Assigner assignOn needs: the log repository's
// client assigns and never unassigns.
type assigning interface {
	Assign(ctx context.Context, repository string, issue int, handle string) ([]string, error)
}

// unassign takes somebody off the issue's assignees, and says why not when it
// could not.
func (s *Server) unassign(ctx context.Context, event mention, handle string) string {
	assigner, ok := s.Replies.(Assigner)
	if !ok {
		return ""
	}
	if err := assigner.Unassign(ctx, event.Repository, event.Issue, handle); err != nil {
		s.Logger.Warn("the codechecker could not be unassigned",
			"repository", event.Repository, "issue", event.Issue, "handle", handle, "error", err)
		return whyNot(err)
	}
	return ""
}

// refresh reads the teams again, so that somebody just added to one does not
// wait for the day's expiry.
//
// The runtime cache is the transient copy of something the organisation owns;
// this and the reload at startup are the two ways it is rebuilt from it.
func (s *Server) refresh(ctx context.Context, parsed command.Command) string {
	if len(parsed.Args) > 0 {
		return usage(command.TeamsRefresh)
	}
	return command.TeamsReply(teamStates(s.Teams.Refresh(ctx, s.Settings.Teams()...)))
}

// version says which build is answering and which catalogue it judges by.
func (s *Server) version() string {
	commit, retrieved := "", ""
	if provenance, err := rules.Provenance(); err == nil {
		commit, retrieved = provenance.Commit(), provenance.Retrieved
	}
	return s.Deployment.VersionReply(commit, retrieved)
}

// check validates a codecheck.yml named in the comment.
//
// The target may be written however a person finds natural - a repository
// spec, a shortcut, or a certificate identifier the register knows - and
// check.ResolveTarget decides which. Working out from the issue alone which
// configuration it is about is still to come: with no target, the check's own
// repository is read when its record or issue names one.
func (s *Server) check(ctx context.Context, event mention, parsed command.Command, services *check.Services) answered {
	part, target := checkArguments(parsed)
	// Nothing named: the check's own repository, when it has one. A guess
	// would be worse than asking, so only what the record or the Repository
	// line says.
	if target == "" {
		if record, issue, ok := s.ownCheck(ctx, event); ok {
			target = s.ownRepository(record, issue, services)
		}
	}
	if target == "" {
		return said(fmt.Sprintf("I need to be told what to check:\n\n"+
			"    %s check codecheckers/repository\n"+
			"    %s check 2020-001\n\n"+
			"A repository may also be named the way `register.csv` does, "+
			"`github::owner/repo`, with `|sub/dir` when the configuration is not at the root.\n",
			command.Bot, command.Bot))
	}

	// Not a part of the catalogue but a description of the repository the
	// configuration would come from, which is asked before there is one to
	// check. See check.AboutRepository.
	if part == check.AboutRepository {
		return said(s.describing(target, services)(ctx))
	}

	// Not a part either: the links around the check, which are asked rather
	// than judged. See check.AboutLinks.
	if part == check.AboutLinks {
		configuration, err := s.read(target, services)
		if err != nil {
			return said(fmt.Sprintf("I could not read `%s`: %s\n", target, err))
		}
		return s.links(ctx, event, configuration, services)
	}

	report, _, err := s.reportOn(ctx, event, target, part, nil, services)
	if err != nil {
		return said(fmt.Sprintf("%s\n", err))
	}
	return said(report.Markdown())
}

// checkArguments reads what `check` was asked: the part, or the description,
// and the target. timeoutFor reads the same words, so that how long a command
// may take and what it does cannot disagree about which command it is.
func checkArguments(parsed command.Command) (part, target string) {
	for _, argument := range parsed.Args {
		// A part name is never a target: the catalogue's own words come first,
		// and everything else is what to read.
		if argument == "" {
			continue
		}
		if check.IsWord(argument) {
			part = check.Narrow(part, argument)
		} else if target == "" {
			// The first target wins. A comment is prose, and "check 2020-001
			// please" must not be read as a request to check "please".
			target = argument
		}
	}
	return part, target
}

// reportOn runs part of the catalogue against a target.
//
// The one path from "a target somebody wrote" to "a report", so that `check`
// and the commands that wrap it - `start`, `status`, `finish` -
// cannot end up with two ideas of what `check config` means. What differs is
// how much of the report each of them shows. The configuration comes back
// with it, for `finish` to hold the register's page against. row is the one to
// be judged in place of the register's, nil to look the certificate up.
func (s *Server) reportOn(ctx context.Context, event mention, target, part string, row *check.RegisterRow,
	services *check.Services) (check.Report, check.Config, error) {
	context, err := s.readFor(ctx, event, target, services)
	if err != nil {
		return check.Report{}, check.Config{}, fmt.Errorf("I could not read `%s`: %w", target, err)
	}
	context.Row = row
	report, err := check.RunPart(context, "", false, part)
	report.Measure(context)
	return report, context.Config, err
}

// rules says which catalogue this build judges by, and whether the register
// has moved on since it was bundled (chekhov#43).
func (s *Server) rules(services *check.Services) string {
	drift, err := check.RulesDrift(services)
	if err != nil {
		return fmt.Sprintf("I could not read my own rules: %s\n", err)
	}
	return drift.Markdown()
}

// recentToots is how many of the account's own toots, boosts left out, are
// searched for an earlier announcement: the most Mastodon returns at once.
const recentToots = 40

// announce previews, or with "confirm" posts, the toot about a published
// certificate. The bot keeps no state, so confirm composes the toot again from
// what is published now rather than posting what the preview showed.
func (s *Server) announce(ctx context.Context, parsed command.Command, services *check.Services) string {
	certificate, confirm := parseCertificateAndConfirm(parsed.Args)
	if certificate == "" {
		return fmt.Sprintf("I need the certificate to announce:\n\n    %s announce 2020-001\n", command.Bot)
	}
	if !services.Enabled() {
		return "Announcing reads the published certificate, and this bot is not online.\n"
	}
	settings := s.Settings.Mastodon()

	// What the instance allows and what the account posted do not depend on
	// the certificate, so they are asked while it is read (#34). A mistyped
	// certificate costs three GETs to Mastodon for it, and still answers
	// that it is not published: the errors are reported in the order the
	// steps used to run.
	var (
		wg                     sync.WaitGroup
		instance               mastodon.Limits
		statuses               []mastodon.Posted
		limitsErr, statusesErr error
	)
	if s.Toots != nil {
		s.aside(&wg, "asking what the instance allows", &limitsErr, func() (err error) {
			instance, err = s.Toots.Limits(ctx)
			return err
		})
		s.aside(&wg, "reading what the account posted", &statusesErr, func() (err error) {
			statuses, err = s.Toots.RecentStatuses(ctx, recentToots)
			return err
		})
	}
	published, directory, err := announce.Load(services, s.Settings, certificate)
	if err != nil {
		// Answered at once: the Mastodon calls finish on their own, into
		// variables nothing reads any more.
		return fmt.Sprintf("I could not read certificate %s: %s\n", certificate, err)
	}
	wg.Wait()

	limits, imageLimit := announce.DefaultLimits, int64(announce.DefaultImageLimit)
	if s.Toots != nil {
		if limitsErr != nil {
			return fmt.Sprintf("I could not ask %s what it allows: %s\n", settings.Instance, limitsErr)
		}
		limits, imageLimit = announce.LimitsFor(instance), instance.ImageSizeLimit
	}

	toot, err := announce.Compose(published, directory, limits, settings.Visibility)
	if err != nil {
		return fmt.Sprintf("I could not compose the toot for certificate %s: %s\n", certificate, err)
	}
	preview := command.Announcement{
		Certificate: certificate, Text: toot.Text, Visibility: settings.Visibility, Defused: toot.Defused,
		Mentioned: toot.Mentioned, Unmatched: toot.Unmatched, Enabled: s.Toots != nil,
	}

	if s.Toots != nil {
		if statusesErr != nil {
			return fmt.Sprintf("I could not read the account's recent toots, so I cannot tell whether %s was announced: %s\n",
				certificate, statusesErr)
		}
		if preview.AnnouncedAt, _ = announce.Announced(statuses, published); preview.AnnouncedAt != "" {
			// Nothing more to build: the answer is that it was done already.
			return command.AnnouncePreview(preview)
		}
	}

	attachment, err := announce.GIF(services, published, imageLimit)
	if err != nil {
		preview.AttachmentProblem = err.Error()
	} else {
		preview.Frames, preview.Bytes = attachment.Frames, len(attachment.GIF)
	}

	if !confirm || s.Toots == nil || preview.Frames == 0 {
		// A confirm that cannot post answers with the preview, which says why.
		return command.AnnouncePreview(preview)
	}

	media, err := s.Toots.UploadMedia(ctx, "codecheck-"+certificate+".gif", "image/gif", attachment.GIF,
		fmt.Sprintf("The first pages of CODECHECK certificate %s", certificate))
	if err != nil {
		return fmt.Sprintf("The certificate could not be uploaded, nothing was posted: %s\n", err)
	}
	digest := sha256.Sum256([]byte(toot.Text))
	posted, err := s.Toots.Post(ctx, mastodon.Status{
		Text: toot.Text, MediaIDs: []string{media}, Visibility: settings.Visibility,
		// A doubled confirm returns the first toot instead of posting twice.
		// The text is part of the key, so that a corrected toot, posted after
		// the first was deleted, is not answered with the deleted one.
		IdempotencyKey: fmt.Sprintf("codecheck-%s-%x", certificate, digest[:8]),
	})
	if err != nil {
		return fmt.Sprintf("The toot could not be posted: %s\n", err)
	}
	s.Logger.Info("announced", "certificate", certificate, "toot", posted.URL, "visibility", settings.Visibility)
	return command.AnnouncePosted(certificate, posted.URL)
}

// parseCertificateAndConfirm reads "<certificate> [confirm]" out of a
// command's arguments, the shape announce and follow both take.
func parseCertificateAndConfirm(args []string) (certificate string, confirm bool) {
	for _, argument := range args {
		switch {
		case strings.EqualFold(argument, "confirm"):
			confirm = true
		case certificate == "" && check.IsCertificateID(argument):
			certificate = argument
		}
	}
	return certificate, confirm
}

// followCollections are the public Mastodon collections follow curates, in
// the order the reply reports them, each with how to read its members out of
// a certificate's resolved mentions and what the collection is described as.
var followCollections = []struct {
	title       string
	description string
	handles     func(announce.Mentions) []string
}{
	{command.CodecheckersList, "Accounts that codechecked a CODECHECK certificate", func(m announce.Mentions) []string { return m.Codecheckers }},
	{command.AuthorsList, "Accounts whose paper was CODECHECKed", func(m announce.Mentions) []string { return m.Authors }},
	{command.VenuesList, "Venues whose paper was CODECHECKed", func(m announce.Mentions) []string {
		if m.Venue == "" {
			return nil
		}
		return []string{m.Venue}
	}},
}

// follow previews, or with "confirm" performs, following a certificate's
// accounts and curating the Codecheckers/Authors/Venues collections. Like
// announce, the bot keeps no state: every run resolves the certificate and
// the collections afresh.
//
// A collection is public and federated, unlike a private List, which is why
// it is the right shape for "who has codechecked, who has been CODECHECKed" -
// but membership needs the account's consent (an item starts "pending" until
// accepted) and Mastodon caps a collection at mastodon.MaxCollectionItems.
// Past the cap, the oldest member is evicted to make room: these collections
// are a curated, rotating sample, not an exhaustive membership record - that
// record is the codechecker lists themselves (codecheckers/codecheckers).
func (s *Server) follow(ctx context.Context, parsed command.Command, services *check.Services) string {
	certificate, confirm := parseCertificateAndConfirm(parsed.Args)
	if certificate == "" {
		return fmt.Sprintf("I need the certificate whose accounts to follow:\n\n    %s follow 2020-001\n", command.Bot)
	}
	if !services.Enabled() {
		return "Following reads the published certificate, and this bot is not online.\n"
	}

	published, directory, err := announce.Load(services, s.Settings, certificate)
	if err != nil {
		return fmt.Sprintf("I could not read certificate %s: %s\n", certificate, err)
	}
	mentions := announce.Resolve(published, directory)

	reply := command.Following{
		Certificate:  certificate,
		Enabled:      s.followEnabled(),
		Codecheckers: mentions.Codecheckers,
		Authors:      mentions.Authors,
		Venue:        mentions.Venue,
		Unmatched:    mentions.Unmatched,
	}
	if !reply.Enabled {
		return command.FollowPreview(reply)
	}

	handles := append([]string{}, mentions.Codecheckers...)
	handles = append(handles, mentions.Authors...)
	if mentions.Venue != "" {
		handles = append(handles, mentions.Venue)
	}
	handles = dedupeHandles(handles)

	// A handle the directory matched can still fail to resolve on the
	// instance - an account since deleted, suspended or moved - and that is
	// the same kind of "known, but unreachable" outcome Unmatched already
	// reports for a person with no account on file at all, not a reason to
	// abandon the whole preview.
	accounts := map[string]mastodon.Account{}
	var resolved []string
	for _, handle := range handles {
		account, err := s.Toots.ResolveAccount(ctx, handle)
		if err != nil {
			reply.Unresolved = append(reply.Unresolved, handle)
			s.Logger.Warn("could not resolve a mentioned account", "certificate", certificate, "handle", handle, "error", err)
			continue
		}
		accounts[handle] = account
		resolved = append(resolved, handle)
	}
	handles = resolved

	ids := make([]string, 0, len(handles))
	for _, handle := range handles {
		ids = append(ids, accounts[handle].ID)
	}
	relationships, err := s.Toots.Relationships(ctx, ids)
	if err != nil {
		return fmt.Sprintf("I could not check who @%s already follows: %s\n", s.Settings.Mastodon().Account, err)
	}
	following := make(map[string]bool, len(relationships))
	for _, relationship := range relationships {
		following[relationship.ID] = relationship.Following
	}
	for _, handle := range handles {
		if following[accounts[handle].ID] {
			reply.AlreadyFollowed = append(reply.AlreadyFollowed, handle)
		} else {
			reply.NewlyFollowed = append(reply.NewlyFollowed, handle)
		}
	}

	if !confirm {
		return command.FollowPreview(reply)
	}

	// announce reaches this same check through RecentStatuses, which it always
	// calls; follow has no equivalent read to piggyback it on, so it is
	// explicit here, and before the first write - a token of the wrong
	// account must never follow or list a real person in this deployment's
	// name.
	if err := s.Toots.VerifyAccount(ctx); err != nil {
		return fmt.Sprintf("%s\n", err)
	}

	for _, handle := range reply.NewlyFollowed {
		if err := s.Toots.Follow(ctx, accounts[handle].ID); err != nil {
			return fmt.Sprintf("I could not follow %s: %s\n", handle, err)
		}
	}

	existing, err := s.Toots.Collections(ctx)
	if err != nil {
		return fmt.Sprintf("I could not read the account's collections: %s\n", err)
	}
	byTitle := make(map[string]mastodon.Collection, len(existing))
	for _, collection := range existing {
		byTitle[collection.Name] = collection
	}

	reply.Requested = map[string][]string{}
	reply.Evicted = map[string]int{}
	reply.NotEligible = map[string][]string{}
	collectionURL := map[string]string{} // title -> its public page, for the follow-back DM
	for _, group := range followCollections {
		handles := group.handles(mentions)
		if !anyResolved(handles, accounts) {
			// Nothing in this group resolved to an account, so there is
			// nothing to request - and no reason to create the collection yet.
			continue
		}

		collection, existed := byTitle[group.title]
		var items []mastodon.CollectionItem
		if !existed {
			if collection, err = s.Toots.CreateCollection(ctx, group.title, group.description); err != nil {
				return fmt.Sprintf("I could not prepare the %s collection: %s\n", group.title, err)
			}
			byTitle[group.title] = collection
			// A freshly created collection has no items by construction - no
			// need to ask for what we already know.
		} else {
			full, err := s.Toots.GetCollection(ctx, collection.ID)
			if err != nil {
				return fmt.Sprintf("I could not read who is in the %s collection already: %s\n", group.title, err)
			}
			items = full.Items
		}
		collectionURL[group.title] = collection.URL

		// handled is every account this collection has ever asked, in any
		// state: pending, accepted, but also rejected and revoked, which
		// activeItems (below) deliberately leaves out because they don't
		// count towards the cap. A rejected or revoked account still must
		// not be asked again every run - that's a declined request, not an
		// absent one.
		handled := make(map[string]bool, len(items))
		for _, item := range items {
			handled[item.AccountID] = true
		}
		active := activeItems(items)

		for _, handle := range handles {
			account, ok := accounts[handle]
			if !ok || handled[account.ID] {
				continue
			}
			for len(active) >= mastodon.MaxCollectionItems {
				oldest := active[0]
				if err := s.Toots.RemoveCollectionItem(ctx, collection.ID, oldest.ID); err != nil {
					return fmt.Sprintf("I could not make room in the %s collection: %s\n", group.title, err)
				}
				active = active[1:]
				reply.Evicted[group.title]++
			}
			item, err := s.Toots.AddCollectionItem(ctx, collection.ID, account.ID)
			if err != nil {
				var status *mastodon.StatusError
				if errors.As(err, &status) && (status.Status == http.StatusForbidden || status.Status == http.StatusNotFound) {
					// Mastodon's own consent model, not a failure of ours: the
					// account has not (yet) declared a feature-approval policy
					// that allows it, typically because it does not follow
					// @codecheck back. A private message below asks for that;
					// nothing more to do here but say so and move on to the
					// next handle. A slot possibly freed by eviction above
					// stays unused this run rather than the confirm aborting
					// outright.
					handled[account.ID] = true
					reply.NotEligible[group.title] = append(reply.NotEligible[group.title], handle)
					continue
				}
				return fmt.Sprintf("I could not request %s for the %s collection: %s\n", handle, group.title, err)
			}
			active = append(active, item)
			handled[account.ID] = true
			reply.Requested[group.title] = append(reply.Requested[group.title], handle)
		}
	}

	// Ask each not-yet-eligible account, once, to follow back - a private
	// message, because that is the only channel that reaches the person
	// themselves; the reply above only reaches the editor reading the issue.
	// Not fatal: a failed ask does not undo the following or requesting
	// already done, so it is logged and skipped rather than aborting.
	asked := map[string]bool{}
	for _, title := range command.FollowListTitles {
		for _, handle := range reply.NotEligible[title] {
			if asked[handle] {
				continue
			}
			asked[handle] = true

			// Named plainly rather than "collection(s)": almost always one
			// title, and a handle named on the same certificate under two
			// roles is the only way it is ever more than that.
			var links []string
			for _, t := range command.FollowListTitles {
				if url := collectionURL[t]; url != "" && slices.Contains(reply.NotEligible[t], handle) {
					links = append(links, fmt.Sprintf("- %s: %s", t, url))
				}
			}
			text := fmt.Sprintf(
				"Hi %s! You're named on CODECHECK certificate %s, and could be featured in:\n%s\n\nFollow this account back to be included - thanks for being part of CODECHECK!",
				handle, certificate, strings.Join(links, "\n"))
			// Guards only against a doubled confirm within Mastodon's own
			// hour-long idempotency window, same as announce's own toot - not
			// a lasting "already asked" record. See PostDirect's own doc.
			digest := sha256.Sum256([]byte(text))
			key := fmt.Sprintf("codecheck-ask-%s-%x", certificate, digest[:8])
			if _, err := s.Toots.PostDirect(ctx, text, key); err != nil {
				s.Logger.Warn("could not ask an account to follow back", "certificate", certificate, "handle", handle, "error", err)
				continue
			}
			reply.Asked = append(reply.Asked, handle)
		}
	}

	s.Logger.Info("followed", "certificate", certificate, "newly_followed", len(reply.NewlyFollowed))
	return command.FollowPosted(reply)
}

// activeItems returns a collection's pending and accepted items, oldest
// first: rejected and revoked items don't count towards
// mastodon.MaxCollectionItems and are left out, and oldest-first is the order
// a caller evicts from to make room for a new item.
func activeItems(items []mastodon.CollectionItem) []mastodon.CollectionItem {
	var active []mastodon.CollectionItem
	for _, item := range items {
		if item.State == mastodon.CollectionItemPending || item.State == mastodon.CollectionItemAccepted {
			active = append(active, item)
		}
	}
	sort.Slice(active, func(i, j int) bool { return active[i].CreatedAt.Before(active[j].CreatedAt) })
	return active
}

// followEnabled says whether this deployment may follow accounts and manage
// the Codecheckers/Authors/Venues lists at all.
func (s *Server) followEnabled() bool {
	return s.Toots != nil && s.Settings.Mastodon().Follow
}

// anyResolved reports whether at least one handle resolved to an account, so
// a list with nobody to add to it is not created for nothing.
func anyResolved(handles []string, accounts map[string]mastodon.Account) bool {
	for _, handle := range handles {
		if _, ok := accounts[handle]; ok {
			return true
		}
	}
	return false
}

// dedupeHandles keeps the first occurrence of each handle, so an account
// mentioned twice (a codechecker who is also named as an author, say) is
// resolved and followed once.
func dedupeHandles(handles []string) []string {
	seen := make(map[string]bool, len(handles))
	out := make([]string, 0, len(handles))
	for _, handle := range handles {
		if !seen[handle] {
			seen[handle] = true
			out = append(out, handle)
		}
	}
	return out
}

// read loads the configuration a command names. A deployment does not read its
// own disk, so there a target is always a repository; check.Load is the one
// place that decides.
func (s *Server) read(target string, services *check.Services) (check.Context, error) {
	return check.Load(target, s.LocalPaths, services)
}

// health says which bot this is, in enough detail that a development
// deployment cannot be mistaken for the real one.
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	// Unauthenticated, so it says only what a stranger may know: which bot,
	// which register, which build. The rest - the commit, where the rules came
	// from, when the token expires, whether the services are reachable - is
	// for whoever is developing the thing, and is a gift to anyone else.
	state := s.Deployment.Facts()
	state["status"] = "ok"
	if s.Deployment.Development() {
		state["online"] = s.Services.Enabled()
		if provenance, err := rules.Provenance(); err == nil {
			state["rules_commit"] = provenance.Commit()
			state["rules_retrieved"] = provenance.Retrieved
		}
		if client, ok := s.Replies.(*github.Client); ok && client.TokenExpiry() != "" {
			state["token_expires"] = client.TokenExpiry()
		}
		state["teams"] = s.teamState()
		if role := s.role.state(); role != nil {
			state["repository_permission"] = role
		}
		if s.Checks != nil {
			state["record_key"] = s.Checks.Signer.PublicKey()
		}
		state["announce"] = map[string]any{
			"configured": s.Toots != nil,
			"account":    s.Settings.Mastodon().Account,
			"visibility": s.Settings.Mastodon().Visibility,
			"follow":     s.followEnabled(),
		}
	}

	writeJSON(w, state)
}

// writeJSON is how the read-only endpoints answer: indented, because a person
// with curl is who reads them.
func writeJSON(w http.ResponseWriter, state map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(state)
}

// Preview renders what the bot would reply to a comment, without posting
// anything.
//
// It exists so that `chekhov comment` and the deployed bot answer through the
// same code: a reply that can be read on the command line is only worth
// reading if it is the reply that would be posted.
//
// A comment with several commands is answered with each reply in turn, as a
// deployment would post them, divided by a rule.
func Preview(settings *config.Settings, services *check.Services, author, body string) (string, bool) {
	commands := command.Split(body)
	if len(commands) == 0 {
		return "", false
	}

	server := New(settings, "", nil, deploymentFor(settings))
	server.Services = services
	// On the command line the path in the comment is the user's own.
	server.LocalPaths = true
	// Roles are the organisation's to say here too. With a token the preview
	// asks it, so that an editor sees what an editor would be answered; with
	// none it falls back to a stranger's reply, which is what a deployment
	// without the permission would give.
	if token := os.Getenv("CHEKHOV_GH_ACCESS_TOKEN"); token != "" {
		client := github.New(token, settings.TargetRepository(), "")
		server.Teams = TeamsFor(settings, client, server.Logger)
		// The register's issues too, so that `certificate next` answers as it
		// would on an issue - and through a path that can do nothing else, so
		// that no command writes to GitHub from a preview.
		server.Replies = memberAware{readOnly{client}, client}
		// The gate, where it can be asked. A preview has no issue, so only
		// the organisation lets anybody in; without a token there is nothing
		// to ask, and gating would only turn everybody away.
		ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
		defer cancel()
		asked := mention{Author: author}
		if may, refused := server.mayTask(ctx, asked); !may {
			return command.TurnedAway(refused), true
		}
	}
	// Each command's own lines travel with its mention: a command may be
	// followed by prose - an abstract, an availability statement - and the
	// preview has to read the same lines a deployment would. A preview posts nothing, so whatever
	// the answer left outstanding is not written here either.
	commands, notRun := command.Capped(commands)
	var replies []string
	if notRun != "" {
		replies = append(replies, notRun)
	}
	for _, parsed := range commands {
		replies = append(replies, previewOne(server, mention{Author: author, Body: parsed.Body, CommentBody: body}, parsed))
	}
	return strings.Join(replies, "\n\n---\n\n"), true
}

// previewOne is one command's answer, as a preview shows it: a command that
// panics - `panic` does, on purpose - is answered with the apology the
// deployment would post, and logged, rather than ending the command line.
func previewOne(server *Server, event mention, parsed command.Command) (reply string) {
	defer safe.Recover("previewing `"+string(parsed.Name)+"`", func(error) { reply = command.PanicApology(parsed.Name) })
	ctx, cancel := context.WithTimeout(context.Background(), timeoutFor(parsed))
	defer cancel()
	return server.answer(ctx, event, parsed).body
}

// readOnly is the reply path of a preview: the reads it embeds and nothing
// more. Embedding an interface promotes only that interface's methods, so the
// client's writes stay out of reach: every command that would write finds no
// Reserving, Assigner or Organisation, and says so. Comment refuses, because
// a preview posts nothing.
type readOnly struct{ Claims }

// memberAware is a read-only path that can also ask whether somebody is in
// the organisation, which the gate needs.
type memberAware struct {
	readOnly
	MemberReader
}

func (readOnly) Comment(context.Context, string, int, string) (int64, error) {
	return 0, errors.New("a preview posts nothing")
}

// recordFailure is the reply when the record of a check could not be written.
// A refusal worded here - a conflict between roles - is said as it is; GitHub
// not taking the write says what was not recorded, and why.
func recordFailure(what string, err error) string {
	if why, ok := gitHubWhy(err); ok {
		return command.NotDone("record "+what, why) + "\n"
	}
	return err.Error() + "\n"
}
