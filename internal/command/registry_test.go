package command

import (
	"slices"
	"strings"
	"testing"
)

// help and commands are the same command, and are not allowed to drift into
// two code paths.
func TestAliasesResolveToOneCommand(t *testing.T) {
	for _, word := range []string{"commands", "help", "HELP"} {
		parsed, addressed := Parse(Bot + " " + word)
		if !addressed || parsed.Name != Commands {
			t.Errorf("%q: command = %q, addressed = %v", word, parsed.Name, addressed)
		}
	}
}

func TestHelloIsACommand(t *testing.T) {
	parsed, addressed := Parse(Bot + " hello")
	if !addressed || parsed.Name != Hello {
		t.Errorf("command = %q, addressed = %v", parsed.Name, addressed)
	}
}

// The listing is generated from the registry, so a command added without a
// summary or a usage line shows up as a hole in the reply.
func TestEveryCommandIsDescribed(t *testing.T) {
	for _, definition := range Definitions() {
		if definition.Summary == "" {
			t.Errorf("%s has no summary, so the listing would show a blank line", definition.Name)
		}
		if definition.Usage == "" {
			t.Errorf("%s has no usage, so the listing would not say how to write it", definition.Name)
		}
		if definition.Group == "" {
			t.Errorf("%s is in no group, so the listing would drop it", definition.Name)
		}
		// A command whose role was forgotten is refused to everybody, editors
		// included, and refused with "is for ." Failing closed is right; doing
		// it silently is not.
		if len(definition.Roles) == 0 {
			t.Errorf("%s names no role, so nobody could run it and the refusal would name nothing",
				definition.Name)
		}
	}
}

func TestListingShowsEveryVisibleCommand(t *testing.T) {
	for _, role := range []Role{RoleAnyone, RoleEditor} {
		listing := Listing(Roles{role})
		for _, definition := range Definitions() {
			// The whole command as listed, mention and code span included:
			// `register ...` is the end of `check register ...` too.
			mentioned := strings.Contains(listing, "`"+Bot+" "+escapePipes(definition.Usage)+"`")
			// The lists' own commands are listed there, not on the register (#49).
			visible := !definition.Hidden && !definition.Lists && definition.Permits(Roles{role})
			if !visible && mentioned {
				t.Errorf("%s is listed for %s but should not be", definition.Name, role)
			}
			if visible && !mentioned {
				t.Errorf("%s is not in the listing for %s", definition.Name, role)
			}
		}
	}
}

// announce posts in the project's name, so only an editor is told about it.
func TestAnnounceIsForEditors(t *testing.T) {
	if strings.Contains(Listing(Roles{}), "announce") {
		t.Error("announce is listed for everyone")
	}
	if !strings.Contains(Listing(Roles{RoleEditor}), "announce <certificate> [confirm]") {
		t.Error("announce is not listed for an editor")
	}
}

// A usage line with alternatives in it must not break the table it is listed
// in: GitHub reads a pipe as a cell boundary even inside a code span.
func TestListingTableIsNotBrokenByUsageLines(t *testing.T) {
	for _, line := range strings.Split(Listing(Roles{}), "\n") {
		if !strings.HasPrefix(line, "| `") {
			continue
		}
		if cells := strings.Count(line, "|") - strings.Count(line, "\\|"); cells != 3 {
			t.Errorf("this row has %d cell boundaries, want 3: %s", cells, line)
		}
	}
}

// A command someone may not run is absent, not shown and refused.
func TestEditorCommandsAreHiddenFromEveryoneElse(t *testing.T) {
	editorOnly := Definition{
		Name: "promote", Summary: "Promote the check",
		Usage: "promote", Group: GroupRun, Roles: Roles{RoleEditor},
	}
	registry = append(registry, editorOnly)
	t.Cleanup(func() { registry = registry[:len(registry)-1] })

	if names(Visible(Roles{})) == names(Visible(Roles{RoleEditor})) {
		t.Fatal("an editor and everyone else see the same commands")
	}
	if strings.Contains(Listing(Roles{}), "promote") {
		t.Error("an editor-only command is listed for everyone")
	}
	if !strings.Contains(Listing(Roles{RoleEditor}), "promote") {
		t.Error("an editor is not shown the editor-only command")
	}
}

func names(definitions []Definition) string {
	var out []string
	for _, definition := range definitions {
		out = append(out, string(definition.Name))
	}
	return strings.Join(out, ",")
}

// A near miss is a typo worth guessing at; a sentence is not.
func TestSuggestionsOnlyForNearMisses(t *testing.T) {
	cases := []struct {
		word string
		want Name
		ok   bool
	}{
		{"chck", Check, true},
		{"helo", Hello, true},
		{"commnds", Commands, true},
		{"polish", "", false},
		{"", "", false},
		{"check", "", false}, // an exact match is not a suggestion
	}
	for _, testCase := range cases {
		got, ok := Suggest(testCase.word)
		if ok != testCase.ok || got != testCase.want {
			t.Errorf("Suggest(%q) = %q, %v; want %q, %v",
				testCase.word, got, ok, testCase.want, testCase.ok)
		}
	}
}

func TestUnknownReplyQuotesAndPointsAtTheListing(t *testing.T) {
	parsed, _ := Parse(Bot + " polish the certificate")
	reply := UnknownReply(parsed, nil)
	if !strings.Contains(reply, "polish the certificate") {
		t.Error("the reply does not quote what was written")
	}
	if !strings.Contains(reply, "commands") {
		t.Error("the reply does not point at the command listing")
	}
	if strings.Contains(reply, "Did you mean") {
		t.Error("the reply guesses at a command that was not nearly written")
	}
}

func TestHelloReplyNamesTheDeployment(t *testing.T) {
	deployment := Deployment{Version: "0.1.0", Register: "codecheckers/testing-dev-register", Environment: "development"}
	reply := deployment.HelloReply()
	for _, want := range []string{"0.1.0", "codecheckers/testing-dev-register"} {
		if !strings.Contains(reply, want) {
			t.Errorf("the reply does not say %q: %s", want, reply)
		}
	}
}

// A production deployment does not describe itself: the footer is what a
// reader sees on every comment, and it is a fingerprint of the machine rather
// than an answer to their question.
func TestProductionRepliesCarryNoFooter(t *testing.T) {
	production := Deployment{Version: "1.2.0", Register: "codecheckers/register", Bot: "chekhovbot", Environment: "production"}

	if signature := production.Signature(); signature != "" {
		t.Errorf("a production reply is signed %q", signature)
	}
	hello := production.HelloReply()
	if strings.Contains(hello, "1.2.0") {
		t.Errorf("the production greeting says which build answered: %s", hello)
	}
	if !strings.Contains(hello, "codecheckers/register") {
		t.Error("the greeting must still say which register it works on")
	}

	// An environment nobody taught it about is treated as production: a
	// deployment says less than it could rather than more than it should.
	unknown := production
	unknown.Environment = "staging"
	if unknown.Signature() != "" {
		t.Error("an unknown environment discloses the build")
	}

	development := production
	development.Environment = "development"
	if !strings.Contains(development.Signature(), "1.2.0") {
		t.Error("a development reply says which build answered")
	}
	if !strings.Contains(development.HelloReply(), "1.2.0") {
		t.Error("a development greeting says which build answered")
	}
}

// version says which build answered and which register it works on: a
// development deployment must not be mistakable for the real one.
func TestVersionReplyNamesBuildRegisterAndRules(t *testing.T) {
	deployment := Deployment{Version: "0.2.0", Register: "codecheckers/testing-dev-register", Bot: "chekhovbot",
		Environment: "development"}

	reply := deployment.VersionReply("abcdef0123456789", "2026-09-16T20:38:45+0000")
	for _, want := range []string{
		"0.2.0",
		"codecheckers/testing-dev-register",
		"https://github.com/codecheckers/register/commit/abcdef0123456789",
		"2026-09-16T20:38:45+0000",
	} {
		if !strings.Contains(reply, want) {
			t.Errorf("the reply does not carry %q:\n%s", want, reply)
		}
	}

	// One version and nothing beside it. The bot used to report a commit of
	// its own as well, through three channels that could each name a
	// different one; there is now a single constant, so there is nothing for
	// a reply to reconcile. The register's rules commit is a different thing
	// and is still named above.
	// The build's own commit used to be a line in this reply, linked into the
	// bot's repository. The register's rules commit is linked too and is a
	// different thing, so the absence is asserted on the repository rather
	// than on the word.
	if strings.Contains(reply, "codecheckers/chekhov/commit/") {
		t.Errorf("the reply links a commit of the bot's own:\n%s", reply)
	}
	for _, own := range []string{deployment.Signature(), deployment.HelloReply()} {
		if strings.Contains(strings.ToLower(own), "commit") {
			t.Errorf("a reply still speaks of a commit of its own:\n%s", own)
		}
	}
}

// Without a rules provenance record the reply still says what it knows.
func TestVersionReplyWithoutRulesProvenance(t *testing.T) {
	deployment := Deployment{Version: "0.2.0", Register: "codecheckers/register",
		Bot: "chekhovbot", Environment: "production"}

	reply := deployment.VersionReply("", "")
	if !strings.Contains(reply, "codecheckers/register") {
		t.Errorf("the reply does not name the register:\n%s", reply)
	}
	if strings.Contains(reply, "validation rules") {
		t.Errorf("the reply invents a rules provenance:\n%s", reply)
	}
}

// The commit is reported when the build can prove one, and only where the
// deployment may say so. A hand-set variable was the old answer and the reason
// the bot stopped naming a commit at all; what it names now is a build fact.
func TestTheBuildsCommitIsNamedOnlyWhenProvenAndOnlyInDevelopment(t *testing.T) {
	proven := Deployment{Version: "0.1.1", Revision: "8c53e4a97af0a4fa54feaf88783b78d81fe56338",
		Register: "codecheckers/testing-dev-register",
		Bot:      "chekhovbot", Environment: "development"}

	reply := proven.VersionReply("", "")
	for _, want := range []string{"8c53e4a9", "codecheckers/chekhov/commit/"} {
		if !strings.Contains(reply, want) {
			t.Errorf("the reply does not carry %q:\n%s", want, reply)
		}
	}
	// A locally built binary signing a preview says its own hash, which is
	// what somebody developing it wants to see.
	if !strings.Contains(proven.Signature(), "8c53e4a9") {
		t.Errorf("the footer does not name the build: %s", proven.Signature())
	}
	if proven.Facts()["commit"] != proven.Revision {
		t.Errorf("health does not name the build's commit: %v", proven.Facts())
	}
	// A tree with uncommitted changes is not the commit it names.
	dirty := proven
	dirty.RevisionDirty = true
	if !strings.Contains(dirty.Signature(), "uncommitted") {
		t.Errorf("the footer does not say the tree was dirty: %s", dirty.Signature())
	}
	if dirty.Facts()["commit_dirty"] != true {
		t.Errorf("health does not say the tree was dirty: %v", dirty.Facts())
	}

	// Production answers a codechecker's question, not a fingerprint.
	production := proven
	production.Environment = "production"
	if strings.Contains(production.VersionReply("", ""), "chekhov/commit/") {
		t.Errorf("production names the build's commit:\n%s", production.VersionReply("", ""))
	}

	// A build that cannot prove a commit says nothing rather than guessing.
	unproven := proven
	unproven.Revision = ""
	if strings.Contains(unproven.VersionReply("", ""), "build:") {
		t.Errorf("a build with no provable commit named one:\n%s", unproven.VersionReply("", ""))
	}
	if _, named := unproven.Facts()["commit"]; named {
		t.Errorf("health invents a commit: %v", unproven.Facts())
	}
	if _, named := production.Facts()["commit"]; named {
		t.Errorf("production health names the build's commit: %v", production.Facts())
	}
	if unproven.describeVersion() != "version 0.1.1" {
		t.Errorf("describeVersion = %q", unproven.describeVersion())
	}
}

// The reply that asks the owners is the one place a handle is written so that
// it notifies. It is bounded, and it does not invite a retry: every attempt
// would notify every owner again.
func TestTheRequestToTheOwnersIsBoundedAndDoesNotInviteARetry(t *testing.T) {
	many := []string{"one", "two", "three", "four", "five"}
	reply := OutsideReply(OutsideRequest{Handle: "a-made-up-newcomer", Role: RoleAssignedCodechecker,
		Organisation: "codecheckers", Team: "codecheckers", Owners: many})

	notified := strings.Count(reply, "@one") + strings.Count(reply, "@two") +
		strings.Count(reply, "@three") + strings.Count(reply, "@four") + strings.Count(reply, "@five")
	if notified != mostOwnersMentioned {
		t.Errorf("%d owners notified, want at most %d:\n%s", notified, mostOwnersMentioned, reply)
	}
	// Nobody has to come back to the thread: the nightly sweep finishes this
	// once they have joined, and the reply says so rather than asking for a
	// retry that would notify every owner again.
	if !strings.Contains(reply, "check every night") {
		t.Errorf("the reply does not say that it follows this up itself:\n%s", reply)
	}
	if !strings.Contains(reply, "asks the owners again if they still have not") {
		t.Errorf("the reply does not say what running it early comes to:\n%s", reply)
	}
	// The subject is discussed, not summoned.
	if !strings.Contains(reply, "`@a-made-up-newcomer`") {
		t.Errorf("the person being assigned should be in backticks:\n%s", reply)
	}
}

// Asking nobody must not panic: the last branch of the conjunction indexes
// one before the end.
func TestTheRequestToTheOwnersSurvivesAnEmptyList(t *testing.T) {
	reply := OutsideReply(OutsideRequest{Handle: "a-made-up-newcomer", Role: RoleAssignedCodechecker,
		Organisation: "codecheckers", Team: "codecheckers"})
	if !strings.Contains(reply, "could not find one") {
		t.Errorf("reply:\n%s", reply)
	}
	if got := notifying(nil); got != "" {
		t.Errorf("notifying(nil) = %q", got)
	}
}

// Only a role that puts somebody in a team may promise one. The handling editor
// is an editor already.
func TestTheRequestPromisesNoTeamForARoleThatNeedsNone(t *testing.T) {
	reply := OutsideReply(OutsideRequest{Handle: "a-made-up-editor", Role: RoleHandlingEditor,
		Organisation: "codecheckers", Owners: []string{"an-owner"}})
	if strings.Contains(reply, "I put them in") {
		t.Errorf("the reply promises a team for the handling editor:\n%s", reply)
	}
	if !strings.Contains(reply, "@an-owner") {
		t.Errorf("the owners are still asked to invite them:\n%s", reply)
	}
}

// A command can be for more than one kind of person: `check start` is the
// assigned codechecker's own command, and an editor's too
// (codecheckers/chekhov#22).
func TestACommandMayNameSeveralRoles(t *testing.T) {
	definition, found := Lookup(string(Start))
	if !found {
		t.Fatal("start is not in the registry")
	}

	for _, who := range []struct {
		roles   Roles
		permits bool
	}{
		{Roles{RoleEditor}, true},
		{Roles{RoleAssignedCodechecker}, true},
		{Roles{RoleCodechecker}, false},
		{nil, false},
	} {
		if got := definition.Permits(who.roles); got != who.permits {
			t.Errorf("permits(%v) = %v, want %v", who.roles, got, who.permits)
		}
	}
	if got := definition.Who(); got != "editors or the assigned codechecker" {
		t.Errorf("who = %q", got)
	}
	// One of its roles belongs to the check, so answering "may they?" costs a
	// read of the record - and a definition that said otherwise would refuse
	// the codechecker whose command it is.
	if !definition.NeedsCheckRoles() {
		t.Error("start does not ask for the per-check roles, so its codechecker would be refused")
	}
	if standing, _ := Lookup(string(Version)); standing.NeedsCheckRoles() {
		t.Error("version asks for the per-check roles, which costs a listing of the comments")
	}
}

// A command someone may not run is absent from the listing rather than shown
// and refused, and the workflow group is where that is easiest to get wrong:
// `status` is for anyone and the other two are not.
func TestTheWorkflowGroupIsListedByRole(t *testing.T) {
	passerBy := Listing(nil)
	if !strings.Contains(passerBy, "status") {
		t.Errorf("a passer-by is not offered `status`:\n%s", passerBy)
	}
	for _, hidden := range []string{"start", "finish"} {
		if strings.Contains(passerBy, "`"+Bot+" "+hidden+" ") {
			t.Errorf("a passer-by is offered `%s`:\n%s", hidden, passerBy)
		}
	}

	codechecker := Listing(Roles{RoleAssignedCodechecker})
	if !strings.Contains(codechecker, "`"+Bot+" start ") {
		t.Errorf("the assigned codechecker is not offered `start`:\n%s", codechecker)
	}
	if strings.Contains(codechecker, "`"+Bot+" finish ") {
		t.Errorf("the assigned codechecker is offered `finish`, which is an editor's:\n%s",
			codechecker)
	}
}

// Which rules the build judges by, and where the lists of codecheckers are, are
// the editors' questions: nobody else is offered the two commands or answered.
func TestRulesAndCodecheckersAreForEditors(t *testing.T) {
	for _, name := range []Name{Rules, ListCodecheckers} {
		definition, _ := Lookup(string(name))
		for _, roles := range []Roles{nil, {RoleCodechecker}, {RoleAssignedCodechecker}, {RoleAuthor}} {
			if definition.Permits(roles) || strings.Contains(Listing(roles), "`"+Bot+" "+string(name)+"`") {
				t.Errorf("%s is offered to %v", name, roles)
			}
		}
		if !definition.Permits(Roles{RoleEditor}) || !strings.Contains(Listing(Roles{RoleEditor}), "`"+Bot+" "+string(name)+"`") {
			t.Errorf("%s is not offered to editors", name)
		}
	}
}

// The parser learned about phrases, so the typo hint had to as well: without
// SuggestSub a mistyped subcommand falls through to its parent, which answers
// with whatever the typo looked like as an argument.
func TestASubcommandTypoIsSuggested(t *testing.T) {
	for _, want := range []struct {
		word  string
		meant Name
		found bool
	}{
		{"fnish", Finish, true},
		{"strt", Start, true},
		// Spelled perfectly and attached to the wrong parent: `check status`
		// is the mistake `check start` and `check finish` invite, and the
		// answer is the plain command. A correctly spelled *subcommand* never
		// reaches here - Parse matches the phrase and never asks.
		{"status", Status, true},
		{"rules", Rules, true},
		// A slip of the one-word command after a parent that is a command.
		{"statuss", Status, true},
		{"config", "", false}, // a part of the catalogue, not a near miss
		{"codecheckers/demo", "", false},
		{"", "", false},
	} {
		meant, found := SuggestSub(Check, want.word)
		if found != want.found || meant != want.meant {
			t.Errorf("SuggestSub(check, %q) = %q, %v; want %q, %v",
				want.word, meant, found, want.meant, want.found)
		}
	}

	// A phrase can never be a near miss for one typed word, so it stays out
	// of the single-word candidates rather than sitting there unmatched.
	if meant, found := Suggest("chek"); !found || meant != Check {
		t.Errorf("Suggest(chek) = %q, %v; want check", meant, found)
	}
}

// A word that only begins phrases is answered with the phrases: `record`
// alone is half a command, and `set` - how three of them began before #56 -
// is none of the three things it could set. `set venu` is one of them
// mistyped, answered with the form it is written in now.
func TestTheFirstWordOfAPhraseIsAnsweredWithThePhrases(t *testing.T) {
	for raw, want := range map[string]string{
		"set":             "`@chekhovbot certificate set`, `@chekhovbot repository set` or `@chekhovbot venue set`",
		"set venu Nature": "Did you mean `@chekhovbot venue set`?",
		"record":          "`@chekhovbot record` needs a second word.\n\nDid you mean `@chekhovbot record accept`?",
		"teams":           "Did you mean `@chekhovbot teams refresh`?",
		"next":            "Did you mean `@chekhovbot certificate next`?",
		"suggest":         "Did you mean `@chekhovbot codecheckers suggest`?",
	} {
		parsed, _ := Parse(Bot + " " + raw)
		reply := UnknownReply(parsed, Roles{RoleEditor})
		if !strings.Contains(reply, want) {
			t.Errorf("%q: the reply does not say %q:\n%s", raw, want, reply)
		}
		if len(strings.Fields(raw)) == 1 && strings.Contains(reply, "I do not know") {
			t.Errorf("%q: a subject alone is answered as an unknown command:\n%s", raw, reply)
		}
	}

	// Somebody who may set nothing is offered nothing to set.
	parsed, _ := Parse(Bot + " set")
	if reply := UnknownReply(parsed, Roles{RoleAnyone}); strings.Contains(reply, "certificate set") {
		t.Errorf("an editor's command was offered to anybody:\n%s", reply)
	}
}

// Every command renamed by #56 is still understood the way it was written
// before, phrase aliases included, and arrives with the same arguments.
func TestTheVerbFirstFormsStillWork(t *testing.T) {
	for written, want := range map[string]Name{
		"set certificate 2026-001 anyway": CertificateSet,
		"next certificate":                CertificateNext,
		"set repository github::a/b":      RepositorySet,
		"set venue journal Nature":        VenueSet,
		"suggest codecheckers 10.1/x":     CodecheckersSuggest,
		"refresh teams":                   TeamsRefresh,
		"refresh":                         TeamsRefresh,
		"accept record":                   RecordAccept,
		"accept roles":                    RecordAccept,
		"Set Certificate":                 CertificateSet,
	} {
		old, _ := Parse(Bot + " " + written)
		if old.Name != want {
			t.Errorf("%q parsed as %q, want %q", written, old.Name, want)
		}
		// The new form of the same command, with the same arguments.
		words := strings.Fields(written)
		if len(words) < 2 {
			continue
		}
		current, _ := Parse(Bot + " " + string(want) + " " + strings.Join(words[2:], " "))
		if current.Name != want || strings.Join(current.Args, " ") != strings.Join(old.Args, " ") {
			t.Errorf("%q: %q with %v, against %q with %v", written, current.Name, current.Args, old.Name, old.Args)
		}
	}
}

// No two commands claim one spelling: the index would keep the later one and
// say nothing.
func TestNoSpellingNamesTwoCommands(t *testing.T) {
	claimed := map[string]Name{}
	for _, definition := range Definitions() {
		for _, spelling := range definition.spellings() {
			if other, found := claimed[spelling]; found {
				t.Errorf("%q is both %q and %q", spelling, other, definition.Name)
			}
			claimed[spelling] = definition.Name
		}
	}
}

// `codecheck` is `check`, for the command and everything under it
// (register#242). Read from the registry, so a new subcommand is covered.
func TestCodecheckIsCheck(t *testing.T) {
	covered := 0
	for _, definition := range Definitions() {
		written := string(definition.Name)
		if written != string(Check) && !strings.HasPrefix(written, string(Check)+" ") {
			continue
		}
		covered++
		for _, alias := range []string{"code" + written, "Code" + written + "."} {
			if parsed, _ := Parse(Bot + " " + alias); parsed.Name != definition.Name {
				t.Errorf("%q parsed as %q, want %q", alias, parsed.Name, definition.Name)
			}
		}
		want, _ := Parse(Bot + " " + written + " owner/repo")
		got, _ := Parse(Bot + " code" + written + " owner/repo")
		if got.Name != want.Name || !slices.Equal(got.Args, want.Args) {
			t.Errorf("code%s: %q with %v, against %q with %v", written, got.Name, got.Args, want.Name, want.Args)
		}
	}
	if covered < 2 {
		t.Fatalf("only %d commands under check", covered)
	}
	if listing := Listing(Roles{RoleEditor}); strings.Contains(listing, Bot+" codecheck ") {
		t.Errorf("the listing shows the alias:\n%s", listing)
	}
	// The alias is no typo candidate: it is one letter from these slips of
	// `codecheckers`, and would take them from it.
	for _, slip := range []string{"codechecks", "codecheckr", "codechecke"} {
		if meant, found := Suggest(slip); !found || meant != ListCodecheckers {
			t.Errorf("Suggest(%s) = %q, %v; want codecheckers", slip, meant, found)
		}
	}
}

// The old forms are aliases and say so nowhere: the listing shows each
// command once, as it is written now, and the commands about one subject sit
// together.
func TestTheListingShowsTheSubjectFirstForms(t *testing.T) {
	listing := Listing(Roles{RoleEditor})
	for _, old := range []string{"set certificate", "next certificate", "set repository", "set venue",
		"suggest codecheckers", "refresh teams", "accept record"} {
		if strings.Contains(listing, old) {
			t.Errorf("the listing still shows %q:\n%s", old, listing)
		}
	}
	for _, together := range [][]string{
		{"`@chekhovbot certificate`", "`@chekhovbot certificate next`", "`@chekhovbot certificate set"},
		{"`@chekhovbot codecheckers`", "`@chekhovbot codecheckers suggest"},
	} {
		// One row after another, in this order, with nothing between them.
		first := strings.Index(listing, together[0])
		if first < 0 {
			t.Fatalf("%q is not listed:\n%s", together[0], listing)
		}
		rows := strings.Split(listing[first:], "\n")
		for i, usage := range together {
			if !strings.Contains(rows[i], usage) {
				t.Errorf("row %d after %q is %q, want %q", i, together[0], rows[i], usage)
			}
		}
	}
}

// A command that begins others knows its children, the ones the asker may
// run, and the old forms find theirs through the aliases.
func TestChildrenAreTheCommandsAWordBegins(t *testing.T) {
	for word, want := range map[string][]Name{
		"certificate":  {CertificateNext, CertificateSet},
		"codecheckers": {CodecheckersSuggest},
		// A phrase begins commands of its own, which are its children and not
		// those of the word it begins with.
		"codecheckers suggest": {CodecheckersMatch, CodecheckersRandom},
		"set":                  {CertificateSet, RepositorySet, VenueSet},
		// `start` and `finish` are `check start` and `check finish` only as
		// aliases, so they are not offered as something under `check`.
		"check":    {CheckReady, CheckZenodo, CheckRegister},
		"announce": nil,
	} {
		if got := Children(word, Roles{RoleEditor}); !slices.Equal(got, want) {
			t.Errorf("Children(%q) = %q, want %q", word, got, want)
		}
	}
	if got := Children("certificate", Roles{RoleAnyone}); len(got) != 0 {
		t.Errorf("an editor's commands are children for anybody: %q", got)
	}
	for _, parent := range []Name{Check, Certificate, ListCodecheckers} {
		if !IsParent(parent) {
			t.Errorf("%q begins no command", parent)
		}
	}
	if IsParent(Announce) || IsParent(CertificateSet) {
		t.Error("a command that begins nothing is a parent")
	}
	if got := MoreUnder(Certificate, Children("certificate", Roles{RoleEditor})); !strings.Contains(got,
		"Also under `certificate`: `@chekhovbot certificate next` and `@chekhovbot certificate set`.") {
		t.Errorf("MoreUnder = %q", got)
	}
}

// A mistyped second word is answered for every parent, against its own
// subcommands and their old forms alike.
func TestASubcommandTypoIsSuggestedForEveryParent(t *testing.T) {
	for _, want := range []struct {
		parent Name
		word   string
		meant  Name
	}{
		{Certificate, "nxt", CertificateNext},
		{Certificate, "sett", CertificateSet},
		{ListCodecheckers, "sugest", CodecheckersSuggest},
		{"set", "certifcate", CertificateSet},
		{"teams", "refesh", TeamsRefresh},
	} {
		if meant, found := SuggestSub(want.parent, want.word); !found || meant != want.meant {
			t.Errorf("SuggestSub(%q, %q) = %q, %v; want %q", want.parent, want.word, meant, found, want.meant)
		}
	}
}

// The commands of the lists are answered there and nowhere else, so the
// register's listing leaves them out for everybody (#49).
func TestTheListsCommandsAreNotListedOnTheRegister(t *testing.T) {
	definition, found := Lookup(string(IncludeCheck))
	if !found || !definition.Lists {
		t.Fatalf("include check: found %v, lists %v", found, definition.Lists)
	}
	for _, role := range []Role{RoleAnyone, RoleEditor} {
		if strings.Contains(Listing(Roles{role}), "include check") {
			t.Errorf("the register's listing for %s offers include check", role)
		}
	}
}

// Nor does the register offer one under its first word, or as a typo.
func TestTheRegisterDoesNotSuggestTheListsCommands(t *testing.T) {
	if children := Children("include", Roles{RoleEditor}); len(children) != 0 {
		t.Errorf("`include` offers %q on the register", children)
	}
	if name, _ := SuggestSub("include", "chek"); name == IncludeCheck {
		t.Errorf("a typo after `include` is answered with %q", name)
	}
}

// A typo is never answered with a hidden command its asker may not run:
// `panic` is the editors', and absent rather than shown and refused (#73).
func TestAHiddenEditorsCommandIsNeverSuggested(t *testing.T) {
	for _, typo := range []string{"panik", "panc", "pnic"} {
		if got, found := Suggest(typo); found && got == Panic {
			t.Errorf("%q is answered with %q", typo, got)
		}
	}
	if got, found := Suggest("helo"); !found || got != Hello {
		t.Errorf("a hidden command for anyone is still suggested: %q %v", got, found)
	}
}

// The groups follow a check through its life, and a group lists its commands
// in the order they are used: somebody reading down a table is reading the
// steps. Hidden commands stay out of the count, as they stay out of the page.
func TestTheGroupsFollowACheckThroughItsLife(t *testing.T) {
	order := []string{GroupBasics, GroupRun, GroupAfter,
		GroupCodecheckers, GroupRoles, GroupCertificates, GroupUpkeep, GroupLists}
	if got := groups(); !slices.Equal(got, order) {
		t.Fatalf("groups = %q, want %q", got, order)
	}
	want := map[string][]Name{
		GroupBasics:       {Commands, Version},
		GroupRun:          {CheckReady, Start, Status, Remind, Check, CheckZenodo, Rules, Finish, CheckRegister, Register},
		GroupAfter:        {Announce, Follow},
		GroupCodecheckers: {ListCodecheckers, CodecheckersSuggest, CodecheckersMatch, CodecheckersRandom, Invite},
		GroupRoles:        {Assign, Remove, ListRoles, Allowlist, AllowlistAdd, AllowlistRemove},
		GroupCertificates: {Certificate, CertificateNext, CertificateSet, Repository, RepositorySet, Venue, VenueSet},
		GroupUpkeep:       {RecordAccept, Nudge, TeamsRefresh, Log, LogSweep},
		GroupLists:        {IncludeCheck, IncludeOpen, Include, ECRConfirm},
	}
	shown := 0
	for _, group := range order {
		var got []Name
		for _, definition := range registry {
			if definition.Group == group && !definition.Hidden {
				got = append(got, definition.Name)
			}
		}
		if !slices.Equal(got, want[group]) {
			t.Errorf("%s = %q, want %q", group, got, want[group])
		}
		shown += len(got)
	}
	for _, definition := range registry {
		if !definition.Hidden {
			shown--
		}
	}
	if shown != 0 {
		t.Errorf("a command is in no group of the listing, or in two: %d off", shown)
	}
}

// Whatever can be set can be read: a command written `<thing> set` has a
// `<thing>` that says what is set, for anyone who may see the check, so that
// nobody has to set a value to find out what it is.
func TestEverySetCommandHasACommandThatReads(t *testing.T) {
	for _, definition := range registry {
		thing, isSet := strings.CutSuffix(string(definition.Name), " set")
		if !isSet {
			continue
		}
		read, found := Lookup(thing)
		if !found || read.Name != Name(thing) {
			t.Errorf("%s has no %q command that reads what it sets", definition.Name, thing)
			continue
		}
		if !read.Permits(Roles{RoleAnyone}) {
			t.Errorf("%q reads what %s sets, and is for %s", thing, definition.Name, read.Who())
		}
		if read.Group != definition.Group {
			t.Errorf("%q is listed under %q, away from %s under %q", thing, read.Group, definition.Name, definition.Group)
		}
	}
}

// A word after a parent that is no command - `suggest` only begins
// `suggest codecheckers` - is a slip of its subcommands alone: `venues` is
// what somebody wants suggested, and not a slip for the command `venue`.
func TestAWordAfterAParentThatIsNoCommandIsNotASlipOfAOneWordCommand(t *testing.T) {
	if meant, found := SuggestSub("suggest", "venues"); found {
		t.Errorf("SuggestSub(suggest, venues) = %q; the word is not a slip for a command", meant)
	}
}

// The old forms of a command that begins others begin them too: without the
// child's own alias, `suggest codecheckers random` would be the parent, with
// "random" as something to match on.
func TestAnAliasOfAParentBeginsItsChildren(t *testing.T) {
	parent, _ := Lookup(string(CodecheckersSuggest))
	for _, child := range Children(string(CodecheckersSuggest), Roles{RoleEditor}) {
		last := strings.TrimPrefix(string(child), string(parent.Name))
		for _, alias := range parent.Aliases {
			if found, _ := Lookup(alias + last); found.Name != child {
				t.Errorf("%q is %q, want %q", alias+last, found.Name, child)
			}
		}
	}
}
