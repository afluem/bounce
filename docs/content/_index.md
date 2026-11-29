---
title: bounce
layout: hextra-home
description: Parse SMTP replies and delivery status notifications into explainable delivery results.
---

<section class="eg-hero not-prose">
<div>
<span class="eg-eyebrow">Open source - Go library - Apache-2.0</span>
<h1 class="eg-display">Return to sender,<br><em>with the reason.</em></h1>
<p class="eg-lead">bounce reads an SMTP reply or a delivery status notification and returns what the server said, what the codes most likely mean, and which codes support that reading. Retry and suppression come back as separate recommendations.</p>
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
<span class="eg-eyebrow">Three 550 replies</span>
<h2 class="eg-title">A permanent failure is not a bad address.</h2>
<p class="eg-lead">All three replies end the delivery attempt. Only the first one says the mailbox does not exist.</p>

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
    title="Codes kept as sent"
    subtitle="The reply code, the enhanced status code, the DSN fields and the stage you passed stay in the result next to the classification."
  >}}
  {{< hextra/feature-card
    title="Every answer has a basis"
    subtitle="Each result lists the codes it read, in order, with the rule that used them. There are no confidence scores."
  >}}
  {{< hextra/feature-card
    title="Disagreements are reported"
    subtitle="550 4.2.2, a delayed DSN with a 5.x.x Status, or a Status that contradicts its Diagnostic-Code each produce a named conflict."
  >}}
  {{< hextra/feature-card
    title="Narrow suppression"
    subtitle="Suppression is consider only for a permanent, conflict-free code saying the mailbox or domain does not exist. Policy blocks, full mailboxes and size limits do not qualify."
  >}}
  {{< hextra/feature-card
    title="One result per recipient"
    subtitle="A DSN that reports failed, delayed and delivered recipients gives one result for each of them."
  >}}
  {{< hextra/feature-card
    title="Bounded parsing"
    subtitle="Replies, MIME depth, parts, recipients and fields have fixed limits. The package opens no connections, reads no files, writes no logs and imports only the standard library."
  >}}
{{< /hextra/feature-grid >}}

<div class="hx:mt-16"></div>

<div class="hx:w-full">

{{< cards cols="3" >}}
  {{< card link="docs/quickstart" title="Quickstart" icon="lightning-bolt" subtitle="Classify a reply and a DSN." >}}
  {{< card link="docs/concepts/retry-and-suppression" title="Retry and suppression" icon="shield-check" subtitle="When a failure is evidence against the address." >}}
  {{< card link="docs/reference/categories" title="Categories" icon="book-open" subtitle="Each category, its codes and the next step." >}}
{{< /cards >}}

</div>
