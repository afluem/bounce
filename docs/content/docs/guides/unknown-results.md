---
title: Handle unknown results
weight: 3
description: What Category, Retry and Suppression unknown mean, and reasonable defaults.
---

bounce returns `unknown` when the codes do not support a specific answer.
It reports the gap instead of filling it with a guess.

## Category unknown

The reply has no enhanced code, an undefined one (X.0.0, X.5.0), or one
whose detail is not in the IANA registry under a subject that has no
general category (0, 1, 2 and 5), such as 5.1.99. The reply code still
decides `Failure`:

```
550 Requested action not taken
  permanent unknown; retry no; suppression unknown
```

An unregistered detail that Microsoft documents, such as 5.7.606 for a
banned sending IP, takes a provider rule (`microsoft.banned-sender` in
`Basis`) and `Suppression` `no`. Any other unregistered detail under
subjects 3, 4, 6 and 7 is classified by its subject, as RFC 3463 section 2
asks: Gmail's 4.7.40 is `policy`, with the rule `subject-only` in `Basis`
and `Suppression` `unknown`. The category is the general one for the
subject; the provider's documentation says what the detail means.

bounce does not read diagnostic text yet, so `550 User unknown` is also
`unknown`. If your traffic depends on replies like that, a narrow rule of
your own, applied after bounce and limited to texts you have seen from a
known server, keeps the risk contained.

## Retry unknown

The codes disagree, or a DSN reports that the remote MTA stopped retrying
a transient condition. A common default is one more attempt after a long
delay, then a final failure.

## Suppression unknown

The codes say nothing reliable about the address. Treating `unknown` as
`consider` would suppress addresses that may be valid. Counting repeated
`unknown` failures for the same address over time gives a better basis for
that decision, with one condition: count only results whose `Category` is
`unknown`, `recipient_unknown`, `mailbox_disabled`, `domain_unknown` or
`routing`. A ban on your sending IP, a policy block or an authentication
failure also repeats for every address while it lasts, and counting those
would suppress valid recipients.
