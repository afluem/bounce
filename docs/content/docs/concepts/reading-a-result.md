---
title: Reading a result
weight: 1
description: Facts, Failure, Category, Basis and Conflicts, and the order in which evidence is read.
---

A `Result` for `550 4.2.2 Mailbox full` at RCPT, as JSON:

```json
{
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

The JSON field names follow the Go types and are not yet a versioned
contract.

## Facts

What was observed, as sent: the reply code, the enhanced status code of the
first line, the text of each line, and the stage you supplied. For a DSN
recipient: the Action and Status fields, the Final-Recipient address, and
the reply parsed from an `smtp` Diagnostic-Code. bounce never infers a
stage.

## Failure

| Value | SMTP reply | DSN recipient |
|---|---|---|
| `none` | 2xx, 3xx | Action delivered, relayed, expanded |
| `temporary` | 4xx | Action delayed, or failed with a 4.x.x Status |
| `permanent` | 5xx | Action failed with a 5.x.x Status |
| `unknown` | never for a parsed reply | Action not recognized, or no usable Status or Diagnostic-Code |

The reply code's first digit decides, as RFC 5321 section 4.2.1 and the
Postfix, Exim and Haraka delivery code do. An enhanced code never overrides
it.

## Category

The likely cause, from the enhanced status code's subject and detail
through the [categories table](../../reference/categories/). In a DSN, a
Status that is less specific in the same class (`5.0.0`) gives way to the
enhanced code in Diagnostic-Code. `unknown` means the evidence does not
support a specific cause; it is a result, not an error.

## Basis

The evidence that decided `Failure` and `Category`, in the order it was
read, each with a source (`reply_code`, `enhanced_code`, `stage`,
`dsn_action`, `dsn_status`, `dsn_diagnostic`) and a stable rule ID.

## Conflicts

Contradictions that were kept instead of resolved. Any conflict makes
`Retry` `unknown` and prevents `Suppression` `consider`.

| Kind | Example |
|---|---|
| `class_mismatch` | `550 4.2.2`: RFC 2034 requires the classes to agree |
| `line_status_mismatch` | a multiline reply with 5.1.1 on one line and 5.7.1 on another |
| `stage_category_mismatch` | 5.1.1 at MAIL FROM, before any recipient was given |
| `action_status_mismatch` | Action delayed with Status 5.1.1 |
| `status_diagnostic_mismatch` | Status 5.1.1 with a `452 4.2.2` or a `550 5.7.1` Diagnostic-Code |
