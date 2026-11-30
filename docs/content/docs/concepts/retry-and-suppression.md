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

Whether the sender should attempt the same message again.

- `yes`: a temporary failure with no conflict.
- `no`: a permanent failure with no conflict.
- `unknown`: a conflict, an unknown Failure, or a DSN recipient with Action
  failed and a 4.x.x Status: the reporting MTA stopped retrying a
  transient condition, usually at the end of its queue lifetime.
- `wait`: a DSN recipient with Action delayed. The reporting MTA keeps
  trying until Will-Retry-Until, and sending again would duplicate the
  message. A later DSN, or none, reports the outcome.

`Retry` says whether to try again, not when. RFC 5321 section 4.5.4.1 asks
the sender to wait before retrying a destination: "the retry interval
SHOULD be at least 30 minutes", and "the give-up time generally needs to
be at least 4-5 days".

## Suppression

Whether the codes are evidence that the address cannot receive mail. bounce
reports it; your policy acts on it.

`consider` needs all three:

- a permanent failure with no conflict;
- a code saying the mailbox or the domain does not exist: X.1.1, X.1.3,
  X.1.6, X.1.10, or reply code 556 without a usable enhanced code; or that
  the mailbox or its domain changed owner: X.7.17, X.7.18 (RFC 7293);
- a point where the recipient was evaluated: RCPT TO, an LMTP
  per-recipient reply, an unknown stage, or a DSN recipient with Action
  failed.

`no` means the codes point somewhere other than the address: policy,
reputation, content, size, rate, sender authentication or a full mailbox.
`unknown` means they do not say.

Microsoft documents its own enhanced codes outside the IANA registry, and
bounce has provider rules for the ones that point away from the recipient:
a banned sender or sending IP (5.7.501-503, 5.7.511, 5.7.606-649, 5.7.705,
5.7.708, 5.7.750, 5.7.800), a temporary restriction (4.7.500-699,
4.7.850-899), a sending limit (5.7.508, 5.7.232, 5.7.233, 5.7.236), and
sender authentication (5.7.57, 5.7.367, 5.7.509, and Outlook.com's
5.7.515). They give `no`. 5.7.504 and 5.7.505 say the recipient is not
valid; no provider rule can give `consider`, so they stay `unknown`.

> [!WARNING]
> Suppressing on policy or reputation blocks stops mail to valid addresses. Microsoft documents 5.7.606 to 5.7.649 as a ban on the sending IP that is lifted by requesting delisting; the recipient is not involved.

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
