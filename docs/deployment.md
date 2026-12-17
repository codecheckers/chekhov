# Deployment

The bot runs on [runway.horse](https://runway.horse) as two apps:

| App | `CHEKHOV_ENV` | Register | Settings |
|---|---|---|---|
| `chekhov` | `production` | `codecheckers/register` | `config/settings-production.yml` |
| `chekhov-dev` | `development` | `codecheckers/testing-dev-register` | `config/settings-development.yml` |

Two apps rather than one switched by a variable, so that a mistake in
development cannot reach the real register: each has its own token, scoped to
its own register, its own webhook secret and its own record key. The production
file writes its target out, and every other settings file is refused at startup
if it names `codecheckers/register` - a `CHEKHOV_TARGET_REPO` on the
development app cannot point it there. See
[chekhov#37](https://github.com/codecheckers/chekhov/issues/37).

Development and testing, and every command below unless it says otherwise, go
to `chekhov-dev`.

## Why runway.horse

The constraint from [register#209](https://github.com/codecheckers/register/issues/209)
is a free tier that does not sleep: a codechecker who waits thirty seconds for a
cold start assumes the bot is broken. Runway's free plan is 0.5 CPU, 128 MB RAM,
2 GB storage, up to six apps, and says plainly that it imposes no sleeps. A Go
binary of some 15 MB with no runtime to boot fits that with room to spare.

The alternatives and why not: render.com's free web services sleep; fly.io needs
a card on file; a GitHub Actions cron cannot answer a webhook within the ten
seconds GitHub allows; a container on CODECHECK infrastructure means owning
uptime and TLS for a bot that is still an experiment.

## Once

```sh
bash <(curl -s https://www.runway.horse/install.sh)   # installs ~/.local/bin/runway
runway login
runway key add ~/.ssh/id_ed25519.pub <you>-<machine>-ed25519 -y
runway local key unset                                # sign through the ssh agent
```

The deploy key is your own SSH key, protected by a passphrase and held by an
SSH agent - never a key without a passphrase. See "SSH keys" below.

## Creating the app

From a checkout of this repository, for the development app:

```sh
runway app create chekhov-dev -y
runway app config set -a chekhov-dev BP_GO_TARGETS=./cmd/chekhov
runway app config set -a chekhov-dev 'BP_GO_VERSION=1.26.*'       # the release go.mod names, see below
runway app config set -a chekhov-dev CHEKHOV_ENV=development
runway app config set -a chekhov-dev CHEKHOV_TARGET_REPO=codecheckers/testing-dev-register
runway app config set -a chekhov-dev CHEKHOV_BOT_GH_USER=chekhovbot
runway app config set -a chekhov-dev CHEKHOV_GH_ACCESS_TOKEN=...   # see github-token.md
runway app config set -a chekhov-dev CHEKHOV_GH_SECRET_TOKEN=...   # openssl rand -hex 32
runway app config set -a chekhov-dev CHEKHOV_MASTODON_TOKEN=...    # optional, see "Announcing" below
runway app config set -a chekhov-dev GOMEMLIMIT=96MiB             # the free plan has 128 MB, see "Memory" below
runway app config set -a chekhov-dev CHEKHOV_RECORD_KEY=...       # `chekhov record-key`, see record-key.md
runway app config set -a chekhov-dev CHEKHOV_ADMIN_ISSUE=...      # optional, see "Watching it" below
# CHEKHOV_NUDGE_* only to switch the nudges on, see "Nudges" below
# CHEKHOV_SHARE_LINK_REPLIES only to change how often a deleted share link is explained
# to somebody the bot takes no commands from: 3 unless set, 0 for never
# CHEKHOV_MASTODON_ACCOUNT / CHEKHOV_MASTODON_INSTANCE only to post elsewhere than @codecheck@fediscience.org;
# the production file writes them out and does not read either
runway app deploy source -y
```

Production is the same list on `chekhov` with `CHEKHOV_ENV=production` and
**without** `CHEKHOV_TARGET_REPO`, which the production file does not read;
the Mastodon account, the certificates and the codechecker lists are written
in that file too. See "Moving to production" below for the order.

Two things `runway app create` does that are easy to miss, both seen when
`chekhov-dev` was made on 2026-10-30 with runway CLI 1.48.1:

- **It rewrites the `runway` git remote** of the checkout it runs in to the new
  app, without asking under `-y`. That remote is how `deploy source` knows the
  app, so the next deploy from that checkout goes to the new app. Create from a
  checkout whose remote you mean to change, or set it back with
  `git remote set-url runway ...`.
- **`--inherit-from` / `--with-config-from` copied no variables**: the new app
  had none. To copy them without displaying a value, pipe one app's
  configuration into the other's in a script that prints only the keys:

  ```sh
  runway app config ls -a chekhov -o json | python3 -c "
  import json,sys,subprocess
  d=json.load(sys.stdin)
  pairs=[f'{k}={v}' for k,v in sorted(d.items())]
  subprocess.run(['runway','app','config','set','-a','chekhov-dev','-y','-q',*pairs],check=True)
  print(sorted(d))"
  ```

A variable is removed with `runway app config rm -a <app> NAME ...`; there is
no `unset`.

There is no Dockerfile: the Go buildpack detects the module and builds what
`BP_GO_TARGETS` names.

**`BP_GO_VERSION` pins the Go release.** The buildpack reads the `go` line of
`go.mod` as a minimum and otherwise builds with the newest Go it has - 1.27.3
while CI tested 1.26. The pin is the release `go.mod` names, written as
`1.26.*` so that patch releases still arrive, and it moves when `go.mod` does;
`TestTheDeploymentDocsPinTheReleaseGoModNames` holds this page to it.

**The `Procfile` is what starts the bot.** Without one, runway runs the built
binary as a single `web` process *with no command line arguments*, and
`chekhov` with no arguments is a tool that prints its usage and exits - which
the platform reads as a crash loop. The file says:

```txt
web: chekhov serve
```

`web`, `init` and `worker` are the process types runway knows; as soon as a
Procfile exists it is the complete list, nothing is added implicitly.

The tool is in the container either way, so a live deployment can be asked
questions directly, from an interactive terminal - `exec` needs one, and takes
the whole command as a single argument:

```sh
runway app exec -a chekhov-dev "chekhov version"
runway app exec -a chekhov-dev "chekhov check github::codecheckers/Piccolo-2020"
```

The binary listens on `$PORT`, which the platform sets. `chekhov serve --addr`
overrides it for local runs.

**Changing configuration does not restart the app.** `runway app config set`
stores the value; the running process keeps what it started with. Follow it
with `runway app restart -a chekhov` whenever the new value has to take effect
now - a rotated token above all, where the symptom is 401 on everything and no
reply for anyone to notice. A deploy restarts on its own.

### The version

`@chekhovbot version` and `/healthz` report one version, the
`internal/build.Version` constant. Nothing about the deployment decides it: the
string a local build reports is the string the deployment reports, because
there is only one place it can come from. Bumping it is a commit in this
repository, described in `CLAUDE.md` -> The version, and a test holds it to the
newest heading in `CHANGELOG.md`.

That is a deliberate retreat from stamping the commit, and a temporary one. A
`CHEKHOV_COMMIT` configuration variable was the channel that worked: read at
runtime, written by hand, and on 2026-09-21 it named a commit four behind the
running code for a morning without anything noticing. **Nothing reads it now**
- if a deployment still carries `CHEKHOV_COMMIT` or `CHEKHOV_VERSION`, they do
nothing and are worth removing so that the next person does not set them and
wonder why the version did not move:

```sh
runway app config rm -a chekhov CHEKHOV_COMMIT CHEKHOV_VERSION
```

A development deployment also reports the commit the build was made from -
**when the toolchain stamped one**. That is the only source read, because it is
the only one nothing can hand over wrongly: `go build` reads the commit out of
the checkout itself. `REVISION`, which `paketo-buildpacks/git` sets into the
image when it finds a `.git`, looked like the answer and is not: it is an
environment variable, so a deployment's own configuration can set a variable of
that name, and nothing distinguishes the two. Reading it would report a hand-set
value as though the build had proved it - the 2026-09-21 failure with a better
disguise.

**This builder has no `.git`, and the deployment therefore reports no commit.**
Settled on 2026-09-21 by reading the build log of a real deploy, which this
file had twice guessed at instead:

```
[builder] Paketo Buildpack for Go Distribution 2.10.27
[builder] Paketo Buildpack for Go Mod Vendor 1.1.38
[builder] Paketo Buildpack for Go Build 2.4.38
[builder]     Running 'go build -o … -buildmode pie -trimpath ./cmd/chekhov'
[builder] Paketo Buildpack for Procfile 5.13.7
```

Two things there are conclusive.
[`paketo-buildpacks/git`](https://github.com/paketo-buildpacks/git) **is not in
the list**, and it detects on finding a `.git` directory - so there is none,
which also closes the `REVISION` route for good. And the `go build` line
carries no `-buildvcs=false`, so Go's automatic stamping would have written the
revision had there been a repository to read. `/healthz` on that release
reports `version 0.1.1` with no `commit` field, which is the design working: no
commit rather than a guess.

The platform does know the commit - it tags the image `chekhov:git-369b08c6` -
it simply does not hand it to the builder.

What remains is the one channel the buildpack reads:

```sh
runway app config set -a chekhov "BP_GO_BUILD_LDFLAGS=-X main.commit=$(git rev-parse HEAD)"
```

[`paketo-buildpacks/go-build`](https://github.com/paketo-buildpacks/go-build)
adds `-ldflags` to the compiler's command line only when that variable is set,
which is why the line above shows none. The catch is the one `CHEKHOV_COMMIT`
failed on: somebody has to set it beside each deploy. It is better than
`CHEKHOV_COMMIT` was - injected at build time, so the value cannot outlive the
binary it describes - and it is still a step that can be skipped, which is why
it is not done here yet. See
[chekhov#4](https://github.com/codecheckers/chekhov/issues/4).

### SSH keys

`runway app deploy source` is a `git push` to the remote the CLI adds, so the
platform builds a **commit**: anything uncommitted is not deployed.

**Deploy only with a passphrase-protected key, signed by an SSH agent.** A
key without a passphrase is a file anybody who can read it deploys with -
to production as well, because Runway's keys belong to the account, not to
an app. The CLI asks for no passphrase when it reads a key file with `-y`
("bcrypt_pbkdf: empty password"), so the key is not pointed at with
`runway local key set`: `runway local key unset` makes it sign through the
agent in `SSH_AUTH_SOCK`, which holds the unlocked key.

- One key per person and machine, named for both
  (`<you>-<machine>-ed25519`), so that `runway key ls` says who can deploy
  from where, and a lost machine is one `runway key rm`.
- Load it with a lifetime, `ssh-add -t 4h ~/.ssh/id_ed25519`, so that the
  agent forgets it when you are done; `ssh-add -c` asks before every
  signature.
- `runway key ls` lists only keys that are still in use. Remove one the day
  it is not, and never register a key Runway is not meant to keep.

**A deploy that hangs at `using ssh agent`** is the agent not signing: the
server accepted a key the agent offered, and the agent never answered -
GNOME's `gcr-ssh-agent` does this with a key it will not unlock. Check with
`ssh-add -T ~/.ssh/id_ed25519.pub`, which returns at once when the agent can
sign; a key Runway does not know is rejected before the agent is asked, so
removing a stale key from `runway key ls` also stops the agent being asked
to sign with it.

The CLI is installed by `install.sh` into `~/.local/bin`. The snap it used
to be could neither read hidden directories nor reach the agent, and had a
private `/tmp`, so a checkout under `/tmp` was not a git repository as far
as the CLI was concerned ("Deployments are only possible from a git repo").
Deploy from somewhere in the home directory all the same.

### `object not found`, with nothing deployed

`runway app deploy source` reads the repository with go-git rather than with
`git`, and go-git only looks for packs named `pack-*.pack`. The `loose-objects`
task of `git maintenance` packs loose objects into **`loose-*.pack`** files
instead, and an object that is only there is, to go-git, not there at all
([go-git#2345](https://github.com/go-git/go-git/issues/2345), open; the fixes,
[#2390](https://github.com/go-git/go-git/pull/2390) and
[#2346](https://github.com/go-git/go-git/pull/2346), are not released). From
then on every deploy fails with `object not found` before anything is pushed,
while the platform happily goes on serving the build it received last.
`-l debug` shows it resolving `refs/heads/main` and then giving up.

Check with `ls .git/objects/pack/`: a `loose-*.pack` is the symptom. A
`multi-pack-index` usually sits beside it, written by the same maintenance run,
and this file used to name that as the cause; go-git reads each pack's own
`.idx` and never the multi-pack-index, so it is a bystander.

```sh
git multi-pack-index expire --object-dir=.git/objects   # drop the index
git repack -ad                                          # one pack-*.pack again
git commit-graph write --reachable                      # forget what the repack dropped
```

The repack drops commits nothing reaches any more - a deleted branch, say - and
the commit-graph still lists them, which `git fsck` reports as a commit it
cannot read; rewriting the graph from what is reachable clears that.

**GitKraken writes them back within the hour**, whatever git is configured to
do. Opening a repository in a tab starts a background `git maintenance run
--task=commit-graph --task=loose-objects --task=geometric-repack` (or
`incremental-repack`) with GitKraken's own bundled git, fifteen seconds later
and at most once an hour per repository. No preference turns it off - that is
read from GitKraken's application bundle, as its documentation mentions only
the manual "Perform Repo Maintenance". Because the tasks are named explicitly,
git ignores `maintenance.loose-objects.enabled`; `core.multiPackIndex false`
stops only the index, which does not matter here; and `git maintenance
unregister` does nothing, since the repository is not registered - it exits 5.
So while the checkout you work in is open in GitKraken, a repack buys a deploy
or two, not a fix.

### Deploying from a clone of its own

The way out that does not depend on GitKraken is a clone that is used for
deploying and **never opened in GitKraken**. It needs `--no-local`, or it
hardlinks the same packs, and the `runway` remote, which is how the CLI knows
the app. `deploy source` has no `-a`: the remote is the only thing that picks
the app, so there is **one clone per app**, and the directory name says which:

| Clone | Deploys to |
|---|---|
| `~/git/codecheck/chekhov-deploy` | `chekhov-dev`, for every live test |
| `~/git/codecheck/chekhov-deploy-prod` | `chekhov`, production |

Once:

```sh
git clone --no-local --branch main ~/git/codecheck/chekhov ~/git/codecheck/chekhov-deploy
git -C ~/git/codecheck/chekhov-deploy remote add runway ssh://git@deploy.runway.horse:2222/chekhov-dev.git
git clone --no-local --branch main ~/git/codecheck/chekhov ~/git/codecheck/chekhov-deploy-prod
git -C ~/git/codecheck/chekhov-deploy-prod remote add runway ssh://git@deploy.runway.horse:2222/chekhov.git
```

Every deploy, after committing in the working checkout:

```sh
cd ~/git/codecheck/chekhov-deploy   # or chekhov-deploy-prod
git remote get-url runway           # which app this is about to replace
git pull --ff-only                  # from the working checkout, commits only
runway app deploy source -y
```

A deploy of a commit the app already runs answers "app is already up-to-date"
and does not restart; `runway app restart -a <app>` does.

It pulls from the local checkout, so what it deploys is what is committed
there, pushed or not - the same as deploying from the working checkout, which
the platform builds from a commit rather than a working tree either way.

Keep it under your home directory, not `/tmp`: see "SSH keys" above.

## The webhook

On each register, at the app that works on it - `codecheckers/testing-dev-register`
at `chekhov-dev`, `codecheckers/register` at `chekhov`: Settings → Webhooks →
Add webhook.

| Field | Value |
|---|---|
| Payload URL | `https://<app>.pqapp.dev/dispatch` |
| Content type | `application/json` |
| Secret | the same value as `CHEKHOV_GH_SECRET_TOKEN` |
| Events | **Issues** and **Issue comments** only |

The codechecker lists are a second repository each app answers on, a
registration there and nothing else (#49): `codecheckers/testing-dev-codecheckers`
at `chekhov-dev`, `codecheckers/codecheckers` at `chekhov`, named by `lists` in
the settings file. Each gets a webhook of its own, to the same app, with the
same secret and the same two events **plus Pull requests**, so that a pull
request on the lists is commented on, and the app's token needs that repository
too; see `docs/github-token.md`. Until both are there the bot simply hears
nothing from the lists.

GitHub's *Recent Deliveries* tab on that page is the first place to look when
something is wrong: it shows the request, the response, and has a **Redeliver**
button, which is how a failed delivery is replayed without writing another
comment.

## Announcing

`@chekhovbot announce` posts as `CHEKHOV_MASTODON_ACCOUNT` on
`CHEKHOV_MASTODON_INSTANCE` (by default `codecheck` on fediscience.org), and
needs `CHEKHOV_MASTODON_TOKEN` of that account. Without it announcing is switched off: an editor
still gets the preview, and `confirm` says it will not post. `/healthz` in
development says whether it is configured, for which account and with which
visibility. [`mastodon-token.md`](mastodon-token.md) has the application's
scopes, where the token is kept, and its rotation.

The settings file decides the visibility. `settings-development.yml` says
`direct`, a test asserts it, and with `direct` every mention in the toot is
written without its `@`, so a development toot notifies nobody.
`settings-production.yml` says `public`, and a test asserts that too.

Where the toot comes from is in the `env:` block: `certificates`, the URL of a
published certificate, and `codechecker_lists`. `persons.csv` and `venues.csv`
are read from the target repository. In development all of it is the testing
register's fake certificate `1970-001`.

`@chekhovbot follow` uses the same account, instance and token, plus
`mastodon.follow` in the settings file - `false` in development, a test
asserts it - because following an account and requesting it for a public
collection are not softened by `direct` visibility the way a toot's mentions
are. `/healthz`
in development reports `announce.follow`, true only when both a token is
configured and the settings file turns it on. `settings-production.yml` turns
it on, so the production token needs the extra scopes
[`mastodon-token.md`](mastodon-token.md) lists for it.

## Memory

The free plan kills the process above 128 MB, and a restart loses the command
in flight without a word on the issue. Building the certificate animation is
the heavy part: each page is scaled with a float buffer of about 45 MB, one
page at a time. Without a limit, Go lets garbage pile up past 150 MB before it
collects; `GOMEMLIMIT=96MiB` makes it collect in time, and a local preview of
`1970-001` then peaks at about 73 MB.

A real certificate's pages are no larger than the fake one: the register
renders every page at a fixed `CONFIG$CERT_DPI <- 72`, whatever the source
`cert.pdf`'s own size or colour depth - so a big PDF is not a proxy for a big
raster page. Previewing `2026-019`, the largest `cert.pdf` in the register
(15.6 MB over 15 pages), on the deployment itself peaked at 103 MB: safe, 25 MB
under the kill limit, but well above the 73 MB the local figure predicts. The
gap is the container's own overhead, not the certificate's - a local preview
before trusting a change here should read the deployment's own
`runway app stats`, not just its own process. See
[chekhov#32](https://github.com/codecheckers/chekhov/issues/32).

## Moving to production

Done on 2026-10-30 (#37). The app that had run against the testing register
was `chekhov`, and it became the production one. In this order, so that the
testing register is never without a bot and the real one never has a
development one; kept here because a second production deployment, or a move
to another platform, goes the same way:

1. **Development first.** Create `chekhov-dev` as above, with the existing
   testing-register token, webhook secret and record key moved over to it, and
   deploy. Point the `codecheckers/testing-dev-register` webhook at its
   `/dispatch`, and check `/healthz` and a `hello` on a test issue. The
   development `/healthz` URL in `CLAUDE.md` and the `nudges.yml` default move
   with it.
   Then `runway app lockdown on -a chekhov-dev`, which makes the container's
   filesystem read-only and redeploys, and run `hello`,
   `check github::codecheckers/Piccolo-2020` and `announce 1970-001` (the
   preview) on a new test issue. The bot writes nothing to disk, so all three
   should answer; if one does not, `lockdown off` and write down on
   [chekhov#36](https://github.com/codecheckers/chekhov/issues/36) what broke,
   before production goes anywhere near it.
2. **A production token**, new, fine-grained, scoped to `codecheckers/register`
   alone - not the testing one widened; see `github-token.md`. An owner
   approves it under the organisation's Third-party Access → Pending requests
   before it can read the teams.
3. **A production record key**: `chekhov record-key`, the private half into
   `chekhov`'s configuration, the public half on the `codecheckers/register`
   line of `record-keys.pub`, committed; see `record-key.md`.
4. **A new webhook secret**, `openssl rand -hex 32`.
5. **Switch `chekhov`**: `CHEKHOV_ENV=production`, the new token, secret and
   record key, `runway app config rm -a chekhov CHEKHOV_TARGET_REPO`, the
   Mastodon token with the follow scopes `mastodon-token.md` lists, and
   `CHEKHOV_ADMIN_ISSUE` on an issue of the real register if one is wanted -
   removed otherwise, because a number carried over from the testing register
   names an unrelated issue on the real one.
   `runway app lockdown on -a chekhov`, as proven on `chekhov-dev` in step 1.
   Deploy, and wait for `/healthz` to say `"environment": "production"` and
   `"register": "codecheckers/register"`.
6. **The webhook on `codecheckers/register`**, at `chekhov`'s `/dispatch`,
   `issues` and `issue_comment` only - after the switch, so that no delivery
   from the real register reaches a development deployment.

Back to testing only, if the first week goes wrong: delete or deactivate the
webhook on `codecheckers/register`. The bot then hears nothing from the real
register, and `chekhov-dev` is untouched.

## The deployment as it stands

Both apps on runway.horse, owner `chekhovbot`, plan `free-launch`, region
`ber1`, lockdown on, since 2026-10-30.

| | `chekhov` (production) | `chekhov-dev` (development) |
|---|---|---|
| URL | <https://chekhov.pqapp.dev> | <https://chekhov-dev.pqapp.dev> |
| Register | `codecheckers/register` | `codecheckers/testing-dev-register` |
| Webhook | hook `705217404`, `issues` and `issue_comment` | hook `680342187`, `issues` and `issue_comment` |
| Token | `chekhov-production`, fine-grained, that register alone, expires 2027-10-31 | fine-grained, that register alone, expires 2027-09-22 |
| Record key | `gwhsgP7b…`, see `record-keys.pub` | `ynujENA0…`, see `record-keys.pub` |
| Admin issue | none | testing-dev-register#204 |
| Deployed from | `~/git/codecheck/chekhov-deploy-prod` | `~/git/codecheck/chekhov-deploy` |

The Mastodon token is the same on both, because it is the same account; the
settings file decides `public` and following in production, `direct` and no
following in development.

A config change does **not** rebuild: the image is built from a pushed commit,
so a new `BP_GO_BUILD_FLAGS` only takes effect with the next deploy of new
source.

## Checking that it works

```sh
curl https://<app>.pqapp.dev/healthz
```

In development it answers with the version, the commit, the bot account, the
register it works on, the environment, whether external services are on, which
register commit the rules came from, and — once it has posted anything — when
the token expires. A development instance is meant to be impossible to mistake
for a production one at a glance.

`/healthz` is unauthenticated, so a production deployment (`CHEKHOV_ENV`)
reports only status, version, bot, register and environment, and its comments
carry no footer naming the build.

`/help` lists the commands as a web page, for anybody who wants to look one up
without commenting on an issue; the `commands` reply links to it, at the
`public_url` of the settings file. A development or live-test app other than
`chekhov-dev` sets `CHEKHOV_PUBLIC_URL`, or its replies link to that one's page. Its stylesheets and logo are loaded from
`codecheck.org.uk`. It also says who may ask the bot at all.

When first deploying 0.50.0, look through the open checks for people who ask
the bot and are no longer answered - an author outside the organisation who
neither opened the issue nor is assigned to it - and `assign` them `as author`
(from 0.58.3), or `allowlist add` somebody who is not one. Look
for automation commenting commands too: a person's account it posts as can be
added the same way, but a GitHub App or Actions account (`…[bot]`) cannot be
added or given a role, and is answered only on an issue it opened or is
assigned to. Rolling back, a record with an
allowlist reads as edited to the older build; see
[`record-key.md`](record-key.md).

```sh
curl https://<app>.pqapp.dev/nudges
```

`/nudges` is the other read-only endpoint: when the process started, what the
nightly sweep of the register found (issues walked, replies posted, follow-ups
left waiting, how many problems), and when the next sweep is due. It is
unauthenticated too, so a problem is a *number* everywhere but development —
the words name the person the follow-up is about.

The sweep is a goroutine in this process, not a scheduled job: the reply path
and the token are already here, and a second copy of either is a second thing
to rotate. The history is in memory and a deploy loses it, which is the same
bargain as the rest of the bot having no database. The weekly **Nightly
sweep** workflow reads this endpoint without any credential and fails when no
sweep has run in 36 hours *and* the process is older than that — a timer
cannot report its own death, so something outside the process has to look.

Then, on an issue of the testing register:

```txt
@chekhovbot hello
@chekhovbot commands
@chekhovbot frobnicate
```

## Watching it

```sh
runway app logs -a chekhov                    # keeps tailing through a deploy
runway app logs -a chekhov --no-build --limit 50   # runtime only
```

Every answered command logs the command, the issue, the author, the identifier
of the comment it posted and how long it took. A refused delivery logs why: a
bad signature, the wrong repository, the bot's own comment. A failed post logs
the command, the issue and what GitHub said.

Nobody watches the logs, so a command that **panics** is also reported on an
issue: `CHEKHOV_ADMIN_ISSUE` names one in the target repository, and the bot
posts the command, the issue it was asked on, who asked and the stack trace
there. Open an issue for it once, subscribe to it, and set its number; nobody
is mentioned in the report, so subscribing is how you hear of one. The person
who asked still gets an apology on their own issue; on the admin issue itself
the report is the answer. Unset or `0`, the trace is
in the log only. In the target repository because that is the one repository
the reply path writes to, so in production the trace is as public as the
register. It covers a panic and nothing else: a kill from the memory limit
above ends the process before any of this runs. See
[chekhov#38](https://github.com/codecheckers/chekhov/issues/38).

The trace itself is **development's alone**: in production the target
repository is the public register, and a trace names the build's paths, its
packages and its line numbers, so the report there carries the panic value -
which is what a command was given, and already on the issue - and says the
trace is in the log. Every other fact about the machine is reported the same
way; see `/healthz` above.

The nightly sweep, the team load at startup and the goroutines a command asks
Mastodon on are reported there too. A panic in
any of them would otherwise end the process: they are goroutines of their own,
which the guard around a command cannot reach. The first two run for the timer
rather than for somebody, so the admin issue is the only place anyone hears of
them, and a failed sweep is counted by `/nudges` like any other - a sweep that
keeps panicking shows up as well as one that has stopped. The third is a
command's own, so the person who asked is told that step failed. See
[chekhov#50](https://github.com/codecheckers/chekhov/issues/50).

### The private log repository

[`codecheckers/chekhov-log`](https://github.com/codecheckers/chekhov-log) is a
**private** repository of the organisation, named by `log.repository` in every
settings file, so that somebody without access to the platform can see what
went wrong without anything reaching the public register (#73).

- **Every record at `Error`** - a panic anywhere in the process, an answer that
  could not be posted, a staged reply left unfinished, a handler net/http
  recovered - opens an issue there on its own, labelled `fatal` and the
  deployment's label, with the full stack trace in production too, and the
  records logged in the fifteen minutes before it about the same issue. The
  same error again (same words, same place) is a comment on the open issue,
  not a new one; at most ten new issues and thirty writes an hour. Nobody is
  assigned or mentioned: **watch the repository (*Watch → All activity*) to
  hear of them.** Close an issue once its cause is fixed, and a recurrence
  opens a fresh one.
- **Nothing is written there until GitHub says it is private**, asked before
  the first write; a repository that is not private is written nothing for the
  life of the process, logged as a warning, and `/nudges` shows
  `log_sink.refused`. `config.validate` refuses a settings file that names the
  register or the lists, of this deployment or production's, as the log.
- **Logging never waits on GitHub.** An error goes to a queue of 64 and one
  worker writes it through the deployment's one write queue; a full queue
  drops it, counted. A stopping process gives the queue five seconds.
  `/nudges` reports `log_sink` as counts - `queued`, `posted`, `dropped`,
  `limited`, `failed`.
- **Redacted, wherever it is going.** Every value goes through
  `logbook.Redact` - GitHub tokens, Authorization headers, `token=`-like pairs,
  URL queries, credentials in a URL, long key-like strings - and an attribute
  whose key names a secret is shown as `[hidden]`. Everything is posted as an
  indented code block, where a handle notifies nobody.
- Both deployments write to the one repository. An issue carries `production`
  or `development`, taken from `CHEKHOV_ENV` (`live-test` counts as
  `development`), and a deployment comments only on the issues that carry its
  own label.
- With a log repository, the **admin issue** gets only the headline of a panic
  and a link to its issue there, `codecheckers/chekhov-log#N` - the bot waits
  up to thirty seconds for the report to be written - never the panic value
  or the trace. A report held back by a limit, dropped or refused leaves the
  note naming the repository and the deployment's log instead.
- **Which issue a repeat goes to** is decided by a fingerprint at the end of
  the title, `[272a7b13]`: the record's message and the function it came
  from - for a panic, the first function under the runtime's `panic` frame
  that is not the runtime's - without the line, so that a deploy that moves
  a line keeps the issue. Not the issue or who asked, or every check would
  get an issue of its own for one bug: two commands that panic in the same
  function share an issue, whose title keeps the first one's words.
- Records are kept in memory, the last 2000 since the process started, so a
  deploy empties them as it does `/nudges`. A Go runtime fatal or a kill from
  the memory limit cannot report itself; those stay in the runway log.
- **To see it work**, an editor posts `@chekhovbot panic` on an issue of the
  register: an apology there, the pointer on the admin issue when
  `CHEKHOV_ADMIN_ISSUE` names one, and a `fatal`
  issue in the log repository with the trace. The command is hidden and the
  editors'; its panic value is the bot's own words, never the comment's.
- Every goroutine of the deployment recovers - through `internal/safe`, or a
  recover of its own - and `TestEveryGoroutineRecovers` fails on one that does
  not.

**`@chekhovbot log`** on a check, by an editor, writes the newest of what the
bot keeps about that issue - up to 500 records, as many as fit in one
comment, stack traces included - as a comment on the check's standing issue
there, "`codecheckers/register#N (production)`", opened the first time, and
assigns it to the editor who asked: the assignment is how they hear of it.
GitHub keeps an earlier asker subscribed to the issue, so they hear of later
comments on it too. **`@chekhovbot log sweep`** does the same for what is
about no check of the register - the nightly sweep, the start, the teams, and
the codechecker lists, where `log` is not answered - in "Not about a check
(production)". The bot keeps its last 2000 records, so on a busy day they do
not reach back to its start, and the reply says from when they do. The reply
on the check is the link and nothing else; the privacy of the repository is
asked of GitHub before every write, and nothing is written when it is not
private or there is nothing to write. Every log line that names an issue
names its repository beside it (`TestEveryIssueInTheLogNamesItsRepository`),
so a lists issue's records never reach a register issue of the same number.
Somebody GitHub will not assign, for want of access, is told so and to ask
the owners. The bot remembers a standing issue once it has found it, until
the next deploy: close one, and the next deploy's first `log` opens a fresh
one.

The token needs the repository selected as well, see
[`github-token.md`](github-token.md).

## Nudges

The nightly sweep can nudge a check that has stalled, and does not until a
deployment says so (#25). Each threshold is in days; unset or `0` is off.

| Variable | Nudge |
|---|---|
| `CHEKHOV_NUDGE_QUIET_DAYS` | the assigned codechecker, on a check carrying `work in progress` that no person has commented on for this long; again each such interval, three times at most without an answer |
| `CHEKHOV_NUDGE_NEEDS_CODECHECKER_DAYS` | the editors, about a check that has carried the `needs codechecker` label for this long, and again each such interval |
| `CHEKHOV_NUDGE_MOST_PER_SWEEP` | how many nudges one sweep posts at most, 5 when unset; the rest wait a night |
| `CHEKHOV_NUDGE_ONLY_ISSUES` | the issues nudged, comma-separated, every issue when empty; outside production a nudge that is switched on with this empty is refused at startup |

In production the editors are the editors team, mentioned. Anywhere else
they are the people `teams.owners` names, and the nudge says so; a settings
file other than production's that switches the queue nudge on without them
is refused at startup. The testing
register is two hundred old test issues, so a development deployment has to
name the issues it nudges in `CHEKHOV_NUDGE_ONLY_ISSUES`: the live test issue.
`GET /nudges` reports the thresholds as `nudge_days`, and each sweep's
`nudged` and `held`.

Setting a threshold takes `runway app restart -a <app>`, as every
configuration change does, and `nudge_days` is how to tell that it took. The
restart moves the sweep with it: the first runs five minutes after the process
starts and each next one a day after that, so a live test reads its nudges
at the hour of the restart, not at night.

## Redeploying

```sh
git commit ...           # the platform builds a commit, not a working tree
runway app deploy source -y
```

From a checkout that is open in GitKraken, deploy from the clone of its own
instead - see "`object not found`" above. A redeploy replaces the process. The HTTP server is given fifteen seconds to
stop and the log sink the last five to send the error reports still queued
(#73). A command runs on its own goroutine after its delivery was answered,
so Shutdown does not wait for it: one still running when the process ends is
cut off.

## When it falls over

1. `curl https://<app>.pqapp.dev/healthz` — is it up, and which version?
   The version moves only when somebody bumps the constant, so it says which
   release is running rather than which commit. A development deployment also
   reports `commit` when the build carried a stamp, which is the field that
   answers "is this the code I pushed"; production reports neither, so there
   the answer comes from `runway app logs` and the build log.
2. GitHub's *Recent Deliveries* — did the event arrive, and what was answered?
   A 401 there means the secret on the platform and the secret on the webhook
   have drifted apart.
3. `runway app logs` — what did it do with the delivery?
4. A `401 Bad credentials` in the log means the token expired or was revoked,
   and a `403 Resource not accessible by personal access token` means the
   token **or the account** lacks a permission - Issues: read and write is what
   posting a comment needs, and the account needs the `write` role on the
   register for everything else. Look for `the bot's account cannot write to
   the register` near the start of the log, which the startup check writes
   when the role is too low. See [`github-token.md`](github-token.md).
5. Members or editors told "I have not run that" means the bot cannot see that
   they are members: the same token causes as in 4, or an unapproved token (see
   [`github-token.md`](github-token.md)). A refusal beginning "I have not run
   that yet", and `unread=true` in the log, mean something could not be read:
   the membership, the record, or whom a registration is for. The same refusal
   is not posted twice on one issue, so look at the log for later attempts.
6. Redeliver the event from GitHub once the cause is fixed. The bot is not
   idempotent — a redelivery posts another comment — which is fine for a
   listing and worth thinking about for anything that changes the register.

Access: the runway account is Daniel's; the bot account is `chekhovbot`, whose
credentials live with the CODECHECK organisation.
