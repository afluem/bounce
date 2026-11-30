<img alt="Afluem" src="https://raw.githubusercontent.com/afluem/design-system/main/packages/brand/assets/mark.svg" width="48" height="48">

# bounce

Parse SMTP replies and delivery status notifications into explainable delivery results.

bounce reads the reply a server sent during your SMTP transaction, or a DSN
(RFC 3464) that came back later, and answers three questions separately:
did the attempt fail and is the failure temporary, what do the codes say
about the cause, and is there enough evidence to stop mailing the
recipient. Each answer lists the codes it came from. It is a Go library
with no dependencies outside the standard library.

[Documentation](https://afluem.github.io/bounce/) |
[Quickstart](https://afluem.github.io/bounce/docs/quickstart/) |
[Categories](https://afluem.github.io/bounce/docs/reference/categories/) |
[Go API](https://pkg.go.dev/github.com/afluem/bounce)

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
go get github.com/afluem/bounce
```

Go 1.26 or later.

## Use

```go
res, err := bounce.Classify("550 5.1.1 User unknown")
if err != nil {
	return err // the input is not an SMTP reply
}
fmt.Println(res.Failure, res.Category, res.Retry, res.Suppression)
// permanent recipient_unknown no consider
```

When you know which command the reply answered, pass the stage:

```go
reply, err := bounce.ParseReply(text)
if err != nil {
	return err
}
res := bounce.ClassifyReply(reply, bounce.StageRCPT)
for _, e := range res.Basis {
	fmt.Println(e.Source, e.Value, e.Rule)
}
```

An SMTP client library reports a failed command as a code and a text, not
as the reply the server sent. `NewReply` rebuilds the reply from them:

```go
var te *textproto.Error // what net/smtp returns
if errors.As(err, &te) {
	reply, err := bounce.NewReply(te.Code, te.Msg)
	// ...
}
```

A DSN carries one outcome per recipient, and each one is classified on its
own:

```go
dsn, err := bounce.ParseDSN(r) // r reads the whole message
if err != nil {
	return err // ErrNotDSN, ErrMalformedDSN, ErrTooLarge, or the reader's error
}
for _, rcpt := range dsn.Recipients {
	res := rcpt.Classify()
	fmt.Println(rcpt.FinalRecipient.Address, rcpt.Action, res.Failure, res.Suppression)
}
```

`ParseDSN` finds the `message/delivery-status` part of a
`multipart/report`, including RFC 6533 `global-delivery-status` and reports
nested in other multipart entities. To match the notification to the
message you sent, `dsn.Header` holds the header of the notification (its
`To` field carries your VERP address) and `dsn.OriginalHeader` holds the
header of the returned message when the report carries it (its
`Message-ID`, for example). The body of the returned message is not read.
Deviations from RFC 3464 that leave the recipients readable, such as a
missing Action or whitespace before a colon, are tolerated and listed in
`dsn.Anomalies`.
Input is capped at 4 MiB, 8 MIME levels, 64 parts per level, 1000
recipients, 10000 fields, 10000 lines of notification header and 64 KiB
of returned-message header.

## How a result is built

- The first digit of the reply code decides `Failure`: 4xx is temporary,
  5xx is permanent (RFC 5321 section 4.2.1). For a DSN recipient, the
  Action field decides first, and a failed recipient takes the class of
  its Status.
- The enhanced status code (RFC 3463) decides `Category`. A detail that is
  not in the IANA registry takes a provider rule when the provider
  documents it, such as Microsoft's 5.7.606 for a banned sending IP, and
  otherwise is classified by its subject alone (RFC 3463 section 2).
  Provider rules never decide `Failure` and never give `consider`. X.1.10
  is a null MX with reply code 556 and an unknown recipient with any other,
  as Microsoft uses it. Without an enhanced code, only
  reply codes 556 and 521 say enough; any other reply gives `unknown`. When
  a DSN Status is less specific than its Diagnostic-Code in the same class,
  as Exim's `5.0.0` is, the Diagnostic-Code supplies the category.
- Codes that disagree are reported in `Conflicts`: `550 4.2.2`, lines of a
  multiline reply with different enhanced codes, a recipient code at MAIL
  FROM, a delayed DSN with a 5.x.x Status, or a Status that contradicts its
  Diagnostic-Code. A conflict makes `Retry` `unknown` and rules out
  `consider`.
- A DSN recipient with Action delayed gets `Retry` `wait`: the reporting
  MTA is still trying, and sending again would duplicate the message.
- Each result carries `RulesVersion`, which grows whenever a release
  changes the result of any input, so a stored result can be traced to
  its rules.
- `Suppression` is `consider` only for a permanent failure without
  conflicts that carries X.1.1, X.1.3, X.1.6, X.1.10 or 556, returned at
  RCPT TO, in an LMTP per-recipient reply, at an unknown stage, or in a DSN
  recipient with Action failed.

The suppression rule is narrow because most 5xx replies are not about the
address. A 5.7.1 policy block, a blocklisted sending IP, a full mailbox and
an oversized message all end the attempt while the mailbox stays valid.
Suppressing on them stops mail to people who can receive it.

## Scope

bounce classifies. Retry scheduling, suppression lists and sending stay in
your system. It reads codes, not diagnostic text, so `550 User unknown`
classifies as `unknown`. Its only provider rules cover enhanced codes that
Microsoft documents outside the IANA registry.
Plain-text bounces that are not RFC 3464 reports return `ErrNotDSN`.

## Project

Pre-release (v0): the API may change before v1.0.
[Contributing](.github/CONTRIBUTING.md) | [Security](.github/SECURITY.md) |
[Apache License 2.0](LICENSE)
