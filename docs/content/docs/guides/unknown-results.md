---
title: Handle unknown results
weight: 3
description: What Category unknown, Retry unknown and Suppression unknown mean, and sensible defaults.
---

`unknown` is a result, not an error: the evidence available to bounce does
not support a specific answer. It is returned instead of a guess.

## Category unknown

The reply has no enhanced code, an undefined one (X.0.0, X.5.0), or one
that is not in the IANA registry, such as Microsoft's 5.7.606 or Gmail's
4.7.40. `Failure` is still decided by the reply code.

```
550 Requested action not taken
  permanent unknown; retry no; suppression unknown
```

bounce does not match diagnostic text yet, so `550 User unknown` is also
`unknown`. If your traffic depends on such replies, keep your own narrow
rules after bounce, and only for texts you have seen.

## Retry unknown

A conflict, or a DSN that gave up on a transient condition. A common
default is one more attempt after a long delay, then failure.

## Suppression unknown

Never treat it as `consider`. Count repeated `unknown` failures for the
same address over time, and decide with that history.
