---
title: Limits and untrusted input
weight: 3
description: What bounce bounds, what it retains in results, and what remains the caller's responsibility.
---

Every reply and DSN is untrusted input. Input over a limit returns an error
wrapping `ErrTooLarge` and no partial result.

| Constant | Value | Applies to |
|---|---|---|
| `MaxReplyBytes` | 64 KiB | one SMTP reply |
| `MaxReplyLines` | 128 | lines of one SMTP reply |
| `MaxDSNBytes` | 4 MiB | bytes read from the DSN reader, up to the end of the delivery-status part |
| `MaxMIMEDepth` | 8 | multipart nesting |
| `MaxMIMEParts` | 64 | parts examined in one multipart entity |
| `MaxRecipients` | 1000 | recipient groups in one DSN |
| `MaxFieldBytes` | 64 KiB | one unfolded DSN field |
| `MaxFields` | 10000 | fields in one delivery-status part, across all groups |

`ParseDSN` stops reading once it has the delivery-status part. The
original message that a DSN usually carries after it is read no further
than the read-ahead of the internal buffers (a few KiB) and is never
buffered. `message/rfc822` parts are never entered.

## Rejected input

- Control characters other than horizontal tab, in a reply or a
  delivery-status part.
- Reply lines whose codes differ, or whose continuation markers are
  inconsistent (RFC 5321 section 4.2).
- Delivery-status lines that are neither a field nor a continuation.
- A recipient group that repeats Final-Recipient, Action or Status with a
  different value.

## What results contain

Results keep what the server sent: addresses, host names, IP addresses and
URLs from the diagnostic text. Error messages name the line or part, never
its content.

A `Stage` value that is not one of the constants is recorded in `Basis`
with the rule `unrecognized` and never allows `consider`.

## The caller's responsibility

- Escaping text before writing it to logs or terminals.
- Retention and access control for stored results, which contain
  addresses.
- Retry scheduling and suppression policy.

The package makes no network calls, reads no files, does not log and does
not read the clock to decide anything.
