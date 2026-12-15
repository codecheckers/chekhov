package bot

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/codecheckers/chekhov/internal/announce/announcetest"
	"github.com/codecheckers/chekhov/internal/command"
	"github.com/codecheckers/chekhov/internal/mastodon"
)

// fakeToots stands in for Mastodon and records what would have been posted,
// followed or listed.
type fakeToots struct {
	mu       sync.Mutex
	recent   []mastodon.Posted
	uploads  int
	posts    []mastodon.Status
	limitErr error
	// limitPanic is a Mastodon client that panics rather than failing, which
	// is what the guard on a command's own goroutines is for.
	limitPanic any

	directMessages []string // texts PostDirect was asked to send
	postDirectErr  error

	// accounts maps a handle to the account ResolveAccount returns; a handle
	// missing here resolves to a deterministic account id derived from it, so
	// a test that does not care about ids need not set this up. resolveErr
	// makes resolving a handle fail instead.
	accounts   map[string]mastodon.Account
	resolveErr map[string]error

	followed  map[string]bool // account id -> already followed
	followErr error
	verifyErr error // non-nil simulates a token belonging to the wrong account

	// collections maps a title to the collection created (or preseeded) for
	// it; collectionItems maps a collection id to its items, mirroring what
	// GetCollection embeds. nextCollectionID/nextItemID generate ids for what
	// Create/Add return; each item's CreatedAt is derived from nextItemID, so
	// insertion order is deterministic regardless of wall-clock resolution.
	collections      map[string]mastodon.Collection
	collectionItems  map[string][]mastodon.CollectionItem
	nextCollectionID int
	nextItemID       int
	collectionsCalls int // how many times Collections was asked

	addItemDenied map[string]bool // account id -> AddCollectionItem returns 403
}

func (f *fakeToots) Post(_ context.Context, status mastodon.Status) (mastodon.Posted, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.posts = append(f.posts, status)
	posted := mastodon.Posted{ID: fmt.Sprint(len(f.posts)), URL: "https://example.social/@codecheck/1", Content: status.Text}
	f.recent = append([]mastodon.Posted{posted}, f.recent...)
	return posted, nil
}

func (f *fakeToots) PostDirect(_ context.Context, text, _ string) (mastodon.Posted, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.postDirectErr != nil {
		return mastodon.Posted{}, f.postDirectErr
	}
	f.directMessages = append(f.directMessages, text)
	return mastodon.Posted{ID: fmt.Sprint(len(f.directMessages)), URL: "https://example.social/@codecheck/direct"}, nil
}

func (f *fakeToots) UploadMedia(context.Context, string, string, []byte, string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.uploads++
	return "media-1", nil
}

func (f *fakeToots) RecentStatuses(context.Context, int) ([]mastodon.Posted, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.recent, nil
}

func (f *fakeToots) Limits(context.Context) (mastodon.Limits, error) {
	if f.limitPanic != nil {
		panic(f.limitPanic)
	}
	return mastodon.Limits{MaxCharacters: 1500, CharactersPerURL: 23, ImageSizeLimit: 16 << 20}, f.limitErr
}

func (f *fakeToots) VerifyAccount(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.verifyErr
}

func (f *fakeToots) ResolveAccount(_ context.Context, handle string) (mastodon.Account, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.resolveErr[handle]; err != nil {
		return mastodon.Account{}, err
	}
	if account, ok := f.accounts[handle]; ok {
		return account, nil
	}
	return mastodon.Account{ID: "id-" + handle, Acct: strings.TrimPrefix(handle, "@")}, nil
}

func (f *fakeToots) Relationships(_ context.Context, ids []string) ([]mastodon.Relationship, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	relationships := make([]mastodon.Relationship, len(ids))
	for i, id := range ids {
		relationships[i] = mastodon.Relationship{ID: id, Following: f.followed[id]}
	}
	return relationships, nil
}

func (f *fakeToots) Follow(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.followErr != nil {
		return f.followErr
	}
	if f.followed == nil {
		f.followed = map[string]bool{}
	}
	f.followed[id] = true
	return nil
}

func (f *fakeToots) Collections(context.Context) ([]mastodon.Collection, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.collectionsCalls++
	collections := make([]mastodon.Collection, 0, len(f.collections))
	for _, collection := range f.collections {
		collections = append(collections, collection)
	}
	return collections, nil
}

func (f *fakeToots) GetCollection(_ context.Context, id string) (mastodon.Collection, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	items := append([]mastodon.CollectionItem{}, f.collectionItems[id]...)
	for _, collection := range f.collections {
		if collection.ID == id {
			collection.Items = items
			return collection, nil
		}
	}
	return mastodon.Collection{ID: id, Items: items}, nil
}

func (f *fakeToots) CreateCollection(_ context.Context, name, description string) (mastodon.Collection, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.collections == nil {
		f.collections = map[string]mastodon.Collection{}
	}
	f.nextCollectionID++
	// Prefixed so a generated id never collides with one a test preseeds by
	// hand.
	collection := mastodon.Collection{
		ID: fmt.Sprintf("created-%d", f.nextCollectionID), Name: name, Description: description, Discoverable: true,
		URL: "https://example.social/collections/" + fmt.Sprintf("created-%d", f.nextCollectionID),
	}
	f.collections[name] = collection
	return collection, nil
}

func (f *fakeToots) AddCollectionItem(_ context.Context, collectionID, accountID string) (mastodon.CollectionItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.addItemDenied[accountID] {
		// Mirrors Mastodon's own consent check refusing an account that has
		// not agreed to be featured - see AccountPolicy#feature? upstream.
		return mastodon.CollectionItem{}, &mastodon.StatusError{Status: http.StatusForbidden, Body: "This action is not allowed"}
	}
	f.nextItemID++
	item := mastodon.CollectionItem{
		ID:        fmt.Sprintf("item-%d", f.nextItemID),
		State:     mastodon.CollectionItemPending,
		AccountID: accountID,
		CreatedAt: time.Unix(int64(f.nextItemID), 0),
	}
	if f.collectionItems == nil {
		f.collectionItems = map[string][]mastodon.CollectionItem{}
	}
	f.collectionItems[collectionID] = append(f.collectionItems[collectionID], item)
	return item, nil
}

func (f *fakeToots) RemoveCollectionItem(_ context.Context, collectionID, itemID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, item := range f.collectionItems[collectionID] {
		if item.ID == itemID {
			f.collectionItems[collectionID] = append(f.collectionItems[collectionID][:i], f.collectionItems[collectionID][i+1:]...)
			return nil
		}
	}
	return nil
}

// announceServer is a test server whose services read the published
// certificate 1970-001, with one page image, and whose toots go to a fake.
func announceServer(t *testing.T) (*Server, *fakeToots) {
	t.Helper()
	server, _ := testServer(t)

	published := announcetest.New(t)
	published.Pages(t, 1)
	server.Services = published.Services
	server.Settings.Chekhov.Env.Certificates = published.Settings.Chekhov.Env.Certificates
	server.Settings.Chekhov.Env.CodecheckerLists = published.Settings.CodecheckerLists()

	toots := &fakeToots{}
	server.Toots = toots
	return server, toots
}

func announceAs(server *Server, author string, args ...string) string {
	return server.answer(context.Background(),
		mention{Repository: server.Settings.TargetRepository(), Issue: 1, Author: author},
		command.Command{Name: command.Announce, Args: args}).body
}

func TestAnnouncePreviewPostsNothing(t *testing.T) {
	server, toots := announceServer(t)

	reply := announceAs(server, "nuest", "1970-001")
	for _, want := range []string{
		"Preview of the announcement of certificate 1970-001",
		"carberry@example.social",
		"visibility: `direct`, so the mentions are written without `@`",
		"no fediverse account on record for: Fake Author Without ORCID",
		"1 page",
		"@chekhovbot announce 1970-001 confirm",
	} {
		if !strings.Contains(reply, want) {
			t.Errorf("the preview does not say %q:\n%s", want, reply)
		}
	}
	// The mention list is in code spans, which GitHub does not link; the toot
	// itself must carry no mention at all.
	if _, toot, _ := strings.Cut(reply, "```text\n"); regexp.MustCompile(`(^|[\s(])@`).MatchString(toot[:strings.Index(toot, "```")]) {
		t.Errorf("a direct toot carries a live mention:\n%s", reply)
	}
	if toots.uploads != 0 || len(toots.posts) != 0 {
		t.Error("a preview posted something")
	}
}

func TestAnnounceConfirmPostsOnceAndThenRefuses(t *testing.T) {
	server, toots := announceServer(t)

	reply := announceAs(server, "nuest", "1970-001", "confirm")
	if !strings.Contains(reply, "Announced certificate 1970-001: https://example.social/@codecheck/1") {
		t.Fatalf("confirm did not post: %s", reply)
	}
	if len(toots.posts) != 1 || toots.uploads != 1 {
		t.Fatalf("%d posts and %d uploads, want 1 each", len(toots.posts), toots.uploads)
	}
	status := toots.posts[0]
	if !strings.HasPrefix(status.IdempotencyKey, "codecheck-1970-001-") || status.Visibility != "direct" ||
		len(status.MediaIDs) != 1 || status.MediaIDs[0] != "media-1" {
		t.Errorf("posted %+v", status)
	}

	again := announceAs(server, "nuest", "1970-001", "confirm")
	if !strings.Contains(again, "Already announced: https://example.social/@codecheck/1") {
		t.Errorf("a second confirm was not refused: %s", again)
	}
	if len(toots.posts) != 1 || toots.uploads != 1 {
		t.Errorf("a second confirm posted or uploaded: %d posts, %d uploads", len(toots.posts), toots.uploads)
	}
}

// announce is the first editor-only command, so the refusal is reachable.
func TestAnnounceIsRefusedForANonEditor(t *testing.T) {
	server, toots := announceServer(t)

	reply := announceAs(server, "someone-else", "1970-001", "confirm")
	if !strings.Contains(reply, "is for editors") {
		t.Errorf("a non-editor was not refused: %s", reply)
	}
	if len(toots.posts) != 0 {
		t.Error("a non-editor's confirm posted")
	}
}

func TestAnnounceWithoutTootsPreviewsButDoesNotPost(t *testing.T) {
	server, _ := announceServer(t)
	server.Toots = nil

	reply := announceAs(server, "nuest", "1970-001", "confirm")
	if !strings.Contains(reply, "Announcing is switched off for this deployment") {
		t.Errorf("the reply does not say announcing is off: %s", reply)
	}
}

func TestAnnounceNeedsACertificate(t *testing.T) {
	server, _ := announceServer(t)
	if reply := announceAs(server, "nuest", "please"); !strings.Contains(reply, "announce 2020-001") {
		t.Errorf("the reply does not say how to name a certificate: %s", reply)
	}
	if reply := announceAs(server, "nuest", "1970-099"); !strings.Contains(reply, "could not read certificate 1970-099") {
		t.Errorf("an unpublished certificate was not reported: %s", reply)
	}
}

// The certificate and the instance are asked at once, and the reply still
// names the first thing that went wrong in the order the steps depend on each
// other: a certificate that is not published, then the instance.
func TestAnnounceReportsTheCertificateBeforeTheInstance(t *testing.T) {
	server, toots := announceServer(t)
	toots.limitErr = errors.New("the instance is down")

	if reply := announceAs(server, "nuest", "1970-099"); !strings.Contains(reply, "could not read certificate 1970-099") {
		t.Errorf("an unpublished certificate was not reported first: %s", reply)
	}
	if reply := announceAs(server, "nuest", "1970-001"); !strings.Contains(reply, "what it allows: the instance is down") {
		t.Errorf("the instance's error was not reported: %s", reply)
	}
}

// A command asks Mastodon on goroutines of its own, which recoverCommand does
// not cover: a panic in one would end the process and every command in flight
// with it. It costs the answer instead, and the person who asked is told that
// step failed. See codecheckers/chekhov#50.
func TestAPanicAskingMastodonCostsTheAnswerAndNotTheProcess(t *testing.T) {
	t.Setenv("CHEKHOV_ADMIN_ISSUE", "99")
	server, toots := announceServer(t)
	toots.limitPanic = "boom"

	reply := announceAs(server, "nuest", "1970-001")
	// The admin issue is written on a goroutine of its own, as panicIn waits
	// for: the answer is back before the report is.
	server.reporting.Wait()

	if !strings.Contains(reply, "I could not ask") || !strings.Contains(reply, "logged") {
		t.Errorf("the reply does not say the step failed:\n%s", reply)
	}
	replies := server.Replies.(*recorder)
	if replies.count() != 1 || !strings.Contains(replies.last(), "boom") {
		t.Errorf("the panic was not reported on the admin issue: %d comments, %q",
			replies.count(), replies.last())
	}
}
