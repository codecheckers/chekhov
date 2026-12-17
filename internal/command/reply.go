package command

import (
	"cmp"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/codecheckers/chekhov/internal/build"
	"github.com/codecheckers/chekhov/internal/check"
)

// Deployment is what a reply says about the bot answering it.
//
// The register is in there deliberately: a development bot and the real one
// look alike in a comment, and a codechecker has to be able to tell which one
// just answered them.
//
// How much else a reply says depends on the Environment. A development
// deployment is being watched by whoever is developing it, and every detail -
// the build, the register - saves a question. A production deployment is read
// by codecheckers who want an answer, not a fingerprint of the machine that
// gave it.
type Deployment struct {
	// Version is build.Version, the one version this bot reports.
	Version string
	// Revision is the commit the build was made from, empty unless the
	// toolchain stamped one - see internal/build. RevisionDirty says the tree
	// had uncommitted changes, so the binary is not that commit. Only a
	// development deployment says either.
	Revision      string
	RevisionDirty bool
	Register      string
	// Lists is the codechecker lists' repository, empty where the deployment
	// does not work on them, and RegistrationLabel what marks an issue there
	// as a registration. For the help page.
	Lists             string
	RegistrationLabel string
	// HelpURL is where this deployment serves the help page, empty where
	// nobody said, and then no reply points at it.
	HelpURL     string
	Bot         string
	Environment string
}

// Development reports whether this deployment may talk about itself.
//
// Only "development" does. Anything else - production, a future staging
// environment, or a Deployment somebody forgot to fill in - says less than it
// could rather than more than it should.
func (d Deployment) Development() bool {
	return d.Environment == "development"
}

// Facts are what a deployment says about itself, for the health endpoint: the
// four fields production is allowed to disclose, plus the commit the build was
// made from where a development deployment may say it. The rest of what
// development adds - whether the services answer, when the token expires, who
// holds a role - needs the server and is assembled in bot.health.
func (d Deployment) Facts() map[string]any {
	facts := map[string]any{
		"version":     d.Version,
		"bot":         d.Bot,
		"register":    d.Register,
		"environment": d.Environment,
	}
	// A tree with uncommitted changes is worth saying: the binary is then not
	// the commit it names, and a bug report that says so saves an afternoon.
	if d.Development() && d.Revision != "" {
		facts["commit"] = d.Revision
		if d.RevisionDirty {
			facts["commit_dirty"] = true
		}
	}
	return facts
}

// Signature goes under every comment in development: which bot, which build,
// which register. In production a reply is signed by the account that posts
// it, which is all a reader needs.
func (d Deployment) Signature() string {
	if !d.Development() {
		return ""
	}
	return fmt.Sprintf("`@%s` %s · working on `%s`", d.Bot, d.describeVersion(), d.Register)
}

// Listing is the reply to "@chekhovbot commands", generated from the registry
// and filtered by what the asker may run.
func Listing(roles Roles) string {
	var out strings.Builder
	out.WriteString("**Commands I understand**\n")

	visible := Visible(roles)
	for _, group := range byGroup(visible) {
		fmt.Fprintf(&out, "\n**%s**\n\n| Command | What it does |\n|---|---|\n", group.Title)
		for _, definition := range group.Commands {
			fmt.Fprintf(&out, "| `%s %s` | %s |\n",
				Bot, escapePipes(definition.Usage), escapePipes(definition.Summary))
		}
	}

	fmt.Fprintf(&out, "\nWrite the command on the **first line** of a comment. More may follow, "+
		"each on a line of its own beginning with `%s`, up to %d in one comment.\n", Bot, MostCommands)
	return out.String()
}

// CommandsReply is the listing, ending with where the same commands are to be
// read without commenting.
func (d Deployment) CommandsReply(roles Roles) string {
	return Listing(roles) + d.HelpPointer()
}

// HelpPointer is what ends a reply to somebody asking for the commands: the
// paragraph linking the help page, empty where its address is not known.
func (d Deployment) HelpPointer() string {
	if d.HelpURL == "" {
		return ""
	}
	return fmt.Sprintf("\nAll commands, and who may run each, are on the [help page](%s).\n", d.HelpURL)
}

// HelloReply is the answer to the liveness check: short, and specific enough
// that it says which deployment is awake. Which register it works on is said
// either way - that is the point of the command - and the build only where
// someone is watching the build.
func (d Deployment) HelloReply() string {
	running := ""
	if d.Development() {
		running = ", running " + d.describeVersion()
	}
	return fmt.Sprintf("Hello! I am awake%s and working on `%s`.\n\n"+
		"Type `%s commands` to see what I can do.\n", running, d.Register, Bot)
}

// ThanksReply acknowledges being thanked, in the words of the bot's namesake.
//
// pick chooses which quote, and is the caller's: the listener passes a random
// one, so that the same pleasantry twice reads differently, and a test passes a
// fixed one, so that it can say what the answer should be.
func ThanksReply(pick func(n int) int) string {
	collection, err := quotes()
	if err != nil || len(collection.Quotes) == 0 {
		// The quotes are embedded, so this cannot happen in a built binary -
		// and if it somehow does, being thanked is not the moment to complain.
		return "You are welcome.\n"
	}

	quote := collection.Quotes[pick(len(collection.Quotes))]
	return fmt.Sprintf("> %s\n\n<sub>Anton Chekhov, %s · [Wikiquote](%s)</sub>\n",
		quote.Text, quote.Cite(), collection.Source)
}

// GoodbyeReply signs off. It says that it did nothing else, because somebody
// saying goodbye at the end of a check may well think the check is now closed:
// `finish` is the command that does that, and who may run it is read from
// the registry, as the refusal reads it.
func GoodbyeReply() string {
	finish, _ := Lookup(string(Finish))
	return fmt.Sprintf("Goodbye, and thank you for checking with me!\n\n"+
		"<sub>This changes nothing on the issue: `%s %s` closes the check, and is for %s.</sub>\n",
		Bot, Finish, finish.Who())
}

// VersionReply is the answer to "@chekhovbot version": which build is
// answering, and - deliberately - which register it is configured against, so
// that a development deployment cannot be mistaken for the real one.
//
// The rules carry their own provenance: they are maintained in the register,
// and a certificate checked today should be traceable to the exact catalogue
// that judged it.
func (d Deployment) VersionReply(rulesCommit, rulesRetrieved string) string {
	var out strings.Builder
	fmt.Fprintf(&out, "`@%s` version %s\n\n", d.Bot, d.Version)
	// Behind the development check, as every other detail of the machine is:
	// production answers a codechecker's question, not a fingerprint.
	if d.Development() && d.Revision != "" {
		fmt.Fprintf(&out, "- build: [`%s`](https://github.com/codecheckers/chekhov/commit/%s)%s\n",
			build.Shorten(d.Revision), d.Revision, d.describeDirt())
	}

	fmt.Fprintf(&out, "- working on: [`%s`](https://github.com/%s)\n", d.Register, d.Register)
	if rulesCommit != "" {
		fmt.Fprintf(&out, "- validation rules: [`%s`](https://github.com/codecheckers/register/commit/%s)",
			build.Shorten(rulesCommit), rulesCommit)
		if rulesRetrieved != "" {
			fmt.Fprintf(&out, ", retrieved %s", rulesRetrieved)
		}
		out.WriteString("\n")
	}
	return out.String()
}

// MoreUnder is what can follow a command that begins others, said under its
// own answer when it was given nothing else: `check` alone is a question about
// what to check, and the commands that begin with it are part of the answer.
func MoreUnder(parent Name, children []Name) string {
	if len(children) == 0 {
		return ""
	}
	named := make([]string, len(children))
	for i, child := range children {
		named[i] = fmt.Sprintf("`%s %s`", Bot, child)
	}
	return fmt.Sprintf("\nAlso under `%s`: %s.\n", parent, list(named, "and"))
}

// UnknownReply answers a comment addressed to the bot that it cannot read,
// quoting back what it saw so the writer can tell a typo from a
// misunderstanding.
func UnknownReply(parsed Command, roles Roles) string {
	var out strings.Builder
	words := strings.Fields(parsed.Raw)
	subs := Subcommands(firstWord(parsed.Raw), roles)
	switch {
	case parsed.Raw == "":
		out.WriteString("You called, but did not say what for.\n")
	case len(subs) > 0 && len(words) == 1:
		// A subject alone - `repository` - is not a command it does not
		// know, but half of one: what can follow it is the answer.
		fmt.Fprintf(&out, "`%s %s` needs a second word.\n", Bot, Defuse(words[0]))
	default:
		fmt.Fprintf(&out, "I do not know the command `%s`.\n", Defuse(parsed.Raw))
	}

	if len(subs) > 0 {
		// The first word of a phrase that is no command alone - `repository`,
		// or `set` as the commands were written before #56 - and either a
		// mistyped second word or none.
		if len(words) > 1 {
			if meant, found := SuggestSub(Name(normalize(words[0])), words[1]); found {
				fmt.Fprintf(&out, "\nDid you mean `%s %s`?\n", Bot, meant)
				subs = nil
			}
		}
		if len(subs) > 0 {
			named := make([]string, len(subs))
			for i, sub := range subs {
				named[i] = fmt.Sprintf("`%s %s`", Bot, sub)
			}
			fmt.Fprintf(&out, "\nDid you mean %s?\n", list(named, "or"))
		}
	} else if suggestion, found := Suggest(firstWord(parsed.Raw)); found {
		fmt.Fprintf(&out, "\nDid you mean `%s %s`?\n", Bot, suggestion)
	}
	fmt.Fprintf(&out, "\nType `%s commands` for the list.\n", Bot)
	return out.String()
}

// describeVersion names the build: the version, and the commit after it when
// the build can prove one. Its two callers are the footer and the greeting,
// both of which only a development deployment writes, which is where somebody
// wants to know exactly what answered - a locally built binary signing a
// preview says its own hash. The version reply writes its own line, because
// there it is a link to a full hash rather than a short one in a sentence.
func (d Deployment) describeVersion() string {
	if d.Revision == "" {
		return "version " + d.Version
	}
	return fmt.Sprintf("version %s (`%s`%s)", d.Version, build.Shorten(d.Revision), d.describeDirt())
}

// describeDirt is what to add when the binary is not the commit it names.
func (d Deployment) describeDirt() string {
	if !d.RevisionDirty {
		return ""
	}
	return ", " + build.Uncommitted
}

// escapePipes keeps a usage line like "check [config|bundle]" from breaking
// the table it sits in. A code span does not protect a pipe in GitHub's
// Markdown tables.
func escapePipes(text string) string { return strings.ReplaceAll(text, "|", "\\|") }

func firstWord(text string) string {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// An Announcement is what the preview of "@chekhovbot announce" shows.
type Announcement struct {
	Certificate string
	Text        string
	Visibility  string
	// Defused says the mentions in Text are written without their @.
	Defused   bool
	Mentioned []string
	Unmatched []string
	// Frames and Bytes describe the attachment; Frames is 0 when there is none.
	Frames int
	Bytes  int
	// AttachmentProblem says why there is no attachment.
	AttachmentProblem string
	// AnnouncedAt is the toot that already announced the certificate.
	AnnouncedAt string
	// Enabled says whether this deployment can post at all.
	Enabled bool
}

// AnnouncePreview is the answer to "@chekhovbot announce <certificate>":
// everything the toot will be, and the exact line that posts it.
func AnnouncePreview(a Announcement) string {
	var out strings.Builder
	fmt.Fprintf(&out, "**Preview of the announcement of certificate %s**\n\n", a.Certificate)
	fmt.Fprintf(&out, "```text\n%s\n```\n\n", a.Text)

	switch {
	case a.AnnouncedAt != "":
		// Not built: there is nothing to post.
	case a.Frames > 0:
		fmt.Fprintf(&out, "- attachment: the certificate as an animated GIF, %d page%s, %s\n",
			a.Frames, plural(a.Frames), humanBytes(a.Bytes))
	default:
		fmt.Fprintf(&out, "- attachment: none, %s\n", a.AttachmentProblem)
	}
	fmt.Fprintf(&out, "- visibility: `%s`", a.Visibility)
	if a.Defused {
		out.WriteString(", so the mentions are written without `@` and nobody is notified")
	}
	out.WriteString("\n")
	if len(a.Mentioned) > 0 {
		fmt.Fprintf(&out, "- mentions: %s\n", CodeList(a.Mentioned))
	} else {
		out.WriteString("- mentions: nobody\n")
	}
	if len(a.Unmatched) > 0 {
		fmt.Fprintf(&out, "- no fediverse account on record for: %s\n", strings.Join(a.Unmatched, ", "))
	}

	switch {
	case !a.Enabled:
		out.WriteString("\nAnnouncing is switched off for this deployment, so I did not check whether it was announced already, " +
			"and `confirm` will not post.\n")
	case a.AnnouncedAt != "":
		fmt.Fprintf(&out, "\n⚠ Already announced: %s\n", a.AnnouncedAt)
	case a.Frames == 0:
		out.WriteString("\nIt cannot be posted without its attachment.\n")
	default:
		fmt.Fprintf(&out, "\nTo post it, write:\n\n    %s announce %s confirm\n", Bot, a.Certificate)
	}
	return out.String()
}

// AnnouncePosted is the answer to a confirm that posted.
func AnnouncePosted(certificate, url string) string {
	return fmt.Sprintf("Announced certificate %s: %s\n", certificate, url)
}

// Names of the public Mastodon lists follow keeps in sync, and the order a
// reply reports them in. The single definition both bot.go (what it builds)
// and FollowPosted (what it reports) work from, so the two cannot drift.
const (
	CodecheckersList = "Codecheckers"
	AuthorsList      = "Authors"
	VenuesList       = "Venues"
)

// FollowListTitles are CodecheckersList, AuthorsList and VenuesList, in the
// order a reply reports them.
var FollowListTitles = []string{CodecheckersList, AuthorsList, VenuesList}

// A Following is what the preview and the posted reply of "@chekhovbot
// follow" show: who a certificate names, who @codecheck already follows, and
// - after confirm - what changed.
type Following struct {
	Certificate string
	// Enabled says whether this deployment may follow accounts and curate
	// collections at all.
	Enabled bool

	Codecheckers []string
	Authors      []string
	// Venue is the matched handle, or "" when there is none.
	Venue string
	// Unmatched are the people, and the venue, with no account on record.
	Unmatched []string
	// Unresolved are handles on record that the instance could not resolve
	// to an account - deleted, suspended or moved, say - as opposed to
	// Unmatched, where there was no handle to try in the first place.
	Unresolved []string

	// NewlyFollowed and AlreadyFollowed are the matched handles, split by
	// whether @codecheck followed them already - known in the preview, and
	// unchanged by it.
	NewlyFollowed   []string
	AlreadyFollowed []string

	// Requested is filled by confirm: the handles newly asked to join each
	// collection, keyed by its title. A collection needs the account's
	// consent, so this is a request, not immediate membership.
	Requested map[string][]string
	// Evicted counts, per collection, how many older members were dropped to
	// make room under Mastodon's cap - see mastodon.MaxCollectionItems.
	Evicted map[string]int
	// NotEligible is filled by confirm: handles Mastodon refused to request
	// for a collection because the account's own feature-approval policy
	// does not allow it yet - commonly because they do not follow @codecheck
	// back. Not an error: worth another try on a later confirm, once they do.
	NotEligible map[string][]string
	// Asked is who among NotEligible was sent a private message asking them
	// to follow back, deduplicated across collections - the only channel
	// that reaches the person themselves, this reply being a GitHub comment.
	Asked []string
}

// FollowPreview is the answer to "@chekhovbot follow <certificate>": who is
// matched, who is already followed, and the exact line that acts.
func FollowPreview(f Following) string {
	var out strings.Builder
	fmt.Fprintf(&out, "**Preview of following certificate %s's accounts**\n\n", f.Certificate)
	writeMentionGroup(&out, "codecheckers", f.Codecheckers)
	writeMentionGroup(&out, "authors", f.Authors)
	if f.Venue != "" {
		writeMentionGroup(&out, "venue", []string{f.Venue})
	}
	if len(f.Unmatched) > 0 {
		fmt.Fprintf(&out, "- no fediverse account on record for: %s\n", strings.Join(f.Unmatched, ", "))
	}
	if len(f.Unresolved) > 0 {
		fmt.Fprintf(&out, "- on record, but the instance could not resolve: %s\n", CodeList(f.Unresolved))
	}
	if f.Enabled {
		if len(f.AlreadyFollowed) > 0 {
			fmt.Fprintf(&out, "- already followed: %s\n", CodeList(f.AlreadyFollowed))
		}
		if len(f.NewlyFollowed) > 0 {
			fmt.Fprintf(&out, "- not yet followed: %s\n", CodeList(f.NewlyFollowed))
		}
	}

	switch {
	case !f.Enabled:
		out.WriteString("\nFollowing is switched off for this deployment, so `confirm` will not follow anyone or touch any collection.\n")
	case len(f.Codecheckers)+len(f.Authors) == 0 && f.Venue == "":
		out.WriteString("\nNobody on this certificate has a fediverse account on record.\n")
	default:
		fmt.Fprintf(&out, "\nTo follow whoever is not yet followed, and request the Codecheckers, Authors and Venues collections for them, write:\n\n    %s follow %s confirm\n",
			Bot, f.Certificate)
	}
	return out.String()
}

// FollowPosted is the answer to a confirm that ran.
func FollowPosted(f Following) string {
	var out strings.Builder
	fmt.Fprintf(&out, "**Followed for certificate %s**\n\n", f.Certificate)
	if len(f.NewlyFollowed) > 0 {
		fmt.Fprintf(&out, "- followed: %s\n", CodeList(f.NewlyFollowed))
	} else {
		out.WriteString("- followed: nobody new, everyone matched was already followed\n")
	}
	if len(f.Unresolved) > 0 {
		fmt.Fprintf(&out, "- on record, but the instance could not resolve: %s\n", CodeList(f.Unresolved))
	}
	any := false
	for _, title := range FollowListTitles {
		if requested := f.Requested[title]; len(requested) > 0 {
			fmt.Fprintf(&out, "- requested for the %s collection: %s\n", title, CodeList(requested))
			any = true
		}
		if evicted := f.Evicted[title]; evicted > 0 {
			fmt.Fprintf(&out, "- made room in the %s collection by evicting %d older member%s\n", title, evicted, plural(evicted))
			any = true
		}
		if notEligible := f.NotEligible[title]; len(notEligible) > 0 {
			fmt.Fprintf(&out, "- not yet eligible for the %s collection (they do not follow @codecheck back): %s\n", title, CodeList(notEligible))
			any = true
		}
	}
	if len(f.Asked) > 0 {
		fmt.Fprintf(&out, "- privately asked to follow back: %s\n", CodeList(f.Asked))
		any = true
	}
	if !any {
		out.WriteString("- collections: already up to date\n")
	}
	return out.String()
}

func writeMentionGroup(out *strings.Builder, label string, handles []string) {
	if len(handles) == 0 {
		return
	}
	fmt.Fprintf(out, "- %s: %s\n", label, CodeList(handles))
}

// CodeList is a list of words, each in a code span, as a reply names labels,
// handles or venues.
func CodeList(items []string) string {
	quoted := make([]string, len(items))
	for i, item := range items {
		quoted[i] = Code(item)
	}
	return strings.Join(quoted, ", ")
}

// Code puts text somebody else wrote in a code span, where a handle does not
// notify and markup does not render. A backtick in it would end the span
// early, so it becomes a quote.
func Code(text string) string { return "`" + strings.ReplaceAll(text, "`", "'") + "`" }

// Days is a number of days as a sentence says it: "a day", "3 days".
func Days(n int) string {
	if n == 1 {
		return "a day"
	}
	return fmt.Sprintf("%d days", n)
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func humanBytes(n int) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d kB", n/(1<<10))
	default:
		return fmt.Sprintf("%d bytes", n)
	}
}

// shareLinkStart is a Zenodo share link up to its secret: what the bot knows a
// share link by, to delete the comment holding one and to cut the secret out of
// what it writes itself.
const shareLinkStart = `(?i)zenodo\.org/\S*?[?&](?:amp;)?token=`

var (
	shareLink  = regexp.MustCompile(shareLinkStart)
	shareToken = regexp.MustCompile("(" + shareLinkStart + `)[^\s&"'\x60<>()\[\]|…]+`)
)

// HoldsShareLink says text holds a Zenodo share link.
func HoldsShareLink(text string) bool { return shareLink.MatchString(text) }

// WithoutShareTokens is text with the secret of every share link cut out, for
// what the bot posts and for what it keeps in a comment of its own.
func WithoutShareTokens(text string) string { return shareToken.ReplaceAllString(text, "${1}…") }

// Defuse is how anything somebody else wrote goes into a reply.
//
// The bot quotes people - an unknown command is echoed back, a check report
// carries strings out of a codecheck.yml somebody controls - and its own
// comments are where the per-check roles are kept. An HTML comment in quoted
// text would let a stranger write what looks like a record into a comment
// authored by the bot, so the opening sequence never survives the journey.
// internal/people/record.go has the other half of that defence.
//
// Nor does the secret of a Zenodo share link: a link quoted back would be a
// second copy to use, and one nobody deletes.
func Defuse(text string) string {
	text = WithoutShareTokens(text)
	// The opener only: "-->" on its own starts nothing, and escaping it would
	// show up as literal "--&gt;" inside the code blocks of a check report,
	// where entities are not decoded.
	return strings.ReplaceAll(text, "<!--", "&lt;!--")
}

// oneLine puts a message in a table cell, or in a sentence: a GitHub error
// carries the response body, and a proxy's HTML page would otherwise end the
// row and the table with it.
func oneLine(message string) string {
	return Defuse(escapePipes(strings.Join(strings.Fields(message), " ")))
}

// A TeamState is what reading one team found, as a reply shows it. The cache
// itself is internal/people; this is the handful of fields a comment says out
// loud, so that the reply bodies stay free of what fetched them.
type TeamState struct {
	Team    string
	Members int
	// Read is when the membership in hand was read, zero when it never was.
	Read time.Time
	// Previous is when the copy this one replaced was read, zero when there
	// was none. An editor who has just changed a team wants to know whether
	// the copy being replaced already had their change in it.
	Previous time.Time
	// Problem is why the team could not be read, empty when it could.
	Problem string
}

// TeamsReply says what reading the teams found, for `teams refresh`.
//
// It names the size of each team and whether the copy it holds is current, so
// that an editor who has just added somebody can see their change arrive
// rather than trusting that it did.
func TeamsReply(states []TeamState) string {
	if len(states) == 0 {
		return "There are no teams configured, so nobody holds a standing role here.\n"
	}

	var reply strings.Builder
	refused := false
	reply.WriteString("Read the organisation's teams again:\n\n")
	reply.WriteString("| Team | Members | Read |\n|---|---|---|\n")
	for _, state := range states {
		switch {
		case state.Problem != "" && state.Members == 0:
			refused = true
			fmt.Fprintf(&reply, "| `%s` | — | could not be read: %s |\n",
				state.Team, oneLine(state.Problem))
		case state.Problem != "":
			fmt.Fprintf(&reply, "| `%s` | %d | could not be read, so the copy from %s still stands |\n",
				state.Team, state.Members, state.Read.UTC().Format(time.RFC3339))
		case state.Previous.IsZero():
			fmt.Fprintf(&reply, "| `%s` | %d | just now, for the first time |\n",
				state.Team, state.Members)
		default:
			fmt.Fprintf(&reply, "| `%s` | %d | just now, replacing the copy from %s |\n",
				state.Team, state.Members, state.Previous.UTC().Format(time.RFC3339))
		}
	}

	if refused {
		reply.WriteString("\nUntil a team can be read, nobody holds the role it carries, " +
			"so the commands that need it will refuse.\n")
	}
	return reply.String()
}

// Holders is who holds each per-check role, as a reply shows it. The record
// itself is internal/people; this is what a comment says out loud.
type Holders struct {
	HandlingEditor      string
	AssignedCodechecker string
	Authors             []string
	// Certificate is the identifier this check has reserved, empty when it
	// has none. Not a role, but part of the same record and shown by the same
	// renderer: `roles` used to leave it out while the record comment carried
	// it, which is the drift RolesTable exists to prevent.
	Certificate string
	// Repository, Type and Venue are what an editor set for the register row,
	// each empty when it is left to the issue (#21).
	Repository string
	Type       string
	Venue      string
	// Allowlist are the people an editor let task the bot on this check.
	Allowlist []string
}

// Teams are the teams the standing roles come from, for a reply that says
// where a role came from rather than only who holds it.
type Teams struct {
	Editors      string
	Codecheckers string
}

// Provenance is what a reply says about where a record came from: whether the
// bot wrote what it just read, and whether anybody has adopted an edit of it.
type Provenance struct {
	// Unsigned says the record carries no signature, which only a deployment
	// with no key of its own accepts.
	Unsigned bool
	// Why is what is wrong with the record, empty when nothing is.
	Why string
	// AcceptedBy and AcceptedAt are set when an editor has adopted an edited
	// record.
	AcceptedBy, AcceptedAt string
}

// Sentence is the provenance in words, for the foot of a reply. Empty when
// there is nothing worth saying: a record the bot wrote and nobody touched.
func (p Provenance) Sentence() string {
	var said strings.Builder
	switch {
	case p.Why != "":
		said.WriteString(TamperedNote(p.Why))
	case p.Unsigned:
		said.WriteString("\nThis record is unsigned: I have no key.\n")
	}
	said.WriteString(adoptionNote(p.AcceptedBy, p.AcceptedAt))
	return said.String()
}

// AcceptedReply says that an editor has adopted a record the bot did not
// write.
func AcceptedReply(holders Holders, editor string, signed bool, when time.Time) string {
	var reply strings.Builder
	reply.WriteString("✔ Adopted.\n\n")
	reply.WriteString(RolesTable(holders))
	if signed {
		reply.WriteString("\nSigned again.\n")
	} else {
		reply.WriteString("\nStill unsigned: I have no key.\n")
	}
	reply.WriteString(entry("adopted", editor, when))
	return reply.String()
}

// RecordNote is the foot of the comment the bot keeps a check's record in: what
// the comment is, and what editing it by hand would and would not do.
//
// Here rather than in internal/people because every other rendering of a
// record is here, and two wordings of the same fact drift.
func RecordNote(acceptedBy, acceptedAt string, signed bool) string {
	var note strings.Builder
	note.WriteString("\nI read the record at the top, not this table.")
	if signed {
		note.WriteString(" It is signed.\n")
	} else {
		note.WriteString(" It is unsigned.\n")
	}
	note.WriteString(adoptionNote(acceptedBy, acceptedAt))
	return note.String()
}

// adoptionNote says that an editor adopted a record the bot did not write. One
// wording, used in the record comment and in a reply.
func adoptionNote(by, at string) string {
	if by == "" {
		return ""
	}
	return fmt.Sprintf("\nAdopted by `@%s`, %s.\n", by, at)
}

// TamperedNote is what the bot says about a record that no longer matches its
// signature: in a reply to a command it will not carry out, and under the
// roles it still shows.
//
// It says what happened to the record, not who did it - the bot cannot tell,
// and saying so would be a guess dressed as a fact.
func TamperedNote(why string) string {
	return fmt.Sprintf("\n⚠ **The record of this check was edited after I wrote it**: %s. "+
		"I will not change it - the roles or the certificate identifier - "+
		"nor take its word for who may ask me, "+
		"until an editor runs `%s record accept`.\n",
		why, Bot)
}

// RolesTable is the per-check roles as a table. One renderer, used by the
// `roles` reply and by the record comment the bot keeps in the issue, so that
// the two readings of the same fact cannot drift apart.
func RolesTable(holders Holders) string {
	var table strings.Builder
	table.WriteString("**Roles on this check**\n\n")
	table.WriteString("| Role | Who |\n|---|---|\n")
	fmt.Fprintf(&table, "| %s | %s |\n", RoleHandlingEditor, mention(holders.HandlingEditor))
	fmt.Fprintf(&table, "| %s | %s |\n", RoleAssignedCodechecker, mention(holders.AssignedCodechecker))
	fmt.Fprintf(&table, "| %s | %s |\n", RoleAuthor, mentions(holders.Authors))
	table.WriteString(CertificateLine(holders.Certificate))
	table.WriteString(RowLine(holders))
	table.WriteString(AllowlistLine(holders.Allowlist))
	return table.String()
}

// AllowlistLine is who an editor let task the bot on this check, empty when
// nobody - and it must be: the bot checks a record by writing its comment
// again, so a line every record gained would read as every record edited.
func AllowlistLine(handles []string) string {
	if len(handles) == 0 {
		return ""
	}
	return fmt.Sprintf("\n**Also may ask me here**: %s\n", mentions(handles))
}

// RolesReply says who holds which role on this check, and where each role
// comes from - the issue, or a team the organisation maintains.
func RolesReply(holders Holders, teams Teams, asker Roles, told Provenance) string {
	var reply strings.Builder
	reply.WriteString(RolesTable(holders))
	reply.WriteString(told.Sentence())
	fmt.Fprintf(&reply, "\nStanding roles: the `%s` and `%s` teams on GitHub.\n",
		teams.Editors, teams.Codecheckers)

	if len(asker) > 0 {
		names := make([]string, 0, len(asker))
		for _, role := range asker {
			names = append(names, string(role))
		}
		fmt.Fprintf(&reply, "\nYou are %s here.\n", strings.Join(names, " and "))
	}
	return reply.String()
}

// AssignedReply says what an assignment did, and is the record of it.
//
// One comment, not two: the confirmation carries what a separate audit entry
// would have said - who asked, what changed, and when. The roles comment above
// always shows the current state, so the thread has to be what says how it got
// there. It matters most when the record is gone: a comment somebody deleted
// leaves these behind, and a check can be reconstructed from them.
//
// onTheIssue is the reply's lines about the issue rather than the record - what
// AssigneeNote said about its assignee, and what LabelChanges said about the
// queue label - empty when there was nothing to say.
func AssignedReply(role Role, handle, replaced, onTheIssue, by string, when time.Time) string {
	var reply strings.Builder
	fmt.Fprintf(&reply, "✔ %s is now the %s of this check.\n", mention(handle), role)
	if replaced != "" {
		fmt.Fprintf(&reply, "\nReplaces %s.\n", mention(replaced))
	}
	if onTheIssue != "" {
		fmt.Fprintf(&reply, "\n%s\n", onTheIssue)
	}
	reply.WriteString(entry("assigned", by, when))
	return reply.String()
}

// AssigneeNote is what a reply says about the issue's assignee: set, not set
// and why, or nothing when there was nothing to do. The role stands either
// way, and the reply must not read as though both happened when only one did
// - which is how codecheckers/register#238 read.
func AssigneeNote(handle string, set bool, why string) string {
	switch {
	case set:
		return "✔ Assignee of this issue set."
	case why != "":
		return NotDone(fmt.Sprintf("make %s the assignee of this issue", mention(handle)), why)
	default:
		return ""
	}
}

// AssigneeIgnored is why the assignee was not set when GitHub took the request
// and left them out: it does that, without an error, for an account that may
// not be assigned on the repository.
const AssigneeIgnored = "GitHub took the request and left them out, which it does for an account " +
	"that may not be assigned here."

// UnassignFailed says the previous assignee is still on the issue, and why:
// without it the reply reads as though they had been replaced there too.
func UnassignFailed(handle, why string) string {
	return NotDone(fmt.Sprintf("take %s off as assignee of this issue", mention(handle)), why)
}

// NotDone is the line for a write a reply reports and GitHub did not take:
// what was not done, as the end of "I could not ...", and why. Marked `✖`
// like a failed rule, because on codecheckers/register#238 a refused pull
// request read "…", which says "not checked", and was easy to read past.
// One place for the mark and the punctuation, so that the next such line
// cannot be written without either.
func NotDone(what, why string) string {
	return strings.TrimSpace(fmt.Sprintf("✖ I could not %s. %s", what, Sentence(why)))
}

// Sentence makes a reason read as a sentence after another one: a capital
// first and a full stop last. A reason worded for a list - "the settings do
// not list it" - and one worded as advice both end up in prose.
func Sentence(why string) string {
	why = strings.TrimSpace(oneLine(why))
	if why == "" {
		return ""
	}
	why = strings.ToUpper(why[:1]) + why[1:]
	if !strings.HasSuffix(why, ".") {
		why += "."
	}
	return why
}

// RemovedReply says what a removal did, and is the record of it. onTheIssue
// is what is to be said about the issue - its assignee, the queue label -
// empty when nothing is.
func RemovedReply(role Role, handle string, held bool, onTheIssue, by string, when time.Time) string {
	if !held {
		return fmt.Sprintf("%s was not the %s of this check.\n", mention(handle), role)
	}
	reply := fmt.Sprintf("✔ %s is no longer the %s of this check.\n", mention(handle), role)
	if onTheIssue != "" {
		reply += "\n" + onTheIssue + "\n"
	}
	return reply + entry("removed", by, when)
}

// entry is what makes a reply the record of a change: who did it, and when.
//
// Terse on purpose. The reply is read by somebody who asked for the change and
// knows what they asked for; explaining what a comment is for belongs in the
// documentation, not in every comment.
func entry(what, by string, when time.Time) string {
	return fmt.Sprintf("\n— %s by %s, %s\n", what, mention(by), when.UTC().Format(time.RFC3339))
}

// mention writes a handle the way GitHub renders it, or an em dash for nobody.
//
// Deliberately without the @: a role table that mentions five people notifies
// five people every time somebody asks who holds what.
func mention(handle string) string {
	if handle == "" {
		return "—"
	}
	return "`@" + handle + "`"
}

func mentions(handles []string) string {
	if len(handles) == 0 {
		return "—"
	}
	written := make([]string, 0, len(handles))
	for _, handle := range handles {
		written = append(written, mention(handle))
	}
	return strings.Join(written, ", ")
}

// A CodecheckerList is one of the lists people register themselves on, as the
// reply names it: where it is, and how many people are on it.
type CodecheckerList struct {
	// Page is where a person should be sent to read the list.
	Page string
	// Count is how many entries it has, negative when it was not counted -
	// an offline bot links the lists without pretending to know their length.
	Count int
	// Problem is why it could not be read, empty when it could or when it was
	// never tried.
	Problem string
}

// CodecheckerListsReply answers "@chekhovbot codecheckers" with a link to each
// list rather than a copy of it.
//
// A copy in an issue is out of date the day somebody registers, while the file
// stays current; and the lists are long enough that pasting one would bury the
// conversation it was pasted into.
func CodecheckerListsReply(lists []CodecheckerList) string {
	if len(lists) == 0 {
		return "No codechecker lists are configured.\n"
	}

	var reply strings.Builder
	reply.WriteString("Codechecker lists, current as of now - read these rather than a copy:\n\n")
	for _, list := range lists {
		page := list.Page
		switch {
		case list.Problem != "":
			fmt.Fprintf(&reply, "- [%s](%s) — could not read it: %s\n",
				nameOfList(page), page, oneLine(list.Problem))
		case list.Count < 0:
			fmt.Fprintf(&reply, "- [%s](%s)\n", nameOfList(page), page)
		default:
			fmt.Fprintf(&reply, "- [%s](%s) — %d entr%s\n",
				nameOfList(page), page, list.Count, entryPlural(list.Count))
		}
	}
	fmt.Fprintf(&reply, "\nTo be listed, register at [codecheckers/codecheckers]"+
		"(https://github.com/codecheckers/codecheckers).\n")
	return reply.String()
}

// nameOfList is the file a list URL ends in, which is what people call it.
func nameOfList(url string) string { return path.Base(url) }

func entryPlural(n int) string {
	if n == 1 {
		return "y"
	}
	return "ies"
}

// A Candidate is one suggested codechecker, as the reply shows them. The
// ranking itself is internal/suggest; this is what a comment says out loud.
type Candidate struct {
	Handle string
	Name   string
	// Why is what they share with this check, in words, and for a random pick
	// the languages they declare.
	Why string
	// Registration is the number of their registration issue in the lists
	// repository, or empty when the list does not record it.
	Registration string
	// Activity is what the register says they have done, or nil when that is
	// not known: no ORCID in the list, or a page that could not be read.
	Activity *check.Activity
}

// A Source is something that was read for an answer: what it is, in words, and
// its address, empty for what is in the thread itself.
type Source struct {
	What string
	URL  string
}

// A LeftOut is somebody deliberately not suggested, and the reason.
type LeftOut struct {
	Handle string
	Why    string
}

// Suggestions is the answer to "@chekhovbot codecheckers suggest".
type Suggestions struct {
	// Candidates are the matches, and Random who was picked at random.
	Candidates []Candidate
	Random     []Candidate
	// ListsRepository is owner/repo of the lists, where the registration
	// issues are; without it the column has nothing to link to.
	ListsRepository string
	LeftOut         []LeftOut
	// Read is what the answer was taken from.
	Read []Source
	// Unread is what could not be read, and why; the command answers with
	// what it has rather than failing on one source.
	Unread []string
	// Languages and Fields are what the check was matched on: what the
	// suggestions actually share with it, when there are any, and otherwise
	// what was looked for. A metadata source can say thirty things a paper is
	// about, and a reader wants the handful that decided the answer.
	Languages []string
	Fields    []string
	// NotChecked names the exclusions that could not be applied - on the
	// command line there is no issue, so this check's roles are unknown.
	NotChecked []string
	// Matched is how many codecheckers share anything with this check, of
	// which Candidates is the first few.
	Matched int
	// Considered is how many codecheckers were read from the lists.
	Considered int
	// Sorted says the candidates are in order of their checks and their
	// registration, not of how well they fit.
	Sorted bool
	// NothingToMatchOn says nothing was named that a codechecker could be
	// matched to, which the reply asks for.
	NothingToMatchOn bool
	// SaidNothing says what was named was read, and names nothing anybody
	// declares.
	SaidNothing bool
	// Undistinguished says the shortlist is not in order of fitness, because
	// nothing about the check separates the people on it.
	Undistinguished bool
}

// SuggestionsReply names the candidates without mentioning them.
//
// Every handle is in backticks, deliberately: asking me who could check a paper
// must not notify half the community. The editor mentions whom they choose.
func SuggestionsReply(s Suggestions) string {
	var reply strings.Builder

	people := len(s.Candidates) + len(s.Random)
	if people == 0 {
		reply.WriteString("No codechecker to suggest.\n")
	} else {
		both := len(s.Candidates) > 0 && len(s.Random) > 0
		fmt.Fprintf(&reply, "%s, of %d listed%s:\n\n",
			describeShortlist(len(s.Candidates), s.Matched, len(s.Random)), s.Considered, describeOrder(s.Sorted, both))
		reply.WriteString("| Handle | Codechecker | Declares | Checks | Last check | Works | Registration |\n" +
			"|---|---|---|---|---|---|---|\n")
		for _, candidate := range s.Candidates {
			reply.WriteString(suggestionRow(candidate, "", s.ListsRepository))
		}
		for _, candidate := range s.Random {
			reply.WriteString(suggestionRow(candidate, " "+randomMark, s.ListsRepository))
		}
		if s.Undistinguished {
			reply.WriteString("\nAll matches share the same terms. " +
				"Please provide work DOI or abstract for better matches.\n")
		}
	}

	// In the open is what an editor has to act on or allow for; how the answer
	// came about is folded away.
	if s.NothingToMatchOn {
		reply.WriteString("\n" + NothingToMatchOn)
	}
	if s.SaidNothing {
		reply.WriteString("\nWhat was read names no language or field that a codechecker declares. " +
			"The work DOI or the abstract may say more.\n")
	}
	if matched := describeMatch(s); matched != "" && s.onlyRandom() {
		// The people above are not matches, and must not read as such.
		// Whoever does match may be among those left out below.
		fmt.Fprintf(&reply, "\nNobody available matches %s.\n", matched)
	}
	for _, note := range s.NotChecked {
		fmt.Fprintf(&reply, "\n%s\n", oneLine(note))
	}
	for _, problem := range s.Unread {
		fmt.Fprintf(&reply, "\nCould not read %s.\n", oneLine(problem))
	}

	if details := suggestionDetails(s); people == 0 {
		reply.WriteString(details)
	} else {
		fmt.Fprintf(&reply, "\n<details>\n<summary>Details</summary>\n%s\n</details>\n", details)
	}
	return reply.String()
}

// onlyRandom says nobody shown is a match.
func (s Suggestions) onlyRandom() bool { return len(s.Candidates) == 0 && len(s.Random) > 0 }

// suggestionDetails is how the answer came about: what was matched on, who was
// left out, and everything that was read.
func suggestionDetails(s Suggestions) string {
	var details strings.Builder
	if len(s.Candidates)+len(s.Random) > 0 {
		details.WriteString("\nChecks as codechecker and works as author are from the register.\n" +
			"\nHandles are in backticks, so nobody is notified. " +
			"`" + Bot + " assign @user as codechecker` records your choice.\n")
	}
	if matched := describeMatch(s); matched != "" && !s.onlyRandom() {
		fmt.Fprintf(&details, "\nMatched on %s.\n", matched)
	}
	if len(s.LeftOut) > 0 {
		left := make([]string, 0, len(s.LeftOut))
		for _, out := range s.LeftOut {
			left = append(left, fmt.Sprintf("`@%s` (%s)", out.Handle, out.Why))
		}
		fmt.Fprintf(&details, "\nLeft out: %s.\n", strings.Join(left, ", "))
	}
	if len(s.Read) > 0 {
		details.WriteString("\nRead:\n\n")
		for _, source := range s.Read {
			fmt.Fprintf(&details, "- %s", oneLine(WithoutMentions(source.What)))
			if source.URL != "" {
				fmt.Fprintf(&details, ": <%s>", Defuse(inAngles.Replace(source.URL)))
			}
			details.WriteString("\n")
		}
	}
	return details.String()
}

// inAngles keeps an address whole between angle brackets, and from naming
// somebody: the end of one can be a file somebody else named.
var inAngles = strings.NewReplacer("<", "%3C", ">", "%3E", " ", "%20", "@", "%40")

// randomMark stands beside the handle of a random pick.
const randomMark = "🎲"

// activityCells are the checks, last check and works of a candidate. Nothing
// done is a zero, and not known is a question mark: an editor would read a
// zero as a newcomer.
func activityCells(activity *check.Activity) string {
	if activity == nil {
		return "? | ? | ?"
	}
	last := "-"
	if !activity.LastCheck.IsZero() {
		last = activity.LastCheck.Format(time.DateOnly)
	}
	return fmt.Sprintf("%d | %s | %d", activity.Checks, last, activity.Works)
}

// registrationLink is a candidate's registration issue as an icon to click, with
// its number when pointed at, or a dash when the list does not record one. The
// number is the list's own and was checked to be digits when it was read; the
// repository is the settings'.
func registrationLink(repository, number string) string {
	if repository == "" || number == "" {
		return "-"
	}
	// redirect.github.com is GitHub's own way to link without leaving a
	// "mentioned this" event on the issue: asking who could check a paper must
	// not write on the registration of everybody it names.
	return fmt.Sprintf(`[🔗](https://redirect.github.com/%s/issues/%s "registration issue %s")`, repository, number, number)
}

// WithoutMentions writes an at sign so that it cannot notify anybody.
//
// A name comes out of a list people fill in about themselves, and a name with
// an @ in it would mention whoever owns that handle from a reply whose whole
// promise is that asking me notifies nobody. The entity renders as an @ and
// links to nothing.
func WithoutMentions(text string) string { return strings.ReplaceAll(text, "@", "&#64;") }

// describeShortlist says whether the reply is the whole answer or a slice of
// it. Five out of forty is a different answer from five out of five, and an
// editor choosing between them should be told which they are reading.
func describeShortlist(shown, matched, random int) string {
	if shown == 0 {
		return fmt.Sprintf("%d random codechecker%s (%s)", random, plural(random), randomMark)
	}
	described := fmt.Sprintf("%d matching codechecker%s", shown, plural(shown))
	if matched > shown {
		described = fmt.Sprintf("%d of %d matching codecheckers", shown, matched)
	}
	switch random {
	case 0:
		return described
	case 1:
		return described + " and 1 random one (" + randomMark + ")"
	default:
		return fmt.Sprintf("%s and %d random ones (%s)", described, random, randomMark)
	}
}

// describeOrder says what a list is sorted by when it is not by fit, which is
// what a reader would otherwise take it for.
func describeOrder(sorted, two bool) string {
	switch {
	case !sorted:
		return ""
	case two:
		return ", each by fewest checks first, then newest registration"
	default:
		return ", by fewest checks first, then newest registration"
	}
}

// suggestionRow is one person in the table, with a mark beside the handle.
func suggestionRow(candidate Candidate, mark, lists string) string {
	return fmt.Sprintf("| `@%s`%s | %s | %s | %s | %s |\n", candidate.Handle, mark,
		oneLine(WithoutMentions(candidate.Name)), cmp.Or(oneLine(candidate.Why), "-"),
		activityCells(candidate.Activity), registrationLink(lists, candidate.Registration))
}

// A NamedCodechecker is somebody a codecheck.yml names: their handle when they
// are on the lists, and otherwise their ORCID, if the file gives one.
type NamedCodechecker struct{ Handle, ORCID string }

// AlreadyNamedReply says the check has its codechecker, and how to record them
// on the issue. Their name is not repeated: it is whatever the file says.
//
// A list that could not be read is said, because "not on the lists" is then
// only about those that could.
func AlreadyNamedReply(file Source, named []NamedCodechecker, unreadLists []string) string {
	var reply strings.Builder
	fmt.Fprintf(&reply, "The [codecheck.yml](<%s>) already names a codechecker, so I suggest nobody else.\n\n",
		Defuse(inAngles.Replace(file.URL)))
	for _, person := range named {
		switch {
		case person.Handle != "":
			fmt.Fprintf(&reply, "- `@%s`: `%s assign @%s as codechecker`\n", person.Handle, Bot, person.Handle)
		case person.ORCID != "":
			where := "the codechecker lists"
			if len(unreadLists) > 0 {
				where = "the lists that could be read"
			}
			fmt.Fprintf(&reply, "- [%s](https://orcid.org/%s), not on %s: "+
				"`%s assign @user as codechecker`\n", person.ORCID, person.ORCID, where, Bot)
		default:
			fmt.Fprintf(&reply, "- somebody without an ORCID: `%s assign @user as codechecker`\n", Bot)
		}
	}
	reply.WriteString("\nTo find somebody else, give the work DOI or the abstract instead of the repository.\n")
	for _, list := range unreadLists {
		fmt.Fprintf(&reply, "\nCould not read %s.\n", oneLine(list))
	}
	return reply.String()
}

// NothingToMatchOn asks for what the matches need.
const NothingToMatchOn = "Nothing to match on. Please provide a repository, work DOI or " +
	"certificate without a codechecker yet, or paste the abstract under the command:\n\n" +
	"```\n" + Bot + " " + string(CodecheckersSuggest) + " github::owner/repo\n```\n"

func describeMatch(s Suggestions) string {
	var matched []string
	if len(s.Languages) > 0 {
		matched = append(matched, "languages "+codeListUpTo(s.Languages, mostTermsShown))
	}
	if len(s.Fields) > 0 {
		matched = append(matched, "fields "+codeListUpTo(s.Fields, mostTermsShown))
	}
	return strings.Join(matched, " and ")
}

// mostTermsShown is how many matched terms a line names before it stops being
// a sentence and becomes a dump.
const mostTermsShown = 8

func codeListUpTo(items []string, most int) string {
	if len(items) <= most {
		return CodeList(items)
	}
	return fmt.Sprintf("%s and %d more", CodeList(items[:most]), len(items)-most)
}

// An OutsideRequest is somebody an editor tried to give a role to who is not
// in the organisation yet, as the reply says it.
//
// The one reply in this package that writes a plain @mention. Everywhere else
// a handle is in backticks, because a reply is not the place to notify a
// person who has not asked to be in the thread - but this reply exists to
// reach the owners, who are the only people who can invite somebody in, and a
// notification is what it is for. The handles are the organisation's current
// owners, read from the organisation; nothing here writes one down. See
// CLAUDE.md -> Committing and publishing.
type OutsideRequest struct {
	// Handle is the person who is not in the organisation. In backticks, as
	// everywhere: they are being discussed, not summoned.
	Handle string
	// Role is what the editor tried to give them.
	Role Role
	// Organisation and Team are where they need to end up.
	Organisation string
	Team         string
	// Owners are the handles this reply mentions. Empty when they could not
	// be read, which the reply says rather than asking nobody.
	Owners []string
	// Unreadable is why the owners could not be read, empty when they could.
	Unreadable string
	// Asker is who asked for them, empty when nobody is known to have. One
	// of Owners is the only one asked (register#243): they can send the
	// invitation themselves, and the other owners would be handed an errand
	// somebody already holds. Anybody else leaves all of Owners asked.
	Asker string
	// Configured says the handles came from the settings rather than from the
	// organisation. The reply says so: otherwise it reads as though the
	// organisation's owners had been asked, when in a test they have not
	// been.
	Configured bool
}

// OutsideReply asks the owners to invite somebody, and says what the bot will
// do once they have.
//
// Only an organisation owner can invite somebody from outside into a team -
// GitHub's rule, not this bot's - so the division of labour is the point of
// the wording: the owners invite, the bot does the rest.
//
// Without a role it is `invite`'s ask (#68): somebody wanted on the
// codechecker list, for whom nothing on the check is waiting.
func OutsideReply(request OutsideRequest) string {
	var out strings.Builder
	out.WriteString(notInTheOrganisation(request.Handle, request.Organisation, request.Role))

	if !request.ask(&out, fmt.Sprintf("please invite `@%s` to the organisation. "+
		"I will handle the rest: once they accept, %s", request.Handle, request.rest())) {
		return out.String()
	}
	out.WriteString(request.whereToInvite())
	// What to do next, said once and honestly: the nightly sweep picks this
	// up (codecheckers/chekhov#48), so nobody has to come back to the thread,
	// and the command is offered only as a way of not waiting for it.
	fmt.Fprintf(&out, "\nOnly an owner can invite somebody from outside the organisation, "+
		"which is why this is not something I can do. I will check every night and finish "+
		"this once they have joined; `%s` does it sooner, and asks %s "+
		"again if they still have not.\n", AskAgain(request.Handle, request.Role), request.whom())
	return out.String()
}

// whereToInvite links the page that invites this very person, so that nobody
// has to look for it or search for them (#68). GitHub does not document the
// URL: it is where *Invite member* on the people page leads after the search.
func (request OutsideRequest) whereToInvite() string {
	return fmt.Sprintf("\nInvite them at https://github.com/orgs/%s/invitations/%s/edit.\n",
		request.Organisation, request.Handle)
}

// AssignAskedAlready is `assign`'s answer for somebody outside the
// organisation whom an `invite` on this check asked the owners for already:
// the role waits for them to join, and the owners are not notified again.
func AssignAskedAlready(handle string, role Role, organisation string) string {
	return notInTheOrganisation(handle, organisation, role) + "\n" + InviteAskedAlready(handle) +
		fmt.Sprintf("\nOnce they have joined, I make them the %s.\n", role)
}

// notInTheOrganisation is the first line of every answer about somebody the
// organisation does not have yet, and why a role, when one was asked for, is
// not theirs.
func notInTheOrganisation(handle, organisation string, role Role) string {
	if role == "" {
		return fmt.Sprintf("`@%s` is not in the `%s` organisation yet.\n", handle, organisation)
	}
	return fmt.Sprintf("`@%s` is not in the `%s` organisation yet, so I have not made them "+
		"the %s of this check: that role is for members of the organisation.\n",
		handle, organisation, role)
}

// asked is whom the reply notifies: the owner who asked, alone, when they
// are one, or every owner.
func (request OutsideRequest) asked() (owners []string, alone bool) {
	asker := Handle(request.Asker)
	if i := slices.IndexFunc(request.Owners, func(owner string) bool {
		return asker != "" && Handle(owner) == asker
	}); i >= 0 {
		return request.Owners[i : i+1], true
	}
	return request.Owners, false
}

// whom is who a repeated ask reaches: the owner who asked, or all of them.
func (request OutsideRequest) whom() string {
	if _, alone := request.asked(); alone {
		return "you"
	}
	return "the owners"
}

// ask writes the request to the owners - the one paragraph that notifies them
// - or why nobody could be asked, which it reports as false. please is what
// they are asked to do.
func (request OutsideRequest) ask(out *strings.Builder, please string) bool {
	if request.Unreadable != "" {
		fmt.Fprintf(out, "\nAn organisation owner has to invite them, and I could not read "+
			"who the owners are: %s\n", oneLine(request.Unreadable))
		return false
	}
	if len(request.Owners) == 0 {
		out.WriteString("\nAn organisation owner has to invite them, and I could not find one.\n")
		return false
	}
	owners, _ := request.asked()
	fmt.Fprintf(out, "\n%s — %s\n", notifying(owners), please)
	if request.Configured {
		// Said plainly: a reader must not take this for the organisation's
		// owners having been asked.
		out.WriteString("\n*This deployment is configured to ask the people above rather than " +
			"the organisation's owners, so the owners have not been notified.*\n")
	}
	return true
}

// UnmanagedTeamReply refuses a team the settings do not allow the bot to add
// to, and says which it does - a refusal that names what it would have
// accepted saves the next command.
func UnmanagedTeamReply(team string, managed []string) string {
	if len(managed) == 0 {
		return "I am not set up to put anybody in a team.\n"
	}
	return fmt.Sprintf("I can only put somebody in %s, not in `%s`.\n", CodeList(managed), team)
}

// rest is what the bot promises to do once the person has joined, said from
// what is actually true of this role: a team only for somebody who checks, and
// the issue's assignee only for the one role the issue shows.
func (request OutsideRequest) rest() string {
	var promised []string
	if request.Team != "" {
		promised = append(promised, fmt.Sprintf("put them in `%s/%s`", request.Organisation, request.Team))
	}
	if request.Role != "" {
		promised = append(promised, "record the role")
	}
	if request.Role == RoleAssignedCodechecker {
		promised = append(promised, "assign this issue to them")
	}
	switch len(promised) {
	case 0:
		return "I let you know here."
	case 1:
		return "I " + promised[0] + "."
	default:
		return "I " + strings.Join(promised[:len(promised)-1], ", ") + " and " + promised[len(promised)-1] + "."
	}
}

// AskAgain is the command that asks the owners again for somebody: the
// `assign` that wanted a role for them, or the `invite` that wanted none.
func AskAgain(handle string, role Role) string {
	if role == "" {
		return fmt.Sprintf("%s %s @%s", Bot, Invite, handle)
	}
	return fmt.Sprintf("%s %s @%s as %s", Bot, Assign, handle, role.Typed())
}

// A Swept is what one walk of the register came to, as the reply says it.
type Swept struct {
	// Issues are the open issues walked, and Closed the ones closed lately,
	// read for the follow-ups that outlive a check.
	Issues int
	Closed int
	// Registrations are the open issues of the codechecker lists, walked
	// for what an `include` left outstanding (#49).
	Registrations int
	Acted         int
	Outstanding   int
	// Nudged are the stalled checks the walk nudged, and Held the ones it
	// would have nudged had it not reached the most one walk posts.
	Nudged, Held int
	Problems     []string
}

// SweptReply says what the walk found. Short when there was nothing to do,
// which is the usual answer and should read as reassurance rather than as a
// shrug.
// mostProblemsListed bounds the problems one reply prints; see SweptReply.
const mostProblemsListed = 20

func SweptReply(swept Swept) string {
	var out strings.Builder
	fmt.Fprintf(&out, "I walked %d open issue%s", swept.Issues, plural(swept.Issues))
	if swept.Closed > 0 {
		fmt.Fprintf(&out, " and %d closed in the last ninety days", swept.Closed)
	}
	if swept.Registrations > 0 {
		fmt.Fprintf(&out, ", and %d open registration%s on the lists", swept.Registrations, plural(swept.Registrations))
	}
	out.WriteString(".\n")

	switch {
	case swept.Acted > 0:
		fmt.Fprintf(&out, "\nAnswered %d follow-up%s", swept.Acted, plural(swept.Acted))
		if swept.Outstanding > 0 {
			fmt.Fprintf(&out, ", and left %d waiting", swept.Outstanding)
		}
		out.WriteString(".\n")
	case swept.Outstanding > 0:
		fmt.Fprintf(&out, "\n%d follow-up%s waiting, none of them ready for anything yet.\n",
			swept.Outstanding, plural(swept.Outstanding))
	default:
		out.WriteString("\nNothing outstanding.\n")
	}
	if swept.Nudged > 0 {
		fmt.Fprintf(&out, "\nNudged %d stalled check%s.\n", swept.Nudged, plural(swept.Nudged))
	}
	if swept.Held > 0 {
		fmt.Fprintf(&out, "\nAt least %d more stalled check%s will be nudged on a later night: "+
			"I post only so many nudges in one walk.\n", swept.Held, plural(swept.Held))
	}

	// Bounded, because a register-wide failure - an expired token, a walk
	// that ran out of time - is one problem per open issue, and a comment
	// GitHub refuses for its length is no answer at all.
	listed := swept.Problems
	if len(listed) > mostProblemsListed {
		listed = listed[:mostProblemsListed]
	}
	for _, problem := range listed {
		fmt.Fprintf(&out, "\nCould not check: %s\n", oneLine(problem))
	}
	if left := len(swept.Problems) - len(listed); left > 0 {
		fmt.Fprintf(&out, "\nAnd %d more like that, which I have left out.\n", left)
	}
	return out.String()
}

// Joined is somebody who has accepted the organisation's invitation, and what
// was done about it.
type Joined struct {
	// Handle is who joined. In backticks, as everywhere: the reply is about
	// them, and the invitation already reached them.
	Handle string
	Role   Role
	// Taken is who holds the role now, when it went to somebody else while
	// the invitation was outstanding. The role is left with them: an editor
	// decided that after the ask, and a three-day-old record does not
	// overrule it.
	Taken string
	// Granted says the role was recorded now rather than by somebody who got
	// there first, and OnTheIssue the reply's lines about the issue: what
	// AssigneeNote said about its assignee, and what LabelChanges said about
	// the queue label.
	Granted    bool
	OnTheIssue string
	// TeamNote is what the team change came to, empty when there was nothing
	// to change.
	TeamNote string
	// Lists is where a codechecker's row is kept, for the reply to point at.
	Lists []string
	// Organisation is the one they joined, named from the settings rather
	// than written down here.
	Organisation string
	// Registration is what opening their registration on the lists came to,
	// empty when none was tried, and Registered whether one is there now, or
	// no need for one: only then is the row not a person's job (#49).
	Registration string
	Registered   bool
}

// JoinedReply says that the wait is over and what was done, for the nightly
// sweep that noticed.
func JoinedReply(joined Joined) string {
	var out strings.Builder
	fmt.Fprintf(&out, "`@%s` has joined the `%s` organisation.\n", joined.Handle, joined.Organisation)

	var did []string
	if joined.TeamNote != "" {
		did = append(did, joined.TeamNote)
	}
	if joined.Granted {
		did = append(did, fmt.Sprintf("✔ They are now the %s of this check.", joined.Role))
	}
	if joined.Taken != "" {
		did = append(did, fmt.Sprintf("The %s of this check is `@%s`, who was given the role "+
			"after I asked for the invitation, so I have left it with them.", joined.Role, joined.Taken))
	}
	if joined.OnTheIssue != "" {
		did = append(did, joined.OnTheIssue)
	}
	for _, done := range did {
		fmt.Fprintf(&out, "\n%s\n", done)
	}

	if joined.Registration != "" {
		fmt.Fprintf(&out, "\n%s", joined.Registration)
	}
	if joined.Registered {
		return out.String()
	}
	if (joined.Role == "" || joined.Role.Checks()) && len(joined.Lists) > 0 {
		out.WriteString("\nThe row in the codechecker list is still a person's job - " +
			"it carries their name, ORCID, fields and languages, which I have no way to know:\n\n")
		for _, list := range joined.Lists {
			fmt.Fprintf(&out, "- [%s](%s)\n", nameOfList(list), list)
		}
	}
	return out.String()
}

// mostOwnersMentioned is how many owners one reply will notify. Asking three
// people to do a thing gets it done; asking thirty is a broadcast.
const mostOwnersMentioned = 3

// notifying writes handles so that GitHub notifies their owners: the one
// place in this package that does, see OutsideRequest. Not to be confused
// with mentions above, which writes a handle in backticks precisely so that
// it does not.
func notifying(handles []string) string {
	// Bounded, because a large organisation would otherwise make one
	// paragraph that notifies everybody holding owner rights.
	if len(handles) > mostOwnersMentioned {
		handles = handles[:mostOwnersMentioned]
	}
	named := make([]string, 0, len(handles))
	for _, handle := range handles {
		named = append(named, "@"+handle)
	}
	switch len(named) {
	case 0:
		// Guarded against by every caller, and guarded here too: the last
		// branch indexes named[:len-1], which would panic.
		return ""
	case 1:
		return named[0]
	case 2:
		return named[0] + " and " + named[1]
	default:
		return strings.Join(named[:len(named)-1], ", ") + " and " + named[len(named)-1]
	}
}
