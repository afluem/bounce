---
title: Process inbound DSNs
weight: 2
description: Parse a DSN, classify each recipient, and route what is not a DSN.
---

DSNs arrive at the reverse-path of the original message, with an empty
reverse-path of their own (`MAIL FROM:<>`). Pass the whole message to
`ParseDSN`:

```go
dsn, err := bounce.ParseDSN(r)
switch {
case errors.Is(err, bounce.ErrNotDSN):
	// Not an RFC 3464 report: an auto-reply, a read receipt, a complaint
	// report or a plain-text bounce. Route it elsewhere.
case errors.Is(err, bounce.ErrMalformedDSN), errors.Is(err, bounce.ErrTooLarge):
	// A report that cannot be read within the limits. Keep it for review.
case err != nil:
	return err // the reader failed
}
for _, rcpt := range dsn.Recipients {
	res := rcpt.Classify()
	// rcpt.FinalRecipient.Address, rcpt.Action, res.Failure, res.Suppression
}
```

## One DSN, several outcomes

A DSN reports one outcome per recipient. The same report can say that one
recipient failed, another is delayed and a third was delivered, and bounce
returns a separate result for each.

| Action | Failure | Meaning (RFC 3464 section 2.3.3) |
|---|---|---|
| `failed` | from the Status class | final: the reporting MTA stopped trying |
| `delayed` | `temporary`, `Retry` `wait` | not final: still trying, until Will-Retry-Until; do not send again |
| `delivered` | `none` | delivered to the mailbox, which does not mean read |
| `relayed` | `none` | handed to a system that sends no further DSNs; a failure Status means information was lost in relaying (section 2.3.3) and is not a conflict |
| `expanded` | `none` | delivered to an alias or list and expanded |
| missing, or any other value | `unknown` | not defined by RFC 3464 |

## Matching a DSN to your message

Two fields in the delivery-status part link a DSN back to your message, and
they exist only if you asked for them when sending (RFC 3461):

- `Original-Envelope-Id` carries the `ENVID` you set on MAIL FROM.
- `Original-Recipient` carries the `ORCPT` you set on RCPT TO. Without it,
  only `Final-Recipient` is present, and after aliasing or forwarding it
  can differ from the address you sent to.

Both are available in `DSN.OriginalEnvelopeID` and
`Recipient.OriginalRecipient`. Many servers drop them, and Haraka puts the
Message-ID of your message in `Original-Envelope-Id`, so two more sources
are kept:

- `DSN.Header` is the header of the notification itself. Its `To` field is
  the address the notification was sent to, which is your envelope sender:
  with VERP it identifies the message and the recipient. Postfix, Exim and
  Haraka also set `References` to the Message-ID of your message, and Exim
  and Gmail add `X-Failed-Recipients`.
- `DSN.OriginalHeader` is the header of the returned message, from the
  part that follows the delivery-status part (`message/rfc822`,
  `text/rfc822-headers`, or the RFC 6533 `global` forms). It holds your
  `Message-ID` and any header you added when sending.

```go
verp := dsn.Header.Get("To")
msgID := dsn.OriginalHeader.Get("Message-ID") // "" when the report has no such part
```

`OriginalHeader` is nil when the report has no such part, when its header
cannot be parsed, or when it is over 64 KiB (`MaxOriginalHeaderBytes`).
The body of the returned message is not read. Header values are kept as
sent: encoded words (RFC 2047) are not decoded, and control characters
are not removed, so escape them before logging.

## What is kept

- From the notification message: `Header`, and `OriginalHeader` when the
  report returns the message or its header.
- Per message: `ReportingMTA`, `DSNGateway`, `ReceivedFromMTA`,
  `OriginalEnvelopeID`, `ArrivalDate`, and every field in order in
  `Fields`.
- Per recipient: `OriginalRecipient`, `FinalRecipient`, `Action`, `Status`,
  `RemoteMTA`, `Diagnostic`, `LastAttemptDate`, `WillRetryUntil`,
  `FinalLogID`, and every field in order in `Fields`, including extension
  fields such as `X-Postfix-Sender`.

An invalid Status becomes the zero `Status`, and its raw value stays in
`Fields`. RFC 6533 `utf-8` addresses are decoded: each `\x{HEX}` becomes
the character it names, and the value as sent stays in `Fields`.

## When the Status is generic

Exim writes `Status: 5.0.0` for every permanent failure and leaves the
real code in the Diagnostic-Code. Postfix writes X.0.0 when the remote
server sent no enhanced code, or one whose class did not match its reply
code. When the Status is less specific than the Diagnostic-Code in the same
class, bounce takes the category from the Diagnostic-Code:

```
Status: 5.0.0
Diagnostic-Code: smtp; 550 5.2.1 The email account that you tried to reach is inactive.

permanent mailbox_disabled from DSN diagnostic 5.2.1; retry no; suppression unknown
```

When the two disagree in class, or in an enhanced code that is not just
more specific, the result carries a `status_diagnostic_mismatch` conflict,
and the Status decides `Failure`.

## Deviations that are tolerated

Reporting systems do not all follow RFC 3464. When a deviation leaves the
recipients readable, `ParseDSN` reads the notification and lists what it
tolerated in `DSN.Anomalies`. Each entry has a `Kind` and a `Detail` that
names the part, line, recipient group or field, never its content.

| Kind | What was tolerated | Seen from |
|---|---|---|
| `missing_field` | no Reporting-MTA, no Action, no Status, or no Final-Recipient when Original-Recipient identifies the recipient | Haraka (no Action or Status without a remote reply), McAfee appliances (Original-Recipient only) |
| `invalid_value` | a Status that is not an enhanced code, a date that does not parse, a Diagnostic-Code without a type | SendGrid |
| `field_syntax` | whitespace before the colon of a field; a line that is neither a field nor folded, read as part of the field before it | Mimecast, MessageLabs |
| `grouping` | no empty line between the per-message fields and the first recipient's fields | Mimecast |
| `part_skipped` | a part before the delivery-status part whose header or Content-Type cannot be parsed | Exchange Online reports with an unfolded header line |

```go
for _, a := range dsn.Anomalies {
	log.Printf("dsn anomaly %s: %s", a.Kind, a.Detail)
}
```

Anomalies do not change a classification. A recipient without an Action
has `Failure` `unknown`; a Diagnostic-Code without a type is read as an
SMTP reply when it starts with a reply code. At most 64 anomalies are kept
per notification.

For the `rfc822` address type and for an address without a type, the
angle brackets around the address and the comments before and after it
are removed, with or without a space before the parenthesis; a comment
inside a quoted local part stays. Comments are also removed from a `dns`
MTA name and from the address type itself (`(x) rfc822` reads as
`rfc822`). Other address types, such as
`x400`, keep their parentheses, which are part of the address. The values
as sent stay in `Fields`.

## Input that is still malformed

- A recipient group with neither Final-Recipient nor Original-Recipient.
- A group that repeats Final-Recipient, Action or Status with a different
  value, which is also what two recipients without an empty line between
  them look like. Values are compared as read: spacing, comments, the case
  of the address type, of the domain, of the Action and the form of the
  Status do not count, while the case of the local part does
  (`a@example.net` and `A@example.net` are different recipients).
- A line that is not a field at the start of a group.
- A delivery-status part with no recipient group.
- A multipart entity with an unparseable Content-Type, because its
  boundary is unknown, and a report whose delivery-status part has a
  header that cannot be parsed.
- Control characters other than horizontal tab in the delivery-status
  part.
