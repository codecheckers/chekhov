package config

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// The shipped settings must name the testing register. Development and testing
// run against it and never against the production register, and this is the
// one file that decides which.
func TestShippedSettingsNameTheTestingRegister(t *testing.T) {
	t.Setenv("CHEKHOV_TARGET_REPO", "")

	settings, err := Load("development")
	if err != nil {
		t.Fatal(err)
	}
	if got := settings.TargetRepository(); got != "codecheckers/testing-dev-register" {
		t.Errorf("target repository = %q, want the testing register", got)
	}
	if strings.EqualFold(settings.TargetRepository(), productionRegister) {
		t.Error("the development settings point at the production register")
	}
}

func TestEnvironmentOverridesTheDefault(t *testing.T) {
	t.Setenv("CHEKHOV_TARGET_REPO", "codecheckers/another-test-register")
	t.Setenv("CHEKHOV_BOT_GH_USER", "someonebot")

	settings, err := Load("development")
	if err != nil {
		t.Fatal(err)
	}
	if got := settings.TargetRepository(); got != "codecheckers/another-test-register" {
		t.Errorf("target repository = %q, want the one from the environment", got)
	}
	if got := settings.BotUser(); got != "someonebot" {
		t.Errorf("bot user = %q, want the one from the environment", got)
	}
}

// An environment is a settings file in this build, and a name with no file is
// refused rather than read as development.
func TestUnknownEnvironmentSaysSo(t *testing.T) {
	if _, err := Load("staging"); err == nil {
		t.Fatal("there are no staging settings, so loading them must fail")
	}
}

// The production file names the real register, its certificates and its
// lists, and no variable can move any of them: the leftovers of a development
// deployment are exactly what this sets.
func TestProductionSettingsNameTheProductionRegister(t *testing.T) {
	t.Setenv("CHEKHOV_TARGET_REPO", "codecheckers/testing-dev-register")

	settings, err := Load("production")
	if err != nil {
		t.Fatal(err)
	}
	if got := settings.TargetRepository(); got != productionRegister {
		t.Errorf("target repository = %q, want %s", got, productionRegister)
	}
	if got := settings.CertificateURL("2020-010"); got != "https://codecheck.org.uk/register/certs/2020-010/" {
		t.Errorf("certificate URL = %q", got)
	}
	if got := settings.PersonURL("0000-0000-0000-0003"); got != "https://codecheck.org.uk/register/persons/0000-0000-0000-0003/" {
		t.Errorf("person URL = %q", got)
	}
	lists := []string{
		"https://raw.githubusercontent.com/codecheckers/codecheckers/HEAD/codecheckers.csv",
		"https://raw.githubusercontent.com/codecheckers/codecheckers/HEAD/institutional-codecheckers.csv",
	}
	if got := settings.CodecheckerLists(); !slices.Equal(got, lists) {
		t.Errorf("codechecker lists = %q, want %q", got, lists)
	}
	// Production asks the organisation's own owners; a name here would send
	// every invitation to one person instead.
	if owners := settings.OwnersOverride(); len(owners) != 0 {
		t.Errorf("owners = %q, want none so that the organisation is asked", owners)
	}
	want := Mastodon{Instance: "https://fediscience.org", Account: "codecheck", Visibility: "public", Follow: true}
	if got := settings.Mastodon(); got != want {
		t.Errorf("mastodon = %+v, want %+v", got, want)
	}
}

// Only the production file may name the production register, so the variable
// a development file reads its target from cannot point it there.
func TestDevelopmentRefusesTheProductionRegister(t *testing.T) {
	for _, target := range []string{"codecheckers/register", " Codecheckers/Register ", "codecheckers/register.git", "codecheckers/register/"} {
		t.Setenv("CHEKHOV_TARGET_REPO", target)
		for _, environment := range []string{"development", "live-test"} {
			if _, err := Load(environment); err == nil || !strings.Contains(err.Error(), "production register") {
				t.Errorf("%s with %q: error %v, want the production register refused", environment, target, err)
			}
		}
	}
}

func TestSettingsNameTeamsRatherThanPeople(t *testing.T) {
	settings, err := Load("development")
	if err != nil {
		t.Fatal(err)
	}
	if settings.TeamOrganisation() == "" {
		t.Error("no organisation to read the teams from")
	}
	if settings.EditorsTeam() == "" {
		t.Error("no editors team, so no one could run an editor command")
	}
	// Membership belongs to the organisation. A list of handles here is a
	// second copy that goes stale the day somebody joins.
	for _, team := range settings.Teams() {
		if strings.HasPrefix(team, "@") || strings.Contains(team, " ") {
			t.Errorf("%q looks like a person rather than a team", team)
		}
	}
}

// A development toot is a direct message, so that it cannot reach the public
// or - with its mentions defused - notify anyone.
func TestDevelopmentAnnouncesDirectOnly(t *testing.T) {
	t.Setenv("CHEKHOV_TARGET_REPO", "")

	settings := mustLoad(t)
	if visibility := settings.Mastodon().Visibility; visibility != "direct" {
		t.Errorf("visibility = %q, want direct", visibility)
	}
	if settings.Mastodon().Follow {
		t.Error("development follows accounts and curates collections, which is a public act on a real account")
	}
	for _, source := range append([]string{settings.Chekhov.Env.Certificates, settings.Chekhov.Env.Persons}, settings.CodecheckerLists()...) {
		if !strings.Contains(source, "testing-dev-register") {
			t.Errorf("development reads %s, which is not the testing register", source)
		}
	}
	if len(settings.CodecheckerLists()) == 0 {
		t.Error("no codechecker lists")
	}
	if got := settings.PersonURL("0000-0000-0000-0003"); got != "https://codecheck.org.uk/testing-dev-register/persons/0000-0000-0000-0003/" {
		t.Errorf("person URL = %q", got)
	}
	if got := settings.PersonURL(""); got != "" {
		t.Errorf("person URL without an ORCID = %q, want none", got)
	}
	if got := settings.CertificateURL("1970-001"); got != "https://codecheck.org.uk/testing-dev-register/1970-001/" {
		t.Errorf("certificate URL = %q", got)
	}
}

// live-test exists only to flip mastodon.follow on for a deliberate, brief
// run against real fediverse test data; everything else about it must match
// development, especially which register it reads.
func TestLiveTestSettingsMatchDevelopmentExceptFollow(t *testing.T) {
	t.Setenv("CHEKHOV_TARGET_REPO", "")

	settings, err := Load("live-test")
	if err != nil {
		t.Fatal(err)
	}
	if got := settings.TargetRepository(); got != "codecheckers/testing-dev-register" {
		t.Errorf("target repository = %q, want the testing register", got)
	}
	if !settings.Mastodon().Follow {
		t.Error("live-test settings do not enable follow, so they serve no purpose over development")
	}
	if visibility := settings.Mastodon().Visibility; visibility != "direct" {
		t.Errorf("visibility = %q, want direct - live-test is not where announce's own behaviour changes", visibility)
	}
}

// A panic is reported on an issue of the target repository, and nowhere when
// none is named - which is the default, so a deployment opts in.
func TestTheAdminIssueComesFromTheEnvironment(t *testing.T) {
	if got := mustLoad(t).AdminIssue(); got != 0 {
		t.Errorf("admin issue = %d by default, want 0", got)
	}
	t.Setenv("CHEKHOV_ADMIN_ISSUE", "42")
	if got := mustLoad(t).AdminIssue(); got != 42 {
		t.Errorf("admin issue = %d, want the one from the environment", got)
	}
	// A typo must not quietly turn the reports off.
	t.Setenv("CHEKHOV_ADMIN_ISSUE", "#42")
	if _, err := Load("development"); err == nil {
		t.Error("an admin issue that is not a number was accepted")
	}
	t.Setenv("CHEKHOV_ADMIN_ISSUE", "-1")
	if _, err := Load("development"); err == nil || !strings.Contains(err.Error(), "not an issue number") {
		t.Errorf("error %v, want a negative admin issue refused", err)
	}
}

func mustLoad(t *testing.T) *Settings {
	t.Helper()
	settings, err := Load("development")
	if err != nil {
		t.Fatal(err)
	}
	return settings
}

func TestTheMastodonAccountComesFromTheEnvironment(t *testing.T) {
	t.Setenv("CHEKHOV_MASTODON_ACCOUNT", "codecheck_test")
	t.Setenv("CHEKHOV_MASTODON_INSTANCE", "https://example.social")

	mastodon := mustLoad(t).Mastodon()
	if mastodon.Account != "codecheck_test" || mastodon.Instance != "https://example.social" {
		t.Errorf("account %q on %q, want the ones from the environment", mastodon.Account, mastodon.Instance)
	}
}

// The bot may add people to the codecheckers team and no other, and the guard
// that keeps `invite` from handing out the bot's own permissions compares team
// names. Naming the same team twice would leave that guard holding while
// meaning nothing.
func TestTheEditorsAndCodecheckersTeamsMayNotBeTheSame(t *testing.T) {
	settings := &Settings{}
	settings.Chekhov.Env.TargetRepository = "codecheckers/testing-dev-register"
	settings.Chekhov.Mastodon.Visibility = "direct"
	settings.Chekhov.Teams.Organisation = "codecheckers"
	settings.Chekhov.Teams.Editors = "editors"
	// The same team, written as somebody would write it by accident.
	settings.Chekhov.Teams.Codecheckers = "Editors"

	err := validate("settings-test.yml", settings)
	if err == nil {
		t.Fatal("inviting a codechecker into the editors team was allowed")
	}
	if !strings.Contains(err.Error(), "they must differ") {
		t.Errorf("error %q, want it to say why", err)
	}

	settings.Chekhov.Teams.Codecheckers = "codecheckers"
	settings.Chekhov.Teams.Managed = []string{"codecheckers"}
	if err := validate("settings-test.yml", settings); err != nil {
		t.Errorf("two different teams should be accepted: %v", err)
	}
}

// The bot may add people to the managed teams, so the editors team must not be
// one of them: every editor-only command rests on a membership the bot cannot
// grant itself.
func TestTheEditorsTeamMayNotBeManaged(t *testing.T) {
	settings := &Settings{}
	settings.Chekhov.Env.TargetRepository = "codecheckers/testing-dev-register"
	settings.Chekhov.Mastodon.Visibility = "direct"
	settings.Chekhov.Teams.Organisation = "codecheckers"
	settings.Chekhov.Teams.Editors = "editors"
	settings.Chekhov.Teams.Codecheckers = "codecheckers"
	settings.Chekhov.Teams.Managed = []string{"codecheckers", " Editors "}

	err := validate("settings-test.yml", settings)
	if err == nil {
		t.Fatal("the editors team was allowed into the managed list")
	}
	if !strings.Contains(err.Error(), "editor commands are gated on") {
		t.Errorf("error %q, want it to say why", err)
	}

	settings.Chekhov.Teams.Managed = []string{"codecheckers", "institutional-codecheckers"}
	if err := validate("settings-test.yml", settings); err != nil {
		t.Errorf("a list without the editors team should be accepted: %v", err)
	}
}

// The shipped settings name the two teams a codechecker can belong to, and not
// the editors team.
func TestShippedSettingsManageTheCodecheckerTeams(t *testing.T) {
	eachShipped(t, func(t *testing.T, settings *Settings) {
		managed := settings.ManagedTeams()
		if len(managed) != 2 || managed[0] != "codecheckers" || managed[1] != "institutional-codecheckers" {
			t.Errorf("managed teams = %v", managed)
		}
		for _, team := range managed {
			if strings.EqualFold(team, settings.EditorsTeam()) {
				t.Errorf("the editors team is managed: %q", team)
			}
		}
	})
}

// A team the bot is told to put somebody in has to be one it may add to.
// Without this a settings file with no teams.managed passes and the team half
// of `assign` silently does nothing.
func TestANamedTeamMustBeManaged(t *testing.T) {
	settings := &Settings{}
	settings.Chekhov.Env.TargetRepository = "codecheckers/testing-dev-register"
	settings.Chekhov.Mastodon.Visibility = "direct"
	settings.Chekhov.Teams.Organisation = "codecheckers"
	settings.Chekhov.Teams.Editors = "editors"
	settings.Chekhov.Teams.Codecheckers = "codecheckers"
	settings.Chekhov.Teams.Institutional = "institutional-codecheckers"
	settings.Chekhov.Labels.Institution = "institution"

	// Nothing managed at all: the commonest way to get this wrong.
	err := validate("settings-test.yml", settings)
	if err == nil || !strings.Contains(err.Error(), "not in teams.managed") {
		t.Fatalf("error %v, want it to refuse a team the bot cannot add to", err)
	}

	// The institutional team left out of the list.
	settings.Chekhov.Teams.Managed = []string{"codecheckers"}
	err = validate("settings-test.yml", settings)
	if err == nil || !strings.Contains(err.Error(), "teams.institutional") {
		t.Fatalf("error %v, want it to name the team that is missing", err)
	}

	settings.Chekhov.Teams.Managed = []string{"codecheckers", "institutional-codecheckers"}
	if err := validate("settings-test.yml", settings); err != nil {
		t.Errorf("both named teams are managed: %v", err)
	}
}

// The shipped settings name the institutional team, and it is managed.
func TestShippedSettingsNameTheInstitutionalTeam(t *testing.T) {
	eachShipped(t, func(t *testing.T, settings *Settings) {
		if got := settings.InstitutionalTeam(); got != "institutional-codecheckers" {
			t.Errorf("institutional team = %q", got)
		}
		if !settings.Managed(settings.InstitutionalTeam()) {
			t.Error("the institutional team is not in teams.managed")
		}
	})
}

// The label names belong to the register, so the shipped file names them: a
// register that renames `institution` needs a settings change, not a build.
func TestShippedSettingsNameTheRegistersLabels(t *testing.T) {
	eachShipped(t, func(t *testing.T, settings *Settings) {
		labels := []string{settings.InstitutionLabel(), settings.NeedsCodecheckerLabel(),
			settings.IDAssignedLabel(), settings.WorkInProgressLabel(), settings.MetadataPendingLabel()}
		want := []string{"institution", "needs codechecker", "id assigned", "work in progress", "metadata pending"}
		if !slices.Equal(labels, want) {
			t.Errorf("labels = %q, want %q", labels, want)
		}
	})
}

// eachShipped runs a test against every settings file this build ships, so
// that what is copied between them is asserted in all of them.
func eachShipped(t *testing.T, test func(*testing.T, *Settings)) {
	t.Helper()
	t.Setenv("CHEKHOV_TARGET_REPO", "")
	for _, environment := range []string{"development", "live-test", "production"} {
		t.Run(environment, func(t *testing.T) {
			settings, err := Load(environment)
			if err != nil {
				t.Fatal(err)
			}
			test(t, settings)
		})
	}
}

// The labels the bot may change are few and named, and the list is the whole
// of what it can do to a register's labels: `certificate set` adds
// `id assigned`, `assign` and `remove` move `needs codechecker` (#67), and the
// workflow commands move the other two. Anything not here is only ever read.
// Every shipped file says so, because live-test is development with one
// switch flipped.
func TestShippedSettingsLetTheBotChangeOnlyTheNamedLabels(t *testing.T) {
	addable := []string{"needs codechecker", "id assigned", "work in progress", "metadata pending"}
	removable := []string{"needs codechecker", "work in progress", "metadata pending"}
	eachShipped(t, func(t *testing.T, settings *Settings) {
		if got := settings.AddableLabels(); !slices.Equal(got, addable) {
			t.Errorf("addable labels = %q, want %q", got, addable)
		}
		if got := settings.RemovableLabels(); !slices.Equal(got, removable) {
			t.Errorf("removable labels = %q, want %q", got, removable)
		}
	})
}

// A label the bot counts reservations by, but may not add, would leave every
// reservation unlabelled and invisible to the next one. The file is refused
// rather than the command failing quietly on every check.
func TestTheIDAssignedLabelMustBeOneTheBotMayAdd(t *testing.T) {
	settings, err := Load("development")
	if err != nil {
		t.Fatal(err)
	}
	settings.Chekhov.Labels.Managed.Add = []string{"id-assigned", "work in progress"}
	if err := validate("settings-test.yml", settings); err == nil ||
		!strings.Contains(err.Error(), "labels.managed.add") {
		t.Errorf("validate = %v, want a refusal naming labels.managed.add", err)
	}

	// Written differently is the same label, as GitHub has it.
	settings.Chekhov.Labels.Managed.Add = []string{"ID Assigned", "work in progress"}
	if err := validate("settings-test.yml", settings); err != nil {
		t.Errorf("validate = %v, want the label accepted", err)
	}
}

// Which team an institutional check leads to is decided by reading the label
// that marks one, so naming the team without the label would route every
// institutional codechecker to the ordinary team in silence.
func TestTheInstitutionalTeamNeedsTheLabelThatFindsIt(t *testing.T) {
	settings, err := Load("development")
	if err != nil {
		t.Fatal(err)
	}
	settings.Chekhov.Labels.Institution = ""
	if err := validate("settings-test.yml", settings); err == nil ||
		!strings.Contains(err.Error(), "labels.institution") {
		t.Errorf("validate = %v, want a refusal naming labels.institution", err)
	}
}

// The links command asks third-party sites, and the shipped files decide how
// noisy that is and how much it downloads: both carry the list of sites that
// refuse every robot, and a size limit a deployment can change without a build.
func TestShippedSettingsBoundTheLinksCommand(t *testing.T) {
	eachShipped(t, func(t *testing.T, settings *Settings) {
		if !slices.Contains(settings.LinkSkipHosts(), "linkedin.com") {
			t.Errorf("skip hosts = %q, want the sites that refuse robots", settings.LinkSkipHosts())
		}
		if got := settings.MaxCertificateBytes(); got != DefaultMaxCertificateBytes {
			t.Errorf("certificate limit = %d, want the default %d", got, DefaultMaxCertificateBytes)
		}
	})

	t.Setenv("CHEKHOV_LINKS_MAX_CERTIFICATE_BYTES", "1000")
	if got := mustLoad(t).MaxCertificateBytes(); got != 1000 {
		t.Errorf("certificate limit = %d, want the one from the environment", got)
	}
}

func TestANegativeCertificateLimitIsRefused(t *testing.T) {
	settings := mustLoad(t)
	settings.Chekhov.Links.MaxCertificateBytes = -1
	if err := validate("settings-test.yml", settings); err == nil ||
		!strings.Contains(err.Error(), "links.max_certificate_bytes") {
		t.Errorf("validate = %v, want a refusal naming links.max_certificate_bytes", err)
	}
}

// Nudges are off in every shipped file until a deployment sets a threshold,
// and post a handful a night when the settings do not say.
func TestNudgesAreOffByDefault(t *testing.T) {
	t.Setenv("CHEKHOV_TARGET_REPO", "")
	for _, env := range []string{"development", "live-test", "production"} {
		settings, err := Load(env)
		if err != nil {
			t.Fatal(err)
		}
		if settings.QuietAfter() != 0 || settings.QueueAfter() != 0 {
			t.Errorf("%s: nudges are on by default", env)
		}
		if got := settings.NudgesPerSweep(); got != DefaultNudgesPerSweep {
			t.Errorf("%s: %d nudges a sweep, want %d", env, got, DefaultNudgesPerSweep)
		}
	}
}

func TestNudgeThresholdsComeFromTheEnvironment(t *testing.T) {
	t.Setenv("CHEKHOV_NUDGE_QUIET_DAYS", "14")
	t.Setenv("CHEKHOV_NUDGE_NEEDS_CODECHECKER_DAYS", "7")
	t.Setenv("CHEKHOV_NUDGE_ONLY_ISSUES", "240")
	settings := mustLoad(t)
	if settings.QuietAfter() != 14*24*time.Hour || settings.QueueAfter() != 7*24*time.Hour {
		t.Errorf("quiet after %s, unassigned after %s", settings.QuietAfter(), settings.QueueAfter())
	}

	t.Setenv("CHEKHOV_NUDGE_QUIET_DAYS", "-1")
	if _, err := Load("development"); err == nil {
		t.Error("a negative threshold was accepted")
	}
	t.Setenv("CHEKHOV_NUDGE_QUIET_DAYS", "14")
	t.Setenv("CHEKHOV_NUDGE_ONLY_ISSUES", "240, x")
	if _, err := Load("development"); err == nil || !strings.Contains(err.Error(), "not an issue number") {
		t.Errorf("error %v, want an issue list with a word in it refused", err)
	}
}

// The testing register is two hundred issues of test debris, so outside
// production a nudge may be switched on only for the issues named.
func TestOnlyTheNamedIssuesAreNudgedOutsideProduction(t *testing.T) {
	t.Setenv("CHEKHOV_TARGET_REPO", "")
	t.Setenv("CHEKHOV_NUDGE_QUIET_DAYS", "14")
	if _, err := Load("development"); err == nil || !strings.Contains(err.Error(), "only_issues") {
		t.Errorf("error %v, want development refused a nudge on every issue", err)
	}

	t.Setenv("CHEKHOV_NUDGE_ONLY_ISSUES", "240, #241")
	settings := mustLoad(t)
	if !settings.Nudges(240) || !settings.Nudges(241) || settings.Nudges(1) {
		t.Errorf("nudged 240 %v, 241 %v, 1 %v; want the named two only",
			settings.Nudges(240), settings.Nudges(241), settings.Nudges(1))
	}

	t.Setenv("CHEKHOV_NUDGE_ONLY_ISSUES", "")
	production, err := Load("production")
	if err != nil {
		t.Fatal(err)
	}
	if !production.Nudges(1) {
		t.Error("production nudges nothing when no issue is named")
	}
}

// Outside production the queue nudge would mention the editors team unless
// teams.owners names substitutes, so it is refused without them.
func TestTheQueueNudgeOutsideProductionNeedsSubstitutes(t *testing.T) {
	t.Setenv("CHEKHOV_NUDGE_NEEDS_CODECHECKER_DAYS", "7")
	t.Setenv("CHEKHOV_NUDGE_ONLY_ISSUES", "240")
	settings := mustLoad(t)
	settings.Chekhov.Teams.Owners = nil
	if err := validate("settings-development.yml", settings); err == nil || !strings.Contains(err.Error(), "real editors") {
		t.Errorf("error %v, want the queue nudge refused without substitutes", err)
	}
}

// The lists are a second target, and the shipped files name the testing one
// outside production, as they name the testing register (#49).
func TestShippedSettingsNameTheTestingLists(t *testing.T) {
	t.Setenv("CHEKHOV_LISTS_REPO", "")
	for _, environment := range []string{"development", "live-test"} {
		settings, err := Load(environment)
		if err != nil {
			t.Fatal(err)
		}
		if got := settings.ListsRepository(); got != "codecheckers/testing-dev-codecheckers" {
			t.Errorf("%s: lists = %q, want the testing lists", environment, got)
		}
		if got := settings.RegistrationLabel(); got != "registration" {
			t.Errorf("%s: registration label = %q", environment, got)
		}
		for _, file := range settings.ListFiles() {
			if !strings.Contains(file, "/codecheckers/testing-dev-codecheckers/") {
				t.Errorf("%s: list file %q is not on the testing lists", environment, file)
			}
		}
	}

	settings, err := Load("production")
	if err != nil {
		t.Fatal(err)
	}
	if got := settings.ListsRepository(); got != productionLists {
		t.Errorf("production lists = %q, want %s", got, productionLists)
	}
	if len(settings.ListFiles()) != 3 {
		t.Errorf("production list files = %q, want the three lists", settings.ListFiles())
	}
}

// Only the production file may name the real lists, however it is written.
func TestDevelopmentRefusesTheProductionLists(t *testing.T) {
	for _, lists := range []string{"codecheckers/codecheckers", " Codecheckers/Codecheckers/", "codecheckers/codecheckers.git"} {
		t.Setenv("CHEKHOV_LISTS_REPO", lists)
		for _, environment := range []string{"development", "live-test"} {
			if _, err := Load(environment); err == nil || !strings.Contains(err.Error(), "production lists") {
				t.Errorf("%s with %q: error %v, want the production lists refused", environment, lists, err)
			}
		}
	}
}

// The register and the lists are two repositories, and lists without the
// label that marks a registration would never answer one.
func TestTheListsAreTheirOwnRepositoryWithALabel(t *testing.T) {
	settings, err := Load("development")
	if err != nil {
		t.Fatal(err)
	}

	same := *settings
	same.Chekhov.Lists.Repository = settings.TargetRepository()
	if err := validate("settings-development.yml", &same); err == nil || !strings.Contains(err.Error(), "both the register and the lists") {
		t.Errorf("lists naming the register: error %v", err)
	}

	unlabelled := *settings
	unlabelled.Chekhov.Lists.RegistrationLabel = " "
	if err := validate("settings-development.yml", &unlabelled); err == nil || !strings.Contains(err.Error(), "registration_label") {
		t.Errorf("lists without a label: error %v", err)
	}

	off := *settings
	off.Chekhov.Lists = Lists{}
	if err := validate("settings-development.yml", &off); err != nil {
		t.Errorf("no lists at all must be allowed, it switches them off: %v", err)
	}
}

// Whom `include` asks to review: the asker by default, one mode, or handles -
// never a mode beside a handle, nor something that is not a handle (#49).
func TestTheListsReviewersAreOneModeOrHandles(t *testing.T) {
	for given, valid := range map[string]bool{
		"":                                    true,
		"owners":                              true,
		"Editors":                             true,
		"@a-made-up-community-manager":        true,
		"a-made-up-community-manager,@x1":     true,
		"owners,@a-made-up-community-manager": false,
		"not a handle":                        false,
	} {
		settings, err := Load("development")
		if err != nil {
			t.Fatal(err)
		}
		settings.Chekhov.Lists.Reviewers = nil
		if given != "" {
			settings.Chekhov.Lists.Reviewers = strings.Split(given, ",")
		}
		if err := validate("test", settings); (err == nil) != valid {
			t.Errorf("%q: validate = %v, want valid %v", given, err, valid)
		}
	}
	settings, _ := Load("development")
	if mode, named := settings.ListReviewers(); mode != ReviewByAsker || named != nil {
		t.Errorf("the shipped default is %q %q, want the asker", mode, named)
	}
}

// The limit on explaining deleted share links is a count: three unless said,
// none at 0, and nothing below.
func TestShareLinkReplies(t *testing.T) {
	for written, want := range map[string]int{"": DefaultShareLinkReplies, "0": 0, "7": 7} {
		t.Setenv("CHEKHOV_SHARE_LINK_REPLIES", written)
		settings, err := Load("development")
		if err != nil {
			t.Fatalf("%q: %v", written, err)
		}
		if got := settings.ShareLinkReplies(); got != want {
			t.Errorf("%q: %d, want %d", written, got, want)
		}
	}
	if got := (&Settings{}).ShareLinkReplies(); got != DefaultShareLinkReplies {
		t.Errorf("settings that say nothing: %d", got)
	}
	t.Setenv("CHEKHOV_SHARE_LINK_REPLIES", "-1")
	if _, err := Load("development"); err == nil || !strings.Contains(err.Error(), "share_link_replies") {
		t.Errorf("a negative limit was accepted: %v", err)
	}
}

// Every shipped file names the one private log repository, and none may name
// a repository people read as the log: the register, the lists, or
// production's either (#73).
func TestTheLogIsARepositoryOfItsOwn(t *testing.T) {
	for _, environment := range []string{"development", "live-test", "production"} {
		settings, err := Load(environment)
		if err != nil {
			t.Fatal(err)
		}
		if got := settings.LogRepository(); got != "codecheckers/chekhov-log" {
			t.Errorf("%s: the log repository is %q, want codecheckers/chekhov-log", environment, got)
		}
	}

	settings, err := Load("development")
	if err != nil {
		t.Fatal(err)
	}
	for _, public := range []string{settings.TargetRepository(), settings.ListsRepository(),
		"codecheckers/register", " Codecheckers/Codecheckers.git"} {
		named := *settings
		named.Chekhov.Log.Repository = public
		if err := validate("settings-development.yml", &named); err == nil || !strings.Contains(err.Error(), "log repository") {
			t.Errorf("the log naming %q: error %v, want it refused", public, err)
		}
	}

	off := *settings
	off.Chekhov.Log = Log{}
	if err := validate("settings-development.yml", &off); err != nil {
		t.Errorf("no log repository must be allowed, it switches the log off: %v", err)
	}
}
