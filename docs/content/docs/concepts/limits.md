---
title: Limits and untrusted input
weight: 3
description: What bounce bounds, what a result contains, and what stays your responsibility.
---

SMTP replies and DSNs come from systems you do not control, and bounce
parses them as untrusted input. Input over a limit returns an error that
wraps `ErrTooLarge`, with no partial result.

| Constant | Value | Applies to |
|---|---|---|
| `MaxReplyBytes` | 64 KiB | one SMTP reply |
| `MaxReplyLines` | 128 | lines in one SMTP reply; a DSN Diagnostic-Code with more lines keeps its text and has no parsed reply |
| `MaxDSNBytes` | 4 MiB | bytes read from the DSN, up to the end of the delivery-status part and of the returned-message header |
| `MaxOriginalHeaderBytes` | 64 KiB | header of the returned message; a longer one is left out and is not an error |
| `MaxMIMEDepth` | 8 | multipart nesting |
| `MaxMIMEParts` | 64 | parts examined in one multipart entity |
| `MaxRecipients` | 1000 | recipient groups in one DSN |
| `MaxFieldBytes` | 64 KiB | one unfolded DSN field |
| `MaxFields` | 10000 | fields in one delivery-status part, and lines of the notification's header |

RFC 5321 section 4.5.3.1.5 limits a reply line to 512 octets. Real servers
exceed it, so bounce accepts longer lines within `MaxReplyBytes`.

`ParseDSN` reads the delivery-status part and then the header of the
returned message, when the next part holds it. The body of that message is
read only as far as the internal buffers read ahead (a few KiB), and a
`message/rfc822` part is never searched for a report.

## Input that is rejected

- Control characters other than horizontal tab, in a reply or in a
  delivery-status part.
- Reply lines with different reply codes, or with continuation markers out
  of place (RFC 5321 section 4.2).
- A delivery-status line that is not a field at the start of a group. In
  any other position it is read as part of the field before it and listed
  in `DSN.Anomalies`.
- A recipient group that repeats Final-Recipient, Action or Status with a
  different value, or that has neither Final-Recipient nor
  Original-Recipient.

[Processing DSNs](../../guides/processing-dsns/) lists the deviations that
are tolerated and reported in `DSN.Anomalies`, of which at most 64 are
kept. Skipping parts whose header cannot be parsed stops after 10000
lines per notification; past that the DSN is malformed.

## What a result contains

The server's text as sent: addresses, host names, IP addresses and URLs.
Error messages name the line or the part that failed and leave out its
content. A `Stage` value outside the defined constants is recorded in
`Basis` with the rule `unrecognized` and does not allow `consider`.

## What stays with you

- Escaping server text before it reaches logs or terminals.
- Retention of and access to stored results, which contain addresses.
- Retry scheduling and suppression policy.

The package opens no network connections, reads no files, writes no logs
and does not use the clock to decide anything.
