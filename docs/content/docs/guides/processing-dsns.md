---
title: Process inbound DSNs
weight: 2
description: Parse a DSN, classify each recipient on its own, and handle errors.
---

```go
dsn, err := bounce.ParseDSN(r)
switch {
case errors.Is(err, bounce.ErrNotDSN):
	// Not an RFC 3464 report: an auto-reply, a read receipt, a plain-text
	// bounce, or a complaint. Route it elsewhere.
case errors.Is(err, bounce.ErrMalformedDSN), errors.Is(err, bounce.ErrTooLarge):
	// A report that cannot be read safely. Keep it for manual review.
case err != nil:
	return err // the reader failed
}
for _, rcpt := range dsn.Recipients {
	res := rcpt.Classify()
	// rcpt.FinalRecipient.Address, rcpt.Action, res.Failure, res.Suppression
}
```

## One DSN, many outcomes

A DSN reports one outcome per recipient. A single report can say that one
recipient failed, one is delayed and one was delivered; bounce never folds
them into one verdict.

| Action | Failure | Meaning |
|---|---|---|
| `failed` | from the Status class | final: the reporting MTA stopped trying |
| `delayed` | `temporary` | not final: still retrying, until Will-Retry-Until |
| `delivered` | `none` | delivered to the mailbox (not "read") |
| `relayed` | `none` | handed to a system that sends no further DSNs |
| `expanded` | `none` | delivered to an alias or list and expanded |

## What is kept

- Per-message fields: `ReportingMTA`, `DSNGateway`, `ReceivedFromMTA`,
  `OriginalEnvelopeID`, `ArrivalDate`, and every field in order in
  `Fields`.
- Per recipient: `OriginalRecipient`, `FinalRecipient`, `Action`, `Status`,
  `RemoteMTA`, `Diagnostic`, `LastAttemptDate`, `WillRetryUntil`,
  `FinalLogID`, and every field in order in `Fields`, including extension
  fields such as `X-Postfix-Sender`.

An invalid Status becomes the zero `Status`; its raw value stays in
`Fields`. RFC 6533 `utf-8` addresses are kept as sent, not decoded.

## Reports that need the Diagnostic-Code

Exim writes `Status: 5.0.0` for every failure and puts the real code only in
Diagnostic-Code. bounce uses the more specific enhanced code from the
Diagnostic-Code reply when the Status is less specific in the same class:

```
Status: 5.0.0
Diagnostic-Code: smtp; 550 5.2.1 The email account that you tried to reach is inactive.

permanent mailbox_disabled from DSN diagnostic 5.2.1; retry no; suppression unknown
```

A Status and a Diagnostic-Code that disagree, in class or in an enhanced
code that is not just more specific, are a `status_diagnostic_mismatch`
conflict; the Status decides `Failure`.

## Required fields

A recipient group without Final-Recipient or Action, or one that repeats
Final-Recipient, Action or Status with a different value, makes the DSN
malformed. A missing Reporting-MTA is accepted, because it does not change
any recipient's outcome.
