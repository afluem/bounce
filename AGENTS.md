# AGENTS.md

Instructions for coding agents working on this repository.

## Commands

- `just check`: gofmt, go vet, staticcheck, race tests, govulncheck. Run it
  before and after a change; a change is done when it passes.
- `just check-ci`: what CI runs (adds `go mod tidy -diff` and a 10s fuzz
  pass per target).
- `just golden`: regenerate `registry.go` from
  `testdata/iana/smtp-enhanced-status-codes.xml` (after replacing the XML
  with a newer IANA revision) and
  `docs/content/docs/reference/categories.md` from the rule tables in
  `rules.go` and the category texts in `docs_test.go`.
- `just docs`: serve the documentation site; `just docs-build` builds it.
- `just fuzz <target> <time>`, `just bench`.

## Layout

- `bounce.go`: package doc, `Classify`, `ClassifyReply`, and the result
  types (`Result`, `Facts`, `Failure`, `Category`, `Evidence`, `Conflict`,
  `Retry`, `Suppression`, `Stage`).
- `rules.go`: `RulesVersion` and the ordered rule tables from enhanced
  status code (and the reply codes 556 and 521) to category and
  suppression contribution, including the provider rules for enhanced
  codes a provider documents outside the IANA registry.
- `reply.go`: `Reply`, `ParseReply`, `NewReply` and their limits.
- `status.go`: `Status`, `ParseStatus`.
- `dsn.go`: `ParseDSN`, `DSN`, `Recipient`, `Recipient.Classify`,
  `Anomaly`, the bounded MIME walk and the delivery-status field reader,
  and the DSN limits.
- `testdata/dsn/`: synthetic DSN fixtures, listed in its `README.md`.
- `registry.go`: generated from the IANA registry XML; never edit by hand.
- `docs/`: the documentation site, published to GitHub Pages by
  `.github/workflows/docs.yml`. It is a Hugo module with its own `go.mod`
  that imports `github.com/afluem/hugo-template`, which brings Hextra, the
  Afluem design system, the shortcodes (`install`, `receipt`, `note`,
  `status`, `rubber`, `stamp`), the favicons, `llms.txt` and a Markdown
  version of every page. The site holds only `hugo.yaml` and `content/`:
  no layouts, styles or static files. A change to how the site looks goes
  to the template; `params.llms` in `hugo.yaml` holds the text agents read
  first in `llms.txt`. `just docs-build` fails on a warning or on a link
  to a page, heading or file the site does not have. Update the template
  with `go run github.com/gohugoio/hugo@v0.170.1 mod get -u` in `docs/`.
- `release-please-config.json`, `.release-please-manifest.json` and
  `CHANGELOG.md` (written by the first release): the release state.
  `.github/workflows/release.yml` runs release-please on every push to
  `main`; merging its pull request tags the version. The tag is the
  release, with no build artifacts.
- `research/`: local research notes, git-ignored.

## Rules

- Commit titles are Conventional Commits (`<type>(<scope>): <summary>`,
  lowercase summary, at most 80 characters) and choose the next release
  version through release-please; CI runs `just commit-check` and
  `just title-check`. A breaking change carries `!` and a
  `BREAKING CHANGE:` footer with how to migrate. Never edit `CHANGELOG.md`
  or `.release-please-manifest.json` by hand.
- No dependencies outside the standard library.
- The package makes no network calls, reads no files outside tests, reads
  no clock for decisions and never panics on input.
- Rules live in ordered slices; no map iteration decides a result.
- Classification uses codes, the stage and the DSN Action and Status
  only. A diagnostic-text or provider-specific rule needs an official
  source, a positive and a negative fixture, and may never change
  `Failure` or produce `SuppressionConsider`.
- `SuppressionConsider` only for permanent, conflict-free addressing codes
  at an unknown, RCPT or LMTP per-recipient stage or in a DSN recipient
  with Action failed; never from the subject-only fallback for a detail
  that is not in the IANA registry;
  `TestSuppressionConsiderOnlyWithAddressEvidence` and
  `TestDSNSuppressionConsiderOnlyWithAddressEvidence` enforce it.
- A new or changed category or rule updates `categoryDocs` in
  `docs_test.go` and runs `just golden`; `TestGeneratedCategoryDocs` fails
  otherwise.
- A change that alters the Result of any input increases `RulesVersion`
  in `rules.go` and runs `just golden`; `TestRulesVersion` compares a
  digest of the results with `testdata/rules.sum` and fails otherwise.
- Every classification change adds a case to `classifyCases` in
  `bounce_test.go`, with its source, or a fixture to `dsnCases` in
  `dsn_test.go`.
- Test fixtures use reserved names (`example.com`, `203.0.113.0/24`);
  provider error texts may be quoted verbatim with their source URL.
- Doc comments on exported identifiers; no other code comments.
