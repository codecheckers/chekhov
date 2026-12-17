// Package config reads the bot's settings.
//
// The settings file is the single place that names the target repository. The
// rule behind that is not tidiness: a deployment pointed at
// codecheckers/register by accident would comment on real checks, so there is
// one name to look at, and a test that asserts what the shipped file says.
//
// The schema follows buffy's, so that the responder names and the target
// repository stay recognisable to anyone who knows the Open Journals bots.
// buffy interpolates with ERB; this uses ${VAR:-default}, which is the same
// idea in a form Go can read without running Ruby.
package config

import (
	"embed"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

//go:embed *.yml
var files embed.FS

// Settings are the bot's configuration, as the file is shaped.
type Settings struct {
	Chekhov struct {
		Env struct {
			BotGitHubUser    string `yaml:"bot_github_user"`
			TargetRepository string `yaml:"target_repository"`
			// PublicURL is where the deployment is reached, for a reply to
			// point at its help page. Empty means no reply does.
			PublicURL    string `yaml:"public_url"`
			RegisterFile string `yaml:"register_file"`
			// Certificates is the URL of a published certificate, with {id}
			// for its identifier.
			Certificates string `yaml:"certificates"`
			// Persons is the URL of the register's page of one person, with
			// {orcid} for their ORCID. Empty means nobody's is read.
			Persons string `yaml:"persons"`
			// CodecheckerLists are the URLs of the codechecker lists.
			CodecheckerLists []string `yaml:"codechecker_lists"`
			// AdminIssue is where a command's panic is reported, 0 for nowhere.
			AdminIssue IssueNumber `yaml:"admin_issue"`
		} `yaml:"env"`
		Metadata Metadata `yaml:"metadata"`
		Refusals Refusals `yaml:"refusals"`
		Lists    Lists    `yaml:"lists"`
		Log      Log      `yaml:"log"`
		Links    Links    `yaml:"links"`
		Mastodon Mastodon `yaml:"mastodon"`
		Nudges   Nudges   `yaml:"nudges"`
		Teams    struct {
			// Organisation the teams belong to.
			Organisation string `yaml:"organisation"`
			// Editors may run the editor-only commands, Codecheckers are the
			// people who perform checks. These are GitHub team slugs, not
			// handles: membership is maintained by the organisation, in one
			// place, and the bot reads it with the token's Members: read
			// permission. See docs/github-token.md.
			Editors      string `yaml:"editors"`
			Codecheckers string `yaml:"codecheckers"`
			// Owners replaces the organisation's owners in the reply that
			// asks them to invite somebody. Empty in production, where the
			// organisation is asked; set in development and for a live test,
			// because that reply is the one place the bot writes a plain
			// @mention, and a test must not notify people who did not ask to
			// be in it. See CLAUDE.md -> Committing and publishing.
			Owners []string `yaml:"owners"`
			// Institutional is where a codechecker on a check an
			// institution's arrangement covers belongs. Named rather than
			// found among Managed by the shape of its name: which team is
			// which is not something to infer from a substring.
			Institutional string `yaml:"institutional"`
			// Managed are the teams the bot may add somebody to. An
			// allow-list rather than a single name, because which team a
			// codechecker belongs in follows from the check - an
			// institutional one belongs in the institutional team - and a
			// list that cannot contain the editors team is the property that
			// matters, not a count of one. validate refuses a list that
			// does contain it: adding to `editors` would let the bot hand out
			// the permission its own editor commands are gated on.
			Managed []string `yaml:"managed"`
		} `yaml:"teams"`
		// Labels are the register's own labels, which say things about a
		// check that the bot can compare against what it can see. The names
		// are the register's and not this bot's, so they are named here, as
		// the teams are: a register that renames `institution` needs a
		// settings change, not a new build. A label left empty switches off
		// whatever would have been said about it.
		Labels struct {
			// Institution marks a check an institution's arrangement covers.
			Institution string `yaml:"institution"`
			// NeedsCodechecker is the queue: a check nobody is doing yet.
			NeedsCodechecker string `yaml:"needs_codechecker"`
			// IDAssigned says a check holds a certificate identifier, in its
			// title: what `certificate next` counts, and what
			// `certificate set` puts on the check it reserves one for.
			IDAssigned string `yaml:"id_assigned"`
			// WorkInProgress says a codechecker is assigned and working on
			// the check: what `start` puts on and `finish` takes
			// off again.
			WorkInProgress string `yaml:"work_in_progress"`
			// MetadataPending says the check is done but something it needs
			// is not settled yet - a DOI still a placeholder, most often -
			// so `finish` leaves this on instead of clearing.
			MetadataPending string `yaml:"metadata_pending"`
			// Managed is what the bot may do to labels itself, as
			// teams.managed is what it may do to teams: the labels it may add
			// and the ones it may remove, by name, and nothing else. A label
			// in neither list is only ever read. internal/github holds the
			// fence; this is the list it is given.
			Managed struct {
				Add    []string `yaml:"add"`
				Remove []string `yaml:"remove"`
			} `yaml:"managed"`
		} `yaml:"labels"`
	} `yaml:"chekhov"`
}

// Refusals bounds what the bot posts at the asking of somebody it takes no
// commands from. That is one refusal per person and issue, except where the bot
// deletes a comment holding a share link, which it explains.
type Refusals struct {
	// ShareLinkReplies is how many such deletions are explained to one person
	// on one issue; later comments are deleted without a reply. A pointer
	// because 0, never explain, is not the same as not saying.
	ShareLinkReplies *int `yaml:"share_link_replies"`
}

// DefaultShareLinkReplies is the limit when the settings name none.
const DefaultShareLinkReplies = 3

// ShareLinkReplies is how many deletions of a share link the bot explains to
// somebody it takes no commands from, on one issue.
func (s *Settings) ShareLinkReplies() int {
	if limit := s.Chekhov.Refusals.ShareLinkReplies; limit != nil {
		return *limit
	}
	return DefaultShareLinkReplies
}

// Nudges are the nightly sweep's own comments about a check that has stalled,
// as opposed to the follow-ups an earlier reply asked for. Each is off at 0,
// which is the default: a register switches them on when its editors want
// them, by setting the threshold. See codecheckers/chekhov#25.
type Nudges struct {
	// QuietDays is how long a check with an assigned codechecker may go
	// without a comment before the codechecker is asked where it stands.
	QuietDays int `yaml:"quiet_days"`
	// NeedsCodecheckerDays is how long a check may wait in the queue - the
	// needs_codechecker label - before the editors are told.
	NeedsCodecheckerDays int `yaml:"needs_codechecker_days"`
	// MostPerSweep is how many nudges one sweep posts at most. The first
	// night after a register switches them on, every check that has stalled
	// is due at once, and a burst of comments is what GitHub's spam
	// detection hid the bot for; the rest wait for the next night.
	MostPerSweep int `yaml:"most_per_sweep"`
	// OnlyIssues are the issues a deployment nudges, comma-separated, and
	// every issue when empty. Only the production file may leave it empty
	// with a nudge switched on - validate refuses the others - because the
	// testing register is two hundred issues of test debris, some naming
	// real accounts, and a live test of nudges must name the issue it is
	// trying them on.
	OnlyIssues string `yaml:"only_issues"`
}

// DefaultNudgesPerSweep is how many nudges a sweep posts when the settings do
// not say.
const DefaultNudgesPerSweep = 5

// QuietAfter is how long a check may be quiet before its codechecker is
// nudged, 0 when that nudge is off.
func (s *Settings) QuietAfter() time.Duration { return days(s.Chekhov.Nudges.QuietDays) }

// QueueAfter is how long a check may wait in the queue for a codechecker
// before the editors are told, 0 when that nudge is off.
func (s *Settings) QueueAfter() time.Duration { return days(s.Chekhov.Nudges.NeedsCodecheckerDays) }

// NudgesOn reports whether any nudge is switched on.
func (s *Settings) NudgesOn() bool { return s.QuietAfter() > 0 || s.QueueAfter() > 0 }

func days(n int) time.Duration { return time.Duration(n) * 24 * time.Hour }

// NudgesPerSweep is how many nudges one sweep posts at most.
func (s *Settings) NudgesPerSweep() int {
	if s.Chekhov.Nudges.MostPerSweep <= 0 {
		return DefaultNudgesPerSweep
	}
	return s.Chekhov.Nudges.MostPerSweep
}

// Nudges reports whether the sweep may nudge on an issue; see
// Nudges.OnlyIssues.
func (s *Settings) Nudges(issue int) bool {
	listed, _ := issueList(s.Chekhov.Nudges.OnlyIssues)
	return len(listed) == 0 || listed[issue]
}

// issueList reads a comma-separated list of issue numbers, a # in front of
// one allowed, and refuses anything else in it.
func issueList(written string) (map[int]bool, error) {
	listed := map[int]bool{}
	for _, field := range strings.Split(written, ",") {
		field = strings.TrimPrefix(strings.TrimSpace(field), "#")
		if field == "" {
			continue
		}
		n, err := strconv.Atoi(field)
		if err != nil || n <= 0 {
			return nil, fmt.Errorf("%q is not an issue number", field)
		}
		listed[n] = true
	}
	return listed, nil
}

// EditorsToTell is whom a nudge to the editors mentions: the editors team,
// or the people teams.owners names instead, which a deployment that may not
// notify the real editors sets - and then configured is true, so that the
// reply can say the editors were not told. See OwnersOverride.
func (s *Settings) EditorsToTell() (handles []string, configured bool) {
	if substitutes := s.OwnersOverride(); len(substitutes) > 0 {
		return substitutes, true
	}
	return []string{s.TeamOrganisation() + "/" + s.EditorsTeam()}, false
}

// IssueNumber is an issue of the target repository, 0 for none.
//
// Written quoted in the settings file and parsed here, because a bare value is
// expanded before the YAML is read: a mistyped "#42" would become a comment,
// and switch off what it was meant to switch on.
type IssueNumber int

// UnmarshalYAML refuses anything but a number that is not negative.
func (n *IssueNumber) UnmarshalYAML(node *yaml.Node) error {
	issue, err := strconv.Atoi(node.Value)
	if err != nil || issue < 0 {
		return fmt.Errorf("line %d: %q is not an issue number; 0 means none", node.Line, node.Value)
	}
	*n = IssueNumber(issue)
	return nil
}

// Metadata is where the bot asks what a paper is: its title, its authors and
// what it is about.
//
// One source at a time, named here rather than decided in the code, because
// which one answers changes what four validation rules compare against.
type Metadata struct {
	// Source is "openalex" or "crossref". OpenAlex is the default: of ten
	// article DOIs taken from the register it answered for nine against
	// Crossref's seven, carried an abstract for nine against four, and knew
	// twenty of thirty-two author ORCIDs against seven of twenty-seven -
	// and Crossref's `subject` field, which said what a paper was about, is
	// empty on every record it returns now.
	Source string `yaml:"source"`
	// Mailto is the address OpenAlex asks for, which puts the bot in its
	// polite pool. A shared project address, never a person's.
	Mailto string `yaml:"mailto"`
}

// MetadataSource is where the bot asks what a paper is.
func (s *Settings) MetadataSource() string { return s.Chekhov.Metadata.Source }

// MetadataMailto is the address sent to OpenAlex for its polite pool.
func (s *Settings) MetadataMailto() string { return s.Chekhov.Metadata.Mailto }

// Lists is the second repository the bot works on: the codechecker lists,
// where people register as codecheckers (codecheckers/chekhov#49).
//
// A second target and not a widening of the first: the bot answers there only
// to a registration, and writes there through a client of its own that names
// that repository and no other, so a register command can never reach the
// lists nor a registration the register. Empty switches it off.
type Lists struct {
	// Repository is owner/repo.
	Repository string `yaml:"repository"`
	// RegistrationLabel marks a registration issue; the issue template puts
	// it on, and an opened issue without it is not answered.
	RegistrationLabel string `yaml:"registration_label"`
	// Files are the URLs of the lists a registration is compared with, to
	// say whether somebody is listed already.
	Files []string `yaml:"files"`
	// Reviewers are whom `include` asks to review the pull request adding a
	// row: `asker`, the editor who ran it, which is what empty means;
	// `owners`, the organisation's; `editors`, the editors team; or one or
	// more handles - a community manager, say. Never the registrant.
	Reviewers []string `yaml:"reviewers"`
}

// Log is the private repository the bot's log goes to (codecheckers/chekhov#73):
// every record at Error, on its own, and a check's records when an editor
// runs `log`. One repository for every deployment, kept apart by a label each, so
// unlike the register and the lists it is not refused outside production.
// Empty switches it off; the bot writes there only once GitHub says it is
// private.
type Log struct {
	// Repository is owner/repo.
	Repository string `yaml:"repository"`
}

// LogRepository is the private log repository, owner/repo, or empty for none.
func (s *Settings) LogRepository() string { return strings.TrimSpace(s.Chekhov.Log.Repository) }

// Who reviews the pull request `include` opens; see Lists.Reviewers.
const (
	ReviewByAsker   = "asker"
	ReviewByOwners  = "owners"
	ReviewByEditors = "editors"
)

// ListReviewers says whom `include` asks to review: one of the ReviewBy
// modes, or, with an empty mode, the named handles.
func (s *Settings) ListReviewers() (mode string, named []string) {
	given := trimmed(s.Chekhov.Lists.Reviewers)
	switch {
	case len(given) == 0:
		return ReviewByAsker, nil
	case len(given) == 1 && reviewModes[strings.ToLower(given[0])]:
		return strings.ToLower(given[0]), nil
	}
	for _, handle := range given {
		named = append(named, strings.TrimPrefix(handle, "@"))
	}
	return "", named
}

var reviewModes = map[string]bool{ReviewByAsker: true, ReviewByOwners: true, ReviewByEditors: true}

// reviewerHandle is a GitHub handle as the settings may name a reviewer.
var reviewerHandle = regexp.MustCompile(`^@?[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)

// productionLists is the repository real people register in.
const productionLists = "codecheckers/codecheckers"

// ListsRepository is the repository of the codechecker lists, owner/repo, or
// empty when this deployment does not work on it.
func (s *Settings) ListsRepository() string { return strings.TrimSpace(s.Chekhov.Lists.Repository) }

// RegistrationLabel marks a registration issue on the lists repository.
func (s *Settings) RegistrationLabel() string {
	return strings.TrimSpace(s.Chekhov.Lists.RegistrationLabel)
}

// ListFiles are the URLs of the lists a registration is compared with.
func (s *Settings) ListFiles() []string { return trimmed(s.Chekhov.Lists.Files) }

// Links is how `check links` keeps its noise down and its downloads small.
type Links struct {
	// SkipHosts are sites that answer an automated request with a refusal
	// or a login page whatever the link is, so asking them says nothing but
	// "blocked". A link to one is reported as not checked, and no request is
	// made. A host matches itself and its subdomains, so `linkedin.com`
	// covers `www.linkedin.com`.
	SkipHosts []string `yaml:"skip_hosts"`
	// MaxCertificateBytes is the largest certificate source that is read for
	// links. A notebook with its figures embedded in the outputs runs to tens
	// of megabytes, all of it held in memory to be parsed, for the handful of
	// links in its text. Zero means DefaultMaxCertificateBytes.
	MaxCertificateBytes int64 `yaml:"max_certificate_bytes"`
}

// DefaultMaxCertificateBytes is the certificate size limit when the settings
// name none: a text certificate is a few tens of kilobytes, and a notebook
// with its outputs cleared not much more.
const DefaultMaxCertificateBytes int64 = 5 << 20

// LinkSkipHosts are the sites `check links` does not ask.
func (s *Settings) LinkSkipHosts() []string { return s.Chekhov.Links.SkipHosts }

// MaxCertificateBytes is the largest certificate source `check links` reads.
func (s *Settings) MaxCertificateBytes() int64 {
	if s.Chekhov.Links.MaxCertificateBytes == 0 {
		return DefaultMaxCertificateBytes
	}
	return s.Chekhov.Links.MaxCertificateBytes
}

// Mastodon is where the announcements go and what they are composed from.
type Mastodon struct {
	// Instance is the server, https://fediscience.org.
	Instance string `yaml:"instance"`
	// Account is the account the bot posts as, without @ or instance. The
	// token has to belong to it, which the client checks.
	Account string `yaml:"account"`
	// Visibility is the only one the bot posts with: public, unlisted,
	// private or direct.
	Visibility string `yaml:"visibility"`
	// Follow says whether this deployment may follow accounts and curate the
	// Codecheckers/Authors/Venues collections at all. Following is a public,
	// hard to reverse act on a real account - unlike posting, it is not
	// softened by direct visibility - so it defaults to off rather than
	// inheriting "switched on unless configured otherwise".
	Follow bool `yaml:"follow"`
}

// CertificateURL is the published page of one certificate, ending in a slash.
func (s *Settings) CertificateURL(id string) string {
	return pageURL(s.Chekhov.Env.Certificates, "{id}", id)
}

// PersonURL is the register's page of one person, ending in a slash, or empty
// without an ORCID to find it by or a register that has such pages.
func (s *Settings) PersonURL(orcid string) string {
	if orcid == "" || s.Chekhov.Env.Persons == "" {
		return ""
	}
	return pageURL(s.Chekhov.Env.Persons, "{orcid}", orcid)
}

// pageURL fills in the one placeholder of a configured page.
func pageURL(template, placeholder, value string) string {
	page := strings.ReplaceAll(template, placeholder, value)
	if !strings.HasSuffix(page, "/") {
		page += "/"
	}
	return page
}

// productionRegister is the register real checks are filed in.
const productionRegister = "codecheckers/register"

// productionFile is the one settings file allowed to name productionRegister.
var productionFile = settingsFile("production")

// isProductionRegister compares the way a person might write the repository:
// case aside, and with a trailing slash or ".git" left on.
func isProductionRegister(repository string) bool {
	return sameRepository(repository, productionRegister)
}

// sameRepository compares two repositories the way isProductionRegister does.
func sameRepository(written, repository string) bool {
	written = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(written), "/"), ".git")
	return strings.EqualFold(written, repository)
}

// settingsFile is the embedded file an environment reads.
func settingsFile(environment string) string { return "settings-" + environment + ".yml" }

// Environment names which settings file to read, from CHEKHOV_ENV.
func Environment() string {
	if env := strings.TrimSpace(os.Getenv("CHEKHOV_ENV")); env != "" {
		return env
	}
	return "development"
}

// Load reads the settings for an environment, expanding ${VAR:-default} from
// the process environment.
//
// Running against the production register is a deliberate act: it is
// CHEKHOV_ENV=production, which reads settings-production.yml, and nothing
// else. Every other file is refused if it names that register, so a variable
// cannot do what choosing the file is meant to.
func Load(environment string) (*Settings, error) {
	name := settingsFile(environment)
	raw, err := files.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("no settings for environment %q: %s is not part of this build", environment, name)
	}

	var settings Settings
	if err := yaml.Unmarshal([]byte(expand(string(raw))), &settings); err != nil {
		return nil, fmt.Errorf("could not read %s: %w", name, err)
	}
	if err := validate(name, &settings); err != nil {
		return nil, err
	}
	return &settings, nil
}

// validate is what a settings file has to say before the bot will run on it.
//
// Its own function so that each refusal can be tested: the file itself is
// embedded, so a test cannot write one, and these are the rules worth having
// a test for rather than a comment.
func validate(name string, s *Settings) error {
	if s.Chekhov.Env.TargetRepository == "" {
		return fmt.Errorf("%s names no target repository", name)
	}
	// The development files take their target from CHEKHOV_TARGET_REPO, so a
	// development deployment given the production register by that variable
	// would comment on real checks, with direct toots and the maintainer as
	// the owners to ask. Only the production file may name it, and that one
	// writes it out rather than reading it.
	if isProductionRegister(s.Chekhov.Env.TargetRepository) && name != productionFile {
		return fmt.Errorf("%s names the production register %s; only %s may",
			name, productionRegister, productionFile)
	}
	// The lists are a second target, held to the same rule as the register:
	// only the production file may name the real one, so a test registration
	// cannot invite somebody into the real team or propose a row to the real
	// list. They must not be the register either, or a registration would be
	// answered with the register's commands and the other way round.
	if lists := s.ListsRepository(); lists != "" {
		switch {
		case sameRepository(lists, productionLists) && name != productionFile:
			return fmt.Errorf("%s names the production lists %s; only %s may",
				name, productionLists, productionFile)
		case sameRepository(lists, s.TargetRepository()):
			return fmt.Errorf("%s names %s as both the register and the lists; they are two repositories",
				name, lists)
		case s.RegistrationLabel() == "":
			return fmt.Errorf("%s names the lists %s but no lists.registration_label; "+
				"no registration would ever be recognised", name, lists)
		}
		// A mode alone, or handles alone: `owners` beside a handle is a
		// mistake, and a handle that is not one would be asked of nobody.
		if mode, named := s.ListReviewers(); mode == "" {
			for _, handle := range named {
				if reviewModes[strings.ToLower(handle)] || !reviewerHandle.MatchString(handle) {
					return fmt.Errorf("%s: lists.reviewers is %q - one of asker, owners or editors, "+
						"or GitHub handles, not both", name, s.Chekhov.Lists.Reviewers)
				}
			}
		}
	}
	// The log is never a repository people read: not the register, not the
	// lists, of this deployment or of production. Its being private is asked
	// of GitHub at startup, since a file cannot know it.
	if log := s.LogRepository(); log != "" {
		for _, public := range []string{s.TargetRepository(), s.ListsRepository(), productionRegister, productionLists} {
			if public != "" && sameRepository(log, public) {
				return fmt.Errorf("%s names %s as the log repository; the log goes to a private repository of its own",
					name, log)
			}
		}
	}
	if s.ShareLinkReplies() < 0 {
		return fmt.Errorf("%s: refusals.share_link_replies is %d; it is a count, 0 for no replies",
			name, s.ShareLinkReplies())
	}
	nudges := s.Chekhov.Nudges
	if nudges.QuietDays < 0 || nudges.NeedsCodecheckerDays < 0 || nudges.MostPerSweep < 0 {
		return fmt.Errorf("%s: a nudge threshold or limit is negative; 0 switches a nudge off", name)
	}
	listed, err := issueList(nudges.OnlyIssues)
	if err != nil {
		return fmt.Errorf("%s: nudges.only_issues: %w", name, err)
	}
	if len(listed) == 0 && (nudges.QuietDays > 0 || nudges.NeedsCodecheckerDays > 0) &&
		name != productionFile {
		return fmt.Errorf("%s switches a nudge on for every issue; only %s may - "+
			"name the issues to nudge in nudges.only_issues", name, productionFile)
	}
	// The queue nudge mentions the editors team unless teams.owners names
	// substitutes, and a deployment that is not production may not notify
	// the real editors.
	if nudges.NeedsCodecheckerDays > 0 && len(s.OwnersOverride()) == 0 && name != productionFile {
		return fmt.Errorf("%s switches the queue nudge on with no teams.owners, so it would "+
			"notify the real editors; only %s may", name, productionFile)
	}
	switch s.Chekhov.Metadata.Source {
	case "openalex", "crossref":
	case "":
		s.Chekhov.Metadata.Source = "openalex"
	default:
		return fmt.Errorf("%s: metadata source %q is neither openalex nor crossref",
			name, s.Chekhov.Metadata.Source)
	}
	// The editors team is what grants the editor-only commands, and the
	// codecheckers team is a standing role anybody on a check may hold, so
	// naming the same team twice would make every codechecker an editor.
	editors, codecheckers := s.EditorsTeam(), s.CodecheckersTeam()
	if codecheckers != "" && strings.EqualFold(editors, codecheckers) {
		return fmt.Errorf("%s: the editors and codecheckers teams are both %q; "+
			"they must differ, or every codechecker would be an editor", name, codecheckers)
	}
	// The bot may add people to the managed teams, so the editors team must
	// not be one of them: every editor-only command rests on a membership the
	// bot must not be able to grant itself.
	if editors != "" && s.Managed(editors) {
		return fmt.Errorf("%s: the editors team %q is in teams.managed; "+
			"the bot must not be able to add anybody to the team its own "+
			"editor commands are gated on", name, editors)
	}
	// A team the bot is told to put somebody in must be one it is allowed to
	// add to. Without this a settings file with no teams.managed passes, and
	// then the team half of `assign` silently does nothing at all.
	// A slice rather than a map, so that a file with both wrong is refused
	// with the same message every time.
	for _, named := range []struct{ what, team string }{
		{"teams.codecheckers", codecheckers},
		{"teams.institutional", s.InstitutionalTeam()},
	} {
		if named.team != "" && !s.Managed(named.team) {
			return fmt.Errorf("%s: %s is %q, which is not in teams.managed; "+
				"the bot could not put anybody in it", name, named.what, named.team)
		}
	}
	// Which team an institutional check sends a codechecker to is decided by
	// reading the label that marks one, so a file that names the team and not
	// the label would route every institutional codechecker to the ordinary
	// team, and say nothing about it.
	if s.InstitutionalTeam() != "" && s.InstitutionLabel() == "" {
		return fmt.Errorf("%s: teams.institutional is %q but labels.institution names no label; "+
			"nothing would ever be recognised as an institutional check",
			name, s.InstitutionalTeam())
	}
	// `certificate set` puts labels.id_assigned on the check it reserves an
	// identifier for, and `certificate next` counts only the checks carrying
	// it. A label the bot may not add would leave every reservation invisible
	// to the next one - the duplicate the label exists to prevent - so a file
	// that names the label has to let the bot add it.
	if label := s.IDAssignedLabel(); label != "" && !s.Addable(label) {
		return fmt.Errorf("%s: labels.id_assigned is %q, which is not in labels.managed.add; "+
			"certificate set could not put it on the check it reserves an identifier for",
			name, label)
	}
	// The workflow labels - needs_codechecker, work_in_progress,
	// metadata_pending - are deliberately *not* held to the same rule. A
	// label the bot may not move costs nothing there: `start` and
	// `finish` say in the reply which label they left alone and why,
	// and a register may reasonably keep the key to its own queue. Here it
	// costs correctness: an identifier reserved without the label is
	// invisible to the next reservation, which is the duplicate the label
	// exists to prevent, and nothing would say so.
	if s.Chekhov.Links.MaxCertificateBytes < 0 {
		return fmt.Errorf("%s: links.max_certificate_bytes is %d; a size is not negative, and 0 means the default",
			name, s.Chekhov.Links.MaxCertificateBytes)
	}
	switch s.Chekhov.Mastodon.Visibility {
	case "public", "unlisted", "private", "direct":
	default:
		return fmt.Errorf("%s: mastodon visibility %q is none of public, unlisted, private, direct",
			name, s.Chekhov.Mastodon.Visibility)
	}
	return nil
}

// Current loads the settings for the current environment.
func Current() (*Settings, error) { return Load(Environment()) }

// TargetRepository is the register the bot works on, as owner/repo.
func (s *Settings) TargetRepository() string { return s.Chekhov.Env.TargetRepository }

// PublicURL is where the deployment is reached, without a closing slash, empty
// where the settings name none.
func (s *Settings) PublicURL() string {
	return strings.TrimRight(strings.TrimSpace(s.Chekhov.Env.PublicURL), "/")
}

// RegisterFile is the file of the target repository that `register` adds a
// row to, in a pull request (#21).
func (s *Settings) RegisterFile() string { return s.Chekhov.Env.RegisterFile }

// BotUser is the account the bot posts as. A comment by this account is never
// acted on, so that a reply cannot trigger a reply.
func (s *Settings) BotUser() string { return s.Chekhov.Env.BotGitHubUser }

// AdminIssue is the issue of the target repository a panic is reported on,
// 0 when there is none.
func (s *Settings) AdminIssue() int { return int(s.Chekhov.Env.AdminIssue) }

// CodecheckerLists are the URLs of the codechecker lists.
func (s *Settings) CodecheckerLists() []string { return s.Chekhov.Env.CodecheckerLists }

// Mastodon is where announcements are posted.
func (s *Settings) Mastodon() Mastodon { return s.Chekhov.Mastodon }

// TeamOrganisation is the organisation the standing roles are read from.
//
// Trimmed, as the team names are: these go into request paths and into the
// guard that keeps `invite` out of the editors team, and a stray space would
// make that comparison pass while the two names mean the same team.
func (s *Settings) TeamOrganisation() string { return strings.TrimSpace(s.Chekhov.Teams.Organisation) }

// EditorsTeam is the team whose members may run the editor-only commands.
func (s *Settings) EditorsTeam() string { return strings.TrimSpace(s.Chekhov.Teams.Editors) }

// CodecheckersTeam is the team of people who perform CODECHECKs, which grants
// the codechecker role.
func (s *Settings) CodecheckersTeam() string { return strings.TrimSpace(s.Chekhov.Teams.Codecheckers) }

// ManagedTeams are the teams the bot may add somebody to, trimmed and in the
// order the settings name them. Never the editors team, which validate
// refuses.
func (s *Settings) ManagedTeams() []string { return trimmed(s.Chekhov.Teams.Managed) }

// InstitutionalTeam is where a codechecker on an institutional check belongs,
// empty when the settings name none - and then an institutional check is
// treated as an ordinary one.
func (s *Settings) InstitutionalTeam() string {
	return strings.TrimSpace(s.Chekhov.Teams.Institutional)
}

// InstitutionLabel marks a check an institution's arrangement covers, empty
// when the settings name none.
func (s *Settings) InstitutionLabel() string {
	return strings.TrimSpace(s.Chekhov.Labels.Institution)
}

// NeedsCodecheckerLabel is the queue a check without a codechecker belongs in,
// empty when the settings name none.
func (s *Settings) NeedsCodecheckerLabel() string {
	return strings.TrimSpace(s.Chekhov.Labels.NeedsCodechecker)
}

// IDAssignedLabel marks a check that holds a certificate identifier, empty
// when the settings name none.
func (s *Settings) IDAssignedLabel() string {
	return strings.TrimSpace(s.Chekhov.Labels.IDAssigned)
}

// WorkInProgressLabel says a codechecker is working on the check, empty when
// the settings name none - and then `start` and `finish` have no
// label to move and say so.
func (s *Settings) WorkInProgressLabel() string {
	return strings.TrimSpace(s.Chekhov.Labels.WorkInProgress)
}

// MetadataPendingLabel says the check is waiting on metadata, empty when the
// settings name none.
func (s *Settings) MetadataPendingLabel() string {
	return strings.TrimSpace(s.Chekhov.Labels.MetadataPending)
}

// AddableLabels are the labels the bot may put on an issue, trimmed, empty
// names dropped.
func (s *Settings) AddableLabels() []string { return trimmed(s.Chekhov.Labels.Managed.Add) }

// Addable reports whether the bot may put a label on an issue, compared as
// GitHub and internal/github compare label names: case aside.
func (s *Settings) Addable(label string) bool {
	return containsFold(s.AddableLabels(), label)
}

// RemovableLabels are the labels the bot may take off an issue.
func (s *Settings) RemovableLabels() []string { return trimmed(s.Chekhov.Labels.Managed.Remove) }

// Removable reports whether the bot may take a label off an issue, compared
// the way Addable compares: case aside.
func (s *Settings) Removable(label string) bool {
	return containsFold(s.RemovableLabels(), label)
}

func containsFold(names []string, want string) bool {
	for _, name := range names {
		if strings.EqualFold(name, strings.TrimSpace(want)) {
			return true
		}
	}
	return false
}

func trimmed(names []string) []string {
	kept := make([]string, 0, len(names))
	for _, name := range names {
		if name = strings.TrimSpace(name); name != "" {
			kept = append(kept, name)
		}
	}
	return kept
}

// OwnersOverride are the handles to ask instead of the organisation's owners,
// empty when the organisation itself should be asked.
//
// A leading @ is tolerated, because somebody writing a settings file will
// write one half the time.
func (s *Settings) OwnersOverride() []string {
	configured := make([]string, 0, len(s.Chekhov.Teams.Owners))
	for _, owner := range s.Chekhov.Teams.Owners {
		if owner = strings.TrimPrefix(strings.TrimSpace(owner), "@"); owner != "" {
			configured = append(configured, owner)
		}
	}
	return configured
}

// Managed reports whether a team is one the bot may add somebody to.
func (s *Settings) Managed(team string) bool {
	_, ok := s.ManagedTeam(team)
	return ok
}

// ManagedTeam is the team as the settings spell it, for a name somebody typed.
//
// The spelling matters: the guard in internal/github compares exactly, as a
// guard at a request boundary should, so a team matched here case-insensitively
// has to be handed on in the settings' own spelling or it would be refused
// there instead - the role recorded and the team not changed.
func (s *Settings) ManagedTeam(team string) (string, bool) {
	team = strings.TrimSpace(team)
	for _, allowed := range s.ManagedTeams() {
		if strings.EqualFold(team, allowed) {
			return allowed, true
		}
	}
	return "", false
}

// Teams are the teams the bot reads, in the order a listing should show them.
func (s *Settings) Teams() []string {
	var teams []string
	for _, team := range []string{s.EditorsTeam(), s.CodecheckersTeam()} {
		if team != "" {
			teams = append(teams, team)
		}
	}
	return teams
}

// expand replaces ${VAR} and ${VAR:-default} with what the environment says.
//
// An unset variable with no default becomes empty, as a shell would have it,
// and the caller reports the field that is missing rather than a puzzle about
// where the value went.
func expand(text string) string {
	return os.Expand(text, func(reference string) string {
		name, fallback, hasFallback := strings.Cut(reference, ":-")
		if value := os.Getenv(name); value != "" {
			return value
		}
		if hasFallback {
			return fallback
		}
		return ""
	})
}
