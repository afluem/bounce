---
title: Standards
weight: 1
description: The specifications bounce implements, their status, and the deliberate deviations.
---

Status checked on rfc-editor.org, datatracker.ietf.org and iana.org on
2026-11-29.

| Specification | Used for | Notes |
|---|---|---|
| RFC 5321 section 4.2 | reply syntax, first-digit semantics | updated by RFC 7504; draft-ietf-emailcore-rfc5321bis-44 is in the RFC Editor queue |
| RFC 7504, RFC 7505 | 521, 556, X.1.10 null MX | |
| RFC 2034 section 4 | enhanced code position in replies | classes "must agree" with the reply code; a disagreement is a conflict |
| RFC 3463, RFC 5248 | enhanced code grammar and registry | the IANA registry revision 2024-12-06 is embedded |
| RFC 3464 | DSN fields and actions | |
| RFC 3461 section 9.2 | the `smtp` diagnostic type | |
| RFC 6522 | multipart/report, also when nested | obsoletes RFC 3462 |
| RFC 6533 | global-delivery-status | accepted; utf-8 addresses kept as sent, not decoded |

## Deliberate deviations

- No RFC says which code wins when the enhanced code's class differs from
  the reply code. bounce follows the sending MTAs (Postfix, Exim, Haraka):
  the reply code decides `Failure`, and the disagreement is reported.
- RFC 5321 section 4.5.3.1.10 asks clients to treat 552 for too many
  recipients as temporary. 5321bis drops this advice and Postfix does not
  apply it; bounce does not either.
- A DSN without Reporting-MTA, required by RFC 3464 section 3, is accepted.
- A multiline reply that the reporting MTA flattened into one
  Diagnostic-Code line is split back into lines at each later occurrence
  of the same reply code, so differing enhanced codes are still a
  conflict.

## Not implemented

RFC 8098 message disposition notifications and RFC 5965 abuse reports are
recognized by their report-type and rejected with `ErrNotDSN`. RFC 3886
MTSN, X.400 address types and the decoding of RFC 2047 comments are out of
scope.
