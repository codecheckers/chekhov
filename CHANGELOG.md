# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.74.5] - 2026-12-18

### Fixed

- A check of every row no longer calls them new or changed, and `ecr confirm`
  on a pull request no longer calls the row the editor's own (#49).

## [0.74.4] - 2026-12-17

### Fixed

- Programming languages and tools named in `fields`, such as `Julia`, `Cylc`
  or `Docker`, are no longer warned for their capital (#49).

## [0.74.3] - 2026-12-17

### Fixed

- A confirmation that cannot be read no longer stops `ecr confirm` from
  replacing it, and a newer unreadable one is not passed over (#49).
- `ecr confirm` says when the pull request could not be written, and `include`
  says when an editor's date differs from the row's (#49).

## [0.74.2] - 2026-12-17

### Fixed

- Filling in the `registration` cell of a listed row, or a list that was wrong
  already and is not touched, no longer fails the lists check (#49).
- `lists check` without `--base` checks every row, however many there are (#49).
- `ecr confirm` no longer asks for the row to be written by hand when the bot
  will write it, and a confirmation that cannot be read, or differs from the
  row, is said (#49).
- The comment on a pull request no longer keeps an earlier verdict when a later
  push could not be checked or answered (#49).

## [0.74.1] - 2026-12-17

### Changed

- The registration template says to write `expired` in `ecr_until` when no PhD
  is planned (#49).

## [0.74.0] - 2026-12-17

### Added

- `ecr confirm` records that an editor checked an early-career date, with the
  link it was checked against, and `include` writes it to the row (#49).

## [0.73.0] - 2026-12-17

### Added

- A pull request on the codechecker lists is answered with a comment saying
  what its new and changed rows still need, rewritten on every push (#49).

## [0.72.0] - 2026-12-17

### Added

- `chekhov lists check` checks the new and changed rows of the codechecker
  lists, and holds up what is insufficient or contradicts itself (#49).

### Fixed

- `chekhov include check` reads the rows of `codecheckers.csv` with its
  `registration` column (#49).

## [0.71.0] - 2026-12-17

### Added

- `codecheckers suggest` reads more of a repository: the paper's title, DOI and
  authors from the `codecheck.yml`, the fields its README mentions, the
  languages and packages of its dependency files, and its tags (#81).
- `codecheckers suggest` infers the languages of an OSF or Zenodo deposit from
  the file names in its root (#81, see #58).

### Changed

- `codecheckers suggest` names nobody when the repository's `codecheck.yml`
  already names a codechecker, and says how to assign them instead: a
  certificate works as the target only while it names none (#81).
- `codecheckers suggest` matches fields on singular and plural alike (#81).

## [0.70.0] - 2026-12-17

### Added

- `codecheckers suggest` lists every list, repository and metadata record it
  read, with its address.

### Changed

- `codecheckers suggest` marks random picks with 🎲 beside the handle, links a
  registration from an icon, and folds the details below the table.

## [0.69.0] - 2026-12-17

### Added

- `codecheckers suggest random` picks five codecheckers at random who have no
  open check, and `codecheckers suggest match` lists the best matches, best
  first, as `codecheckers suggest` did (#80).

### Changed

- `codecheckers suggest` lists the five best matches and three random
  codecheckers, each sorted by fewest checks and then newest registration
  (#80).

## [0.68.1] - 2026-12-17

### Changed

- Both requests to invite somebody, `include`'s now too, link the page that
  invites that very person (#68).

## [0.68.0] - 2026-12-17

### Added

- `codecheckers suggest` shows how many checks each suggested codechecker has
  conducted, when the last one was, and how many checked works they are an
  author of, from the register (#79).

## [0.67.1] - 2026-12-17

### Changed

- The commands are listed in fewer groups: "Run the check" and "Finish and
  register" are now "Run and register a check", and "Roles on a check" and "Who
  may ask me" are now "Roles and access".

## [0.67.0] - 2026-12-17

### Changed

- `rules` and `codecheckers` are for editors only; anybody else is told so, and
  no longer sees them in the listing.

## [0.66.2] - 2026-12-17

### Changed

- The help page lists a command under "Editor commands" exactly when only
  editors may run it: `finish`, `register`, `announce` and `follow` moved there,
  and `codecheckers`, `roles`, `certificate`, `repository`, `venue` and
  `allowlist` moved to the register's commands.
- The summary of `remind` says who may remind somebody else.

## [0.66.1] - 2026-12-16

### Fixed

- `finish` no longer says that nothing is left pending right after listing what
  the register entry needs first (#76).

## [0.66.0] - 2026-12-16

### Added

- The rule `CC-REG-009`: `check register`, `register` and `check certificate`
  warn when the row names a GitHub or GitLab repository outside `codecheckers/`,
  `cdchck/` and the organisations `venues.csv` lists for the venue in its new
  `organisations` column. It never stops `register` (#76).
- `repository set` still records the author's repository, and says that a copy is
  needed before `register`; `finish` says so before the row exists, even when
  there is no `codecheck.yml` to read (#76).
- `finish` runs the register rules on the row `register` would propose, when the
  certificate is not in `register.csv` yet, and names the columns that row lacks,
  so that what would stop the registration is known before it is asked for (#76).

### Changed

- The organisations of the venues are kept between commands for a day, instead
  of being downloaded by every command that needs them (#76).
- `finish` no longer says that the register rules pass when some of them could
  not be checked; it names those (#76).

### Fixed

- A link to a GitLab project in a subgroup is read as that project, instead of
  being cut to the group and the first subgroup (#76).

## [0.65.0] - 2026-12-15

### Added

- `check config` (and the other parts) with no repository named reads the check's own repository, the one its record or its Repository line names, and asks as before when there is none.

## [0.64.0] - 2026-12-15

### Added

- The rule `CC-CFG-034`: `check config`, `status` and the other commands that run
  the configuration rules on a check's own repository fail a `codecheck.yml`
  whose certificate identifier is not the one the check reserved. A repository
  named by the command that is not the check's own, and a file read outside a
  check, are not compared (register#231).

## [0.63.0] - 2026-12-15

### Added

- The rules `CC-CFG-032` (a `reference-other` entry is a DOI), `CC-CFG-033` (no
  entry repeats `paper.reference` or another) and `CC-MET-010` (the DOIs OpenAlex
  lists for the work are named in the file), from the register's current rule
  files.

### Changed

- `scripts/update-rules.sh` records one register commit for the whole bundle,
  the newest of the rule files', so a refresh in which only one file changed
  passes the provenance test.

## [0.62.3] - 2026-12-15

### Fixed

- Two tests of the admin issue's report no longer fail now and then: one waits
  for the log sink's worker to be stuck before it fills the queue, the other for
  the report written on its own goroutine.

## [0.62.2] - 2026-12-15

### Changed

- Words after `venue` or `repository` are answered with the usage and a
  pointer to `venue set` or `repository set`, which takes them.
- `venue` and `repository` without a store say they cannot read a register row,
  not the state of a check.
- The documentation says that `venue` and `repository` refuse a record that
  does not verify, as `check register` does, until `record accept`.

## [0.62.1] - 2026-12-15

### Changed

- A bare `check` no longer offers `start` and `finish` as something under it;
  `check start` and `check finish` still work, as old forms.

### Fixed

- A slip of a one-word command after a parent that is itself a command is
  suggested again - `check statuss` for `status` - which 0.62.0 had stopped
  for every parent; only after a parent that is no command, as `suggest`, does
  a word have to be spelled exactly.

## [0.62.0] - 2026-12-15

### Added

- `venue` says the Type and Venue this check's register row would get, and
  where each came from, and warns when one is not set or `venues.csv` does not
  list the venue; `repository` says which repository the row names, and warns
  when none can be read. They are the reads of `venue set` and `repository set`,
  as `certificate` is of `certificate set`.

### Changed

- The help page sets the commands editors use apart in "Editor commands", in
  subsections: codecheckers, roles on a check, certificate and register row,
  who may ask me, and upkeep. The groups of the listing are those, with "Set up
  a check" gone.
- A word after a parent such as `suggest` is no longer taken for a slip of a
  one-word command it is close to (`suggest venues` for `venue`): the hint
  points at the parent's own commands.

## [0.61.1] - 2026-12-15

### Changed

- The commands are listed in groups that follow a check through its life: set
  up, run, finish and register, after publication. `check ready` is now listed
  before `start`, where it belongs.
- The help page sets the editors' housekeeping - `record accept`, `nudge`,
  `teams refresh`, `log` - apart in a section of its own, "Editor commands".
- `commands` no longer says that `help` does the same: a listing names the
  command, not the other ways of writing it.

## [0.61.0] - 2026-12-15

### Changed

- `check start` and `check finish` are now `start` and `finish`, and are listed
  as such: they move a check along rather than judging anything, which is what
  `check` does. `check start`, `check finish`, `codecheck start` and
  `codecheck finish` still work, and `check fnish` suggests `finish`.

## [0.60.3] - 2026-12-15

### Changed

- `check ready` links the author instructions on the line about a missing
  `codecheck.yml` (register#204).

## [0.60.2] - 2026-12-14

### Changed

- The archive warning of `check finish` and the archive reminders link the
  name of the copy to the settings page where it is archived (register#228).

## [0.60.1] - 2026-12-14

### Fixed

- The certificate record line of `status` reads as one sentence when both
  curation policy items and register rules need attention (register#228).

## [0.60.0] - 2026-12-14

### Added

- `status` says in one line whether the record named as `report` in the
  `codecheck.yml` is published on Zenodo and follows the curation policy, as
  `check zenodo` judges it (register#228).
- `status` recommends `check register` and `register` when the rules pass, the
  record is in order and `register.csv` has no row for the check yet (register#228).

## [0.59.0] - 2026-12-14

### Added

- A warning when a check has no certificate identifier reserved and should:
  when its `codecheck.yml` already names one, when `check register` or
  `register` build the row, or when a codechecker is assigned or being invited.
  `assign`, `repository set`, `venue set`, `status`, `check register`,
  `register` and `check zenodo` say it (register#231).

## [0.58.3] - 2026-12-14

### Fixed

- `assign @user as author` records an author who is not in the organisation at
  once, instead of asking the owners to invite them; the handle has to be a
  person's GitHub account (register#204).

## [0.58.2] - 2026-12-14

### Fixed

- `certificate set` replaces a placeholder after the `|` of the issue's title,
  such as `2026-NNN` or `YYYY-NNN`, instead of adding the identifier behind it
  (register#204).

## [0.58.1] - 2026-12-09

### Fixed

- `include` for somebody already on the list now fills in their empty
  `registration` cell; it only did so when the row appeared between two reads.

## [0.58.0] - 2026-12-09

### Added

- `include` for somebody the list has a row for already, with no number in the
  `registration` column, opens a pull request filling in that one cell.

### Changed

- The Registration column of `codecheckers suggest` links through
  `redirect.github.com`, so a suggestion leaves no "mentioned this" event on
  anybody's registration issue.

## [0.57.0] - 2026-12-09

### Added

- `codecheckers suggest` shows a Registration column linking each candidate to
  their registration issue, as the `registration` column of `codecheckers.csv`
  records it; `include` writes the number into the row it proposes. A list
  without the column, or a row without a number, shows a dash.

## [0.56.2] - 2026-12-04

### Changed

- When an organisation owner runs `invite` or `assign` for somebody outside the
  organisation, the reply asks only that owner to send the invitation, and the
  nightly reminder goes to them alone; the other owners are not notified
  (register#243).

## [0.56.1] - 2026-11-27

### Fixed

- A `log` comment no longer adds a cross-reference from the log repository to
  the check's timeline (#73).

## [0.56.0] - 2026-11-27

### Added

- `@chekhovbot log`, for editors: what the bot logged about the check since it
  last started goes to the check's issue in the private log repository,
  assigned to whoever asked; the reply on the check is the link alone (#73).
- `@chekhovbot log sweep`: the same for what is about no check - the nightly
  sweep, the start, the teams (#73).

## [0.55.0] - 2026-11-27

### Changed

- A panic's note on the admin issue links its issue in the private log
  repository, once the report is written, rather than only naming the
  repository (#73).
- A command's panic is reported with the records logged about its issue
  before it (#73).

## [0.54.0] - 2026-11-27

### Added

- `@chekhovbot panic`, hidden and for editors: panics on purpose, to test that
  the apology, the admin issue and the private log repository all hear of it
  (#73).

## [0.53.0] - 2026-11-26

### Added

- Every error the bot logs is reported, on its own and notifying nobody, as an
  issue labelled `fatal` in the private log repository
  `codecheckers/chekhov-log`, with its stack trace and the records before it;
  the same error again is a comment on that issue (#73).
- `GET /nudges` counts what was reported there as `log_sink` (#73).

### Changed

- With a log repository, a panic's report on the admin issue says only where
  the details are, without the panic value or the trace (#73).
- A panic in any goroutine of the deployment, or in an HTTP handler, is
  reported instead of ending the process or going past the log (#73).

## [0.52.0] - 2026-11-26

### Added

- A registration the bot opens from a check names that check, which links the
  two issues (#72).
- A registration opened from a check, or an open one nobody is assigned to, is
  assigned to the check's handling editor, and the reply says so (#72).

## [0.51.0] - 2026-11-26

### Added

- `refusals.share_link_replies` (3 by default): how many deleted share links
  are explained to somebody the bot takes no commands from, per issue (#70).

### Changed

- Past that limit their share-link comments are deleted without a reply; a
  failed deletion is still warned of (#70).
- A comment whose share links Zenodo shows nothing for is left alone (#70).

### Fixed

- A share link past the five-command limit is deleted (#70).
- A share link on the codechecker lists is deleted (#70).
- Replies and records on GitHub no longer carry a share link's token (#70).

## [0.50.0] - 2026-11-26

### Added

- `allowlist` says who an editor has let ask the bot on a check, and editors
  use `allowlist add @user` and `allowlist remove @user`. The list is part of
  the signed record of the check and gives no role (#70).

### Changed

- The bot no longer takes commands from every GitHub account: only from members
  of the organisation and, on an issue, from whoever opened it or is assigned
  to it (not on a pull request), the people on the check's record or its
  allowlist, and on the lists the person a registration is for. Anybody else is
  told so once on an issue. A comment with a Zenodo share link is still deleted
  (#70).
- Where a command needed no role, the help page and the lists reply now say it
  is for "anyone I take commands from" rather than "anyone" (#70).
- A handle that is no person's account is refused without speaking of teams,
  which not every command asking has to do with (#70).

## [0.49.1] - 2026-11-26

### Changed

- The description of `teams refresh` says why to run it, and that the teams are
  otherwise refreshed every 24 hours.
- A command not supported on the codechecker lists is answered with a list of
  those that are, with where each works and who may run it.

## [0.49.0] - 2026-11-26

### Added

- `help` and `commands` on the codechecker lists link to the help page.

## [0.48.0] - 2026-11-26

### Added

- The `commands` reply ends with a link to the deployment's help page.

### Changed

- The help page has the footer of the CODECHECK website, and the summary of
  `commands` says that `help` does the same.

## [0.47.0] - 2026-11-26

### Added

- The deployment serves a web page at `/help` listing the commands and who may
  run each, apart for the register and for the codechecker lists, styled as the
  CODECHECK website is.

### Fixed

- `include open` asked on the register is pointed to any issue of the codechecker
  lists, not only to a registration issue.

## [0.46.0] - 2026-11-25

### Added

- `codecheck` is understood wherever `check` is, e.g. `codecheck start`
  (codecheckers/register#242).

## [0.45.2] - 2026-11-25

### Fixed

- The sweep says once that somebody asked for has joined, when the team
  could not be done, and from then on the team alone, every three days at
  most, until it is; it no longer repeats the whole reply every night (#69).

## [0.45.1] - 2026-11-25

### Fixed

- The note that the labels may not describe a check says "no other labels"
  in a reply that moved one itself, rather than that it changed none (#67).

## [0.45.0] - 2026-11-24

### Added

- `invite @user` on a check opens the person's registration on the
  codechecker lists before they have joined, and asks the owners to invite
  somebody outside the organisation; the sweep puts them in the team once they
  join (#68).
- The ask to the owners to invite somebody, from `assign` or `invite`, links
  the organisation's people page, where *Invite member* sends the invitation
  (#68).

### Changed

- `include open` opens a registration for somebody outside the organisation
  too, when they have taken part in the issue, and tells them an invitation is
  to come (#68).
- `assign … as codechecker` takes `needs codechecker` off an open check and
  says so, rather than only warning that the check still carries it; so does
  the sweep finishing an assignment that waited for somebody to join (#67).
- `remove … as codechecker` puts `needs codechecker` back on an open check
  that is not waiting on metadata, and `assign` of the same codechecker again
  takes it off; neither, nor the note about the label, acts on a closed
  check (#67).
- The quiet nudge also asks the codechecker of a check that has one and has
  not been started, which carries no workflow label since `assign` takes it
  out of the queue (#67).
- `remind` may name somebody mentioned on the check, as `invite` counts them,
  and says so when it could not read who has taken part (#68).
- `invite` and `include open` put somebody already in the organisation in the
  `codecheckers` team at once, as the sweep does for somebody who joins (#68).

### Fixed

- A registration the bot opens no longer mentions two GitHub accounts in the
  column help's fediverse example; it writes `@user@instance` and CODECHECK's
  own account in backticks (#68).
- `check start` refuses a check without an assigned codechecker, a handling
  editor or a certificate identifier, moves no label, and names the command for
  each one missing (register#244).
- `invite` starting over an `assign`'s ask that has run out keeps the role it
  promised, and `assign` after an `invite` does not ask the owners a second
  time for the same person (#68).
- An earlier `invite`, `include open` or `remind` naming a handle no longer
  counts as their having taken part in the issue, so posting a refused command
  again does not get it through (#68).

## [0.44.0] - 2026-11-23

### Added

- A comment may hold several commands, one on each line that begins with
  `@chekhovbot`; up to five are run, in order, each with its own reply
  (register#244).
- `assign` and `remove` take `editor` for the handling editor (register#244).

### Fixed

- The punctuation ending the sentence a command was written in is no longer
  read as part of its last argument: `as codechecker.` names the role
  (register#244). A venue keeps its full stop.

## [0.43.1] - 2026-11-17

### Fixed

- The sweep's note that no pull request adds an included registrant's row
  says what the registration still needs when it needs something, rather
  than pointing at an `include` that would refuse it (#49).

## [0.43.0] - 2026-11-17

### Added

- The pull request adding a registration's row is kept in step with the
  registration: the bot's own becomes a draft while the registration needs
  something, and once it does not, its row is brought up to date and it is
  ready for review again - on `include check`, `include` and the nightly
  sweep. A pull request somebody else opened is left as it is (#49).

### Changed

- The owners are not reminded of a draft pull request adding a row, which
  waits for the registrant (#49).

## [0.42.2] - 2026-11-16

### Fixed

- CC-MET-003 matches a family name written with or without accents, and with
  an umlaut folded or spelt out, as the registration's name check does (#49).

## [0.42.1] - 2026-11-16

### Fixed

- A registration's reply says that the notes and warnings below the request to
  edit the row hold nothing up (#49).

## [0.42.0] - 2026-11-16

### Added

- A registration is warned, without being held up, when its name has no word
  in common with the name on its ORCID record, when `ecr_until` and
  `ecr_checked` disagree, when a field is capitalised, and when its contact
  has two email addresses or is only a social-media profile (#49).
- A registration with an ECR date and `ecr_checked` left `NA` is told that an
  editor fills in `ecr_checked` (#49).

## [0.41.0] - 2026-11-16

### Added

- `chekhov include check` checks a registration from the command line, as
  `@chekhovbot include check` does: from an issue URL, every row of a CSV
  file, one CSV line, or stdin (#49).

## [0.40.0] - 2026-11-13

### Added

- A registration's contact is checked for an email address or a link that
  cannot be read as one - a missing part, a second `@`, a domain or host
  without a dot - while a contact spelt out in words is taken as written (#49).
- A registration pointing to an ORCID record whose public addresses ORCID has
  not verified is warned, without being held up (#49).

### Fixed

- A registration whose contact points to ORCID in other words than
  `see ORCID page` - `see ORCID`, the iD, a link to the record - is held up
  when the record shows no email, as `see ORCID page` always was; a contact
  naming another ORCID record than the row's is refused (#49).

## [0.39.0] - 2026-11-13

### Added

- The first answer to a registration asks, once and kindly, for the
  template's optional questions when any is left unanswered (#49).

## [0.38.0] - 2026-11-13

### Changed

- `include` for somebody outside the organisation with no invitation is for
  an organisation owner: another editor is told so and nothing is done (#49).
- `include` and its nightly reminder ask the editor who ran it to send the
  organisation invitation, rather than notifying all the owners (#49).

## [0.37.0] - 2026-11-09

### Added

- `include` asked again once the row is merged and the registrant is in the
  team posts the welcome and closes the registration itself, as the nightly
  sweep would, rather than leaving it for the night (#49).

## [0.36.0] - 2026-11-09

### Changed

- `include` asks the editor who ran it to review the pull request it opens,
  rather than the owners; `lists.reviewers` in the settings names somebody
  else - the owners, the editors, or named accounts such as a community
  manager. Never the registrant (#49).

## [0.35.0] - 2026-11-09

### Added

- The sweep tells the editors, once, about a registration that has had
  everything the list needs for two days with nobody having included it and
  no pull request adding its row - where the queue nudge is switched on - and
  reminds the owners of the pull request adding a row when it has waited a
  week to be reviewed and merged, weekly by its own age and for as many weeks
  as any ask is repeated (#49).

## [0.34.0] - 2026-11-09

### Added

- `include` asks the organisation's owners to review the pull request it
  opens - never the registrant, who cannot confirm their own row - so that a
  person confirms an ORCID and a contact before they are listed (#49).
- A registration warns when the person is in the institutional team already
  (#49).

### Changed

- Being on another list - the institutional or the agile one - is a warning
  for an editor rather than a note: it holds nothing up, since somebody can
  be in more than one group, and `include` repeats it (#49).

## [0.33.0] - 2026-11-09

### Added

- A codechecker who joins the organisation after an `assign` asked the owners
  for them is asked for their row on the lists, in a registration the bot
  opens - once, and never beside one they have or are on the list with.
  `@chekhovbot include open @handle`, for editors, opens one by hand. The row
  comes in the registrant's comment, `include check` and `include` read it
  from there, and the sweep reminds them once when none has come a week on
  (#49).

## [0.32.0] - 2026-11-09

### Added

- `include` and the sweep find a pull request already open to add the
  registrant's row, whoever opened it and from whichever branch: `include`
  opens no second one beside an editor's - nor any, when it cannot tell - and
  the sweep does not call such a row missing. Somebody's commits on the bot's
  branch are left for them to finish (#49).

### Fixed

- The same ORCID on the list under another handle no longer counts as the
  registrant being listed already; `include` waits for an editor to look at
  that row (#49).

## [0.31.0] - 2026-11-08

### Added

- The sweep says when a registrant is in the team and not on the list with
  no pull request open to add the row - `include` could not open it, or it
  was closed unmerged - every three days at most, rather than waiting in
  silence (#49).

## [0.30.0] - 2026-11-08

### Added

- The nightly sweep follows up an `include` on the codechecker lists: it
  reminds the owners of an invitation not sent, tells the registrant once
  about one waiting, puts a joined registrant in the team, and - once they
  are in the team and their row is merged - posts the welcome and closes the
  registration (#49).
- `@chekhovbot nudge` and `GET /nudges` count the open registrations the
  sweep walked on the lists, apart from the register's issues (#49).

### Changed

- `assign`'s follow-up no longer reminds the owners while an invitation is
  waiting to be accepted (#49).

## [0.29.1] - 2026-11-08

### Changed

- The ask to the owners in `include` no longer hedges about an invitation
  the bot might not see: GitHub shows it a pending one (#49).

## [0.29.0] - 2026-11-08

### Added

- `@chekhovbot include`, for editors on a complete registration: opens the
  pull request adding the row to `codecheckers.csv`, and checks the
  organisation's side - the owners are asked to invite somebody with no
  invitation in sight, an invitation waiting is said to be waiting, and a
  member is put in the codecheckers team (#49).

## [0.28.1] - 2026-11-08

### Fixed

- A reply on the codechecker lists names the lists in its development footer,
  not the register, and a complete registration of somebody already in the
  team no longer promises to add them to it (#49).

## [0.28.0] - 2026-11-06

### Added

- The bot answers on the codechecker lists, a second repository: a
  registration issue is told what its row still needs - the columns, the
  ORCID, a way to reach the person besides GitHub, whether they are listed
  already - when it is opened, and again on `include check`. A registration
  is complete only when all of it could be checked (#49).

## [0.27.0] - 2026-11-05

### Added

- `check finish` checks the register's page for a certificate that is in
  `register.csv`: a bold link when it agrees with `codecheck.yml` on the
  certificate, the paper's title and reference, the report and the
  codecheckers, and a failure listing what differs, or saying that the page is
  missing. A certificate not registered yet is told where its page will be,
  and one that is not the certificate in the record of the check is refused.

## [0.26.2] - 2026-11-04

### Changed

- A change to the record of a check - a role given or taken, the identifier,
  the register row, an adopted record - is marked `✔` on its first line, as
  the writes reported beneath it are (codecheckers/register#238).
- Every GitHub write a reply reports as not done reads "✖ I could not …",
  followed by why, in one form (codecheckers/register#238).

### Fixed

- A label that could not be added read "could not adde" (codecheckers/register#238).

## [0.26.1] - 2026-11-03

### Changed

- A write a reply reports - the register pull request, the title, a label, the
  assignee, a team, the record - is marked `✔` when done and `✖` when not,
  instead of reading like a skipped step (codecheckers/register#238).
- `register` names the pull request by its number alone, not by its number and
  its link (codecheckers/register#238).

## [0.26.0] - 2026-11-03

### Added

- `assign` says when the issue's assignee could not be set or the previous one
  removed, and why (codecheckers/register#238).

### Changed

- A write GitHub did not take says whether asking again helps: not for a
  refused permission or token, in a few minutes for a rate limit
  (codecheckers/register#238).

### Fixed

- A rate limit on a team change no longer reads as a token that may not manage
  membership (codecheckers/register#238).

## [0.25.3] - 2026-11-03

### Fixed

- `register` says that asking again will not help when GitHub refuses it
  permission to write, instead of asking to be asked again
  (codecheckers/register#238).

### Changed

- At startup the bot checks that its account may write to the register and
  warns in the log when it may not, because a token with write permissions
  still cannot write for an account that is only `read`
  (codecheckers/register#238).

## [0.25.2] - 2026-11-02

### Changed

- A command's roles are one list in the registry instead of a role and "or
  these", with no change to who may run what or how the listing words it (#55).

## [0.25.1] - 2026-11-02

### Changed

- Built with Go 1.26 and `golang.org/x/image` v0.47.0, which fixes two
  advisories in its TIFF decoder; the bot never decodes a TIFF, so neither
  reached it.

## [0.25.0] - 2026-11-02

### Added

- The nightly sweep nudges the assigned codechecker of a check in progress
  that nobody has commented on for a configured number of days, three times
  at most without an answer, and tells the editors about a check that has
  carried `needs codechecker` for a configured number of days, once an
  interval; both are off until a deployment sets them, and a sweep posts at
  most five (#25).
- `nudge` says how many stalled checks it nudged, and how many it left for a
  later night (#25).

## [0.24.0] - 2026-11-02

### Added

- `remind me in <n> days|weeks` and `remind @user in …` mention the person on
  that day, quoting the reason written under the command; anybody may remind
  themselves, an editor or the assigned codechecker somebody else on the
  check, at most ten reminders wait on one issue, and a reminder is dropped
  when the issue is closed (#25).
- `status` lists a reminder that is still waiting, with its day (#25).

## [0.23.1] - 2026-11-02

### Fixed

- `check finish` says how many archive reminders it will send at most, and
  `nudge` counts the recently closed issues it walked apart from the open ones
  (#27).

## [0.23.0] - 2026-11-02

### Added

- `check finish` says when the copy of the repository in `codecheckers/` is not
  archived, links GitHub's instructions, and the nightly sweep reminds the
  handling editor once the certificate is in the register, every two weeks and
  at most six times, until it is archived; a copy in `cdchck/` on GitLab is
  named as not checked (#27).
- `status` lists an archive reminder that is still waiting (#27).

## [0.22.0] - 2026-10-30

### Added

- `certificate` says which certificate identifier the check holds (#56).
- A command that begins others, given nothing else - `check`, `certificate`,
  `codecheckers` - says what can follow it, and a subject alone such as
  `repository` is answered with its commands rather than as an unknown one
  (#56).
- A mistyped second word is answered with the command it was meant to be for
  every such command, not only `check` (#56).

### Changed

- Commands name their subject first: `certificate set`, `certificate next`,
  `repository set`, `venue set`, `codecheckers suggest`, `teams refresh` and
  `record accept`. The forms written before still work and are no longer
  listed (#56).

## [0.21.4] - 2026-10-29

### Added

- Settings for the production register, `codecheckers/register`, selected
  with `CHEKHOV_ENV=production`; any other settings file naming that register
  is refused at startup (#37).

## [0.21.3] - 2026-10-28

### Fixed

- A command lists the comments of its check once instead of up to three
  times, and once more only when it writes the record (#54).

## [0.21.2] - 2026-10-28

### Fixed

- A reply that follows the label note points at it in one line instead of
  leaving it off, so the note is no longer repeated on every other reply (#61).

## [0.21.1] - 2026-10-27

### Changed

- The note that the labels may not describe the check is left off a reply
  when the bot's previous comment on the issue already said the same (#61).

## [0.21.0] - 2026-10-27

### Added

- `goodbye` (also `bye`, `farewell`) signs off when a check ends, changes
  nothing, and says that `check finish` is what closes a check (#6).

## [0.20.0] - 2026-10-27

### Added

- `check zenodo` deletes the comment that held a share link, and says so in
  its reply (#26).

### Fixed

- `check zenodo` says it could not check the community of a draft read by its
  share link, which hides the draft's request to a community, rather than
  failing it (#26).
- `check zenodo` counts the register rules once: those shown with the policy
  are no longer counted again beneath it (#26).

## [0.19.1] - 2026-10-27

### Fixed

- `check zenodo` finds a record on the Zenodo sandbox in the sandbox's own
  CODECHECK community (#26).

## [0.19.0] - 2026-10-27

### Added

- `check zenodo` audits the certificate's Zenodo record against the curation
  policy of the CODECHECK community and the `codecheck.yml`: every policy item,
  and the register rules on the record that need attention. It takes the
  `report` of the check's `codecheck.yml`, a DOI, a record link, or a share
  link to a draft, whose token is never repeated; records on OSF or
  ResearchEquals are out of scope (#26).

## [0.18.1] - 2026-10-23

### Fixed

- `check ready` on a repository it cannot read names the repository once,
  not twice (#28)

## [0.18.0] - 2026-10-22

### Added

- `check ready` says whether a check can start: a README, a `codecheck.yml`
  with a manifest, a licence, and a paper that answers, from `paper.reference`
  or the issue. The repository is the one named, recorded, or on the issue's
  Repository line, and anyone may ask (#28).

## [0.17.2] - 2026-10-21

### Fixed

- `CC-CFG-023` looks for FIXME, TODO and XXXX in capitals, as the template
  writes them, so a name such as Todorov or a Mastodon link is no longer a
  placeholder (#62).
- A link the template left unfilled, such as `https://doi.org/FIXME`, is not
  looked up by `CC-CFG-012`, `CC-MET-004`, `CC-MET-009`, `CC-BUN-004` or
  `check links`, because `CC-CFG-023` already reports it; nor does `CC-CFG-012`
  look up a placeholder report such as `zenodo.example`, which `CC-CFG-013`
  reports (#62).
- `check links` and `CC-CFG-023` read the values of a file that is valid YAML
  of the wrong shape, rather than only its text (#62).

## [0.17.1] - 2026-10-21

### Fixed

- A `codecheck.yml` that starts with a `%YAML 1.2` directive, as the
  specification recommends, is read rather than failing `CC-CFG-001` as
  "incompatible YAML" (#62).

## [0.17.0] - 2026-10-21

### Added

- `set certificate` refuses an identifier numbered in a year that has not
  started, which `CC-REG-002` would fail, and `anyway` does not override it
  (#62).

## [0.16.1] - 2026-10-21

### Fixed

- `CC-CFG-002` accepts directives such as `%YAML 1.2` and comments before the
  document marker, and a comment or a tag after it (#62).
- `CC-CFG-005` accepts a manifest of a single item with only a comment, which
  declares a check without output files; `CC-BUN-001` then has nothing to look
  for rather than counting one file (#62).
- `CC-CFG-013` and `CC-CFG-023` report a placeholder report DOI such as
  `zenodo.example`, as the R package does (#62).
- `CC-REG-002` reports a certificate identifier in a future year (#62).
- `CC-BUN-003` and `CC-BUN-005` say what was looked for: a PDF in the bundle's
  `codecheck/` or `.codecheck/` directory, and a `LICENSE`, `LICENCE` or
  `COPYING` file, or an archive's metadata (#62).

## [0.16.0] - 2026-10-21

### Added

- `check bundle` says how big the bundle is, and whether that is a lot to ask
  of a codechecker (#10).

## [0.15.2] - 2026-10-21

### Fixed

- `CC-MET-001` reports an ORCID whose check digit is wrong (#9).
- `CC-MET-002` reports ORCID being down or rate-limited as "could not check",
  naming the ORCIDs it could not ask about, rather than as ORCIDs that do not
  resolve (#9).
- `CC-MET-002` and `CC-MET-003` no longer look up an ORCID that `CC-MET-001`
  or `CC-CFG-023` already reports, and `CC-MET-002` asks about each ORCID once
  (#9).

## [0.15.1] - 2026-10-21

### Fixed

- A 404 is no longer logged as a failed request: it is how `register` learns
  that its branch does not exist yet, and the caller says what it means (#21).
- The offline suite runs in seconds again: the test of a secondary rate limit
  waited out the minute the queue holds for one.

## [0.15.0] - 2026-10-21

### Added

- `register` does what `check register` does, and when no rule fails as an
  error opens the pull request adding the row to `register.csv`, on a branch
  `register-YYYY-NNN`, in the file's own column order and line endings. Asked
  again, it adds the row to the register as it is by then and updates the
  same pull request, writes nothing when nothing changed, and refuses a branch
  with anybody else's commits on it. It merges nothing (#21).

### Changed

- `check finish` names `register` as well as `check register` for the next
  step (#21).

## [0.14.1] - 2026-10-20

### Fixed

- The register row in `check register` keeps a repository with a sub-directory,
  written with `|`, in one table cell (#21).
- `CC-REG-008` quotes each label, so `'id assigned', 'journal'` reads as two
  labels, and says what the row wants as `the row (journal, GigaScience) wants
  'journal' and 'GigaScience'` (#21).
- The refusal to run the register rules for a configuration that carries
  another certificate is its own paragraph, not the end of the list above it
  (#21).

## [0.14.0] - 2026-10-20

### Added

- `check register` builds the row this check would get in `register.csv` -
  the certificate from the record, the repository from the issue's Repository
  line, Type and Venue from its labels as `CC-REG-008` reads them - says where
  each column came from, and runs the configuration and register rules on it
  before it exists, writing nothing (#21).
- `set repository` and `set venue [<type>] <venue>` record what the row says
  where the issue does not; the record of the check shows them, and
  `check start`, `status` and `check finish` read the recorded repository (#21).

### Changed

- `check register <certificate>`, the register rules against a row already in
  `register.csv`, is now `check certificate <certificate>`, in a comment and on
  the command line; `check register` is the new command above, and answers the
  old form with a pointer to the new one (#21).
- `check finish` points at `check register` for the next step (#21).

## [0.13.1] - 2026-10-20

### Fixed

- A register row whose `Issue` is `NA`, as `2020-001`'s is, names no checks
  issue, as the R package reads it, rather than failing `CC-REG-006` to
  `CC-REG-008` on a request for issue `NA` (codecheckers/register#232).

## [0.13.0] - 2026-10-20

### Added

- `CC-REG-008`: the issue a register row names carries exactly one type label,
  equal to `Type`, and labels that name the row's `Venue` - its name, its label
  in `venues.csv`, or the type label alone where one venue carries it - and a
  warning says which labels the row wants (codecheckers/register#232).
- `CC-REP-007` to `CC-REP-010`: the certificate's Zenodo record carries a PDF,
  named `codecheck.pdf`, and its source, and no more than one of
  `codecheck.Rmd`, `codecheck.qmd` and `codecheck.ipynb`
  (codecheckers/chekhov#57).

### Changed

- The bundled rule files are refreshed from the register, which also brings
  the descriptions aligned with codecheckers/codecheck#100
  (codecheckers/chekhov#57, codecheckers/register#232).

### Removed

- `CC-REP-003`, which passed any record with a file in it, is deprecated by
  the register in favour of `CC-REP-007` to `CC-REP-010`
  (codecheckers/chekhov#57).

### Fixed

- `CC-REG-006` and `CC-REG-007` no longer warn when GitHub refuses, rate
  limits or fails to answer for the checks issue: that is "not checked", and
  only an issue that is not there is a finding (codecheckers/register#232).

## [0.12.4] - 2026-10-19

### Fixed

- A request is sent a second time only when it was lost on the way or the
  service answered with a server error or a rate limit: a comment, a toot or a
  collection that was created but whose answer could not be read is no longer
  created again (codecheckers/chekhov#53).

## [0.12.3] - 2026-10-19

### Fixed

- `check finish` no longer tells the codechecker to type `@chekhovbot register`,
  which is not a command yet: it names the pull request against `register.csv`
  in words (codecheckers/chekhov#59).
- `check finish` on a check waiting on metadata no longer says the entry is
  "ready to be opened" above the line saying it is not finished; the register
  rules' line now names them (`CC-REG`) and is left out while metadata is
  pending (codecheckers/chekhov#60).

## [0.12.2] - 2026-09-25

### Changed

- The bot writes one thing at a time, to GitHub and to Mastodon each, and
  three seconds after the last one finished: a reply, an edit, a label, a
  title, a toot or a follow that comes sooner waits its turn in a queue that
  every command of every editor shares, so a burst of commands no longer
  produces a burst of writes. A rate limit told to one write holds back the
  whole queue, a write whose command gives up leaves the queue unsent, and
  reading is not held up (codecheckers/chekhov#52).

## [0.12.1] - 2026-09-25

### Changed

- Every request to GitHub passes one guard before it is sent, and again at
  every hop of a redirect: a write that is not to an issue of the configured
  repository or the membership of a managed team is refused, and so is any
  request to a host but the API's, whichever method built it
  (codecheckers/chekhov#52).

## [0.12.0] - 2026-09-25

### Added

- `check links <target>` reports which links no longer answer, in the check
  issue, the `codecheck.yml`, the certificate source (R Markdown, Quarto,
  notebook, Markdown or LaTeX) and the Zenodo or ResearchEquals deposit the
  check names; it tells a dead link from a refusal, a rate limit, a timeout
  and a server error, and says it has started when that will take a while
  (codecheckers/chekhov#12).

## [0.11.0] - 2026-09-25

### Added

- `check start`, `status` and `check finish` say where a check stands and move
  the register's labels with it: `check start` takes the check out of the
  queue, describes the repository and posts the codechecker's checklist;
  `status` reports the record, the certificate, the labels and what earlier
  replies left open; `check finish` runs the rules, and leaves
  `metadata pending` on rather than clearing when `CC-CFG-023` still finds
  placeholder values (codecheckers/chekhov#22).
- A reply that takes time is posted as soon as its first stage answers and
  rewritten in place as the rest come in, so one comment carries the whole
  answer (codecheckers/chekhov#22).
- `labels.work_in_progress` and `labels.metadata_pending` in the settings, and
  the labels the bot may move listed under `labels.managed`
  (codecheckers/chekhov#22).
- `docs/live-tests.md`: the live tests each merged change still owes, since the
  bot account cannot post while it is blocked.

### Fixed

- A reply no longer reports a label as removed and then warns that the check
  still carries it: the check the label note is judged against now knows what
  the command just changed (codecheckers/chekhov#22).
- A check whose `codecheck.yml` could not be read is no longer told its
  register entry is ready (codecheckers/chekhov#22).
- A warning is listed as well as counted, with its own symbol, instead of a
  report reading as a pass because nothing failed outright
  (codecheckers/chekhov#22).

### Changed

- A command's name may be a phrase, so `check start` and `check finish` are
  their own entries in the registry with their own roles: `check` is for
  anybody and `check finish` is for editors. Everything `check` accepted before
  parses unchanged (codecheckers/chekhov#22).
- A mistyped or misplaced subcommand is answered with the command it was meant
  to be: `check fnish` suggests `check finish`, and `check status` suggests
  `status` (codecheckers/chekhov#22).
- `set certificate` says why a label could not be added, in the same words the
  workflow commands use (codecheckers/chekhov#22).

## [0.10.0] - 2026-09-23

### Changed

- `roles` shows the certificate identifier of the check, as the record comment
  already did: the identifier is part of the record, and every reading of the
  record now goes through the one renderer, so an editor who runs `roles`
  after `set certificate` is shown what they reserved (codecheckers/chekhov#20).

## [0.9.0] - 2026-09-23

### Added

- `accept record` adopts an edited record of a check, now that it holds the
  certificate identifier as well as the roles; `accept roles` still works
  (codecheckers/chekhov#20).
- `chekhov comment` answers `next certificate` from the register's issues when
  a token is set, and still writes nothing: `set certificate` refuses there
  (codecheckers/chekhov#20).

### Changed

- The record of a check is marked `chekhov:record` instead of
  `chekhov:roles`, and a refusal over an edited record says it covers the
  certificate identifier too. A record under the old marker is still read and
  verifies as written; the next change rewrites it (codecheckers/chekhov#20).
- `CC-REG-007` finds the certificate among every identifier in the issue
  title, a range spelled out, instead of as a substring: a workshop's range
  carries its members, and `2026-001` is no longer found inside a longer
  number (codecheckers/chekhov#20).
- `next certificate` lists an unlabelled issue's identifiers as its title
  writes them, a range as a range (codecheckers/chekhov#20).
- The settings are refused when `labels.id_assigned` is not in
  `labels.managed.add`: every reservation would stay unlabelled and invisible
  to the next one (codecheckers/chekhov#20).

## [0.8.0] - 2026-09-23

### Added

- `next certificate` says which certificate identifier comes next, and where
  the highest so far is. It reads `register.csv` and the titles of every issue
  labelled `id assigned`, open and closed, and names open issues with an
  identifier in the title but no label (codecheckers/chekhov#20).
- `set certificate [YYYY-NNN] [anyway]` reserves the identifier for a check,
  or the next one when none is given. It records the identifier with the
  roles, writes it into the title and adds the `id assigned` label. It refuses
  an identifier that is already taken, and asks for `anyway` before a jump of
  more than 9 (codecheckers/chekhov#20).
- `labels.id_assigned` in the settings names the label, and
  `labels.managed.add` / `labels.managed.remove` list the only labels the bot
  may put on or take off an issue; every other label is only read
  (codecheckers/chekhov#20).

### Changed

- `CC-REG-002` allows a jump of up to 9 past the year's previous identifier,
  as the R package does, instead of failing on any gap
  (codecheckers/chekhov#20).

## [0.7.1] - 2026-09-23

### Changed

- `check metadata references` checks the paper's reference and its
  `reference-other` entries, their form and whether they resolve, and replaces
  `check references`; the comparison of title and authors is left to
  `check metadata`, which now runs the reference rules as well
  (codecheckers/chekhov#11).

### Removed

- `check references`, which answers with where it went
  (codecheckers/chekhov#11).

### Fixed

- A `reference-other` entry that does not resolve is listed with the reason,
  and entries that could not be reached are named rather than counted as
  resolving, so a server that is down no longer reads as a pass
  (codecheckers/chekhov#11).
- The same for the repositories under CC-BUN-004: a repository that answers
  403, 429 or 5xx, or cannot be reached, is "could not check" rather than a
  pass, and one that does not answer is listed with the reason
  (codecheckers/chekhov#11).

## [0.6.1] - 2026-09-23

### Fixed

- `check repository` says "1 file" rather than "1 files" for a bundle of one
  (codecheckers/chekhov#8).

## [0.6.0] - 2026-09-23

### Changed

- `check repository` counts a GitHub bundle with one request to the git tree
  API rather than one listing per directory, and a GitLab bundle with one
  paginated walk rather than one per directory. The count is the platform's
  own answer rather than a floor, so a bundle bigger than the walk would read
  is now reported exactly - where such a bundle used to say "more than 2000
  files", which is what makes this a minor rather than a patch. GitHub's
  `truncated` flag is what makes a count partial, and a bundle in a
  sub-directory asks for its own tree, so it neither fetches the whole
  repository nor inherits a `truncated` that was about somewhere else in it.
  The per-directory listing is unchanged for the rules that ask about one
  directory, a tree that cannot be read falls back to the walk, and GitLab
  still gives no sizes, so its files stay unsized
  (codecheckers/chekhov#46).
- A Zenodo deposit is counted from the record it has already fetched, rather
  than by re-deriving directory prefixes and re-reading the record once per
  directory (codecheckers/chekhov#46).
- Descending an OSF node costs one request per level: each folder's own
  listing is remembered as it is passed, rather than following the node root
  down again for every directory (codecheckers/chekhov#46).

## [0.5.0] - 2026-09-23

### Added

- The commands whose subject is the state of a check now say when the
  register's labels no longer describe it, in the same comment as their own
  answer: `assign`, `remove`, `roles` and `suggest codecheckers`. One table
  decides what follows from what, no command carries its own copy, a reply
  carries the note at most once, and nothing adds or removes a label
  (codecheckers/chekhov#44).
- `assign` warns when the codechecker is on the institutional list and the
  check does not carry the `institution` label, naming the institution they
  check for and asking whether the label is missing or the assignment is
  wrong. A warning, not a refusal: the assignment still happens
  (codecheckers/chekhov#40).
- `labels:` in the settings names the register's own label names, as
  `teams:` names its teams (codecheckers/chekhov#44).

## [0.4.4] - 2026-09-23

### Fixed

- A panic in the nightly sweep, or in a follow-up handler it calls, now costs
  that night's walk rather than the whole process: it is recovered, reported
  on the admin issue, and counted by `GET /nudges`, and the timer still fires
  the next night. The team load at startup, and the goroutines a command asks
  Mastodon on, are guarded the same way - the last of these tells the person
  who asked that the step failed (codecheckers/chekhov#50).
- The stack trace in a panic report is development's alone. In production the
  admin issue is on the public register, and a trace names the build's paths,
  packages and line numbers: the report there carries the panic value and says
  the trace is in the log (codecheckers/chekhov#50).

## [0.4.3] - 2026-09-23

### Fixed

- `assign` no longer reports a failure for somebody who is in the team
  already. An organisation owner is a maintainer of every team they are in,
  and GitHub shows this bot no membership for them at all, so the add was the
  first the bot heard of it and the `maintainer` it got back read as a
  surprise: the reply said it could not put them in the team, when nothing was
  wrong and nothing had changed. It now says they are in it as a maintainer,
  a role the bot did not set and will not change. Somebody already in the team
  is not written to at all, which also means a `member` write can no longer
  take a maintainer's role away (codecheckers/chekhov#47).

## [0.4.2] - 2026-09-23

### Added

- A command that panics is reported with its stack trace on the admin issue
  named by `CHEKHOV_ADMIN_ISSUE`, as well as with the apology on the issue it
  was asked on (codecheckers/chekhov#38).

## [0.4.1] - 2026-09-23

### Fixed

- A reply that GitHub answers with a server error close to the hourly
  rate-limit reset is retried after the usual pause, instead of waiting for the
  reset (codecheckers/chekhov#33).
- A Mastodon request refused with a 403 that says when to try again is retried
  once, the way GitHub's already were (codecheckers/chekhov#33).
- When GitHub or Mastodon asks for a pause of more than two minutes, the reply
  says at once that the request did not go out, rather than falling silent
  until the pause is over (codecheckers/chekhov#33).

## [0.4.0] - 2026-09-23

### Added

- `check` says which line of `codecheck.yml` each finding is about: after the
  identifier in the terminal, and in a Line column of the reply, linked to that
  line when the file came from GitHub or GitLab (codecheckers/chekhov#7).

### Changed

- A `codecheck.yml` that declares a specification version this build does not
  know - a newer one, a malformed one, or an empty `version` - is refused
  rather than checked against a guess. The reply names the version it
  declared and the versions this build knows, and says the build is behind the
  register if the file means a newer one. It used to say the file named no
  version at all (codecheckers/chekhov#7).

## [0.3.1] - 2026-09-23

### Changed

- `announce`, `follow`, `codecheckers` and `suggest codecheckers` read the
  register's lists side by side, and `announce` asks Mastodon while it reads
  the certificate, about a second faster (#34).

## [0.3.0] - 2026-09-22

### Added

- Follow-up records: a reply that leaves something outstanding says so in a
  signed block on its own comment, and a later walk of the register picks it
  up. The bot has no database, so the state is the thread - and the record is
  signed for the reason the roles record is, because a repository collaborator
  can edit a bot comment and an edited record would send the sweep after
  somebody else. `internal/followup` owns it and the handlers are keyed by
  kind, so a new kind of follow-up is a handler rather than a change to the
  walk (codecheckers/chekhov#48).
- `@chekhovbot nudge` (editors) walks every open issue of the register, reads
  the follow-up records and acts on them. The first kind is the invitation the
  owners were asked for: still not a member after three days, and the owners
  are asked again; a member now, and the bot does what the ask promised - the
  team the check implies, the role, the issue's assignee - and says the row in
  the codechecker list is still a person's job. A handler decides by looking at
  the organisation rather than by bookkeeping, so a second sweep the same day
  says nothing twice - and a role that went to somebody else while the
  invitation was outstanding stays with them. The owners are asked at most
  four times before the bot says so and goes quiet
  (codecheckers/chekhov#48).
- The same sweep runs nightly in the deployment itself, which needs no second
  copy of the token, and `GET /nudges` reports what it has found: the process
  start, the last three weeks of sweeps and when the next is due. It is
  unauthenticated, so it counts problems rather than naming the people they
  are about, except in development. The weekly **Nightly sweep** workflow reads
  it without a credential and fails when no sweep has run in 36 hours and the
  process is older than that - a timer cannot report its own death
  (codecheckers/chekhov#48).

## [0.2.1] - 2026-09-22

### Fixed

- `assign` does the team half even when the role is unchanged. Re-running it
  to move somebody into another team means the team, and the reply said
  "already the assigned codechecker" and stopped - silently ignoring what the
  editor asked for. Found by the live test on
  codecheckers/testing-dev-register#202 (codecheckers/chekhov#47).

## [0.2.0] - 2026-09-22

### Changed

- `@chekhovbot invite @user` is removed, and `assign` does the work instead.
  GitHub splits team membership by authority: a team maintainer may add
  somebody already in the organisation, and only an organisation owner may
  bring somebody in from outside - so a bot that could invite a stranger would
  have to be an owner, which reaches membership everywhere, billing and
  repository deletion. `assign @user as codechecker` now asks whether the
  person is in the organisation: if they are not, the role is **not** recorded
  and the reply asks the organisation's owners, mentioning them, to invite
  them - "I will handle the rest". If they are, the bot puts them in the team
  the check implies and says so (codecheckers/chekhov#47).
- `teams.owners` names who to ask when somebody has to be invited to the
  organisation, instead of reading the organisation's owners. That reply is the
  only place the bot writes a plain `@mention`, so a development deployment
  asks whoever is testing it rather than notifying the real owners, and the
  reply says when it did that (codecheckers/chekhov#47).
- Which team that is follows from the check rather than from the person: a
  check carrying the `institution` label sends a codechecker to the
  institutional team, which `teams.institutional` names; an editor can say
  otherwise in either direction with `assign @user as codechecker in <team>`.
  The teams the bot may add to are an allow-list in `config/`, and a settings
  file is refused at load when it contains the editors team - the bot must not
  be able to grant the permission its own editor commands are gated on - or
  when a named team is missing from the list, which would leave the team half
  of `assign` silently doing nothing (codecheckers/chekhov#47).

## [0.1.1] - 2026-09-21

A patch rather than a minor bump: nothing a codechecker can see changes, because
everything below is behind the development check.

### Added

- A development deployment, and a locally built binary previewing a reply,
  report the commit the build was made from - in `@chekhovbot version`, in the
  footer and on `/healthz` - and say when the tree had uncommitted changes, so
  a binary that is not the commit it names says so. The only source read is the
  stamp `go build` makes from the checkout since Go 1.24, which the toolchain
  reads rather than being handed: `go run`, `go test` and a builder without a
  `.git` report no commit rather than a guess. The hand-set `CHEKHOV_COMMIT`
  that started this is not coming back, and neither is the `REVISION` an
  environment a deployment's own configuration can set
  (codecheckers/chekhov#4).

## [0.1.0] - 2026-09-21

Everything below is what the development deployment runs. It is given a version
so that a reply naming one can be traced to a changelog entry; the register bot
has not been released against the production register yet, which is
codecheckers/chekhov#37.

The version is a constant, `internal/build.Version`, and it is the only thing
the bot reports about which build is running. It used to report a commit as
well, through three channels - `-ldflags`, the toolchain's VCS stamp and a
`CHEKHOV_COMMIT` configuration variable - which could each name a different
one, and on the deployment the variable named a commit four behind the running
code for a morning. The commit is gone from `/healthz`, from
`@chekhovbot version` and from the development footer, and so are
`CHEKHOV_VERSION` and `CHEKHOV_COMMIT`. Reporting the commit properly is still
wanted and still open: codecheckers/chekhov#4.

### Changed

- OpenAlex replaces Crossref as the source for what a paper is. Of ten article
  DOIs from the register, Crossref knew seven and OpenAlex nine (the arXiv DOIs
  are DataCite, which Crossref does not hold); OpenAlex carried an abstract for
  nine against four, ORCIDs for twenty authors of thirty-two against seven of
  twenty-seven, and a subject for every record, while Crossref's `subject`
  field came back empty on all seven. `CC-MET-005` to `CC-MET-008` read it too,
  so they keep their names and change where they look. Crossref is still
  implemented and one setting away, `chekhov.metadata.source`
  (codecheckers/chekhov#24).
- `suggest codecheckers` now has a subject to match on: what OpenAlex says a
  paper is about goes into the fields it ranks by, which in ten real checks had
  matched on languages alone (codecheckers/chekhov#24).
- The bundled rule files are refreshed from the register at `101d109e`: the
  four paper rules and `CC-MET-004` now point at the R package's
  `validate_codecheck_yml_metadata`, which replaced
  `validate_codecheck_yml_crossref` when codecheckers/codecheck#92 landed.
  Names, descriptions, severities and rule counts are unchanged, so nothing a
  check reports changes (codecheckers/register#220).
- A `check_time` written as `2019-02-14T10:00:00+0000` now dates a
  configuration that names no specification version, where the form was
  previously not understood and the file fell back to the newest
  specification. One list of timestamp forms serves the rules and the
  provenance record (codecheckers/chekhov#43).

### Added

- `@chekhovbot invite @user` adds somebody to the `codecheckers` team, for an
  editor who has found a codechecker outside it. It says whether GitHub sent an
  invitation or the membership was immediate, tells somebody already in the
  team from somebody in the team but not on a codechecker list, and refuses
  with the reason when the token may not manage membership - never silently,
  and never as though an invitation had been sent. The row in the codechecker
  list stays a person's job, and the reply says so. Adding to any other team,
  asking for any role but plain `member`, and the organisation-role endpoint
  next door are all refused in code and covered by tests. A settings file that
  names the editors and codecheckers teams the same is refused at load, because
  the guard that keeps inviting out of the editors team compares their names
  (codecheckers/chekhov#42).
- `@chekhovbot rules` says which rule catalogue this build judges by and
  whether it is the register's current one, naming the bundled commit, the
  register's commit and the day the bundle was taken - so "behind" can be told
  from "the same day, a different file". A register that cannot be asked is
  reported as "could not check", never as agreement, and so is one file that
  could not be read while the other could. What the register's copy *says*
  decides the verdict, compared against the md5 the refresh recorded, so a
  whitespace fix or a revert is not reported as a bundle that has fallen
  behind. The weekly workflow runs the same comparison through
  `chekhov rules --check` and fails when it has (codecheckers/chekhov#43).
- `@chekhovbot check repository` describes the repository under check before a
  codechecker is assigned: the languages, the licence it states, whether there
  is a `codecheck.yml`, and how many files and bytes the bundle holds, with a
  word when it is large enough to be awkward to check. It is a description
  rather than a verdict - nothing in it passes or fails - and a fact the source
  cannot give is reported as "could not check" rather than as an absence
  (codecheckers/chekhov#8).
- `@chekhovbot codecheckers` says where the lists of codecheckers are, linking
  each one and naming how many entries it has rather than copying it into the
  issue, where it would go out of date (codecheckers/chekhov#24).
- `@chekhovbot suggest codecheckers` proposes at most five codecheckers for a
  check, ranked by the languages and fields they declare against what the check
  is about: a repository, the paper's DOI, a certificate identifier, or the
  abstract or availability statement pasted under the command. Authors of the
  paper, anyone already on this check and anyone with an open check are left
  out and named as such, and every handle is written so that asking notifies
  nobody. A share counts for what it distinguishes - two thirds of the
  community declare R or Python - and a shortlist nothing separates says so
  rather than sending every check to the same five people
  (codecheckers/chekhov#24).

- Every change to a check's roles is its own record in the thread: the reply
  that confirms an assignment also says who asked for it and when, so the issue
  keeps the history while the roles record keeps the current state - and a
  deleted record can be reconstructed from the thread
  (codecheckers/chekhov#18).

- The bot signs the roles record it keeps in each check's issue, and refuses to
  change one it did not write: a comment by the bot can be edited by anyone
  with write access to the repository, which is what this notices. The
  signature covers the record's bytes as they stand in the comment, the
  repository and the issue, so a record cannot be rewritten or moved between
  checks; the table under it is checked against the record, so an edited table
  is an edited record; and a record with no signature is refused as firmly as
  one with a wrong signature, because otherwise deleting a signature would be
  the easier forgery. `@chekhovbot accept roles` lets an editor adopt an edited
  record, recording who adopted it inside the signed payload
  (codecheckers/chekhov#41).
- `chekhov record-key` makes the signing key: the private half goes into the
  deployment's configuration and nowhere else, the public half into
  `docs/record-keys.pub`, so a roles record can be verified without asking the
  bot. A record names the key that signed it, so a reader knows which published
  key to check it against after a rotation (codecheckers/chekhov#41).

- `@chekhovbot assign @user as codechecker|author|handling editor`, `remove`
  the same way, and `roles`, which says who holds which role on this check and
  where each role comes from. The per-check roles are kept in a comment the bot
  posted and edits in place, because the bot has no storage but the issue
  itself (codecheckers/chekhov#18).
- A role that conflicts is refused before anything is recorded, and only a
  member of the editors team can be made the handling editor
  (codecheckers/chekhov#18).
- Assigning a codechecker also sets the issue's assignee, so the role is
  visible where people look for it (codecheckers/chekhov#18).

- Standing roles come from the organisation's GitHub teams rather than a list
  of handles in the settings file: membership is read with the token's
  *Members: read* permission and held in memory for a day, refreshed lazily on
  read and rebuilt at startup. A team that cannot be read has no members, so
  the editor commands refuse rather than open (codecheckers/chekhov#18).
- A `handling editor` role, the editor looking after one check, which only a
  member of the editors team can be given (codecheckers/chekhov#18).
- Roles that cannot be held at once are refused before they are granted: the
  assigned codechecker may not be an author of the paper, and neither may the
  handling editor. Being an editor and a codechecker at the same time is no
  conflict - most editors check papers (codecheckers/chekhov#18).
- The bot knows a person may hold several roles at once: `editor`,
  `codechecker` from the organisation's teams, and `assigned codechecker` and
  `author` once a check records them. A refusal says which role the command
  needs rather than always saying "editors" (codecheckers/chekhov#18).
- `@chekhovbot refresh teams`, for an editor who has just changed a team and
  will not wait for the day's expiry; it reports what each team now holds
  (codecheckers/chekhov#18).
- `/healthz` reports how old each cached membership list is, in development
  (codecheckers/chekhov#18).

- `@chekhovbot thanks` answers with a quote from the bot's namesake, credited to
  the work it is from and linking to the Wikiquote page the collection was
  taken from. Hidden from the `commands` listing (codecheckers/chekhov#5).
- `@chekhovbot follow <certificate>` previews following the fediverse accounts
  a certificate names - who is matched, who `@codecheck` already follows,
  who has no account on record - and `follow <certificate> confirm` follows
  whoever is missing and requests everyone matched for public Mastodon
  collections on `@codecheck`, split by role: Codecheckers, Authors, Venues,
  created on first use. A collection needs the account's consent (Mastodon
  reports a request as "pending" until accepted) and is capped at 25 members,
  so past that the oldest is evicted to make room - a curated, rotating
  sample, not an exhaustive membership record. An account Mastodon refuses to
  request (most commonly: it does not follow `@codecheck` back, which its own
  feature-approval policy requires) is not a hard failure - the run continues,
  and the account is sent a private message asking it to follow back, since a
  GitHub reply never reaches the person it is about. That message has no
  cross-run duplicate protection (only Mastodon's own hour-long idempotency
  window, matching `announce`'s toot): the bot keeps no state, so an account
  still not eligible gets asked again on every later `confirm`. Editors only;
  switched off in development by `mastodon.follow: false`, since following,
  requesting collection membership and messaging an account are public acts a
  development deployment must not perform on a real account
  (codecheckers/chekhov#31).
- `@chekhovbot announce <certificate>` previews a toot about a published
  certificate - its text, the certificate pages as an animated GIF, who is
  mentioned and who has no fediverse account on record - and
  `announce <certificate> confirm` posts it to Mastodon, once. Editors only; in
  development the toot is a direct message with every mention defused
  (codecheckers/chekhov#23).
- `chekhov comment --as <handle> --online` previews a command as someone else,
  with the services it needs.
- The rules about the bundle work for a repository, not only for a directory on
  disk: `codecheck/`, the certificate report and the licence are read over the
  same service the configuration came from, and the manifest is checked for
  GitLab, OSF and Zenodo targets as well as GitHub
  (codecheckers/chekhov#17).
- `check` accepts a target without its platform: `owner/repo` is read as
  GitHub, `chchck/...` as GitLab, five characters as an OSF node and digits as
  a Zenodo record, and an ambiguous target is refused with the forms spelled
  out (codecheckers/chekhov#19).
- `check` accepts a certificate identifier, `2020-001`, and reads the
  repository it names out of the register (codecheckers/chekhov#13). A target
  that could not be read says which repository it resolved to.
- The bot listens: `chekhov serve` receives GitHub's `issues` and
  `issue_comment` deliveries on `/dispatch`, verifies the signature before it
  reads the body, answers immediately and runs the command afterwards
  (codecheckers/chekhov#14).
- The bot answers: one reply path posts the comment as the bot account, with
  truncation at GitHub's limit, one retry, and a footer naming the build and
  the register (codecheckers/chekhov#15).
- `@chekhovbot commands`, and `help` for the same thing: the commands the asker
  may run, grouped, generated from the command registry
  (codecheckers/chekhov#1).
- `@chekhovbot version`: which build is answering, with a link to the commit,
  which register it works on, and which register commit the validation rules
  came from (codecheckers/chekhov#4).
- `@chekhovbot hello`: the liveness check, naming the build and the register it
  works on (codecheckers/chekhov#2).
- A comment the bot cannot read is answered rather than ignored, suggesting the
  command it was probably meant to be (codecheckers/chekhov#3).
- `GET /healthz` reports the version, commit, bot account, register,
  environment, the register commit the rules came from and when the token
  expires, so a development deployment cannot be mistaken for the real one.
- Deployment on runway.horse against the testing register: the Go buildpack
  builds `cmd/chekhov` and the `Procfile` starts `chekhov serve`, and `docs/deployment.md` says
  how to create the app, configure the webhook, read the logs and recover
  (codecheckers/chekhov#16).
- `docs/github-token.md` documents the bot's fine-grained GitHub token: what it
  may do, why it is not a classic token, and how to rotate it.
- `@chekhovbot check` validates a `codecheck.yml` against the CODECHECK
  validation rules and replies with the rules that need attention. First
  command of the bot ([register#209]).
- The validation rules are embedded from the register, one set per version of
  the configuration file specification, with `internal/rules/data/provenance.json`
  recording which register commit they came from.
- `scripts/update-rules.sh` refreshes the embedded rules, from GitHub or from a
  local register checkout.
- `testdata/exhaustive-2.0/` is a maximal configuration that fills in every node
  any 2.0 rule looks at, so every implemented check reaches a verdict and none
  of them skips.
- Every rule of both specification versions now has a check. The 24 that need
  Crossref, ORCID, Zenodo, the GitHub API or `register.csv` skip with what they
  would have needed unless `CHEKHOV_INTEGRATION=1` enables external services.
- `testdata/integration/` holds fixtures split by the service they need, three
  real published CODECHECKs between them, and the integration suite asserts
  that together they make every service-dependent rule reach a verdict.
- Offline coverage for the checks that need an external service: recorded
  cassettes (go-vcr) replay what Crossref, ORCID, Zenodo, GitHub and the
  register answered, and stubbed servers cover the failure paths, so the fast
  suite exercises every rule.
- The report says where the configuration was read from, as a link the reader
  can follow, and how the specification version was chosen: declared, dated or
  assumed.
- `chekhov check --online` runs the checks that need external services from the
  command line.
- A `codecheck.yml` can be read from a repository the way `register.csv` names
  one: `github::org/repo`, `github::org/repo|sub/dir`, `gitlab::group/project`,
  `osf::<id>` and `zenodo::<id>` (codecheckers/chekhov#7).
- `check` can be narrowed to one part of the catalogue: `config`, `metadata`,
  `bundle`, `references`, `report` or `register`, which is what the bot's
  `@chekhovbot check bundle` asks for (codecheckers/chekhov#9, #10, #11).
- CI: `Tests` runs the fast, offline suite on every push and pull request;
  `Integration tests` runs the external-service suite weekly and on request,
  and re-records the cassettes to catch a service changing its answers.
- `chekhov` command line tool: `check` validates a file and exits non-zero on a
  failed rule, `comment` shows the reply to a comment, `rules` lists the rules
  and which of them this bot checks, `version` reports the build, the register
  it targets and the register commit the rules came from, and `serve` runs the
  bot.

### Changed

- The bot's replies state facts and stop: who changed a role and when, without
  a sentence explaining what the comment is for. A record that does not verify
  says what happened to it - "the roles record was edited after I wrote it" -
  rather than naming an actor the bot cannot identify
  (codecheckers/chekhov#18, codecheckers/chekhov#41).

- `@chekhovbot refresh teams` says which copy each read replaced, so an editor
  can tell whether the membership in hand already had their change in it
  (codecheckers/chekhov#18).
- The settings file no longer carries buffy's `only: editors` under a
  responder. Nothing read it, and two places must not be able to disagree about
  who may run a command: the command registry decides, alone
  (codecheckers/chekhov#18).

- A repository that answers 403, 429 or 5xx for a manifest file makes the check
  skip rather than report the file as missing; only "not there" is absence
  (codecheckers/chekhov#17).
- `CC-BUN-001` checks the manifest against the bundle the configuration was
  read from, which for a file on disk means the files beside it rather than a
  repository it names - the same thing the `codecheck` R package checks, and no
  longer a rule that needs the network (codecheckers/chekhov#17).

- The build stamp is found rather than injected: `-ldflags` if a release was
  built by hand, then `CHEKHOV_COMMIT` from the deployment's configuration,
  then Go's own VCS stamp, which a binary built from a checkout always carries
  and which marks a dirty tree as such.
- A deployment says less in production: the comment footer naming the build and
  the register is a development thing, and `/healthz`, which is
  unauthenticated, reports the commit, the rules provenance and the token
  expiry only in development.
- `config/settings-development.yml` is read by the bot rather than only
  documenting its intent: it is the single place naming the target repository,
  the bot account and the editors. The ERB interpolation buffy uses became
  `${VAR:-default}`, which Go can read.

### Fixed

- Nothing the bot posts can be mistaken for the roles record: a record is the
  marker on the first line of a comment the bot wrote, and every reply is
  defused before it is posted, so a stranger cannot have the bot quote a
  forged record back into the issue (codecheckers/chekhov#18).

- A deployment answers every command from what is published now: responses
  were cached for the life of the process, so `check` could report on a
  `register.csv` or a repository as it was hours earlier.
- The GitLab shortcut reads `cdchck/`, the group `register.csv` actually names;
  `chchck/` was a typo that could never match a CODECHECK project
  (codecheckers/chekhov#19).
- `CC-BUN-005` asks a bundle how it states its licence rather than looking only
  for a file: an OSF node and a Zenodo record state one in their metadata, and
  were reported as stating none (codecheckers/chekhov#17).

- A `403` from GitHub is retried only when it is a rate limit. A token without
  the right permission answers 403 too, and asking again never helped.
- `CC-BUN-001` manifest-files-exist now looks only where the specification says
  a manifest file is, relative to the `codecheck.yml`. It used to accept a copy
  under `codecheck/outputs/`, which is where the R package archives outputs
  after a check, and so tolerated manifest paths the specification calls wrong.
- A reference or report answering 401, 403, 405, 429 or a 5xx is reported as
  blocked rather than broken: a publisher refusing robots says nothing about
  whether the reference is right.
- A command that panics is answered with an apology and logged, rather than
  crashing the whole process and losing every other command in flight on a
  shared deployment (codecheckers/chekhov#32).
- `announce` refuses a certificate page taller than 1754 px rather than
  risking the deployment's 128 MB memory limit while scaling it - reproduced
  live: an oversized page got the deployment OOM-killed with no reply ever
  posted (codecheckers/chekhov#32).

### Notes

- The rule identifiers are shared with the `codecheck` R package: the same rule
  has the same identifier in both, so the two implementations can be compared
  by grepping for an identifier rather than by reading both codebases.
- All 58 rules for specification 2.0 are checked: 34 from the file and its
  bundle alone, 24 by asking an external service. `RequiresService` in
  `internal/check/services.go` says which rule needs what.

[register#209]: https://github.com/codecheckers/register/issues/209
