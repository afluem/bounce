<img alt="Afluem" src="https://raw.githubusercontent.com/afluem/design-system/main/packages/brand/assets/mark.svg" width="48" height="48">

# bounce

Parse SMTP replies and delivery status notifications into explainable delivery results.

bounce is a Go library that reads an SMTP reply or a DSN (RFC 3464) and says
whether the failure is temporary, what caused it, and whether the evidence
supports suppressing the recipient, with the codes behind each answer.

[Documentation](https://afluem.github.io/bounce/) |
[Quickstart](https://afluem.github.io/bounce/docs/quickstart/) |
[Go API](https://pkg.go.dev/github.com/afluem/bounce)

## Install

```
go get github.com/afluem/bounce
```

Go 1.26 or later. No dependencies outside the standard library.

## Use

```go
res, err := bounce.Classify("550 5.1.1 User unknown")
if err != nil {
	return err // not an SMTP reply
}
fmt.Println(res.Failure, res.Category, res.Retry, res.Suppression)
// permanent recipient_unknown no consider
```

A DSN carries one outcome per recipient:

```go
dsn, err := bounce.ParseDSN(r)
if err != nil {
	return err
}
for _, rcpt := range dsn.Recipients {
	res := rcpt.Classify()
	fmt.Println(rcpt.FinalRecipient.Address, res.Failure, res.Suppression)
}
```

`consider` is rare on purpose: a policy block, a blocklisted IP or a full
mailbox ends the attempt while the address stays valid.

## Learn more

- [Reading a result](https://afluem.github.io/bounce/docs/concepts/reading-a-result/):
  failure, category, retry and the evidence.
- [Retry and suppression](https://afluem.github.io/bounce/docs/concepts/retry-and-suppression/):
  when a result supports `consider`.
- [Processing DSNs](https://afluem.github.io/bounce/docs/guides/processing-dsns/):
  recipients, headers, anomalies and limits.
- [Categories](https://afluem.github.io/bounce/docs/reference/categories/).

## License

Apache-2.0.
