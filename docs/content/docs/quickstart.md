---
title: Quickstart
weight: 2
description: Install bounce, classify an SMTP reply, and parse a DSN.
---

{{% steps %}}

### Install

```bash
go get github.com/ehloguild/bounce
```

Go 1.26 or later. There are no dependencies outside the standard library.

### Classify a reply

```go
res, err := bounce.Classify("550 5.1.1 The email account that you tried to reach does not exist.")
if err != nil {
	return err // the input is not an SMTP reply
}
fmt.Println(res)
// permanent recipient_unknown from enhanced code 5.1.1; retry no; suppression consider
```

`err` is set only when the input does not follow the reply syntax of RFC
5321 section 4.2. A valid reply with a code bounce has no rule for comes
back with `Category` `unknown` and no error.

### Pass the stage

The same code means different things depending on the command it answered.
When you know the command, pass it:

```go
reply, err := bounce.ParseReply(text)
if err != nil {
	return err
}
res := bounce.ClassifyReply(reply, bounce.StageRCPT)
```

A `550 5.1.1` in reply to MAIL FROM arrives before any recipient was named,
so it gives `suppression no` and a `stage_category_mismatch` conflict.

### Parse a DSN

```go
dsn, err := bounce.ParseDSN(msg) // an io.Reader over the whole message
if err != nil {
	return err // ErrNotDSN, ErrMalformedDSN, ErrTooLarge, or the reader's error
}
for _, rcpt := range dsn.Recipients {
	fmt.Println(rcpt.FinalRecipient.Address, rcpt.Action, rcpt.Classify())
}
```

For a DSN that reports three recipients:

```
bob@example.net failed permanent recipient_unknown from DSN status 5.1.1; retry no; suppression consider
carol@example.org delayed temporary server from DSN status 4.4.1; retry yes; suppression unknown
dave@example.org delivered none (action delivered)
```

### Decide what to do

`Retry` and `Suppression` are recommendations for your own policy. See
[Retry and suppression](../concepts/retry-and-suppression/).

{{% /steps %}}
