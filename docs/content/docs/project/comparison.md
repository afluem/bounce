---
title: Comparison
weight: 2
description: How other bounce libraries and MTAs model the same failures, checked against their source.
---

Checked against source on 2026-11-29.

| Tool | Model | Evidence exposed | `550 4.2.2` |
|---|---|---|---|
| bounce | Failure, Category, Retry, Suppression | Basis and Conflicts | permanent, mailbox_full, class_mismatch conflict |
| Sisimai (Go port v5.8.0) | 34 reasons, hard or soft by reason | no record of the deciding rule | enhanced code wins, reply code cleared |
| Postfix 3.12 | defer or bounce by the status class | raw reply in Diagnostic-Code | Status rewritten to 5.0.0 |
| Exim 4.101 | fail or defer by the reply code's first digit | Diagnostic-Code only | Status always 5.0.0 |
| emersion/go-smtp v0.26.0 | `SMTPError` with `Temporary()` from the reply code | raw fields | no class check |
| listmonk | any 5.x.x except 5.6.x is hard | none | hard bounce |

Sisimai covers far more provider-specific text than bounce. If you need
that coverage today and accept its trade-offs, use it; bounce aims to be
smaller and to show its evidence.
