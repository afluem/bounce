---
title: Handle unknown results
weight: 3
description: What Category, Retry and Suppression unknown mean, and reasonable defaults.
---

bounce returns `unknown` when the codes do not support a specific answer.
It reports the gap instead of filling it with a guess.

## Category unknown

The reply has no enhanced code, an undefined one (X.0.0, X.5.0), or one
that is not in the IANA registry, such as Microsoft's 5.7.606 or Gmail's
4.7.40. The reply code still decides `Failure`:

```
550 Requested action not taken
  permanent unknown; retry no; suppression unknown
```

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
that decision.
