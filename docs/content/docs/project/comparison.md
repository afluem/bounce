---
title: Comparison
weight: 2
description: How other bounce libraries and MTAs handle the same replies, checked against their source.
---

Checked against source code on 2026-11-29.

| Tool | Model | Evidence exposed | `550 4.2.2` |
|---|---|---|---|
| bounce | Failure, Category, Retry, Suppression | Basis and Conflicts | permanent, mailbox_full, class_mismatch conflict |
| Sisimai (Go port v5.8.0) | 34 reasons; hard or soft by reason | no record of the deciding rule | the enhanced code wins and the reply code is cleared |
| Postfix 3.12 | defer or bounce by the status class | raw reply in Diagnostic-Code | Status rewritten to 5.0.0 |
| Exim 4.101 | fail or defer by the first digit of the reply code | Diagnostic-Code only | Status always 5.0.0 |
| emersion/go-smtp v0.26.0 | `SMTPError`, `Temporary()` from the reply code | raw fields | no class check |
| listmonk | any 5.x.x except 5.6.x is a hard bounce | none | hard bounce |

Sisimai carries about 1,300 lines of provider-specific patterns; bounce
carries none yet. If you need that coverage now, Sisimai is the better fit.
bounce trades coverage for a small rule set and a recorded basis for every
answer.
