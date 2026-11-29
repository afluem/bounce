---
title: Classify replies in a delivery worker
weight: 1
description: Pass the SMTP stage, act on Retry, and store the evidence with each attempt.
---

A delivery worker sees one reply per command. Classify each reply with the
stage it answered:

```go
reply, err := bounce.ParseReply(text)
if err != nil {
	// The server sent something that is not an SMTP reply. Count it as a
	// protocol failure of this attempt and keep the raw text.
	return err
}
res := bounce.ClassifyReply(reply, bounce.StageRCPT)

switch res.Retry {
case bounce.RetryYes:
	scheduleRetry(msg)
case bounce.RetryNo:
	markFailed(msg, res)
case bounce.RetryUnknown:
	// The codes disagree, as in 550 4.2.2. Apply your own default, for
	// example one more attempt after a long delay.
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
| `StageDATA` | the DATA command itself (354 or an error) |
| `StageMessage` | end of data (the final dot) or BDAT LAST, in SMTP |
| `StageLMTPRecipient` | LMTP only: one of the per-recipient replies after end of data |
| `StageUnknown` | not known; nothing is assumed |

A value outside these constants is recorded in `Basis` with the rule
`unrecognized` and does not allow `consider`.

## What the stage changes

A reply to the greeting, EHLO or MAIL FROM arrives before any recipient is
named, so its `Suppression` is `no`. A 5xx at RCPT TO concerns that one
recipient; the transaction can continue with the others.

The reply after end of data covers every recipient the server accepted
(RFC 5321 section 4.1.1.4). A recipient-level code there, such as 5.1.1,
cannot be tied to one address, so it produces a `stage_category_mismatch`
conflict and `Suppression` `unknown`.

LMTP (RFC 2033 section 4.2) is different: after end of data it returns one
reply for each recipient it accepted, in the order of the RCPT commands.
Pair each reply with its recipient and classify it with
`StageLMTPRecipient`, which counts as recipient evidence in the same way
as `StageRCPT`.

With PIPELINING (RFC 2920), replies arrive in the order the commands were
sent. Match each reply to its command before choosing the stage.

## Store the evidence

Store `res.Basis` and `res.Conflicts` with the attempt. They record which
code and which rule produced the decision, which is what support needs when
a customer asks why a message was not delivered. `json.Marshal(res)`
produces a record you can keep as is.
