---
title: Standards
weight: 1
description: The specifications bounce implements, their status, and the places where it departs from them.
---

Status checked on rfc-editor.org, datatracker.ietf.org and iana.org on
2026-11-29.

| Specification | Used for | Notes |
|---|---|---|
| RFC 5321 section 4.2 | reply syntax and the meaning of the first digit | updated by RFC 7504; draft-ietf-emailcore-rfc5321bis-44 is in the RFC Editor queue |
| RFC 7504, RFC 7505 | reply codes 521 and 556, X.1.10 (null MX) | 521 in the greeting is about the destination host, so its suppression is `unknown`, not `no`; X.1.10 is a null MX with reply code 556 or no reply code, and an unknown recipient with any other reply code, because Microsoft returns 550 5.1.10 for a recipient it does not find |
| RFC 2034 section 4 | where the enhanced code sits in a reply | the classes must agree; a disagreement becomes a conflict |
| RFC 3463, RFC 5248 | enhanced code syntax and registry | IANA registry revision 2024-12-06, embedded; a detail outside it takes a provider rule when the provider documents it (Microsoft Exchange Online and Outlook.com), and otherwise is classified by its subject (RFC 3463 section 2) |
| RFC 2033 section 4.2 | `StageLMTPRecipient`: one reply per recipient after end of data | LMTP only |
| RFC 7293 sections 8.5 and 15.3 | X.7.17 and X.7.18 (mailbox or domain owner changed) | category `owner_changed`, suppression `consider`: section 8.5 lets the sender remove the address |
| RFC 3464 | DSN fields and actions | Action relayed with a failure Status is not a conflict: section 2.3.3 allows it for relaying with loss of information. Action delayed gives `Retry` `wait` |
| RFC 3461 section 9.2 | the `smtp` diagnostic type | |
| RFC 6522 | multipart/report, including nested reports; the header of the returned message in the third part | obsoletes RFC 3462 |
| RFC 6533 | global-delivery-status | accepted; `utf-8` addresses decoded (`\x{HEX}`) |

## Where bounce departs from the text

- No RFC says which code wins when the class of the enhanced code differs
  from the reply code. bounce follows the sending MTAs (Postfix, Exim,
  Haraka): the reply code decides `Failure`, and the disagreement is
  reported.
- RFC 5321 section 4.5.3.1.10 asks clients to treat 552 for too many
  recipients as temporary. 5321bis drops that advice and Postfix does not
  apply it. bounce does not apply it either.
- RFC 3464 requires Reporting-MTA (section 3), Final-Recipient, Action and
  Status (section 2.3). A DSN without Reporting-MTA, a recipient group
  without Action or Status, and a group identified by Original-Recipient
  alone are accepted and listed in `DSN.Anomalies`, because Haraka,
  Mimecast and McAfee appliances send such reports and the recipient
  outcomes are still readable.
- RFC 3464 section 2.1.1 lets comments appear in field values. bounce
  removes a comment after an `rfc822` address or an MTA name and leaves
  other values as sent.
- When a reporting MTA joins a multiline reply into one Diagnostic-Code
  line, bounce splits it back into lines at each later occurrence of the
  same reply code, so differing enhanced codes still produce a conflict.

## Not implemented

Read receipts (RFC 8098) and abuse reports (RFC 5965) are recognized by
their report-type and return `ErrNotDSN`. MTSN (RFC 3886), X.400 address
types and decoding of RFC 2047 comments are out of scope.
