---
title: Introduction
weight: 1
description: What bounce is, who it is for, and what it deliberately does not do.
---

bounce reads the two ways a delivery failure reaches a sender, and says what
they mean:

- an SMTP reply during your own transaction, such as `550 5.1.1 User
  unknown` to RCPT TO;
- a delivery status notification (DSN, RFC 3464) sent back later by a relay
  or the recipient's server, often with several recipients and mixed
  outcomes.

For each outcome it returns three layers that are often collapsed into one
"hard bounce" boolean:

| Question | Field |
|---|---|
| What did the server send? | `Facts`: reply code, enhanced code, text, DSN Action and Status, stage |
| Did the attempt fail, and how? | `Failure`: `none`, `temporary`, `permanent`, `unknown` |
| What is the likely cause? | `Category`, with the evidence in `Basis` and contradictions in `Conflicts` |
| Should this message be tried again? | `Retry`: `yes`, `no`, `unknown` |
| Is there evidence against the recipient address? | `Suppression`: `consider`, `no`, `unknown` |

## Who it is for

Engineers building delivery workers, relays, MTAs, transactional email
platforms, suppression systems and deliverability or observability tools,
who need a decision they can explain and test.

## What it does not do

{{< callout type="info" >}}
bounce classifies; it never retries, suppresses, sends mail or makes a network call.
{{< /callout >}}

It does not match diagnostic text and has no provider-specific rules yet, so
a reply that carries its meaning only in text (`550 User unknown`) is
`unknown`. It does not parse plain-text bounces that are not RFC 3464
reports, ESP webhook payloads, or message disposition notifications.

{{< cards >}}
  {{< card link="quickstart" title="Quickstart" icon="lightning-bolt" subtitle="Your first classification." >}}
  {{< card link="concepts/reading-a-result" title="Reading a result" icon="academic-cap" subtitle="Facts, classification and recommendations." >}}
{{< /cards >}}
