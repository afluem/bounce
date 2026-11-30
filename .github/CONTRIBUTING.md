# Contributing

The most useful report is a reply or a DSN that bounce classifies
differently from what you expected. Please include:

- the reply exactly as the server sent it, and the SMTP command it
  answered; or the `message/delivery-status` part of the DSN;
- what bounce returned and what you expected, with the source for the
  expected meaning (an RFC or the provider's documentation).

Rewrite addresses and host names to `example.com` names and leave out the
original message, so the report contains nobody's personal data.

## Scope

bounce parses SMTP replies and delivery status notifications and
classifies the outcome. Sending, retry scheduling, suppression storage and
network lookups belong to the systems that use it. A new classification
rule needs a public source for the meaning of the code. A rule that reads
diagnostic text or targets one provider also needs a test that matches and
a test that must not match. New public API needs a concrete use case in
the pull request.

## Development

Requirements: Go 1.26 or later and [just](https://github.com/casey/just).

```
just           # list recipes
just check     # gofmt, go vet, staticcheck, race tests, govulncheck
just check-ci  # check plus go mod tidy and a fuzz pass, as CI runs it
just fuzz      # fuzz the reply parser (default 60s)
just golden    # regenerate registry.go and the categories reference page
just docs      # serve the documentation site at http://localhost:1313/bounce/
```

The documentation site lives in `docs/`, built on
[hugo-template](https://afluem.github.io/hugo-template/).
Pages are Markdown under `docs/content/`, and merging to `main` publishes
them to GitHub Pages. `docs/content/docs/reference/categories.md` is
generated from `rules.go` and `docs_test.go`, and a test fails when it
drifts.

Coding agents: see [AGENTS.md](../AGENTS.md).

## Pull requests

- One change per pull request.
- A title in [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/)
  form, for example `fix: keep 5.4.1 suppression unknown`.
- A test that fails without the change.
- The README or the godoc updated in the same pull request when behavior
  changes.

## Releases

Releases are automated with [release-please](https://github.com/googleapis/release-please).
Every push to `main` updates a release pull request that holds the next
version and its `CHANGELOG.md` section, both computed from the commit
titles since the last release. The first release is 0.1.0
(`initial-version` in `release-please-config.json`); without it
release-please would start at 1.0.0:

- `feat` raises the minor version, `fix` and `perf` the patch version;
- before 1.0, a breaking change (`!` after the type, and a
  `BREAKING CHANGE:` footer saying how to migrate) raises the minor version
  and is listed under Breaking changes. release-please reads the footer from
  the commit on `main`, so a squash merge keeps the body and footer, not only
  the title;
- `docs`, `build`, `ci`, `chore`, `refactor` and `test` release nothing and
  stay out of the changelog.

Merging the release pull request tags the version and publishes its GitHub
release. The tag is the release: bounce is a library and ships no binaries.
A tagged version cannot be changed afterwards, because the Go module proxy
keeps it; a mistake is fixed by a new version, and a broken one is marked
with a `retract` directive in `go.mod`.

Until v1.0, a minor version may change the API.
