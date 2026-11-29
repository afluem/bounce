# Security policy

## Reporting a vulnerability

Please report vulnerabilities privately through GitHub: open the
repository's **Security** tab and choose **Report a vulnerability**. A
private report lets a fix ship before the details are public.

Include the module version, the input that triggers the problem, and what
it causes.

This is a volunteer project with no guaranteed response time. Reports are
handled as soon as a maintainer can, and fixes are released before details
are published.

## Supported versions

Only the latest release receives fixes.

## Scope

bounce parses every reply and DSN as untrusted input. In scope:

- a panic, or memory or CPU use beyond the documented limits
  (`MaxReplyBytes`, `MaxReplyLines`, `MaxDSNBytes`, `MaxMIMEDepth`,
  `MaxMIMEParts`, `MaxRecipients`, `MaxFieldBytes`, `MaxFields`,
  `MaxOriginalHeaderBytes`), on any input;
- reading the returned message of a DSN past its header, or past
  `MaxOriginalHeaderBytes` of it, beyond the read-ahead of the internal
  buffers, or buffering its body;
- a network call, file access or log write made by the package;
- a `SuppressionConsider` result outside the documented conditions;
- an error message that includes content from the input.

Escaping server text before it reaches logs or terminals, and retaining
results that contain addresses, are the responsibility of the application
that uses bounce.
