---
title: bounce
layout: hextra-home
description: Parse SMTP replies and delivery status notifications into explainable delivery results.
---

<section class="eg-hero not-prose">
<div>
<span class="eg-eyebrow">Open source - Go library - Apache-2.0</span>
<h1 class="eg-display">Return to sender,<br><em>with the reason.</em></h1>
<p class="eg-lead">bounce turns an SMTP reply or a delivery status notification into evidence: temporary or permanent, the likely cause, what decided it, and what contradicts it. Retry and suppression come back as separate, conservative recommendations.</p>
<div class="eg-actions">
<a class="eg-button eg-button--primary" href="docs/quickstart/">Quickstart</a>
<a class="eg-button" href="https://github.com/ehloguild/bounce">View on GitHub</a>
</div>
{{< install command="go get github.com/ehloguild/bounce" >}}
</div>
<div class="eg-hero-object">
{{< stamp port="5.1.1" caption="Status" name="bounce" size="lg" >}}
{{< postmark top="EHLO GUILD" bottom="RETURNED" day="550" year="5.1.1" wide="true" >}}
</div>
</section>

<section class="eg-section not-prose">
<span class="eg-eyebrow">Three answers, kept apart</span>
<h2 class="eg-title">A permanent failure is not a bad address.</h2>
<p class="eg-lead">The same first digit, three different decisions. Only one of these replies is evidence against the recipient.</p>

{{< receipt title="Classify" target="RCPT TO" >}}
550 5.1.1 The email account that you tried to reach does not exist.
  <span class="eg-fail">permanent</span> recipient_unknown <span class="eg-dim">from enhanced code 5.1.1</span>
  retry no; suppression <span class="eg-fail">consider</span>

550 5.7.1 Message rejected due to policy
  <span class="eg-fail">permanent</span> policy <span class="eg-dim">from enhanced code 5.7.1</span>
  retry no; suppression <span class="eg-ok">no</span>

550 4.2.2 Mailbox full
  <span class="eg-fail">permanent</span> mailbox_full <span class="eg-dim">from enhanced code 4.2.2</span>
  <span class="eg-warn">conflict class_mismatch</span>; retry unknown; suppression <span class="eg-ok">no</span>
{{< /receipt >}}

</section>

<div class="hx:mt-16"></div>

{{< hextra/feature-grid >}}
  {{< hextra/feature-card
    title="Facts, then interpretation"
    subtitle="The reply code, the enhanced status code, the DSN fields and the stage are kept as sent. The classification and the recommendations sit beside them, never in place of them."
  >}}
  {{< hextra/feature-card
    title="Evidence for every answer"
    subtitle="Each result lists the evidence that decided it, in order, with a stable rule ID. No confidence scores: an answer either has a basis or is unknown."
  >}}
  {{< hextra/feature-card
    title="Contradictions are kept"
    subtitle="550 4.2.2, a delayed DSN with a 5.x.x Status, a Status that disagrees with its Diagnostic-Code: each is reported as a conflict instead of being resolved silently."
  >}}
  {{< hextra/feature-card
    title="Conservative suppression"
    subtitle="Suppression is consider only for a permanent, conflict-free code that says the address or domain does not exist. Policy, reputation, size and full mailboxes never qualify."
  >}}
  {{< hextra/feature-card
    title="One DSN, many outcomes"
    subtitle="ParseDSN returns one result per recipient, so failed, delayed and delivered recipients in the same report are each classified on their own."
  >}}
  {{< hextra/feature-card
    title="Safe with hostile input"
    subtitle="Bounded replies, MIME depth, parts, recipients and fields. Reading stops at the delivery-status part. No network, no files, no logs, no dependencies outside the standard library."
  >}}
{{< /hextra/feature-grid >}}

<div class="hx:mt-16"></div>

<div class="hx:w-full">

{{< cards cols="3" >}}
  {{< card link="docs/quickstart" title="Quickstart" icon="lightning-bolt" subtitle="Classify your first reply in five minutes." >}}
  {{< card link="docs/concepts/retry-and-suppression" title="Retry and suppression" icon="shield-check" subtitle="Why a permanent failure does not justify suppression." >}}
  {{< card link="docs/reference/categories" title="Categories reference" icon="book-open" subtitle="Every category, its codes and what to do." >}}
{{< /cards >}}

</div>
