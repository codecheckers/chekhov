# Follow-up in the `codecheck` R package: the reserved certificate identifier

Prompts to paste into a session working in `../codecheck` (the R package). They
come from codecheckers/register#231, where a codechecker had written
`2026-032` into `codecheck.yml` before anybody reserved it, so the issue had
no `id assigned` label and no identifier in its title, and the identifier could
have been handed to a second check. chekhov 0.59.0 warns about that; 0.64.0
adds the rule `CC-CFG-034`, **certificate-matches-reserved**: the
identifier in `codecheck.yml` is the one reserved for the check on its register
issue.

The R package's own rules apply: tests are in `inst/tinytest/` and run with
`tinytest::build_install_test(".")`, `/simplify` and `/code-review` run before
staging, and nothing is committed without being told to.

## Prompt 1: record `CC-CFG-034` so the rule tests pass

> The register has a new rule `CC-CFG-034 certificate-matches-reserved`
> (config area, severity error) in `rules-1.0.yml` and `rules-2.0.yml`. Look at
> how `rule_checks()` and `rules_not_implemented()` in `R/rules_checks.R` work
> and what the tests in `inst/tinytest/` require of a rule that is in the
> catalogue.
>
> The rule needs the identifier reserved for the check - held in the check's
> record by the bot, or in the title of an issue labelled `id assigned` - which
> `validate_codecheck_yml_rules()` is not given. Record the rule in
> `rules_not_implemented()` with that reason, unless Prompt 2 is done first.
> Refresh the bundled rule files from the register if the package carries
> copies. Add a `NEWS.md` line.

## Prompt 2: let the caller say which identifier is reserved

> Add an optional argument to `validate_codecheck_yml_rules()` - the context
> that every `check_*` function receives gains a `reserved` field - holding the
> identifier reserved for the check, `NULL` when unknown. Implement
> `check_certificate_matches_reserved()` for `CC-CFG-034`: pass when
> `yml$certificate` equals it, fail when it differs and name both, and
> `rule_skip("no reserved identifier to compare with")` when it is `NULL`,
> because "could not check" is not a failure. Compare as the other rules do:
> trimmed, and a range in an issue title such as `2026-004/2026-017` reserves
> every identifier in it.
>
> chekhov's version is `referenceOtherNotReference`'s neighbour in
> `internal/check/config.go`, if you want to keep the two alike.

## Prompt 3: warn the codechecker before the identifier is in use

> A codechecker writes the certificate identifier into `codecheck.yml` while
> setting up a check (see where the workspace and `codecheck.yml` are created in
> `R/codecheck.R` and `R/configuration.R`). Nothing there asks whether the
> identifier is reserved. Add a check that does, offline-safe and non-blocking:
> an identifier is reserved when `register.csv` has a row for it, or when the
> title of an issue of `codecheckers/register` labelled `id assigned` carries it
> (`context_register_issues()` and `register_issue_lookup()` in
> `R/rules_checks.R` already read those issues). When it is not, say so with
> `cli::cli_warn()` and point to the editor: `@chekhovbot certificate set <id>`
> on the issue reserves it. A register that cannot be read gives no warning at
> all.

## Notes

- chekhov decides "reserved" in `heldCertificate` (`internal/bot/certificate.go`):
  the record's identifier, else the one in the title of an issue labelled
  `id assigned`. `CC-REG-007` already compares the title with `codecheck.yml`,
  but only for a check that has a row in `register.csv`, which is why a check in
  progress was never caught by it.
- `CC-CFG-032`, `CC-CFG-033` and `CC-MET-010` are in chekhov since 0.63.0, from
  the R package's implementations; nothing is needed there.
