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
| `delayed` | `temporary` | not final: still trying, until Will-Retry-Until |
| `delivered` | `none` | delivered to the mailbox, which does not mean read |
| `relayed` | `none` | handed to a system that sends no further DSNs |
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
`Fields`. RFC 6533 `utf-8` addresses are kept as sent, without decoding.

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

## Required fields

A recipient group needs Final-Recipient. A group without it, or one that
repeats Final-Recipient, Action or Status with a different value, makes
the DSN malformed. A missing Reporting-MTA is accepted: it is required by
RFC 3464 section 3, but it does not change any recipient's outcome.

A missing Action is accepted too, although RFC 3464 section 2.3.3 requires
the field: Haraka omits Action and Status when it gives up without a reply
from the remote server (no MX, no such domain, null MX). The recipient
comes back with an empty `Action`, and its `Failure` is `unknown`.

A part before the delivery-status part whose Content-Type cannot be parsed
is skipped. A multipart entity with an unparseable Content-Type makes the
DSN malformed, because its boundary is unknown.
