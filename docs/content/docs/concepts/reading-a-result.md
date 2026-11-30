---
title: Reading a result
weight: 1
description: Facts, Failure, Category, Basis and Conflicts, and the order in which bounce reads the codes.
---

The result for `550 4.2.2 Mailbox full` in reply to RCPT TO, as JSON:

```json
{
  "rules_version": 2,
  "facts": {
    "reply": { "code": 550, "status": "4.2.2", "lines": ["Mailbox full"] },
    "stage": "rcpt"
  },
  "failure": "permanent",
  "category": "mailbox_full",
  "basis": [
    { "source": "reply_code", "value": "550", "rule": "first-digit" },
    { "source": "enhanced_code", "value": "4.2.2", "rule": "x.2.full" },
    { "source": "stage", "value": "rcpt", "rule": "recipient-evaluated" }
  ],
  "conflicts": [
    { "kind": "class_mismatch", "detail": "reply code 550 has class 5, enhanced code 4.2.2 has class 4" }
  ],
  "retry": "unknown",
  "suppression": "no"
}
```

The JSON field names follow the Go types. They are not a versioned
contract yet.

## Facts

What the server sent and what you supplied: the reply code, the enhanced
status code of the first line, the text of each line, and the stage. For a
DSN recipient, also the Action and Status fields, the Final-Recipient
address, and the reply parsed from an `smtp` Diagnostic-Code. bounce does
not guess the stage.

## Failure

| Value | SMTP reply | DSN recipient |
|---|---|---|
| `none` | 2xx, 3xx | Action delivered, relayed or expanded |
| `temporary` | 4xx | Action delayed, or failed with a 4.x.x Status |
| `permanent` | 5xx | Action failed with a 5.x.x Status |
| `unknown` | does not occur for a parsed reply | unrecognized Action, or no usable Status or Diagnostic-Code |

The first digit of the reply code decides, as RFC 5321 section 4.2.1
specifies and as Postfix, Exim and Haraka do when they choose between
deferring and bouncing. An enhanced code does not override it.

## Category

The likely cause, from the subject and detail of the enhanced status code,
through the [categories table](../../reference/categories/). In a DSN, a
Status that is less specific in the same class (`5.0.0`) yields to the
enhanced code in the Diagnostic-Code. A detail that is not in the IANA
registry takes a provider rule when the provider documents it, such as
`microsoft.banned-sender` for 5.7.606, and otherwise the general category
of its subject when the subject has one (subjects 3, 4, 6 and 7), with
the rule `subject-only`. When the codes
do not support a specific cause, the category is `unknown`.

## Basis

The codes that decided `Failure` and `Category`, in the order bounce read
them. Each entry names its source (`reply_code`, `enhanced_code`, `stage`,
`dsn_action`, `dsn_status`, `dsn_diagnostic`) and a stable rule ID, so a
stored result can be traced back to the rule that produced it.
`rules_version` is the `RulesVersion` of the release that produced the
result; it grows whenever a release changes the result of any input.

## Conflicts

Disagreements between codes, recorded as found. A conflict sets `Retry` to
`unknown` and rules out `consider`.

| Kind | Example |
|---|---|
| `class_mismatch` | `550 4.2.2`; RFC 2034 section 4 requires the classes to agree |
| `line_status_mismatch` | a multiline reply with 5.1.1 on one line and 5.7.1 on another |
| `stage_category_mismatch` | 5.1.1 in reply to MAIL FROM, before any recipient was named |
| `action_status_mismatch` | Action delayed with Status 5.1.1; without a Status, Action delivered with a Diagnostic-Code of `550 5.1.1` |
| `status_diagnostic_mismatch` | Status 5.1.1 with a Diagnostic-Code of `452 4.2.2` or `550 5.7.1` |
