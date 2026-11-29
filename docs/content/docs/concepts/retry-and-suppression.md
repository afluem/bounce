---
title: Retry and suppression
weight: 2
description: Why a permanent failure is not enough to stop mailing an address, and when each recommendation is unknown.
---

`Retry` is about this message. `Suppression` is about the address. Neither
one follows from the first digit alone:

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

- `yes`: a temporary failure with no conflict.
- `no`: a permanent failure with no conflict.
- `unknown`: a conflict, an unknown Failure, or a DSN recipient with Action
  failed and a 4.x.x Status: the reporting MTA stopped retrying a
  transient condition, usually at the end of its queue lifetime.

For a DSN recipient with Action delayed, `Retry` is `yes` because the
reporting MTA keeps trying until Will-Retry-Until. Resending from your side
would create a duplicate.

## Suppression

Whether the codes are evidence that the address cannot receive mail. bounce
reports it; your policy acts on it.

`consider` needs all three:

- a permanent failure with no conflict;
- a code saying the mailbox or the domain does not exist: X.1.1, X.1.3,
  X.1.6, X.1.10, or reply code 556 without a usable enhanced code;
- a point where the recipient was evaluated: RCPT TO, an LMTP
  per-recipient reply, an unknown stage, or a DSN recipient with Action
  failed.

`no` means the codes point somewhere other than the address: policy,
reputation, content, size, rate, sender authentication or a full mailbox.
`unknown` means they do not say.

{{< callout type="warning" >}}
Suppressing on policy or reputation blocks stops mail to valid addresses. Microsoft documents 5.7.606 to 5.7.649 as a ban on the sending IP that is lifted by requesting delisting; the recipient is not involved.
{{< /callout >}}

## Codes with more than one documented meaning

Some providers use the same enhanced code for different conditions. bounce
picks recommendations that stay safe under either reading:

- Gmail returns `550 5.2.1` for an inactive account and also for a
  per-recipient rate limit: `mailbox_disabled`, suppression `unknown`.
- Microsoft uses `5.2.2` for a sender over its submission quota, while RFC
  3463 defines X.2.2 as a full mailbox: `mailbox_full`, suppression `no`.
- Microsoft uses `5.4.1` for a relay misconfiguration and also for a
  recipient that does not exist: `server`, suppression `unknown`.

A production policy usually adds what bounce cannot see: how many times an
address has failed, over what period, and whether it ever accepted mail.
