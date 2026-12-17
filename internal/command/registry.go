package command

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Groups the listing is arranged in, in the order they are shown: the steps of
// a check, then what is arranged around it, then the codechecker lists'
// commands, which are not steps of a check. Within a group the commands are in
// the order somebody would use them, which is the order of the registry.
//
// A group is a topic and says nothing about who may run its commands. The help
// page divides by that first (EditorsOnly), so a group can be in two of its
// sections: `roles` is for anyone, `assign` beside it for editors.
const (
	GroupBasics       = "Basics"
	GroupRun          = "Run and register a check"
	GroupAfter        = "After publication"
	GroupCodecheckers = "Codecheckers"
	GroupRoles        = "Roles and access"
	GroupCertificates = "Certificate and register row"
	GroupUpkeep       = "Upkeep"
	GroupLists        = "Codechecker registrations"
)

// A Definition is one command the bot knows: what it is called, what it does,
// and who may run it.
//
// The registry is the single source for all of that. The help listing is
// generated from it, so a command cannot be added and then forgotten in the
// documentation - which is the whole point of having a registry rather than a
// switch.
//
// A Definition's Name may be a **phrase** - `check ready` - and then it is a
// subcommand: the parser tries the longest phrase first and the first word
// alone last, and a subcommand may have its own, `codecheckers suggest
// random`. A subcommand is its own entry, with its own role, summary and line
// in the listing, which is the point: `certificate` is for anyone and
// `certificate set` is for editors, and a command someone may not run is absent
// from the listing rather than shown and refused.
//
// A phrase is the subject first and then what to do with it - `certificate
// set`, `codecheckers suggest` - so that the commands about one thing sit
// together in the listing (#56). The forms written verb first before that,
// `set certificate` and the rest, are Aliases: an alias may be a phrase too,
// and is looked up whole, so nobody who learned the old form is turned away.
type Definition struct {
	Name    Name
	Aliases []string
	// Summary is one line, shown in the listing, as Markdown, and on the help
	// page, which renders backtick spans and no other markup.
	Summary string
	// Usage is how the command is written, without the mention.
	Usage string
	Group string
	// Roles are who may run the command: any one of them is enough. Usually
	// one; `start` is the codechecker's own command and an editor's
	// alike. Asked only of somebody the bot takes commands from at all, which
	// is decided before any command is (internal/bot/gate.go).
	Roles Roles
	// Hidden keeps a working command out of the listing. hello is hidden
	// because it is a smoke test rather than something a codechecker needs,
	// and thanks and goodbye because a listing is for what to do next, not for
	// manners. panic is hidden and the editors': a test of the error reports
	// (#73), never suggested for a typo either.
	Hidden bool
	// WarnsUnreserved marks a command that sets up or looks over a check, and
	// so says when the check has no certificate identifier reserved and
	// should have one by now (internal/bot/unreserved.go).
	WarnsUnreserved bool
	// AboutTheCheck says this command's subject is the state of the check
	// rather than something the check happens to be on - so a label that no
	// longer describes the check belongs under its answer. Here rather than
	// in the command, so that "at most one such note per reply" is a property
	// of the dispatch and not something each command remembers; see
	// labels.go, and codecheckers/chekhov#44. A command whose subject is not
	// the check - check, rules, version, hello - leaves it off.
	AboutTheCheck bool
	// Lists says the command is answered on the codechecker lists, in a
	// registration issue, and nowhere else (#49). The two repositories have
	// commands of their own: a check has no registration and a registration
	// no check, so each listing shows only its own, and a command asked in
	// the wrong place is told where it belongs.
	Lists bool
	// In says where a command of the lists belongs, when that is neither any
	// issue nor a registration: see Where.
	In string
	// AnyListsIssue says a command of the lists is answered on any issue
	// there: it opens a registration rather than answering one. The others
	// need an issue labelled as a registration.
	AnyListsIssue bool
	// AsksAbout says a mention in this command is the asking - to notify the
	// person it names, or to let them ask the bot - and so not their having
	// taken part in the issue; see mentionedOutsideAsking in internal/bot.
	AsksAbout bool
	// NamesInFull says the command's last argument is a name written out -
	// a venue, "J. Stat. Softw." - whose full stop is its own rather than
	// the sentence's, so Parse leaves it on. See arguments in command.go.
	NamesInFull bool
	// TakesProse says any word may follow the command, as what a check is
	// about, so none is taken for a mistyped subcommand: `math` is a subject
	// and not `match`.
	TakesProse bool
	// OnlyTargets says the phrase is this command only when every word after it
	// is a repository, a DOI or a certificate, or there is none:
	// `codecheckers suggest random forests` is about random forests.
	OnlyTargets bool
}

// registry is every command the bot answers to.
var registry = []Definition{
	{
		Name:    Commands,
		Aliases: []string{"help"},
		Summary: "List the commands you can use",
		Usage:   "commands",
		Group:   GroupBasics,
		Roles:   Roles{RoleAnyone},
	},
	{
		Name:    Version,
		Summary: "Report which build is running, and which register it works on",
		Usage:   "version",
		Group:   GroupBasics,
		Roles:   Roles{RoleAnyone},
	},
	{
		Name:    Hello,
		Summary: "Check that the bot is awake",
		Usage:   "hello",
		Group:   GroupBasics,
		Roles:   Roles{RoleAnyone},
		Hidden:  true,
	},
	{
		Name:    Thanks,
		Aliases: []string{"thank", "thx", "cheers"},
		Summary: "Acknowledge thanks, in the words of the bot's namesake",
		Usage:   "thanks",
		Group:   GroupBasics,
		Roles:   Roles{RoleAnyone},
		Hidden:  true,
	},
	{
		Name:    Goodbye,
		Aliases: []string{"bye", "farewell"},
		Summary: "Sign off when a check ends",
		Usage:   "goodbye",
		Group:   GroupBasics,
		Roles:   Roles{RoleAnyone},
		Hidden:  true,
	},
	{
		Name:    CheckReady,
		Summary: "Say whether a check can start: a README, a `codecheck.yml` with a manifest, a licence, and a paper",
		Usage:   "check ready [<repository>|<certificate>]",
		Group:   GroupRun,
		Roles:   Roles{RoleAnyone},
	},
	{
		Name:          Start,
		Aliases:       []string{"check start", "codecheck start"},
		Summary:       "Begin this check: the labels, what the repository holds, and the checklist",
		Usage:         "start [<repository>|<certificate>]",
		Group:         GroupRun,
		Roles:         Roles{RoleEditor, RoleAssignedCodechecker},
		AboutTheCheck: true,
	},
	{
		Name:            Status,
		WarnsUnreserved: true,
		Summary:         "Say where this check stands: the record, the labels, the certificate on Zenodo, and what is still open",
		Usage:           "status [<repository>|<certificate>]",
		Group:           GroupRun,
		Roles:           Roles{RoleAnyone},
		AboutTheCheck:   true,
	},
	{
		Name:      Remind,
		AsksAbout: true,
		Summary:   "Remind yourself, or somebody on this check (" + RemindOthers.Who() + " only), in some days or weeks; a reason can follow on the next lines",
		Usage:     "remind me|@user in <n> days|weeks",
		Group:     GroupRun,
		// Anyone may remind themselves; who may remind somebody else is
		// decided in the command, because it depends on whom it names.
		Roles: Roles{RoleAnyone},
	},
	{
		Name:    Check,
		Summary: "Validate a `codecheck.yml` against the CODECHECK rules, describe the repository under check, or ask whether its links answer",
		Usage:   "check [config|metadata [references]|bundle|report|certificate|repository|links] <repository, or certificate>",
		Group:   GroupRun,
		Roles:   Roles{RoleAnyone},
	},
	{
		Name:            CheckZenodo,
		WarnsUnreserved: true,
		Summary:         "Audit the certificate's Zenodo record, or a draft by its share link, against the community's curation policy",
		Usage:           "check zenodo [<DOI>|<record link>|<share link>]",
		Group:           GroupRun,
		Roles:           Roles{RoleAnyone},
	},
	{
		Name:    Rules,
		Summary: "Say which rules I judge by, and whether they are the register's current ones",
		Usage:   "rules",
		Group:   GroupRun,
		Roles:   Roles{RoleEditor},
	},
	{
		Name:          Finish,
		Aliases:       []string{"check finish", "codecheck finish"},
		Summary:       "Finish this check: run the rules, move the labels, and point at `register`",
		Usage:         "finish [<repository>|<certificate>]",
		Group:         GroupRun,
		Roles:         Roles{RoleEditor},
		AboutTheCheck: true,
	},
	{
		Name:            CheckRegister,
		WarnsUnreserved: true,
		Summary:         "Build this check's register row and run the rules on it, before anything is written",
		Usage:           "check register [<repository>] [<type>] [<venue>]",
		Group:           GroupRun,
		Roles:           Roles{RoleAnyone},
		AboutTheCheck:   true,
		NamesInFull:     true,
	},
	{
		Name:            Register,
		WarnsUnreserved: true,
		Summary:         "Open the pull request adding this check's row to `register.csv`, once the rules allow it",
		Usage:           "register [<repository>] [<type>] [<venue>]",
		Group:           GroupRun,
		Roles:           Roles{RoleEditor},
		AboutTheCheck:   true,
		NamesInFull:     true,
	},
	{
		Name:    Announce,
		Summary: "Toot about a published certificate: a preview first, then `confirm` to post",
		Usage:   "announce <certificate> [confirm]",
		Group:   GroupAfter,
		Roles:   Roles{RoleEditor},
	},
	{
		Name: Follow,
		Summary: "Follow a certificate's accounts and curate the Codecheckers/Authors/Venues collections: " +
			"a preview first, then `confirm` to act",
		Usage: "follow <certificate> [confirm]",
		Group: GroupAfter,
		Roles: Roles{RoleEditor},
	},
	{
		Name:    ListCodecheckers,
		Summary: "Say where the lists of codecheckers are",
		Usage:   "codecheckers",
		Group:   GroupCodecheckers,
		Roles:   Roles{RoleEditor},
	},
	{
		Name:          CodecheckersSuggest,
		Aliases:       []string{"suggest codecheckers", "suggest codechecker"},
		Summary:       "Propose codecheckers for this check: the 5 best matches for a repository, a DOI, or a pasted abstract, and 3 picked at random. A repository or certificate whose codecheck.yml already names a codechecker is answered with them instead",
		Usage:         "codecheckers suggest [<repository>|<DOI>|<certificate>]",
		Group:         GroupCodecheckers,
		Roles:         Roles{RoleEditor},
		TakesProse:    true,
		AboutTheCheck: true,
	},
	{
		Name:          CodecheckersMatch,
		Aliases:       []string{"suggest codecheckers match", "suggest codechecker match"},
		Summary:       "Propose only the best matches for this check, best first; a certificate only while no codechecker is named",
		Usage:         "codecheckers suggest match [<repository>|<DOI>|<certificate>]",
		Group:         GroupCodecheckers,
		Roles:         Roles{RoleEditor},
		AboutTheCheck: true,
	},
	{
		Name:          CodecheckersRandom,
		Aliases:       []string{"suggest codecheckers random", "suggest codechecker random"},
		Summary:       "Propose 5 codecheckers without an open check, picked at random; a certificate only while no codechecker is named",
		Usage:         "codecheckers suggest random [<repository>|<DOI>|<certificate>]",
		Group:         GroupCodecheckers,
		Roles:         Roles{RoleEditor},
		OnlyTargets:   true,
		AboutTheCheck: true,
	},
	{
		Name:      Invite,
		AsksAbout: true,
		Summary:   "Open a registration on the codechecker list for somebody, and ask the owners to invite them if they are not in the organisation yet",
		Usage:     "invite @user",
		Group:     GroupCodecheckers,
		Roles:     Roles{RoleEditor},
	},
	{
		Name:            Assign,
		WarnsUnreserved: true,
		Summary:         "Give somebody a role on this check",
		Usage:           "assign @user as codechecker|author|handling editor [in <team>]",
		Group:           GroupRoles,
		Roles:           Roles{RoleEditor},
		AboutTheCheck:   true,
	},
	{
		Name:          Remove,
		Summary:       "Take a role away again",
		Usage:         "remove @user as codechecker|author|handling editor",
		Group:         GroupRoles,
		Roles:         Roles{RoleEditor},
		AboutTheCheck: true,
	},
	{
		Name:          ListRoles,
		Summary:       "Say who holds which role on this check",
		Usage:         "roles",
		Group:         GroupRoles,
		Roles:         Roles{RoleAnyone},
		AboutTheCheck: true,
	},
	{
		Name:      Allowlist,
		AsksAbout: true,
		Summary:   "Say who an editor has added to those who may ask me on this check",
		Usage:     "allowlist",
		Group:     GroupRoles,
		Roles:     Roles{RoleAnyone},
	},
	{
		Name:      AllowlistAdd,
		AsksAbout: true,
		Summary:   "Let somebody ask me on this check who otherwise could not; it gives them no role",
		Usage:     "allowlist add @user",
		Group:     GroupRoles,
		Roles:     Roles{RoleEditor},
	},
	{
		Name:      AllowlistRemove,
		AsksAbout: true,
		Summary:   "Take somebody off this check's allowlist",
		Usage:     "allowlist remove @user",
		Group:     GroupRoles,
		Roles:     Roles{RoleEditor},
	},
	{
		Name:    Certificate,
		Summary: "Say which certificate identifier this check holds",
		Usage:   "certificate",
		Group:   GroupCertificates,
		Roles:   Roles{RoleAnyone},
	},
	{
		Name:    CertificateNext,
		Aliases: []string{"next certificate"},
		Summary: "Say which certificate identifier comes next, from `register.csv` and the issues",
		Usage:   "certificate next",
		Group:   GroupCertificates,
		Roles:   Roles{RoleEditor},
	},
	{
		Name:    CertificateSet,
		Aliases: []string{"set certificate"},
		Summary: "Reserve a certificate identifier for this check: the next one, or the one given",
		Usage:   "certificate set [YYYY-NNN] [anyway]",
		Group:   GroupCertificates,
		Roles:   Roles{RoleEditor},
	},
	{
		Name:    Repository,
		Summary: "Say which repository this check's register row names, and where that came from",
		Usage:   "repository",
		Group:   GroupCertificates,
		Roles:   Roles{RoleAnyone},
	},
	{
		Name:            RepositorySet,
		WarnsUnreserved: true,
		Aliases:         []string{"set repository"},
		Summary:         "Record the repository this check's register row names, where the issue's Repository line does not",
		Usage:           "repository set <repository>",
		Group:           GroupCertificates,
		Roles:           Roles{RoleEditor},
	},
	{
		Name:    Venue,
		Summary: "Say the Type and Venue this check's register row would get, and warn when they are not set or `venues.csv` does not list the venue",
		Usage:   "venue",
		Group:   GroupCertificates,
		Roles:   Roles{RoleAnyone},
	},
	{
		Name:            VenueSet,
		WarnsUnreserved: true,
		Aliases:         []string{"set venue"},
		Summary:         "Record the Type and Venue of this check's register row, where its labels do not say",
		Usage:           "venue set [<type>] <venue>",
		Group:           GroupCertificates,
		Roles:           Roles{RoleEditor},
		NamesInFull:     true,
	},
	{
		Name:    RecordAccept,
		Aliases: []string{"accept record", "accept roles", "accept"},
		Summary: "Adopt the record of this check - roles, certificate - after somebody edited it",
		Usage:   "record accept",
		Group:   GroupUpkeep,
		Roles:   Roles{RoleEditor},
	},
	{
		Name:    Nudge,
		Summary: "Pick up what earlier replies left outstanding, across the register",
		Usage:   "nudge",
		Group:   GroupUpkeep,
		Roles:   Roles{RoleEditor},
	},
	{
		Name:    TeamsRefresh,
		Aliases: []string{"refresh teams", "refresh"},
		Summary: "Read the organisation's teams again, after a membership change, to ensure access " +
			"to bot commands for example; currently, the list is refreshed every 24 hours",
		Usage: "teams refresh",
		Group: GroupUpkeep,
		Roles: Roles{RoleEditor},
	},
	{
		Name: Log,
		Summary: "Put what the bot logged about this check in the private log repository, " +
			"assigned to you; the reply here is the link alone",
		Usage: "log",
		Group: GroupUpkeep,
		Roles: Roles{RoleEditor},
	},
	{
		Name: LogSweep,
		Summary: "Put what the bot logged about no check - the nightly sweep, its start, the teams - " +
			"in the private log repository, assigned to you",
		Usage: "log sweep",
		Group: GroupUpkeep,
		Roles: Roles{RoleEditor},
	},
	{
		// Hidden and the editors': it is a test of the error reports, not
		// something a codechecker needs, and the panic it causes reaches the
		// admin issue and the private log repository.
		Name:    Panic,
		Summary: "Panic on purpose, to test that errors are reported in the private log repository",
		Usage:   "panic",
		Group:   GroupUpkeep,
		Roles:   Roles{RoleEditor},
		Hidden:  true,
	},
	{
		Name:    IncludeCheck,
		Summary: "Say what a registration as a codechecker still needs: the row, the ORCID, a way to reach you, and whether you are listed already",
		Usage:   "include check",
		Group:   GroupLists,
		Roles:   Roles{RoleAnyone},
		Lists:   true,
	},
	{
		Name:          IncludeOpen,
		AsksAbout:     true,
		Summary:       "Open a registration for somebody, asking for their row",
		Usage:         "include open @handle",
		Group:         GroupLists,
		Roles:         Roles{RoleEditor},
		Lists:         true,
		AnyListsIssue: true,
	},
	{
		Name:    Include,
		Summary: "Add a registered codechecker: the pull request adding their row to the list, and the team once they are in the organisation",
		Usage:   "include",
		Group:   GroupLists,
		Roles:   Roles{RoleEditor},
		Lists:   true,
	},
	{
		Name:          ECRConfirm,
		Summary:       "Record that you checked somebody's early-career date, with the link you checked it against",
		Usage:         "ecr confirm [<YYYY-MM|open|expired>] <source link>",
		Group:         GroupLists,
		Roles:         Roles{RoleEditor},
		Lists:         true,
		AnyListsIssue: true,
		In:            "a registration issue or a pull request",
	},
}

// groupAliases are other words for a command and everything under it:
// `codecheck ready` is `check ready`, as people write it on a CODECHECK issue
// (codecheckers/register#242). Here rather than in each entry's Aliases, so
// that the next `check` subcommand has it too.
var groupAliases = map[Name]string{Check: "codecheck"}

// index maps every spelling of a command to its definition. A phrase is keyed
// whole, so that looking one up is the same operation as looking up a word.
var index = func() map[string]Definition {
	byWord := make(map[string]Definition, len(registry)*2)
	for _, definition := range registry {
		for _, spelling := range definition.spellings() {
			byWord[spelling] = definition
		}
	}
	return byWord
}()

// longestPhrase is how many words the longest spelling of any command has,
// which is as far as the parser has to look.
var longestPhrase = func() int {
	longest := 0
	for spelling := range index {
		longest = max(longest, len(strings.Fields(spelling)))
	}
	return longest
}()

// Definitions returns the registry, in listing order.
func Definitions() []Definition { return registry }

// Lookup finds the command a word names, aliases included.
func Lookup(word string) (Definition, bool) {
	definition, found := index[normalize(word)]
	return definition, found
}

// normalize is what a command word looks like once the sentence around it is
// taken off: "Thanks!" and "check." are the command with the punctuation of
// the comment they were written in. Lookup and Suggest both go through it, so
// that a typo is measured against the same word a match would have been.
func normalize(word string) string {
	return strings.TrimRight(strings.ToLower(strings.TrimSpace(word)), sentencePunctuation)
}

// sentencePunctuation is what a sentence ends a command with: taken off the
// command word, and off its last argument (see arguments in command.go).
const sentencePunctuation = "!.,;:?"

// Permits reports whether somebody's roles let them run the command: any one
// of the roles the command names is enough.
func (d Definition) Permits(roles Roles) bool {
	return slices.ContainsFunc(d.Roles, roles.Has)
}

// EditorsOnly reports whether nobody but an editor may run the command, which
// is what puts it among the help page's "Editor commands".
func (d Definition) EditorsOnly() bool {
	return slices.Equal(d.Roles, Roles{RoleEditor})
}

// Who is who the command is for, in words, for the refusal that has to say
// what the asker would have to be. One function, so the refusal and anything
// else describing the command cannot word it differently.
func (d Definition) Who() string {
	who := make([]string, 0, len(d.Roles))
	for _, may := range d.Roles {
		who = append(who, may.Description())
	}
	return list(who, "or")
}

// Where says which issues of the lists a command of the lists is answered in,
// as the help page and the replies naming such a command say it.
func (d Definition) Where() string {
	if d.In != "" {
		return d.In
	}
	if d.AnyListsIssue {
		return "any issue"
	}
	return "a registration issue"
}

// Refusal is the reply to somebody the command is not for, on the register
// and on the lists alike.
func (d Definition) Refusal() string {
	return fmt.Sprintf("`%s %s` is for %s.\n", Bot, d.Name, d.Who())
}

// NeedsCheckRoles reports whether answering "may they run this?" costs a read
// of the check's own record, which is a listing of the issue's comments.
//
// Asked of every role the command names, not only the first: a command an
// editor **or** the assigned codechecker may run is gated on a per-check role,
// and resolving only the standing ones would refuse the codechecker whose
// command it is.
func (d Definition) NeedsCheckRoles() bool {
	for _, role := range d.Roles {
		if role != RoleAnyone && !role.Standing() {
			return true
		}
	}
	return false
}

// Visible returns the commands a role should be told about on the register:
// the ones they may run, minus the hidden ones and those of the lists. A
// command someone may not run is absent rather than shown and refused, so the
// listing is a list of what to do next.
func Visible(roles Roles) []Definition {
	var visible []Definition
	for _, definition := range registry {
		if !definition.Hidden && !definition.Lists && definition.Permits(roles) {
			visible = append(visible, definition)
		}
	}
	return visible
}

// Suggest finds the command a misspelling was probably meant to be.
//
// Only a near miss counts: "registr" is a typo for "register", "polish the
// certificate" is not a typo for anything, and guessing at it would be worse
// than saying nothing.
func Suggest(word string) (Name, bool) {
	word = normalize(word)
	if word == "" {
		return "", false
	}

	// Names before aliases, both in registry order, so that a word equally
	// close to two commands always gets the same answer - and the answer is
	// the command's own name rather than one of its aliases.
	best, distance := "", 0
	for _, candidate := range candidates() {
		d := editDistance(word, candidate)
		if best == "" || d < distance {
			best, distance = candidate, d
		}
	}
	// A third of the word may be wrong, at most two characters: enough for a
	// slip of the finger, not enough to turn one command into another.
	budget := min(len(word)/3, 2)
	if best == "" || distance > budget || distance == 0 {
		return "", false
	}
	definition, _ := Lookup(best)
	return definition.Name, true
}

// SuggestSub finds the subcommand a misspelling was probably meant to be:
// `check fnish` for `finish`, which `check finish` is an alias of.
//
// The parser learned about phrases; without this the hint did not, and a
// mistyped subcommand falls through to its parent command, which answers with
// whatever the typo looked like as an argument.
//
// Measured on the second word alone, against the second words of that parent's
// subcommands and against the one-word commands - `check status` is what
// somebody types once `check start` and `check finish` exist, and the answer
// is the plain `status` command. The parent is only ever a phrase's first
// word here, so it can never be suggested as its own subcommand.
func SuggestSub(parent Name, word string) (Name, bool) {
	word = normalize(word)
	if word == "" {
		return "", false
	}
	prefix := string(parent) + " "
	_, parentIsCommand := index[string(parent)]
	best, distance, bestIsSub := Name(""), 0, false
	for _, definition := range registry {
		if definition.Lists {
			continue
		}
		// The parent's own subcommands, and the commands whose whole name is
		// one word: `check status` is the mistake somebody makes once
		// `check start` and `check finish` exist, and the answer to it is the
		// plain `status` command rather than a near miss among the two. A
		// subcommand is found by its aliases too, so that `set certifcate`
		// is answered with `certificate set`, the form it was meant to be.
		for _, spelling := range definition.spellings() {
			candidate, isSub := strings.CutPrefix(spelling, prefix)
			if !isSub {
				if spelling != string(definition.Name) || strings.Contains(spelling, " ") {
					continue
				}
				candidate = spelling
			}
			// A subcommand wins a tie with a one-word command: the word was
			// written after its parent, and `set certifcate` is as close to
			// the `certificate` command as to `certificate set`.
			d := editDistance(word, candidate)
			// After a parent that is a command, a one-word command counts
			// near misses too: `check statuss` is the plain `status`. After
			// one that is none - `suggest` only begins `suggest
			// codecheckers` - it counts only as spelled, because a word there
			// is what the subcommand takes: `suggest venues` is not a slip
			// for `venue`.
			if !isSub && d != 0 && !parentIsCommand {
				continue
			}
			if best == "" || d < distance || (d == distance && isSub && !bestIsSub) {
				best, distance, bestIsSub = definition.Name, d, isSub
			}
		}
	}
	// The same budget Suggest allows: a third of the word, at most two
	// characters. Enough for a slip of the finger, not enough to turn a
	// repository name into a command.
	//
	// Unlike Suggest, a distance of nought counts. There it means the word
	// was a command and needs no hint; here it means the word is spelled
	// perfectly and is attached to the wrong parent - `check status` for
	// `status` - which is the mistake most worth answering. A subcommand
	// cannot reach this with a distance of nought, because Parse would have
	// matched the phrase and never asked.
	if best == "" || distance > min(len(word)/3, 2) {
		return "", false
	}
	return best, true
}

// Subcommands are the phrases a word begins that somebody may run, when the
// word is no command on its own: `repository` is `repository set`, for an
// editor. Empty for a word that is a command, whose own reply says what can
// follow it - see Children - and for somebody who may run none of them,
// because a command someone may not run is absent, not offered.
func Subcommands(word string, roles Roles) []Name {
	if _, isCommand := index[normalize(word)]; isCommand {
		return nil
	}
	return Children(word, roles)
}

// families maps a word, or a phrase, to the commands that add one word to it -
// by their name or by an alias - in registry order. Built once, as index is:
// what a word begins never changes after startup, and three questions are
// asked of it for every command.
var families = func() map[string][]Definition {
	byParent := make(map[string][]Definition)
	for _, definition := range registry {
		// The lists' commands are answered there alone, so the register
		// neither lists them under a parent nor offers one as a typo.
		if definition.Lists {
			continue
		}
		begun := make(map[string]bool)
		for _, spelling := range definition.spellings() {
			last := strings.LastIndex(spelling, " ")
			if last < 0 || begun[spelling[:last]] {
				continue
			}
			parent := spelling[:last]
			begun[parent] = true
			byParent[parent] = append(byParent[parent], definition)
		}
	}
	return byParent
}()

// Children are the commands a word begins that somebody may run, each once and
// by its name: `certificate` is `certificate next` and `certificate set`. The
// aliases count for a word that is no command, so `set`, which began them
// before #56, still finds `certificate set`, `repository set` and `venue set`.
// For a word that is a command they do not: `start` is `check start` only as an
// old form, and bare `check` does not offer it as something under `check`.
func Children(word string, roles Roles) []Name {
	word = normalize(word)
	_, isCommand := index[word]
	var children []Name
	for _, definition := range families[word] {
		if isCommand && !strings.HasPrefix(string(definition.Name), word+" ") {
			continue
		}
		if !definition.Hidden && definition.Permits(roles) {
			children = append(children, definition.Name)
		}
	}
	return children
}

// IsParent reports whether a command begins any other, whoever may run them:
// what decides that a second word after it may be a mistyped subcommand.
func IsParent(name Name) bool { return len(families[string(name)]) > 0 }

// ChildrenNeedCheckRoles reports whether any command a name begins is gated on
// a per-check role, so that offering it - in a hint, or under the bare name -
// asks about the roles it is actually gated on.
func ChildrenNeedCheckRoles(name Name) bool {
	return slices.ContainsFunc(families[string(name)], Definition.NeedsCheckRoles)
}

// spellings are every way a command is written: its name, then its aliases,
// then its name under its group's alias.
func (d Definition) spellings() []string {
	spellings := append([]string{string(d.Name)}, d.Aliases...)
	group, rest, phrase := strings.Cut(string(d.Name), " ")
	if alias, found := groupAliases[Name(group)]; found {
		if phrase {
			alias += " " + rest
		}
		spellings = append(spellings, alias)
	}
	return spellings
}

// candidates are the words Suggest compares against, in a fixed order.
func candidates() []string {
	words := make([]string, 0, len(index))
	for _, definition := range registry {
		// A phrase can never be a near miss for one typed word, and
		// SuggestSub is what answers for those. A hidden command that is
		// not for anyone is never offered, nor its aliases: suggesting it
		// would show it to somebody it is then refused to, and a command
		// somebody may not run is absent, not shown and refused.
		if !offered(definition) {
			continue
		}
		if !strings.Contains(string(definition.Name), " ") {
			words = append(words, string(definition.Name))
		}
	}
	for _, definition := range registry {
		if !offered(definition) {
			continue
		}
		for _, alias := range definition.Aliases {
			if !strings.Contains(alias, " ") {
				words = append(words, alias)
			}
		}
	}
	return words
}

// offered says a command may be suggested for a typo, by its name or an
// alias: not a hidden one that is not for anyone.
func offered(definition Definition) bool {
	return !definition.Hidden || slices.Contains(definition.Roles, RoleAnyone)
}

// editDistance is the Levenshtein distance between two words.
func editDistance(a, b string) int {
	previous := make([]int, len(b)+1)
	current := make([]int, len(b)+1)
	for j := range previous {
		previous[j] = j
	}
	for i := 1; i <= len(a); i++ {
		current[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			current[j] = min(previous[j]+1, min(current[j-1]+1, previous[j-1]+cost))
		}
		previous, current = current, previous
	}
	return previous[len(b)]
}

// A section is the commands of one group, under its heading.
type section struct {
	Title    string
	Commands []Definition
}

// byGroup arranges commands as every listing of them does: by group, in the
// order of groups, leaving out a group with none.
func byGroup(definitions []Definition) []section {
	var sections []section
	for _, group := range groups() {
		inGroup := section{Title: group}
		for _, definition := range definitions {
			if definition.Group == group {
				inGroup.Commands = append(inGroup.Commands, definition)
			}
		}
		if len(inGroup.Commands) > 0 {
			sections = append(sections, inGroup)
		}
	}
	return sections
}

// groups returns the group names in the order the listing shows them: the
// declared order first, anything new after it, alphabetically, so a group
// added without a thought here is still listed.
func groups() []string {
	known := []string{GroupBasics, GroupRun, GroupAfter, GroupCodecheckers,
		GroupRoles, GroupCertificates, GroupUpkeep, GroupLists}
	var extra []string
	for _, definition := range registry {
		if !slices.Contains(known, definition.Group) && !slices.Contains(extra, definition.Group) {
			extra = append(extra, definition.Group)
		}
	}
	sort.Strings(extra)
	return append(known, extra...)
}
