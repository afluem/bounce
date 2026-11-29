<img alt="EHLO Guild" src="https://raw.githubusercontent.com/ehloguild/design-system/main/packages/brand/assets/mark.svg" width="48" height="48">

# bounce

Parse SMTP replies and delivery status notifications into explainable delivery results.

bounce reads an SMTP reply, keeps what the server sent, and classifies it:
temporary or permanent, the likely cause, the evidence behind both, and
any contradiction it found. Retry and suppression come back as separate,
conservative recommendations. It is a Go library with no dependencies
outside the standard library.

[Go API](https://pkg.go.dev/github.com/ehloguild/bounce)

```
550 5.1.1 The email account that you tried to reach does not exist.
  permanent recipient_unknown from enhanced code 5.1.1; retry no; suppression consider

550 5.7.1 Message rejected due to policy
  permanent policy from enhanced code 5.7.1; retry no; suppression no

550 4.2.2 Mailbox full
  permanent mailbox_full from enhanced code 4.2.2; conflict class_mismatch; retry unknown; suppression no
```

## Install

```
go get github.com/ehloguild/bounce
```

## Use

```go
res, err := bounce.Classify("550 5.1.1 User unknown")
if err != nil {
	return err // not a syntactically valid SMTP reply
}
fmt.Println(res.Failure, res.Category, res.Retry, res.Suppression)
// permanent recipient_unknown no consider
```

With the SMTP command the reply answered:

```go
reply, err := bounce.ParseReply(text)
if err != nil {
	return err
}
res := bounce.ClassifyReply(reply, bounce.StageRCPT)
for _, e := range res.Basis {
	fmt.Println(e.Source, e.Value, e.Rule) // the evidence, in order
}
```

## What the results mean

- `Failure` comes from the reply code's first digit: 2xx and 3xx are
  `none`, 4xx `temporary`, 5xx `permanent`.
- `Category` comes from the enhanced status code (RFC 3463) through a fixed
  table, or `unknown`. Without an enhanced code, only 556 and 521 give a
  category. `unknown` is a result, not an error.
- `Conflicts` lists contradictions that were kept, not resolved: an
  enhanced code whose class differs from the reply code (`550 4.2.2`),
  lines with different enhanced codes, or a recipient-level code at a stage
  where no recipient was evaluated. Any conflict makes `Retry` `unknown`.
- `Suppression` is `consider` only for a permanent, conflict-free failure
  whose code says the address or its domain does not exist (X.1.1, X.1.3,
  X.1.6, X.1.10, 556), at RCPT or an unknown stage. A permanent failure is
  not evidence against the recipient: policy, reputation, content, size and
  full-mailbox rejections give `no`, and codes that providers are
  documented to reuse for different meanings give `unknown`.

## Scope

bounce parses and classifies; it does not retry, store suppressions, send
mail or make network calls. It does not match diagnostic text and has no
provider-specific rules yet, so replies that carry their meaning only in
text (`550 User unknown`) classify as `unknown`. Delivery status
notification (RFC 3464) parsing is in development.

## Project

Pre-release (v0): the API may change before v1.0.
[Contributing](.github/CONTRIBUTING.md) | [Security](.github/SECURITY.md) |
[Apache License 2.0](LICENSE)
