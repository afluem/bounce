package bounce

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const (
	srcGmail     = "https://support.google.com/a/answer/3726730 (retrieved 2026-11-29)"
	srcExchange  = "https://learn.microsoft.com/en-us/exchange/mail-flow-best-practices/non-delivery-reports-in-exchange-online/non-delivery-reports-in-exchange-online (retrieved 2026-11-29)"
	srcExchange3 = "https://learn.microsoft.com/en-us/troubleshoot/exchange/email-delivery/ndr/fix-error-code-550-4-4-7-in-exchange-online (retrieved 2026-11-29)"
	srcRRVS      = "https://www.rfc-editor.org/rfc/rfc7293#section-12.2 (retrieved 2026-11-29)"
	srcLMTP      = "https://www.rfc-editor.org/rfc/rfc2033#section-4.2 (retrieved 2026-11-29)"
	srcOutlook   = "https://techcommunity.microsoft.com/blog/microsoftdefenderforoffice365blog/strengthening-email-ecosystem-outlook%E2%80%99s-new-requirements-for-high%E2%80%90volume-senders/4399730 (retrieved 2026-11-29)"
	srcNullMX    = "https://www.rfc-editor.org/rfc/rfc7505#section-4.1 (retrieved 2026-11-29)"
	srcRFC7504   = "https://www.rfc-editor.org/rfc/rfc7504#section-3 (retrieved 2026-11-30)"
	srcRFC5321   = "https://www.rfc-editor.org/rfc/rfc5321#section-4.5.3.1.10 (retrieved 2026-11-29)"
	srcSynthetic = "synthetic"
)

type classifyCase struct {
	id          string
	source      string
	reply       string
	stage       Stage
	failure     Failure
	category    Category
	retry       Retry
	suppression Suppression
	conflicts   []ConflictKind
}

var classifyCases = []classifyCase{
	{"GM-27", srcGmail, "550 5.1.1 The email account that you tried to reach does not exist. Please double-check the recipient's email address for typos or unnecessary spaces. For more information, go to Fix bounced or rejected emails.", "",
		FailurePermanent, CategoryRecipientUnknown, RetryNo, SuppressionConsider, nil},
	{"GM-27 at rcpt", srcGmail, "550 5.1.1 The email account that you tried to reach does not exist.", StageRCPT,
		FailurePermanent, CategoryRecipientUnknown, RetryNo, SuppressionConsider, nil},
	{"GM-27 at mail", srcGmail, "550 5.1.1 The email account that you tried to reach does not exist.", StageMAIL,
		FailurePermanent, CategoryRecipientUnknown, RetryUnknown, SuppressionNo, []ConflictKind{ConflictStageCategoryMismatch}},
	{"GM-27 at message", srcGmail, "550 5.1.1 The email account that you tried to reach does not exist.", StageMessage,
		FailurePermanent, CategoryRecipientUnknown, RetryUnknown, SuppressionUnknown, []ConflictKind{ConflictStageCategoryMismatch}},
	{"GM-04", srcGmail, "452 4.2.2 The recipient's inbox is out of storage space. Please direct the recipient to Manage files in your Google Drive storage.", "",
		FailureTemporary, CategoryMailboxFull, RetryYes, SuppressionNo, nil},
	{"GM-32", srcGmail, "552 5.2.2 The recipient's inbox is out of storage space and inactive. Please direct the recipient to Manage files in your Google Drive storage.", "",
		FailurePermanent, CategoryMailboxFull, RetryNo, SuppressionNo, nil},
	{"GM-30", srcGmail, "550 5.2.1 The email account that you tried to reach is inactive. For more information, go to https://support.google.com/mail/?p=DisabledUser", "",
		FailurePermanent, CategoryMailboxDisabled, RetryNo, SuppressionUnknown, nil},
	{"GM-31", srcGmail, "550 5.2.1 The user you are trying to contact is receiving email at a rate that prevents additional messages from being delivered. For more information, go to Limits for sending & getting email.", "",
		FailurePermanent, CategoryMailboxDisabled, RetryNo, SuppressionUnknown, nil},
	{"GM-28", srcGmail, "553 5.1.2 We weren't able to find the recipient domain.", "",
		FailurePermanent, CategoryDomainUnknown, RetryNo, SuppressionUnknown, nil},
	{"GM-33", srcGmail, "552 5.3.4 Your message exceeded Google's message size limits. To view our message size guidelines, go to Send attachments with your Gmail message.", "",
		FailurePermanent, CategoryMessageTooLarge, RetryNo, SuppressionNo, nil},
	{"GM-37", srcGmail, "550 5.7.1 This message is likely unsolicited email. To reduce the amount of spam sent to Gmail, this message has been blocked. For more information, go to Why has Gmail blocked my messages?", "",
		FailurePermanent, CategoryPolicy, RetryNo, SuppressionNo, nil},
	{"GM-38", srcGmail, "550 5.7.1 This message is likely suspicious due to the very low reputation of the sending IP address. To best protect our users from spam, the message has been blocked. For more information, go to Why has Gmail blocked my messages?", "",
		FailurePermanent, CategoryPolicy, RetryNo, SuppressionNo, nil},
	{"GM-18", srcGmail, "421 4.7.28 Gmail has detected an unusual rate of unsolicited email originating from your IP Netblock 203.0.113.0. To protect our users from spam, email sent from your IP Netblock has been temporarily rate limited.", "",
		FailureTemporary, CategoryRateLimited, RetryYes, SuppressionNo, nil},
	{"GM-17", srcGmail, "421 4.7.27 Your email has been rate limited because SPF authentication didn't pass for this message.", "",
		FailureTemporary, CategorySenderAuthentication, RetryYes, SuppressionNo, nil},
	{"GM-24 unregistered detail by subject", srcGmail, "421 4.7.40 Your email has been rate limited because the sending domain doesn't have a DMARC record.", "",
		FailureTemporary, CategoryPolicy, RetryYes, SuppressionUnknown, nil},
	{"GM-26 class mismatch", srcGmail, "421 5.7.32 Your email was blocked because the From: header (RFC5322) in this message isn't aligned with either the authenticated SPF or DKIM organizational domain.", "",
		FailureTemporary, CategoryPolicy, RetryUnknown, SuppressionUnknown, []ConflictKind{ConflictClassMismatch}},
	{"GM-05", srcGmail, "421 4.3.0 Temporary System Problem. Try again later. For more information, go to About SMTP error messages.", "",
		FailureTemporary, CategoryServer, RetryYes, SuppressionNo, nil},
	{"GM-07", srcGmail, "452 4.5.3 Your message has too many recipients.", StageRCPT,
		FailureTemporary, CategoryRateLimited, RetryYes, SuppressionNo, nil},
	{"GM-34", srcGmail, "554 5.6.0 Email message is malformed. Not accepted.", StageMessage,
		FailurePermanent, CategoryContent, RetryNo, SuppressionNo, nil},
	{"MS-03 class mismatch", srcExchange3, "550 4.4.7 QUEUE.Expired; message expired", "",
		FailurePermanent, CategoryExpired, RetryUnknown, SuppressionNo, []ConflictKind{ConflictClassMismatch}},
	{"MS-10 recipient not found", srcExchange + "; " + srcNullMX + "; basic code 550 synthetic", "550 5.1.10 Recipient not found", "",
		FailurePermanent, CategoryRecipientUnknown, RetryNo, SuppressionConsider, nil},
	{"MS-11 sender quota read as mailbox full", srcExchange + "; basic code 550 synthetic", "550 5.2.2 Submission quota exceeded", "",
		FailurePermanent, CategoryMailboxFull, RetryNo, SuppressionNo, nil},
	{"MS-15 nonexistent recipient read as server", srcExchange + "; basic code 550 synthetic", "550 5.4.1 Recipient address rejected: Access denied", "",
		FailurePermanent, CategoryServer, RetryNo, SuppressionUnknown, nil},
	{"MS-17", srcExchange, "550 5.5.0 Requested action not taken: mailbox unavailable", "",
		FailurePermanent, CategoryUnknown, RetryNo, SuppressionUnknown, nil},
	{"MS-18", srcExchange + "; basic code 550 synthetic", "550 5.7.1 Delivery not authorized", "",
		FailurePermanent, CategoryPolicy, RetryNo, SuppressionNo, nil},
	{"MS 5.7.606 banned sending IP", srcExchange + "; text synthetic", "550 5.7.606 Access denied, banned sending IP [203.0.113.7]", StageRCPT,
		FailurePermanent, CategoryPolicy, RetryNo, SuppressionNo, nil},
	{"MS 5.7.649 end of the banned IP range", srcExchange + "; text synthetic", "550 5.7.649 Access denied, banned sending IP [203.0.113.7]", "",
		FailurePermanent, CategoryPolicy, RetryNo, SuppressionNo, nil},
	{"5.7.650 after the documented range", srcSynthetic, "550 5.7.650 Access denied", "",
		FailurePermanent, CategoryPolicy, RetryNo, SuppressionUnknown, nil},
	{"MS 5.7.515 authentication level", srcOutlook + "; domain synthetic", "550 5.7.515 Access denied, sending domain example.com does not meet the required authentication level.", StageRCPT,
		FailurePermanent, CategorySenderAuthentication, RetryNo, SuppressionNo, nil},
	{"MS 5.7.509 DMARC reject", srcExchange + "; domain synthetic", "550 5.7.509 Access denied, sending domain example.com does not pass DMARC verification and has a DMARC policy of reject.", "",
		FailurePermanent, CategorySenderAuthentication, RetryNo, SuppressionNo, nil},
	{"MS 5.7.508 IPv6 range limit", srcExchange + "; address synthetic", "550 5.7.508 Access denied, [2001:db8::25] has exceeded permitted limits within /64 range", "",
		FailurePermanent, CategoryRateLimited, RetryNo, SuppressionNo, nil},
	{"MS 4.7.500 temporary restriction", srcExchange + "; basic code 451 synthetic", "451 4.7.500 Access denied, please try again later", "",
		FailureTemporary, CategoryPolicy, RetryYes, SuppressionNo, nil},
	{"5.7.850 outside the class 4 restriction range", srcSynthetic, "550 5.7.850 Access denied", "",
		FailurePermanent, CategoryPolicy, RetryNo, SuppressionUnknown, nil},
	{"MS 5.7.504 recipient rejected keeps unknown", srcExchange + "; basic code 550 synthetic", "550 5.7.504 Recipient address rejected: Access denied", StageRCPT,
		FailurePermanent, CategoryPolicy, RetryNo, SuppressionUnknown, nil},
	{"MS-27 invalid recipient under subject 7", srcExchange + "; basic code 550 synthetic", "550 5.7.505 Access denied, banned recipient", StageRCPT,
		FailurePermanent, CategoryPolicy, RetryNo, SuppressionUnknown, nil},
	{"MS-04 unregistered detail by subject", srcExchange, "451 4.4.316 Connection refused [Message=Socket error code 10061]", "",
		FailureTemporary, CategoryRouting, RetryYes, SuppressionUnknown, nil},
	{"unregistered detail under a whole-subject rule", srcSynthetic, "554 5.6.99 Content rejected", "",
		FailurePermanent, CategoryContent, RetryNo, SuppressionUnknown, nil},
	{"unregistered detail under mail system", srcSynthetic, "554 5.3.99 System problem", "",
		FailurePermanent, CategoryServer, RetryNo, SuppressionUnknown, nil},
	{"unregistered detail under addressing", srcSynthetic, "550 5.1.99 Address problem", StageRCPT,
		FailurePermanent, CategoryUnknown, RetryNo, SuppressionUnknown, nil},
	{"unregistered detail under mailbox", srcSynthetic, "550 5.2.99 Mailbox problem", "",
		FailurePermanent, CategoryUnknown, RetryNo, SuppressionUnknown, nil},
	{"unregistered detail under protocol", srcSynthetic, "550 5.5.99 Protocol problem", "",
		FailurePermanent, CategoryUnknown, RetryNo, SuppressionUnknown, nil},
	{"unregistered subject", srcSynthetic, "550 5.9.1 Unknown subject", "",
		FailurePermanent, CategoryUnknown, RetryNo, SuppressionUnknown, nil},
	{"556 with an unregistered detail under subject 7", srcSynthetic, "556 5.7.99 Refused", "",
		FailurePermanent, CategoryPolicy, RetryNo, SuppressionUnknown, nil},
	{"LMTP recipient unknown after the final dot", srcLMTP + "; text synthetic", "550 5.1.1 User unknown", StageLMTPRecipient,
		FailurePermanent, CategoryRecipientUnknown, RetryNo, SuppressionConsider, nil},
	{"LMTP over quota after the final dot", srcLMTP + "; text synthetic", "452 4.2.2 Mailbox is over quota", StageLMTPRecipient,
		FailureTemporary, CategoryMailboxFull, RetryYes, SuppressionNo, nil},
	{"SMTP recipient unknown after the final dot", srcSynthetic, "550 5.1.1 User unknown", StageMessage,
		FailurePermanent, CategoryRecipientUnknown, RetryUnknown, SuppressionUnknown, []ConflictKind{ConflictStageCategoryMismatch}},
	{"no enhanced code", srcSynthetic, "550 Requested action not taken: mailbox unavailable", "",
		FailurePermanent, CategoryUnknown, RetryNo, SuppressionUnknown, nil},
	{"no enhanced code text says unknown user", srcSynthetic, "550 User unknown", "",
		FailurePermanent, CategoryUnknown, RetryNo, SuppressionUnknown, nil},
	{"text says recipient", srcSynthetic, "550 5.7.1 Recipient address rejected: policy", "",
		FailurePermanent, CategoryPolicy, RetryNo, SuppressionNo, nil},
	{"5xx alone is not recipient evidence", srcSynthetic, "550 5.0.0 Rejected", "",
		FailurePermanent, CategoryUnknown, RetryNo, SuppressionUnknown, nil},
	{"null mx 556", srcNullMX, "556 5.1.10 Recipient address has null MX", "",
		FailurePermanent, CategoryDomainUnknown, RetryNo, SuppressionConsider, nil},
	{"552 5.5.3 too many recipients stays permanent", srcRFC5321 + "; not applied, see standards.md", "552 5.5.3 Too many recipients", StageRCPT,
		FailurePermanent, CategoryRateLimited, RetryNo, SuppressionNo, nil},
	{"556 without enhanced code", srcSynthetic, "556 Domain does not accept mail", "",
		FailurePermanent, CategoryDomainUnknown, RetryNo, SuppressionConsider, nil},
	{"521 at connect", srcRFC7504, "521 Host does not accept mail", StageConnect,
		FailurePermanent, CategoryServer, RetryNo, SuppressionUnknown, nil},
	{"521 after HELO is sender-side", srcSynthetic, "521 Host does not accept mail", StageMAIL,
		FailurePermanent, CategoryServer, RetryNo, SuppressionNo, nil},
	{"451 policy try later", srcSynthetic, "451 4.7.1 Try again later", "",
		FailureTemporary, CategoryPolicy, RetryYes, SuppressionNo, nil},
	{"451 4.1.1 temporary recipient", srcSynthetic, "451 4.1.1 Recipient lookup failed, try again", StageRCPT,
		FailureTemporary, CategoryRecipientUnknown, RetryYes, SuppressionUnknown, nil},
	{"mailbox full class mismatch", srcSynthetic, "550 4.2.2 Mailbox full", "",
		FailurePermanent, CategoryMailboxFull, RetryUnknown, SuppressionNo, []ConflictKind{ConflictClassMismatch}},
	{"recipient class mismatch", srcSynthetic, "450 5.1.1 User unknown", "",
		FailureTemporary, CategoryRecipientUnknown, RetryUnknown, SuppressionUnknown, []ConflictKind{ConflictClassMismatch}},
	{"multiline status mismatch", srcSynthetic, "550-5.1.1 User unknown\r\n550 5.7.1 Blocked\r\n", "",
		FailurePermanent, CategoryRecipientUnknown, RetryUnknown, SuppressionUnknown, []ConflictKind{ConflictLineStatusMismatch}},
	{"sender address", srcSynthetic, "553 5.1.8 Sender domain does not exist", StageMAIL,
		FailurePermanent, CategorySenderAddress, RetryNo, SuppressionNo, nil},
	{"tls required", srcSynthetic, "530 5.7.10 Must issue a STARTTLS command first", StageMAIL,
		FailurePermanent, CategoryTransportSecurity, RetryNo, SuppressionNo, nil},
	{"auth failed", srcSynthetic, "535 5.7.8 Authentication credentials invalid", StageHELO,
		FailurePermanent, CategorySenderAuthentication, RetryNo, SuppressionNo, nil},
	{"protocol", srcSynthetic, "501 5.5.4 Invalid command arguments", StageMAIL,
		FailurePermanent, CategoryProtocol, RetryNo, SuppressionNo, nil},
	{"greeting refused", srcSynthetic, "554 5.7.1 Service unavailable; client host blocked", StageConnect,
		FailurePermanent, CategoryPolicy, RetryNo, SuppressionNo, nil},
	{"RRVS mailbox owner changed after DATA", srcRRVS, "550 5.7.17 receiver@example.com is no longer valid", StageMessage,
		FailurePermanent, CategoryOwnerChanged, RetryUnknown, SuppressionUnknown, []ConflictKind{ConflictStageCategoryMismatch}},
	{"RRVS mailbox owner changed at RCPT", srcRRVS + "; stage synthetic", "550 5.7.17 receiver@example.com is no longer valid", StageRCPT,
		FailurePermanent, CategoryOwnerChanged, RetryNo, SuppressionConsider, nil},
	{"RRVS domain owner changed", srcRRVS + "; text synthetic", "550 5.7.18 Domain owner has changed", StageRCPT,
		FailurePermanent, CategoryOwnerChanged, RetryNo, SuppressionConsider, nil},
	{"RRVS test not completed", srcRRVS + "; text synthetic", "550 5.7.19 RRVS test cannot be completed", StageRCPT,
		FailurePermanent, CategoryPolicy, RetryNo, SuppressionNo, nil},
	{"success", srcSynthetic, "250 2.1.5 Recipient OK", StageRCPT,
		FailureNone, "", "", "", nil},
	{"intermediate", srcSynthetic, "354 Start mail input", StageDATA,
		FailureNone, "", "", "", nil},
	{"success with permanent enhanced code", srcSynthetic, "250 5.1.1 odd", "",
		FailureNone, "", "", "", []ConflictKind{ConflictClassMismatch}},
}

func TestClassifyReply(t *testing.T) {
	for _, tt := range classifyCases {
		t.Run(tt.id, func(t *testing.T) {
			r, err := ParseReply(tt.reply)
			if err != nil {
				t.Fatalf("ParseReply (%s): %v", tt.source, err)
			}
			res := ClassifyReply(r, tt.stage)
			var kinds []ConflictKind
			for _, c := range res.Conflicts {
				kinds = append(kinds, c.Kind)
			}
			if res.Failure != tt.failure || res.Category != tt.category || res.Retry != tt.retry ||
				res.Suppression != tt.suppression || !reflect.DeepEqual(kinds, tt.conflicts) {
				t.Fatalf("source %s\ngot  %s %s retry=%s suppression=%s conflicts=%v\nwant %s %s retry=%s suppression=%s conflicts=%v",
					tt.source, res.Failure, res.Category, res.Retry, res.Suppression, kinds,
					tt.failure, tt.category, tt.retry, tt.suppression, tt.conflicts)
			}
			if len(res.Basis) == 0 || res.Basis[0].Source != SourceReplyCode {
				t.Fatalf("basis does not start with the reply code: %+v", res.Basis)
			}
		})
	}
}

func TestSuppressionConsiderOnlyWithAddressEvidence(t *testing.T) {
	stages := []Stage{StageUnknown, StageConnect, StageHELO, StageMAIL, StageRCPT, StageDATA, StageMessage, StageLMTPRecipient, Stage("RCPT"), Stage("DATA"), Stage("bogus")}
	for _, code := range []int{250, 354, 421, 450, 451, 452, 550, 552, 553, 554, 556} {
		for _, stage := range stages {
			res := ClassifyReply(Reply{Code: code, Lines: []string{""}}, stage)
			if res.Suppression == SuppressionConsider && (code != 556 || !recipientStage(stage)) {
				t.Fatalf("consider for %d without enhanced code at %q: %+v", code, stage, res)
			}
		}
		subjects, details := registryBounds()
		for subject := range subjects {
			for detail := range details {
				for _, cls := range []int{2, 4, 5} {
					st := Status{class: uint16(cls), subject: uint16(subject), detail: uint16(detail)}
					for _, stage := range stages {
						res := ClassifyReply(Reply{Code: code, Status: st, Lines: []string{""}}, stage)
						if res.Suppression != SuppressionConsider {
							continue
						}
						addressCode := subject == 1 && (detail == 1 || detail == 3 || detail == 6 || detail == 10)
						addressCode = addressCode || (subject == 7 && (detail == 17 || detail == 18))
						addressCode = addressCode || (code == 556 && slices.ContainsFunc(res.Basis, func(e Evidence) bool { return e.Rule == "556.domain" }))
						if code/100 != 5 || cls != 5 || !addressCode || !recipientStage(stage) || len(res.Conflicts) > 0 {
							t.Fatalf("consider for %d %s at %q: %+v", code, st, stage, res)
						}
					}
				}
			}
		}
	}
}

func recipientStage(s Stage) bool {
	return s == StageUnknown || s == StageRCPT || s == StageLMTPRecipient
}

func registryBounds() (subjects, details int) {
	for k := range registry {
		subjects, details = max(subjects, int(k[0])+2), max(details, int(k[1])+2)
	}
	return subjects, details
}

func TestRuleTableDetailsDoNotOverlap(t *testing.T) {
	seen := map[[3]int]string{}
	for _, r := range statusRules {
		for _, d := range r.details {
			k := [3]int{r.subject, d, r.replyCode}
			if prev, ok := seen[k]; ok {
				t.Fatalf("X.%d.%d is in rules %s and %s", r.subject, d, prev, r.id)
			}
			if prev, ok := seen[[3]int{r.subject, d, 0}]; ok && r.replyCode != 0 {
				t.Fatalf("rule %s for reply code %d follows the general rule %s for X.%d.%d and can never match", r.id, r.replyCode, prev, r.subject, d)
			}
			seen[k] = r.id
			if _, ok := registry[[2]uint16{uint16(r.subject), uint16(d)}]; !ok {
				t.Fatalf("rule %s names X.%d.%d, which is not in the IANA registry", r.id, r.subject, d)
			}
		}
	}
}

func TestProviderRules(t *testing.T) {
	for _, r := range providerRules {
		if r.suppression == SuppressionConsider {
			t.Fatalf("provider rule %s gives consider; a provider rule never may", r.id)
		}
		if r.provider == "" || !strings.HasPrefix(r.source, "https://") {
			t.Fatalf("provider rule %s has no provider or official source", r.id)
		}
		for _, d := range r.details {
			for det := d.lo; det <= d.hi; det++ {
				if _, ok := registry[[2]uint16{uint16(r.subject), uint16(det)}]; ok {
					t.Fatalf("provider rule %s covers X.%d.%d, which is in the IANA registry", r.id, r.subject, det)
				}
			}
		}
	}
	for _, class := range []int{4, 5} {
		for det := 0; det <= 999; det++ {
			var matched []string
			for _, r := range providerRules {
				if r.class != 0 && r.class != class {
					continue
				}
				for _, d := range r.details {
					if det >= d.lo && det <= d.hi {
						matched = append(matched, r.id)
					}
				}
			}
			if len(matched) > 1 && providerRules[slices.IndexFunc(providerRules, func(r providerRule) bool { return r.id == matched[0] })].class == 0 {
				t.Fatalf("%d.7.%d is in provider rules %v; only a class-specific rule may come before another", class, det, matched)
			}
		}
	}
}

func TestClassifyDeterministic(t *testing.T) {
	for _, tt := range classifyCases {
		r, err := ParseReply(tt.reply)
		if err != nil {
			t.Fatal(err)
		}
		first := ClassifyReply(r, tt.stage)
		for range 100 {
			if got := ClassifyReply(r, tt.stage); !reflect.DeepEqual(got, first) {
				t.Fatalf("%s: result changed between runs", tt.id)
			}
		}
	}
}

func TestClassify(t *testing.T) {
	res, err := Classify("550 5.1.1 User unknown")
	if err != nil {
		t.Fatal(err)
	}
	want := "permanent recipient_unknown from enhanced code 5.1.1; retry no; suppression consider"
	if res.String() != want {
		t.Fatalf("String() = %q, want %q", res.String(), want)
	}
	if _, err := Classify("hello"); err == nil {
		t.Fatal("Classify accepted a non-reply")
	}
}

func TestResultString(t *testing.T) {
	tests := []struct {
		res  Result
		want string
	}{
		{Recipient{FinalRecipient: Address{Address: "a@example.net"}, Action: ActionDelivered}.Classify(), "none (action delivered)"},
		{Result{Failure: FailureNone}, "none"},
		{Recipient{FinalRecipient: Address{Address: "a@example.net"}, Action: ActionFailed}.Classify(), "unknown unknown; retry unknown; suppression unknown"},
		{Recipient{FinalRecipient: Address{Address: "a@example.net"}, Action: ActionFailed, Status: mustStatus(t, "5.0.0"),
			Diagnostic: Diagnostic{Reply: &Reply{Code: 550, Status: mustStatus(t, "5.2.1"), Lines: []string{""}}}}.Classify(),
			"permanent mailbox_disabled from DSN diagnostic 5.2.1; retry no; suppression unknown"},
		{ClassifyReply(Reply{Code: 556, Lines: []string{""}}, StageUnknown), "permanent domain_unknown from reply code 556; retry no; suppression consider"},
	}
	for _, tt := range tests {
		if got := tt.res.String(); got != tt.want {
			t.Errorf("String() = %q, want %q", got, tt.want)
		}
	}
}

func TestResultJSON(t *testing.T) {
	res, err := Classify("550 4.2.2 Mailbox full")
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"reply":{"code":550,"status":"4.2.2","lines":["Mailbox full"]}`,
		`"failure":"permanent"`,
		`"category":"mailbox_full"`,
		`"kind":"class_mismatch"`,
		`"retry":"unknown"`,
		`"suppression":"no"`,
	} {
		if !strings.Contains(string(b), want) {
			t.Errorf("JSON %s lacks %s", b, want)
		}
	}
}

func BenchmarkClassify(b *testing.B) {
	const reply = "550-5.1.1 The email account that you tried to reach does\r\n550-5.1.1 not exist.\r\n550 5.1.1 https://support.google.com/mail/?p=NoSuchUser gsmtp\r\n"
	for b.Loop() {
		if _, err := Classify(reply); err != nil {
			b.Fatal(err)
		}
	}
}

const rulesSum = "testdata/rules.sum"

func rulesDigest(t *testing.T) string {
	t.Helper()
	h := sha256.New()
	enc := json.NewEncoder(h)
	write := func(res Result) {
		res.RulesVersion = 0
		if err := enc.Encode(res); err != nil {
			t.Fatal(err)
		}
	}
	stages := []Stage{StageUnknown, StageConnect, StageHELO, StageMAIL, StageRCPT, StageDATA, StageMessage, StageLMTPRecipient, Stage("bogus")}
	for _, class := range []int{2, 4, 5} {
		codes := []int{class*100 + 50}
		switch class {
		case 4:
			codes = append(codes, 421)
		case 5:
			codes = append(codes, 521, 552, 556)
		}
		for subject := 0; subject <= 8; subject++ {
			last := 40
			if subject == 7 {
				last = 999
			}
			for detail := 0; detail <= last; detail++ {
				for _, code := range codes {
					r, err := NewReply(code, fmt.Sprintf("%d.%d.%d x", class, subject, detail))
					if err != nil {
						t.Fatal(err)
					}
					for _, st := range stages {
						write(ClassifyReply(r, st))
					}
				}
			}
		}
	}
	for _, tt := range classifyCases {
		r, err := ParseReply(tt.reply)
		if err != nil {
			t.Fatal(err)
		}
		write(ClassifyReply(r, tt.stage))
	}
	files, err := os.ReadDir("testdata/dsn")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		d, err := ParseDSN(bytes.NewReader(readFixture(t, f.Name())))
		if err != nil {
			continue
		}
		for _, rcpt := range d.Recipients {
			write(rcpt.Classify())
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func TestRulesVersion(t *testing.T) {
	digest := rulesDigest(t)
	want := fmt.Sprintf("%d %s\n", RulesVersion, digest)
	got, err := os.ReadFile(rulesSum)
	if err != nil && !*update {
		t.Fatalf("%s is missing; run: just golden", rulesSum)
	}
	var version int
	var recorded string
	if len(got) > 0 {
		if _, err := fmt.Sscanf(string(got), "%d %s", &version, &recorded); err != nil {
			t.Fatalf("%s: %v", rulesSum, err)
		}
	}
	if recorded != "" && recorded != digest && version == RulesVersion {
		t.Fatalf("the rules now give a different Result for some input; increase RulesVersion in rules.go, then run: just golden")
	}
	if *update {
		if err := os.WriteFile(rulesSum, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if string(got) != want {
		t.Fatalf("%s is out of date; run: just golden", rulesSum)
	}
}
