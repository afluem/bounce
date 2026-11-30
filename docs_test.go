package bounce

import (
	"bytes"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

const categoriesPage = "docs/content/docs/reference/categories.md"

var categoryDocs = []struct {
	category Category
	meaning  string
	next     string
}{
	{CategoryRecipientUnknown,
		"The receiving server says the mailbox does not exist (X.1.1), the address syntax is invalid (X.1.3), or the mailbox moved and left no forwarding address (X.1.6). X.1.10 with a reply code other than 556 is here too: Microsoft returns 550 5.1.10 for a recipient its directory does not find, while the IANA registry defines X.1.10 as a null MX.",
		"Check the address for typos before suppressing it. Together with `domain_unknown` and `owner_changed`, these are the only categories that can produce `consider`. A 4.1.1 reply means the receiving side could not complete its lookup; it says nothing final about the mailbox, and its suppression stays `unknown`."},
	{CategoryDomainUnknown,
		"The destination domain does not exist (X.1.2), or it publishes a null MX and accepts no mail (X.1.10 with reply code 556 or without a reply code, or 556 alone; RFC 7505 section 4.1).",
		"A null MX is a statement by the domain owner, so X.1.10 with 556, and 556 alone, can produce `consider`. X.1.2 can come from a DNS lookup that failed and was reported as permanent, so its suppression stays `unknown`."},
	{CategoryMailboxDisabled,
		"The mailbox exists but is not accepting mail (X.2.1).",
		"Gmail returns 550 5.2.1 for inactive accounts and also for a per-recipient rate limit, so the code alone does not support suppression. Repeated failures over time are better evidence."},
	{CategoryMailboxFull,
		"The mailbox is over quota (X.2.2). RFC 3463 treats this as a persistent transient condition, even when it arrives with a 5xx reply code.",
		"Retry later or let this message fail. Microsoft also uses 5.2.2 for a sender over its submission quota, which is a problem on the sending side."},
	{CategoryMessageTooLarge,
		"The message exceeds a size limit: per mailbox (X.2.3), per system (X.3.4), or for the requested priority (X.7.16).",
		"Compare the message size with the SIZE value the server announced in its EHLO response (RFC 1870), and send a smaller message."},
	{CategoryRouting,
		"The receiving side could not route the message: a directory lookup failed (X.4.3), no route was found (X.4.4), a routing loop was detected (X.4.6), a mailing list could not be expanded (X.2.4), or the routing problem was not specified (X.4.0).",
		"Check the recipient domain's MX records and, for a loop, the relay configuration on both sides. Suppression stays `unknown`."},
	{CategoryExpired,
		"The reporting MTA gave up because the message stayed in its queue past the configured lifetime (X.4.7), such as Postfix `maximal_queue_lifetime`.",
		"The cause is in the earlier attempts. When the DSN has a Diagnostic-Code, it carries the last reply the MTA received."},
	{CategoryServer,
		"A condition on the receiving system: unspecified (X.3.0), storage full (X.3.1), not accepting network messages (X.3.2, reply code 521), misconfigured (X.3.5), no answer (X.4.1), or a broken connection (X.4.2).",
		"Usually transient. X.4.1 and X.4.2 keep suppression `unknown` because Microsoft also returns 5.4.1 for a recipient that does not exist."},
	{CategoryProtocol,
		"The server rejected a command or its arguments (X.5.1, X.5.2, X.5.4), the protocol version (X.5.5), or an AUTH line that was too long (X.5.6).",
		"Look at the sending software and its configuration; the recipient is not involved."},
	{CategoryContent,
		"The content or media type was rejected or could not be converted (X.6.x, X.3.3), including non-ASCII addresses or headers on a path without SMTPUTF8.",
		"Change the message or the route; the recipient address is not involved."},
	{CategoryPolicy,
		"The receiving side refused delivery by policy (X.7.0, X.7.1, X.7.2, X.7.15, X.7.19). Spam and reputation blocks usually arrive as 5.7.1, with the reason only in the text. Microsoft documents its own details outside the registry: a banned sender or sending IP (5.7.501-503, 5.7.511, 5.7.606-649, 5.7.705, 5.7.708, 5.7.750, 5.7.800), a temporary restriction (4.7.500-699, 4.7.850-899), and blocks set by an organization (5.7.64, 5.7.124, 5.7.133-136, 5.7.506, 5.7.507, 5.7.510, 5.7.513, 5.7.520, 5.7.703).",
		"Read the diagnostic text and the receiving provider's documentation, and check whether the sending IP or domain is listed. The code alone does not say which policy applied."},
	{CategoryOwnerChanged,
		"The mailbox (X.7.17) or its domain (X.7.18) changed owner after the date the sender gave with the RRVS extension (RFC 7293). The address no longer reaches the person it was collected for.",
		"RFC 7293 section 8.5 says the sender can remove the address from further distribution, so these codes can produce `consider`. They only arrive when the sender used RRVS."},
	{CategorySenderAuthentication,
		"Authentication of the sender failed: SMTP AUTH credentials or mechanism (X.7.8, X.7.9, X.7.12-14), or SPF, DKIM, DMARC, ARC, reverse DNS, or a sender domain with a null MX (X.7.20-27, X.7.29). Microsoft adds 5.7.57, 5.7.367 and 5.7.509, and Outlook.com 5.7.515 for a domain below its required authentication level.",
		"Fix the sending domain's DNS records or the submission credentials."},
	{CategorySenderAddress,
		"The server rejected the reverse-path given in MAIL FROM: its syntax (X.1.7) or its domain (X.1.8).",
		"Check the envelope sender address and that its domain resolves."},
	{CategoryTransportSecurity,
		"A transport security requirement was not met: encryption needed (X.7.10, X.7.11), REQUIRETLS (X.7.30), or a security conversion or cryptographic failure (X.7.3-7). Microsoft adds 5.7.321-325 for DANE and DNSSEC failures toward the destination.",
		"Compare the TLS configuration of the sending side with what the receiving side requires."},
	{CategoryRateLimited,
		"The receiving side is limiting the sender: congestion (X.4.5), too many recipients in one transaction (X.5.3), or a mail flood (X.7.28). Microsoft adds 5.7.232, 5.7.233, 5.7.236 and 5.7.508 for sending limits.",
		"Slow down and split large recipient lists across transactions. A temporary failure can be retried later. 552 5.5.3 stays permanent with `Retry` `no`: RFC 5321 section 4.5.3.1.10 asks clients to treat it as temporary, but its successor draft and Postfix do not, and neither does bounce. The limit applies to the sender."},
	{CategoryUnknown,
		"The codes do not support a specific cause: there is no enhanced code, it is undefined (X.0.0, X.5.0, or X.Y.0 where the subject alone says too little), or its detail is not in the IANA registry and its subject (0, 1, 2, 5, or one the registry does not define) has no general category.",
		"The reply code still decides whether the failure is temporary or permanent. Keep the diagnostic text for review."},
}

func renderCategories(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	b.WriteString("---\ntitle: Categories\nweight: 1\ndescription: Each category, the codes that produce it, what it contributes to suppression, and the next step.\n---\n\n")
	b.WriteString("<!-- Generated by \"just golden\" from rules.go and docs_test.go; edit those, not this page. -->\n\n")
	b.WriteString("A category is the likely cause of a failure. bounce derives it from the subject and detail of the enhanced status code (RFC 3463) with the tables below or, when no usable enhanced code is present, from the reply codes listed for a category. The class digit does not affect the category; it decides `Failure`.\n\n")
	fmt.Fprintf(&b, "A rule matches only a code that appears in the IANA registry revision of %s. A detail that is not in the registry takes a provider rule when a provider documents it, such as Microsoft's 5.7.606 for a banned sending IP; provider rules never decide `Failure` and never give `consider`. Any other unregistered detail takes the category of its subject's X.Y.0 code when that code has a rule (subjects 3, 4, 6 and 7), because RFC 3463 section 2 asks clients to report the subject when they do not recognize the detail; the tables list it as `subject-only`, and its suppression stays `unknown` because the detail can concern the recipient, as Microsoft's 5.7.505 \"banned recipient\" does. The suppression column shows what a rule contributes; `consider` also needs a permanent failure with no conflict, at RCPT TO, in an LMTP per-recipient reply, at an unknown stage, or in a DSN recipient with Action failed.\n\n", RegistryUpdated)
	seen := map[Category]bool{}
	for _, d := range categoryDocs {
		seen[d.category] = true
		fmt.Fprintf(&b, "## `%s`\n\n%s\n\n", d.category, d.meaning)
		var rows []string
		for _, r := range statusRules {
			if r.category != d.category {
				continue
			}
			var codes []string
			if r.details == nil {
				codes = append(codes, fmt.Sprintf("X.%d.*", r.subject))
			}
			for _, det := range r.details {
				code := fmt.Sprintf("X.%d.%d", r.subject, det)
				for _, other := range statusRules {
					if r.replyCode == 0 && other.replyCode != 0 && other.subject == r.subject && slices.Contains(other.details, det) {
						code += fmt.Sprintf(" with a reply code other than %d", other.replyCode)
					}
				}
				codes = append(codes, code)
			}
			when := ""
			if r.replyCode != 0 {
				when = fmt.Sprintf(" with reply code %d or none", r.replyCode)
			}
			rows = append(rows, fmt.Sprintf("| `%s` | %s%s | `%s` |", r.id, strings.Join(codes, ", "), when, r.suppression))
			if sub, ok := matchSubject(Status{class: 5, subject: uint16(r.subject), detail: 999}); ok && sub.id == r.id {
				rows = append(rows, fmt.Sprintf("| `%s` | X.%d.z with a detail that is not in the registry | `%s` |", ruleSubjectOnly, r.subject, SuppressionUnknown))
			}
		}
		for _, r := range providerRules {
			if r.category != d.category {
				continue
			}
			class := "X"
			if r.class != 0 {
				class = fmt.Sprint(r.class)
			}
			var codes []string
			for _, dr := range r.details {
				if dr.lo == dr.hi {
					codes = append(codes, fmt.Sprintf("%s.%d.%d", class, r.subject, dr.lo))
				} else {
					codes = append(codes, fmt.Sprintf("%s.%d.%d-%d", class, r.subject, dr.lo, dr.hi))
				}
			}
			rows = append(rows, fmt.Sprintf("| `%s` | %s ([%s](%s)) | `%s` |", r.id, strings.Join(codes, ", "), r.provider, r.source, r.suppression))
		}
		for _, r := range codeRules {
			if r.category == d.category {
				rows = append(rows, fmt.Sprintf("| `%s` | reply code %d without a usable enhanced code | `%s` |", r.id, r.code, r.suppression))
			}
		}
		if len(rows) > 0 {
			b.WriteString("| Rule | Codes | Suppression |\n|---|---|---|\n")
			b.WriteString(strings.Join(rows, "\n") + "\n\n")
		}
		fmt.Fprintf(&b, "Next step: %s\n\n", d.next)
	}
	for _, r := range statusRules {
		if !seen[r.category] {
			t.Fatalf("category %s from rule %s has no entry in categoryDocs", r.category, r.id)
		}
	}
	return bytes.TrimRight(b.Bytes(), "\n")
}

func TestGeneratedCategoryDocs(t *testing.T) {
	want := append(renderCategories(t), '\n')
	if *update {
		if err := os.WriteFile(categoriesPage, want, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(categoriesPage)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s is out of date; run: just golden", categoriesPage)
	}
}
