# Contributing

A misclassified reply is the most useful report. Include the reply exactly
as the server sent it, the SMTP command it answered, what bounce returned
and what you expected, with addresses and hostnames rewritten to
`example.com` names.

## Scope

bounce parses SMTP replies and classifies delivery failures. It does not
send mail, retry deliveries, store suppressions or look anything up on the
network. A new classification rule needs a public source for the reply's
meaning; text- and provider-specific rules need a positive and a negative
test. New public API needs a concrete use case in the pull request.

## Development

Requirements: Go 1.26 or later and [just](https://github.com/casey/just).

```
just           # list recipes
just check     # gofmt, go vet, staticcheck, race tests, govulncheck
just check-ci  # check plus go mod tidy and a fuzz pass (what CI runs)
just fuzz      # fuzz the reply parser (default 60s)
just golden    # regenerate registry.go from the IANA XML
```

Coding agents should read [AGENTS.md](../AGENTS.md).

## Pull requests

- Keep one change per pull request.
- Use [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/)
  for the title, for example `fix: keep 5.4.1 suppression unknown`.
- Add a test that fails without the change.
- Update the README or the godoc in the same pull request when behavior
  changes.

Until v1.0, a minor version may change the API.
