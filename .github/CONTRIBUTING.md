# Contributing

A misclassified reply or DSN is the most useful report. Include the reply
exactly as the server sent it and the SMTP command it answered, or the
`message/delivery-status` part of the DSN, with what bounce returned and
what you expected. Rewrite addresses and hostnames to `example.com` names
and leave out the original message.

## Scope

bounce parses SMTP replies and delivery status notifications and
classifies delivery failures. It does not send mail, retry deliveries,
store suppressions or look anything up on the network. A new classification rule needs a public source for the reply's
meaning; text- and provider-specific rules need a positive and a negative
test. New public API needs a concrete use case in the pull request.

## Development

Requirements: Go 1.26 or later and [just](https://github.com/casey/just).

```
just           # list recipes
just check     # gofmt, go vet, staticcheck, race tests, govulncheck
just check-ci  # check plus go mod tidy and a fuzz pass (what CI runs)
just fuzz      # fuzz the reply parser (default 60s)
just golden    # regenerate registry.go and the categories reference page
just docs      # serve the documentation site at http://localhost:1313/bounce/
```

The documentation site lives in `docs/` (Hugo and the Hextra theme). Pages
are Markdown under `docs/content/`; merging to `main` publishes them to
GitHub Pages. `docs/content/docs/reference/categories.md` is generated from
`rules.go` and `docs_test.go`; tests fail when it drifts.

Coding agents should read [AGENTS.md](../AGENTS.md).

## Pull requests

- Keep one change per pull request.
- Use [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/)
  for the title, for example `fix: keep 5.4.1 suppression unknown`.
- Add a test that fails without the change.
- Update the README or the godoc in the same pull request when behavior
  changes.

Until v1.0, a minor version may change the API.
