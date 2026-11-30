# DSN fixtures

Every file here is synthetic. The files were written for these tests and
use reserved names (`example.com`, `example.net`, `example.org`) and
documentation addresses (`203.0.113.0/24`). Each one follows the format of
the MTA named below; where a diagnostic text quotes a provider, it comes
from that provider's public documentation. None comes from a real mailbox.

| File | Shape |
|---|---|
| `postfix-gmail.eml` | Postfix-style single failure; Gmail's multiline 5.1.1 reply joined into folded Diagnostic-Code lines; X-Postfix fields; a text/rfc822-headers part |
| `mixed.eml` | three recipients: failed 5.1.1, delayed 4.4.1 with Will-Retry-Until, delivered 2.0.0 |
| `exim.eml` | Exim-style `Status: 5.0.0` with the specific code only in the Diagnostic-Code |
| `haraka.eml` | `Action: failed` with `Status: 4.2.2`, an MTA that stopped retrying a transient failure |
| `delivered.eml` | success notification only |
| `nested.eml` | multipart/report inside multipart/mixed |
| `base64.eml` | delivery-status part in base64 |
| `global.eml` | RFC 6533 global-delivery-status with a utf-8 address |
| `relayed-with-loss.eml` | Action relayed with a 5.6.4 Status: relayed with loss of information, as RFC 3464 section 2.3.3 allows |
| `contradiction.eml` | `Status: 5.1.1` with a 452 4.2.2 Diagnostic-Code, and Action delayed with a 5.x.x Status |
| `no-reporting-mta.eml` | recipient group only, no per-message fields |
| `bad-status.eml` | invalid Status value and an x-postfix diagnostic type |
| `haraka-no-action.eml` | Haraka-style group with Final-Recipient only (no Action, no Status), followed by a complete group |
| `no-status.eml` | three groups without Status: delivered with a 550 Diagnostic-Code, failed with a 250 one, failed with a 550 5.1.1 one |
| `bad-part-header.eml` | text part whose Content-Type has no semicolon before its parameter |
| `mimecast.eml` | Mimecast-style part: whitespace before every colon, per-message and recipient fields in one group, an `rfc/822` address type, a pseudo-field |
| `messagelabs.eml` | multiline Diagnostic-Code whose continuation lines start in column 0, with Final-Recipient last |
| `mcafee.eml` | one group with Original-Recipient in angle brackets and no Final-Recipient, Status or Reporting-MTA |
| `office365-part-header.eml` | text part with a header line that is not a field, as in Exchange Online reports with an unfolded header |
| `sendgrid.eml` | Diagnostic-Code without a type, an Arrival-Date that is not a date, Final-Recipient in angle brackets, a comment after Remote-MTA |
| `returned-message.eml` | Exim-style report with a VERP address in To, References, X-Failed-Recipients and a message/rfc822 part with the returned message |
| `mdn.eml` | read receipt (message disposition notification), not a DSN |
| `plain.eml` | plain-text bounce, not a DSN |
| `no-final-recipient.eml` | recipient group without Final-Recipient (malformed) |
| `no-status-part.eml` | delivery-status report without its delivery-status part (malformed) |
