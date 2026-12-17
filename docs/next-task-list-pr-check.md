# Plan: check pull requests on the codechecker lists

Status, 2026-12-17: all three steps implemented; none live yet.

## Goal

A pull request on `codecheckers/codecheckers` that adds or changes a row of
`codecheckers.csv`, `institutional-codecheckers.csv` or
`agile-codecheckers.csv` is checked, and what is missing can be added without
editing CSV by hand. The pull request may be the only time anybody looks, so
what is insufficient or contradictory blocks rather than warns.

## Why (PR #122)

- `include` opened the pull request with `ecr_until` = `expired` and
  `ecr_checked` = `NA`, and an editor committed the month and a source by hand.
- A branch with somebody else's commit is no longer the bot's, so `include` and
  the nightly sweep stopped keeping the pull request in step.
- Nothing checked a row arriving in a pull request: `ecr_checked` = `2026-12;DN`
  reached the list.

## Does CI install the bot?

It installs the program, not the bot. `chekhov` is one Go binary: `chekhov serve`
is the bot, `chekhov lists check` is a command line tool. The workflow runs
`go install github.com/codecheckers/chekhov/cmd/chekhov@<commit>` and then that
command. No server, no webhook, no bot token; only the workflow's read-only
token, to ask GitHub whether a handle exists. It works while the bot is down,
and on pull requests from forks. A new rule reaches CI when somebody raises the
pinned commit.

## Decisions

| Question | Decision |
|---|---|
| CI or bot comment | both, one checker (`internal/registration`) |
| Insufficient or contradictory rows | block |
| `registration` column | filled by the bot, as before |
| `ecr_checked` | filled only by an editor, by hand or with `ecr confirm`; `include` never writes it |
| Which rows | new and changed only; an old row never fails somebody else's pull request |
| Which lists | all three |
| Where CI gets `chekhov` | `go install` at a pinned commit |

## What blocks a row

- A value not written as the list writes it: handle without `@`, ORCID as a
  link, stray space, empty item, `fediverse` not `@user@instance`, a line break.
- Missing: name, contact, `fields`, `languages`, `institution`.
- A contact that is only a social-media profile.
- `ecr_until` without `ecr_checked`, or the reverse; a check in the future; an
  end more than eight years after the check. Both `NA` passes: the person may
  decline to say.
- A handle or ORCID iD that does not exist, or a name sharing no word with the
  ORCID record.
- A second row for one person in a list, or a handle and ORCID iD paired
  differently in two lists.
- A wrong header, a dropped column, the wrong number of cells.
- ORCID or GitHub not answering: not checked is not a pass.

Warned only: two email addresses, an unverified ORCID email, another spelling
of a handle.

A failed check stops a merge only if `master` requires it (branch protection).
It does not yet: an editor can merge a red pull request, which is also the way
out when a rule is wrong about somebody, a name above all.

## Steps, one commit each

### 1. The check and CI

- `chekhov lists check [--online] [--base <directory>] <directory>`.
- `.github/workflows/check-lists.yml` in the lists repository, on
  `pull_request` and on `push` to `master`; `contents: read`, never
  `pull_request_target`.
- `include check` reads a list file with its `registration` column again.

### 2. The bot comments on the pull request

- A `pull_request` delivery (`opened`, `synchronize`, `reopened`) for the lists
  repository; the files are read through the API at the head and at the merge
  base, and treated as data.
- One comment per pull request, rewritten on each push; a push that cannot be
  read replaces the verdict about the one before.
- Needs `pull_request` added to the lists repository's webhook, which sends only
  `issues` and `issue_comment` today.

### 3. `ecr confirm`

- `@chekhovbot ecr confirm [<YYYY-MM|open|expired>] <source link>`, editors.
- Sets `ecr_checked` to `<this month>;<link>`, and `ecr_until` when given.
- Kept in a signed record on the registration issue, so that the next `include`
  or sweep does not undo it; then committed to the bot's own pull request.
- Where the bot does not write the row, it says so and gives the two values.
- A share link is refused as a source: the source is public. So is a row that
  names somebody else than opened the registration.

## Not verified

- That the bot's token may read the files of a pull request from a fork.
- The workflow itself, which can only run once `chekhov` is pushed.
