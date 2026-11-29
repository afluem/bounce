---
title: Go API
weight: 2
description: The exported functions, types, errors and limits of package bounce.
---

The package documentation, with runnable examples, is on
[pkg.go.dev](https://pkg.go.dev/github.com/afluem/bounce). This page is
a summary.

## Functions

| Function | Returns |
|---|---|
| `Classify(reply string) (Result, error)` | `ParseReply`, then `ClassifyReply` with `StageUnknown` |
| `ParseReply(s string) (Reply, error)` | a parsed SMTP reply |
| `NewReply(code int, text string) (Reply, error)` | a reply built from the code and text an SMTP client library reports |
| `ClassifyReply(r Reply, stage Stage) Result` | the classification of one reply |
| `ParseDSN(r io.Reader) (*DSN, error)` | the per-message and per-recipient fields of a DSN |
| `Recipient.Classify() Result` | the classification of one DSN recipient |
| `ParseStatus(s string) (Status, error)` | an enhanced status code such as 5.1.1 |

## Errors

| Error | Returned by | Meaning |
|---|---|---|
| `ErrMalformedReply` | `ParseReply`, `Classify` | not an SMTP reply (RFC 5321 section 4.2) |
| `ErrMalformedStatus` | `ParseStatus` | not class.subject.detail |
| `ErrNotDSN` | `ParseDSN` | no delivery-status part, or a report of another type |
| `ErrMalformedDSN` | `ParseDSN` | MIME structure or fields cannot be parsed |
| `ErrTooLarge` | `ParseReply`, `Classify`, `ParseDSN` | over a [documented limit](../../concepts/limits/) |

Each error names the line or part that failed; compare with `errors.Is`.
An error from the `io.Reader` passed to `ParseDSN` is returned as is.

## Types

- `Result`: `Facts`, `Failure`, `Category`, `Basis []Evidence`,
  `Conflicts []Conflict`, `Retry`, `Suppression`. `String()` gives a
  one-line summary.
- `Facts`: `Reply`, `Stage`, and for a DSN recipient `Action`, `Status`
  and `Recipient`.
- `Evidence`: `Source`, `Value`, `Rule`. `Conflict`: `Kind`, `Detail`.
- `Reply`: `Code`, `Status`, `Lines`; `Text()` joins the lines and
  `String()` gives the single-line form.
- `Status`: `Class()`, `Subject()`, `Detail()`, `Registered()`, `Title()`;
  text-marshals as `5.1.1`. `RegistryUpdated` names the IANA registry
  revision.
- `DSN`, `Recipient`, `Address`, `MTA`, `Diagnostic`, `Field`, `Action`.
  `DSN.Header` and `DSN.OriginalHeader` are `mail.Header` values: the
  header of the notification and of the returned message.
  `DSN.Anomalies []Anomaly` lists the deviations from RFC 3464 that were
  tolerated; `Anomaly` has `Kind` (an `AnomalyKind`) and `Detail`.
- `Stage`, `Failure`, `Category`, `Retry`, `Suppression`, `Source`,
  `ConflictKind`: string types. The value of each constant is also its
  JSON and `%v` form.

The API may change before v1.0.
