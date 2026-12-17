# Chekhov feature list

Sources: [register#209](https://github.com/codecheckers/register/issues/209);
all 27 buffy responders (`openjournals/buffy/app/responders`); the fork
enhancements in `neurolibre/roboneuro-neo` (309 commits ahead, ~20 custom
responders) and `scipy-conference/buffy`.

**Engine decision: own implementation in Go.** Learning goal plus freedom to
deploy anywhere later; the measured footprint of a Go binary (~10-20 MB) fits
every candidate host, including runway.horse free (128 MB, no sleeps).

Priorities: `MVP` = needed for the bot to be useful at all; then `high`,
`medium`, `low`.

A command names its **subject first, then what to do with it** -
`certificate set`, `codecheckers suggest`, `teams refresh` - so that the
commands about one thing sit together (#56). A planned command follows the
same rule; a form written verb first is at most an alias.

## A. Bot basics and command plumbing

Issues opened in `codecheckers/chekhov`; `version` and `thanks` promoted to MVP
for completeness of the conversational set.

**Who may task the bot** (implemented): members of the organisation; on an
issue also whoever opened it or is assigned to it (not on a pull request); on a
check the people on its record and its allowlist; on the codechecker lists the
person a registration is for. Decided once per comment, before any command and
its role. Anybody else is told once per issue.

| Command | Effect | Prio | Issue |
|---|---|---|---|
| `@chekhovbot commands` / `help` | List available commands, filtered by the caller's role | MVP | #1 |
| `@chekhovbot hello` | Liveness check; bot replies it is awake | MVP | #2 |
| `@chekhovbot <unknown>` | Reply that the command is unknown, suggest `commands` | MVP | #3 |
| `@chekhovbot version` | Report bot version, commit and **which register it targets** | MVP | #4 |
| `@chekhovbot thanks` | Friendly acknowledgement: a quote from the namesake | MVP | #5 |
| `@chekhovbot goodbye` | Closing pleasantry when a check ends; points at `finish` | low | #6 |

**The bot's log** (implemented: the errors in 0.53.0, `log` in 0.56.0): editors read it in the private repository
`codecheckers/chekhov-log`, never on the register; errors are reported there
on their own. See `docs/deployment.md`, "The private log repository".

| Command | Effect | Prio | Issue |
|---|---|---|---|
| `@chekhovbot log [sweep]` | Write what the bot logged about this check, or about no check, to the private log repository, assigned to the editor who asked; reply with the link only (editors, implemented) | high | #73 |
| `@chekhovbot panic` | Panic on purpose, to test the error reports end to end; hidden (editors) | low | #73 |
| *(no command)* | Open a `fatal` issue in the private log repository for every `Error` record, assigned to nobody (implemented) | high | #73 |

## B. People, roles and assignment

| Command | Effect | Prio |
|---|---|---|
| `@chekhovbot assign @user as codechecker` | Set the codechecker, assign the issue, record it, take `needs codechecker` off | MVP |
| `@chekhovbot remove @user as codechecker` | Unassign and clear the recorded codechecker | MVP |
| `@chekhovbot assign @user as author` | Record an author of the paper, who need not be in the organisation and is not asked to join; they may then task the bot on this check, and cannot be its codechecker or handling editor | done |
| `@chekhovbot assign @user as editor` | Set the editor handling this check | high |
| `@chekhovbot allowlist` / `allowlist add\|remove @user` | Show, and let editors change, who else may task the bot on this check; kept in the signed record, no role | implemented |
| `@chekhovbot codecheckers` | Link the lists of registered codecheckers, rather than copy them (editors) | high |
| `@chekhovbot codecheckers suggest` | Propose the 5 best matches by declared expertise vs. the repository (languages, README, dependency files, `codecheck.yml`, tags), the DOI, or a pasted abstract, and 3 codecheckers picked at random, both by fewest checks first and then newest registration; each linked to their registration issue (`registration` column of the list), with the number of checks, the date of the last one and the number of works the register has for them; random picks are marked 🎲, and what was matched on and read is folded below the table; when the `codecheck.yml` already names a codechecker, says so and how to assign them instead, so a certificate works only while it names none | high |
| `@chekhovbot codecheckers suggest match` | Propose the 5 best matches alone, best first | medium |
| `@chekhovbot codecheckers suggest random` | Propose 5 codecheckers picked at random, without an open check and not from the institutional list, sorted as above; a repository, DOI or certificate after it names the paper whose authors are left out | medium |
| `@chekhovbot assign @user as codechecker` | Ask the owners to invite a non-member, and put a member in the right team | done |
| `@chekhovbot invite @user` | Open the registration on the codechecker lists from a check, before the person has joined, and ask the owners to invite a non-member the check has mentioned; the sweep puts them in the team once they join (editors, #68) | implemented |
| `@chekhovbot teams list <name>` | List members of a codecheckers team | medium |
| `@chekhovbot add/remove assignee @user` | Manage GitHub assignees without role semantics | medium |
| `@chekhovbot availability @user` | Show whether a codechecker is currently accepting work | low |

## C. Register and certificate

| Command | Effect | Prio |
|---|---|---|
| `@chekhovbot register [<repository>] [<type>] [<venue>]` | Open a PR adding the row to `register.csv`, or update the one it opened (#21) | done |
| `@chekhovbot certificate` | Say which certificate identifier this check holds (#56) | done |
| `@chekhovbot certificate set [<id>] [anyway]` | Reserve/record the certificate identifier for this check: the record of the check, the title, the `id assigned` label (#20) | done |
| `@chekhovbot venue` | Say the Type and Venue the row would get and where each came from; warn when one is not set or `venues.csv` does not list the venue; refuses a record that does not verify, as `check register`, until `record accept` | done |
| `@chekhovbot venue set [<type>] <venue>` | Record the row's Type and Venue in the record of the check, where the labels do not say (#21) | done |
| `@chekhovbot repository` | Say which repository the row names and where that came from; warn when none can be read; refuses a record that does not verify, as `check register`, until `record accept` | done |
| `@chekhovbot repository set <repository>` | Record the repository the row names, where the issue's Repository line does not (#21); an author's repository is recorded with a note that the register needs a copy (#76) | done |
| `@chekhovbot check register [<repository>] [<type>] [<venue>]` | Build the row from the issue and the record, and run the rules on it before the PR (#21); warn when the repository is outside `codecheckers/`, `cdchck/` and the venue's `organisations` in `venues.csv` (#76) | done |
| `@chekhovbot check certificate <certificate>` | The register rules against a row already in `register.csv` (was `check register <certificate>`) | done |
| `@chekhovbot certificate next` | Suggest the next free certificate id for the year, from `register.csv` and every issue labelled `id assigned` (#20) | done |
| `@chekhovbot show entry <id>` | Print an existing register entry | low |

## D. Validation and early checks

| Command | Effect | Prio | Issue |
|---|---|---|---|
| `@chekhovbot check ready` | Say whether a check can start: a README, a `codecheck.yml` with a manifest, a licence, and a paper that answers | high | #28 |
| `@chekhovbot check codecheck.yml` | Validate the config against the spec, report problems in-thread | MVP | #7 |
| `@chekhovbot check repository` | Report languages, licence, size of the repo under check | high | #8 |
| `@chekhovbot check metadata` | Verify ORCIDs, DOIs, author and venue metadata resolve, and the references | high | #9 |
| `@chekhovbot check bundle` | Verify the CODECHECK bundle contents (report, manifest, outputs), and say how big it is | high | #10 |
| `@chekhovbot check metadata references` | Check the form of the paper's references and whether they resolve | medium | #11 |
| `@chekhovbot check links` | Report dead links in the issue, `codecheck.yml`, the certificate source and the deposit | low | #12 |
| `@chekhovbot rules` | Say which rules the build judges by, and whether the register has moved on (editors) | medium | #43 |

**Open design question across this group:** the R package `codecheck` already
implements most of these rules (`R/validation.R`:
`validate_codecheck_yml_crossref`, `validate_codecheck_yml_orcid`,
`validate_contents_references`, `is_doi_placeholder`,
`is_placeholder_certificate`, `validate_certificate_for_rendering`;
`R/configuration.R`: `get_codecheck_yml_{github,gitlab,osf,zenodo}`).
Reimplementing them in Go risks two validators drifting apart. Decide once,
for the whole group, before writing #7.

## E. Zenodo and archiving

| Command | Effect | Prio |
|---|---|---|
| `@chekhovbot check zenodo [<DOI>\|<link>\|<share link>]` | Audit the certificate's Zenodo record, or a draft by its share link, against the community's curation policy and the `codecheck.yml` (#26). The comment holding a share link is deleted, unless Zenodo shows neither record nor draft to any link in it; for somebody the bot takes no commands from, the deletion is explained at most `refusals.share_link_replies` times per issue | implemented |
| `@chekhovbot create deposit` | Create a Zenodo draft deposit for the certificate | medium |
| `@chekhovbot upload bundle` | Upload the bundle to the Zenodo draft | medium |
| `@chekhovbot reserve doi` | Reserve the DOI so it can be printed in the report | medium |
| `@chekhovbot publish deposit` | Publish the Zenodo deposit (irreversible, editors only) | medium |
| `@chekhovbot zenodo status` | Report deposit state, files and DOI | medium |

## F. Workflow state

| Command | Effect | Prio |
|---|---|---|
| `@chekhovbot start` | Move the issue into the checking state, apply labels, describe the repository, post the checklist (#22); refused without an assigned codechecker, a handling editor or a certificate identifier (register#244) | done |
| `@chekhovbot checklist` | Post/refresh the codechecker's checklist comment | high |
| `@chekhovbot status` | Summarise this check: roles, certificate, labels, the configuration, the certificate record on Zenodo, what is still open (#22) | done |
| `@chekhovbot finish` | Run the rules, with the register rules on the row `register` would propose (#76), move the labels, prompt for the register PR (#22) | done |
| (in `finish`) | Check the register's page of a registered certificate against `codecheck.yml` - certificate, paper title and reference, report, codecheckers - and link it in bold | implemented |
| (in `finish` and the nightly sweep) | Warn while the copy in `codecheckers/` is not archived, and remind the handling editor every two weeks once the certificate is registered (#27; GitLab #65) | implemented |
| `@chekhovbot label <command>` | Apply/remove configured label sets (buffy `label_command`) | medium |
| `@chekhovbot close` | Close the issue with a templated message | low |

## G. Reminders and nudges

| Command | Effect | Prio |
|---|---|---|
| `@chekhovbot remind me\|@user in <n> days\|weeks` | Mention the person on the day, quoting the reason given on the lines under the command; kept in a signed follow-up record, dropped when the issue is closed (#25) | implemented |
| `@chekhovbot remind me when the deposit is published` | Event-based rather than time-based reminder | low |
| (automatic) stale check nudge | Mention the assigned codechecker of a check in progress nobody has commented on for N days, three times at most; off until configured (#25) | implemented |
| (automatic) ping editors | Mention the editors about a check that has carried `needs codechecker` for M days, once an interval; off until configured (#25) | implemented |

## H. Onboarding and community

| Command | Effect | Prio |
|---|---|---|
| (automatic) registration report | On an opened registration issue on the codechecker lists, say what the row still needs: the columns, the ORCID, a way to reach the person besides GitHub, whether they are listed already (#49) | implemented |
| `@chekhovbot include check` | The same report again, after the registrant edited the row (#49) | implemented |
| `@chekhovbot include` | Open the pull request adding the row, and ask for its review - the editor who ran it by default, or whom `lists.reviewers` names, never the registrant; check the invitation to the organisation (none: ask the editor who ran it to send one - which is why, then, it is for an owner, and refuses another editor having done nothing - pending: say so, joined: put them in the team) (editors, #49) | implemented |
| `@chekhovbot include open @handle` | Open a registration for somebody, asking for their row - for somebody outside the organisation only when they have taken part in the issue; done by itself when an `assign` asked the owners and they accept (editors, #49, #68) | implemented |
| `chekhov lists check` | The rows of the codechecker lists a pull request adds or changes, for the lists repository's own workflow: what is insufficient or contradicts itself fails it | implemented |
| `@chekhovbot ecr confirm [<YYYY-MM\\|open\\|expired>] <source link>` | Record that an editor checked an early-career date, on a registration or a pull request on the lists: kept in a signed record on the registration, written to the bot's own pull request (editors) | implemented |
| (automatic) pull request comment | On a pull request on the codechecker lists, one comment saying what the new and changed rows still need, rewritten on every push | implemented |
| welcome on merge | Tell the editors once about a complete registration nobody included; remind the owners weekly of the row's pull request waiting; follow up an `include` nightly: remind the editor who ran it of an invitation not sent, tell the registrant once about one waiting, put them in the team, and welcome them and close the issue once the row is merged (#49) | implemented |
| `@chekhovbot buddy exchange` | Open/track a buddy-exchange request (see testing register template) | low |
| `@chekhovbot docs <topic>` | Link the relevant part of the CODECHECK guide | low |

## I. Integrations and automation

| Command | Effect | Prio |
|---|---|---|
| `@chekhovbot rerender register` | Trigger the register site rebuild after a merge | medium |
| `@chekhovbot run <workflow>` | Dispatch a GitHub Actions workflow (buffy `github_action`) | medium |
| `@chekhovbot binder` | Trigger a Binder build of the repo under check (NeuroLibre `binder_build`) | low |
| `@chekhovbot call <service>` | Generic external service call (buffy `external_service`) | low |
| `@chekhovbot stats` | Report register statistics | low |
| `@chekhovbot announce <certificate> [confirm]` | Toot about a published certificate, mentioning its authors, codecheckers and venue; preview first (editors, #23) | medium |
| `@chekhovbot follow <certificate> [confirm]` | Follow the fediverse accounts a certificate names, and curate public, consent-gated Codecheckers/Authors/Venues Mastodon collections on `@codecheck` (capped at 25, oldest evicted); preview first (editors, #31) | medium |

## Proposed MVP

`commands`, `hello`, unknown-command reply, automatic `welcome`,
`assign/remove codechecker`, `check codecheck.yml`, `certificate set`,
`register`. Everything else follows once those work end to end against
`codecheckers/testing-dev-register`.
