# Security policy

## Reporting a vulnerability

Report vulnerabilities privately through GitHub: open the repository's
**Security** tab and choose **Report a vulnerability**. Do not open a public
issue.

Include the module version, the input that triggers the problem, and its
effect.

This is a volunteer project with no guaranteed response time. Reports are
handled as soon as a maintainer can, and fixes are released before details
are published.

## Supported versions

Only the latest release receives fixes.

## Scope

bounce treats every reply and DSN it parses as untrusted. In scope:

- a panic, or memory or CPU use beyond the documented limits
  (`MaxReplyBytes`, `MaxReplyLines`, `MaxDSNBytes`, `MaxMIMEDepth`,
  `MaxMIMEParts`, `MaxRecipients`, `MaxFieldBytes`, `MaxFields`), on any
  input;
- reading past the delivery-status part of a DSN beyond the read-ahead of
  the internal buffers, or buffering the original message it carries;
- a network call, file access or log write made by the package;
- a result of `SuppressionConsider` outside the documented conditions;
- an error message that includes content from the input.

Out of scope, as documented responsibilities of the caller: escaping
server text before writing it to logs or terminals, and the retention of
results that contain addresses.
