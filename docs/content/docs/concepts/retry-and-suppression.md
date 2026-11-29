---
title: Retry and suppression
weight: 2
description: Why a permanent failure does not justify suppression, and when each recommendation is unknown.
---

`Retry` and `Suppression` answer different questions, and neither is
derived from "the reply starts with 5".

| Reply | Failure | Category | Retry | Suppression |
|---|---|---|---|---|
| `550 5.1.1 User unknown` | permanent | recipient_unknown | no | consider |
| `451 4.7.1 Try again later` | temporary | policy | yes | no |
| `550 5.7.1 Message rejected due to policy` | permanent | policy | no | no |
| `552 5.3.4 Message too large` | permanent | message_too_large | no | no |
| `550 Requested action not taken` | permanent | unknown | no | unknown |
| `550 4.2.2 Mailbox full` | permanent | mailbox_full | unknown | no |

## Retry

Whether another attempt of the same message is appropriate.

- `yes`: a temporary failure without conflicts.
- `no`: a permanent failure without conflicts.
- `unknown`: any conflict; a DSN recipient with Action failed and a 4.x.x
  Status (the reporting MTA gave up on a transient condition); an unknown
  Failure.

For a DSN recipient with Action delayed, `Retry` is `yes` because the
reporting MTA is still retrying until Will-Retry-Until. It does not ask you
to resend.

## Suppression

Whether the evidence supports considering the recipient for suppression
from future messages. bounce never suppresses; your policy decides.

`consider` requires all of:

- a permanent failure without conflicts;
- a code that says the address or its domain does not exist: X.1.1, X.1.3,
  X.1.6, X.1.10, or reply code 556 without a usable enhanced code;
- a stage where the recipient was evaluated: RCPT, an unknown stage, or a
  DSN recipient with Action failed.

`no` means the evidence points away from the recipient: policy,
reputation, content, size, rate, sender authentication or a full mailbox.
`unknown` means it does not say.

{{< callout type="warning" >}}
Suppressing on policy or reputation blocks removes valid addresses. Microsoft documents 5.7.606 to 5.7.649 as bans on the sending IP, and SendGrid, Mailgun, Bird and Postmark warn against suppressing on blocks.
{{< /callout >}}

## Codes that providers reuse

Some enhanced codes carry different meanings at different providers. The
recommendations are chosen so that the misreading is harmless:

- Gmail documents `550 5.2.1` both for an inactive account and for a
  per-recipient rate limit: `mailbox_disabled`, suppression `unknown`.
- Microsoft documents `5.2.2` for a sender over its submission quota, while
  RFC 3463 defines X.2.2 as mailbox full: `mailbox_full`, suppression `no`.
- Microsoft documents `5.4.1` both for a relay misconfiguration and for a
  nonexistent recipient: `server`, suppression `unknown`.

A production policy usually adds what bounce cannot see: how many times an
address failed, over what period, and whether it ever accepted mail.
