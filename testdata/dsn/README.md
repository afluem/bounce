# DSN fixtures

Every file here is synthetic: written for these tests, with reserved names
(`example.com`, `example.net`, `example.org`) and documentation addresses
(`203.0.113.0/24`). The formats imitate the documented output of the named
MTA; the diagnostic texts quote provider documentation where the test name
says so. No file comes from a real mailbox.

| File | Shape |
|---|---|
| `postfix-gmail.eml` | Postfix-style single failure, Gmail 5.1.1 diagnostic flattened over folded lines, X-Postfix fields, text/rfc822-headers part |
| `mixed.eml` | three recipients: failed 5.1.1, delayed 4.4.1 with Will-Retry-Until, delivered 2.0.0 |
| `exim.eml` | Exim-style `Status: 5.0.0` with the specific code only in Diagnostic-Code |
| `haraka.eml` | `Action: failed` with `Status: 4.2.2` (gave up on a transient failure) |
| `delivered.eml` | success notification only |
| `nested.eml` | multipart/report inside multipart/mixed |
| `base64.eml` | delivery-status part in base64 |
| `global.eml` | RFC 6533 global-delivery-status with a utf-8 address |
| `contradiction.eml` | `Status: 5.1.1` with a 452 4.2.2 Diagnostic-Code, and delayed with a 5.x.x Status |
| `no-reporting-mta.eml` | recipient group only, no per-message fields |
| `bad-status.eml` | invalid Status value, x-postfix diagnostic type |
| `mdn.eml` | message disposition notification (not a DSN) |
| `plain.eml` | plain-text bounce (not a DSN) |
| `no-final-recipient.eml` | recipient group without Final-Recipient (malformed) |
| `no-status-part.eml` | delivery-status report without a delivery-status part (malformed) |
