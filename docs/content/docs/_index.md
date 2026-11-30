---
title: Introduction
weight: 1
description: What bounce reads, what it returns, and where its job ends.
---

A sender learns about a failed delivery in one of two ways:

- a reply during its own SMTP transaction, such as `550 5.1.1` to
  RCPT TO;
- a delivery status notification (DSN, RFC 3464) that a relay or the
  recipient's MTA sends back to the reverse-path later, often covering
  several recipients with different outcomes.

bounce parses both and returns, for each outcome:

| Question | Field |
|---|---|
| What did the server send? | `Facts`: reply code, enhanced code, text, DSN Action and Status, stage |
| Did the attempt fail, and is it temporary? | `Failure`: `none`, `temporary`, `permanent`, `unknown` |
| What is the likely cause? | `Category`, with the codes in `Basis` and any disagreement in `Conflicts` |
| Should the sender attempt this message again? | `Retry`: `yes`, `no`, `unknown`, or `wait` for a delayed DSN recipient |
| Is the address itself in doubt? | `Suppression`: `consider`, `no`, `unknown` |

Many systems collapse these into a single "hard bounce" flag. Keeping them
apart is what lets a policy block end one message without removing a valid
recipient from every future mailing.

## Who it is for

People who build delivery workers, relays, MTAs, transactional sending
platforms, suppression systems or deliverability tooling, and need a
decision they can explain and test.

## Where its job ends

> [!NOTE]
> bounce classifies. It does not retry, suppress, send mail or open network connections.

It reads codes, not diagnostic text. Its only provider rules cover
enhanced codes that Microsoft documents outside the IANA registry. A reply
that carries its meaning only in text, such as `550 User unknown`,
classifies as `unknown`. Plain-text bounces, ESP webhook payloads
and read receipts (RFC 8098) are out of scope.

{{< cards >}}
  {{< card link="quickstart" title="Quickstart" icon="lightning-bolt" subtitle="Classify a reply and a DSN." >}}
  {{< card link="concepts/reading-a-result" title="Reading a result" icon="academic-cap" subtitle="Facts, classification and recommendations." >}}
{{< /cards >}}
