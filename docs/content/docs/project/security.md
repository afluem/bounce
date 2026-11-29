---
title: Security
weight: 3
description: How to report a vulnerability and what is in scope.
---

Report vulnerabilities privately through GitHub: open the repository's
Security tab and choose Report a vulnerability. Do not open a public issue.

In scope: a panic or resource use beyond the [documented
limits](../../concepts/limits/) on any input; reading past the
delivery-status part of a DSN beyond buffer read-ahead; any network call, file access or log write
by the package; a `consider` result outside the documented conditions; an
error message that includes input content.

Out of scope: escaping server text for logs and terminals, and retention of
results that contain addresses. Both are the caller's responsibility.

The full policy is in
[SECURITY.md](https://github.com/ehloguild/bounce/blob/main/.github/SECURITY.md).
