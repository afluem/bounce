---
title: Quickstart
weight: 2
description: Install bounce and classify an SMTP reply and a DSN.
---

{{% steps %}}

### Install

```bash
go get github.com/ehloguild/bounce
```

Go 1.26 or later. bounce has no dependencies outside the standard library.

### Classify a reply

```go
res, err := bounce.Classify("550 5.1.1 The email account that you tried to reach does not exist.")
if err != nil {
	return err // not a syntactically valid SMTP reply
}
fmt.Println(res)
// permanent recipient_unknown from enhanced code 5.1.1; retry no; suppression consider
```

`err` is set only when the input is not an SMTP reply. An unfamiliar code is
a valid reply with `Category` `unknown`, not an error.

### Say which command it answered

The same reply means different things at different stages. When you know
it, pass it:

```go
reply, err := bounce.ParseReply(text)
if err != nil {
	return err
}
res := bounce.ClassifyReply(reply, bounce.StageRCPT)
```

`550 5.1.1` at MAIL FROM cannot be about the recipient, so it gives
`suppression no` and a `stage_category_mismatch` conflict.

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

For a DSN with three recipients:

```
bob@example.net failed permanent recipient_unknown from DSN status 5.1.1; retry no; suppression consider
carol@example.org delayed temporary server from DSN status 4.4.1; retry yes; suppression unknown
dave@example.org delivered none (action delivered)
```

### Act on it

`Retry` and `Suppression` are recommendations. Your policy decides; see
[Retry and suppression](../concepts/retry-and-suppression/).

{{% /steps %}}
