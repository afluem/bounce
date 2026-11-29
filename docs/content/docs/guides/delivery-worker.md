---
title: Classify replies in a delivery worker
weight: 1
description: Pass the SMTP stage, act on Retry, and keep the evidence with the attempt.
---

A delivery worker sees the reply to each command. Classify it with the
stage the reply answered:

```go
reply, err := bounce.ParseReply(text)
if err != nil {
	// The server sent something that is not an SMTP reply. Treat it as a
	// protocol failure of this attempt and keep the raw text for debugging.
	return err
}
res := bounce.ClassifyReply(reply, bounce.StageRCPT)

switch res.Retry {
case bounce.RetryYes:
	scheduleRetry(msg)
case bounce.RetryNo:
	markFailed(msg, res)
case bounce.RetryUnknown:
	// Conflicting evidence, such as 550 4.2.2. Apply your own default,
	// for example one more attempt with a long delay.
	markForReview(msg, res)
}
if res.Suppression == bounce.SuppressionConsider {
	recordSuppressionCandidate(rcpt, res) // your policy decides
}
```

## Stages

| Stage | Reply to |
|---|---|
| `StageConnect` | the greeting |
| `StageHELO` | HELO, EHLO, STARTTLS or AUTH |
| `StageMAIL` | MAIL FROM |
| `StageRCPT` | RCPT TO |
| `StageDATA` | DATA itself (354 or an error) |
| `StageMessage` | the reply after the final dot or BDAT LAST |
| `StageUnknown` | you do not know; nothing is assumed |

Any other value is recorded in `Basis` with the rule `unrecognized` and
never allows `consider`.

A reply at connect, HELO or MAIL cannot be about a recipient, so its
`Suppression` is `no`. A recipient-level code after DATA applies to every
recipient of the transaction and gives a `stage_category_mismatch`
conflict, with `Suppression` `unknown`.

## Keep the evidence

Store `res.Basis` and `res.Conflicts` with the attempt. They say which code
and which rule produced the decision, which is what you need when a
classification is questioned later. `json.Marshal(res)` gives a usable
record.
