---
title: Security
weight: 3
description: How to report a vulnerability and what is in scope.
---

Please report vulnerabilities privately: open the repository's Security
tab on GitHub and choose Report a vulnerability. A private report lets a
fix ship before the details are public.

In scope:

- a panic, or memory or CPU use beyond the [documented
  limits](../../concepts/limits/), on any input;
- reading the returned message of a DSN past its header, or past
  `MaxOriginalHeaderBytes` of it, beyond buffer read-ahead;
- a network call, file access or log write by the package;
- a `consider` result outside the documented conditions;
- an error message that includes input content.

Escaping server text for logs and terminals, and retaining results that
contain addresses, are the caller's responsibility.

The full policy is in
[SECURITY.md](https://github.com/afluem/bounce/blob/main/.github/SECURITY.md).
