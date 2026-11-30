package bounce

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

type wantRecipient struct {
	address     string
	action      Action
	status      string
	failure     Failure
	category    Category
	retry       Retry
	suppression Suppression
	conflicts   []ConflictKind
}

var dsnCases = []struct {
	file       string
	reporting  string
	recipients []wantRecipient
}{
	{"postfix-gmail.eml", "mx1.example.com", []wantRecipient{
		{"alice@example.net", ActionFailed, "5.1.1", FailurePermanent, CategoryRecipientUnknown, RetryNo, SuppressionConsider, nil},
	}},
	{"mixed.eml", "relay.example.com", []wantRecipient{
		{"bob@example.net", ActionFailed, "5.1.1", FailurePermanent, CategoryRecipientUnknown, RetryNo, SuppressionConsider, nil},
		{"carol@example.org", ActionDelayed, "4.4.1", FailureTemporary, CategoryServer, RetryWait, SuppressionUnknown, nil},
		{"dave@example.org", ActionDelivered, "2.0.0", FailureNone, "", "", "", nil},
	}},
	{"exim.eml", "mail.example.com", []wantRecipient{
		{"erin@example.net", ActionFailed, "5.0.0", FailurePermanent, CategoryMailboxDisabled, RetryNo, SuppressionUnknown, nil},
	}},
	{"haraka.eml", "out.example.com", []wantRecipient{
		{"frank@example.net", ActionFailed, "4.2.2", FailureTemporary, CategoryMailboxFull, RetryUnknown, SuppressionNo, nil},
	}},
	{"delivered.eml", "mx.example.net", []wantRecipient{
		{"grace@example.net", ActionDelivered, "2.0.0", FailureNone, "", "", "", nil},
	}},
	{"nested.eml", "mx.example.com", []wantRecipient{
		{"heidi@example.net", ActionFailed, "5.7.1", FailurePermanent, CategoryPolicy, RetryNo, SuppressionNo, nil},
	}},
	{"base64.eml", "mx.example.com", []wantRecipient{
		{"ivan@example.net", ActionFailed, "5.3.4", FailurePermanent, CategoryMessageTooLarge, RetryNo, SuppressionNo, nil},
	}},
	{"global.eml", "mx.example.com", []wantRecipient{
		{"josé@example.net", ActionFailed, "5.1.1", FailurePermanent, CategoryRecipientUnknown, RetryNo, SuppressionConsider, nil},
	}},
	{"contradiction.eml", "mx.example.com", []wantRecipient{
		{"judy@example.net", ActionFailed, "5.1.1", FailurePermanent, CategoryRecipientUnknown, RetryUnknown, SuppressionUnknown, []ConflictKind{ConflictStatusDiagnosticMismatch}},
		{"mallory@example.net", ActionDelayed, "5.1.1", FailureTemporary, CategoryRecipientUnknown, RetryUnknown, SuppressionUnknown, []ConflictKind{ConflictActionStatusMismatch}},
	}},
	{"relayed-with-loss.eml", "gw.example.com", []wantRecipient{
		{"quinn@example.net", ActionRelayed, "5.6.4", FailureNone, "", "", "", nil},
	}},
	{"no-reporting-mta.eml", "", []wantRecipient{
		{"niaj@example.net", ActionFailed, "5.1.10", FailurePermanent, CategoryDomainUnknown, RetryNo, SuppressionConsider, nil},
	}},
	{"bad-status.eml", "mx.example.com", []wantRecipient{
		{"olivia@example.net", ActionFailed, "", FailureUnknown, CategoryUnknown, RetryUnknown, SuppressionUnknown, nil},
	}},
	{"haraka-no-action.eml", "out.example.com", []wantRecipient{
		{"peggy@example.org", "", "", FailureUnknown, CategoryUnknown, RetryUnknown, SuppressionUnknown, nil},
		{"quinn@example.net", ActionFailed, "5.1.1", FailurePermanent, CategoryRecipientUnknown, RetryNo, SuppressionConsider, nil},
	}},
	{"no-status.eml", "mx.example.com", []wantRecipient{
		{"rupert@example.net", ActionDelivered, "", FailureNone, "", "", "", []ConflictKind{ConflictActionStatusMismatch}},
		{"sybil@example.net", ActionFailed, "", FailureUnknown, CategoryUnknown, RetryUnknown, SuppressionUnknown, []ConflictKind{ConflictActionStatusMismatch}},
		{"trent@example.net", ActionFailed, "", FailurePermanent, CategoryRecipientUnknown, RetryNo, SuppressionConsider, nil},
	}},
	{"bad-part-header.eml", "mx.example.com", []wantRecipient{
		{"victor@example.net", ActionFailed, "5.2.2", FailurePermanent, CategoryMailboxFull, RetryNo, SuppressionNo, nil},
	}},
	{"returned-message.eml", "mail.example.com", []wantRecipient{
		{"wendy@example.net", ActionFailed, "5.0.0", FailurePermanent, CategoryRecipientUnknown, RetryNo, SuppressionConsider, nil},
	}},
	{"mimecast.eml", "relay.example.com", []wantRecipient{
		{"xavier@example.net", ActionFailed, "5.0.0", FailurePermanent, CategoryPolicy, RetryNo, SuppressionNo, nil},
	}},
	{"messagelabs.eml", "server-0.example.com", []wantRecipient{
		{"yolanda@example.net", ActionFailed, "5.0.0", FailurePermanent, CategoryUnknown, RetryNo, SuppressionUnknown, nil},
	}},
	{"mcafee.eml", "", []wantRecipient{
		{"zara@example.net", ActionFailed, "", FailurePermanent, CategoryUnknown, RetryNo, SuppressionUnknown, nil},
	}},
	{"office365-part-header.eml", "EXAMPLE0381.example.com", []wantRecipient{
		{"adam@example.net", ActionFailed, "5.1.10", FailurePermanent, CategoryRecipientUnknown, RetryNo, SuppressionConsider, nil},
	}},
	{"sendgrid.eml", "out.example.com", []wantRecipient{
		{"bella@example.net", ActionFailed, "5.0.0", FailurePermanent, CategoryRecipientUnknown, RetryNo, SuppressionConsider, nil},
	}},
}

var dsnAnomalies = map[string][]AnomalyKind{
	"no-reporting-mta.eml":      {AnomalyMissingField},
	"bad-status.eml":            {AnomalyInvalidValue},
	"haraka-no-action.eml":      {AnomalyMissingField, AnomalyMissingField},
	"no-status.eml":             {AnomalyMissingField, AnomalyMissingField, AnomalyMissingField},
	"bad-part-header.eml":       {AnomalyPartSkipped},
	"mimecast.eml":              {AnomalyFieldSyntax, AnomalyGrouping},
	"messagelabs.eml":           {AnomalyFieldSyntax},
	"mcafee.eml":                {AnomalyMissingField, AnomalyMissingField, AnomalyMissingField},
	"office365-part-header.eml": {AnomalyPartSkipped},
	"sendgrid.eml":              {AnomalyInvalidValue, AnomalyInvalidValue},
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "dsn", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseDSNFixtures(t *testing.T) {
	for _, tt := range dsnCases {
		for _, crlf := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s crlf=%v", tt.file, crlf), func(t *testing.T) {
				raw := readFixture(t, tt.file)
				if crlf {
					raw = bytes.ReplaceAll(raw, []byte("\n"), []byte("\r\n"))
				}
				d, err := ParseDSN(bytes.NewReader(raw))
				if err != nil {
					t.Fatalf("ParseDSN: %v", err)
				}
				if d.ReportingMTA.Name != tt.reporting {
					t.Errorf("ReportingMTA = %+v, want %q", d.ReportingMTA, tt.reporting)
				}
				if len(d.Recipients) != len(tt.recipients) {
					t.Fatalf("%d recipients, want %d", len(d.Recipients), len(tt.recipients))
				}
				for i, want := range tt.recipients {
					rcpt := d.Recipients[i]
					res := rcpt.Classify()
					var kinds []ConflictKind
					for _, c := range res.Conflicts {
						kinds = append(kinds, c.Kind)
					}
					if got := cmp.Or(rcpt.FinalRecipient.Address, rcpt.OriginalRecipient.Address); got != want.address || rcpt.Action != want.action || rcpt.Status.String() != want.status {
						t.Errorf("recipient %d = %q %q %q, want %q %q %q", i, got, rcpt.Action, rcpt.Status, want.address, want.action, want.status)
					}
					if res.Failure != want.failure || res.Category != want.category || res.Retry != want.retry ||
						res.Suppression != want.suppression || !reflect.DeepEqual(kinds, want.conflicts) {
						t.Errorf("recipient %d %s\ngot  %s %s retry=%s suppression=%s conflicts=%v\nwant %s %s retry=%s suppression=%s conflicts=%v",
							i, want.address, res.Failure, res.Category, res.Retry, res.Suppression, kinds,
							want.failure, want.category, want.retry, want.suppression, want.conflicts)
					}
					if res.Facts.Recipient != want.address || res.Facts.Action != want.action {
						t.Errorf("recipient %d facts = %+v", i, res.Facts)
					}
				}
			})
		}
	}
}

func TestParseDSNFields(t *testing.T) {
	d, err := ParseDSN(bytes.NewReader(readFixture(t, "postfix-gmail.eml")))
	if err != nil {
		t.Fatal(err)
	}
	if d.ArrivalDate.UTC() != time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC) {
		t.Errorf("ArrivalDate = %v", d.ArrivalDate)
	}
	if len(d.Fields) != 4 || d.Fields[1] != (Field{"X-Postfix-Queue-ID", "4ABC"}) {
		t.Errorf("per-message Fields = %+v", d.Fields)
	}
	r := d.Recipients[0]
	if r.OriginalRecipient != (Address{"rfc822", "alice@example.net"}) || r.RemoteMTA != (MTA{"dns", "mx.example.net"}) {
		t.Errorf("recipient = %+v", r)
	}
	if r.Diagnostic.Type != "smtp" || r.Diagnostic.Reply == nil || r.Diagnostic.Reply.Code != 550 || r.Diagnostic.Reply.Status.String() != "5.1.1" {
		t.Fatalf("diagnostic = %+v", r.Diagnostic)
	}
	if !strings.HasPrefix(r.Diagnostic.Text, "550-5.1.1 The email account that you tried to reach does not exist. Please try 550-5.1.1") {
		t.Errorf("diagnostic text not unfolded: %q", r.Diagnostic.Text)
	}

	d, err = ParseDSN(bytes.NewReader(readFixture(t, "mixed.eml")))
	if err != nil {
		t.Fatal(err)
	}
	if d.OriginalEnvelopeID != "env-0001" {
		t.Errorf("OriginalEnvelopeID = %q", d.OriginalEnvelopeID)
	}
	if got := d.Recipients[1].WillRetryUntil.UTC(); got != time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC) {
		t.Errorf("WillRetryUntil = %v", got)
	}
	if got := d.Recipients[0].LastAttemptDate.UTC(); got != time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC) {
		t.Errorf("LastAttemptDate = %v", got)
	}

	d, err = ParseDSN(bytes.NewReader(readFixture(t, "global.eml")))
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Recipients[0].OriginalRecipient; got != (Address{"utf-8", "jos\u00e9@example.net"}) {
		t.Errorf("utf-8 OriginalRecipient not decoded: %+v", got)
	}

	d, err = ParseDSN(bytes.NewReader(readFixture(t, "bad-status.eml")))
	if err != nil {
		t.Fatal(err)
	}
	r = d.Recipients[0]
	if r.Diagnostic.Type != "x-postfix" || r.Diagnostic.Reply != nil || r.Fields[2] != (Field{"Status", "5.1"}) {
		t.Errorf("bad-status recipient = %+v", r)
	}
}

func TestParseDSNAnomalies(t *testing.T) {
	seen := map[string]bool{}
	for _, tt := range dsnCases {
		seen[tt.file] = true
		d, err := ParseDSN(bytes.NewReader(readFixture(t, tt.file)))
		if err != nil {
			t.Fatal(err)
		}
		var kinds []AnomalyKind
		for _, a := range d.Anomalies {
			kinds = append(kinds, a.Kind)
			if a.Detail == "" || strings.Contains(a.Detail, "example.") {
				t.Errorf("%s: anomaly detail is empty or exposes content: %q", tt.file, a.Detail)
			}
		}
		if !reflect.DeepEqual(kinds, dsnAnomalies[tt.file]) {
			t.Errorf("%s: anomalies = %+v, want kinds %v", tt.file, d.Anomalies, dsnAnomalies[tt.file])
		}
	}
	for file := range dsnAnomalies {
		if !seen[file] {
			t.Errorf("dsnAnomalies names %s, which is not in dsnCases", file)
		}
	}

	var b strings.Builder
	b.WriteString("Final-Recipient: rfc822; a@example.net\r\nAction: failed\r\nStatus: 5.1.1\r\n")
	for range 2 * maxAnomalies {
		b.WriteString("\r\nFinal-Recipient: rfc822; a@example.net\r\n")
	}
	d, err := ParseDSN(strings.NewReader(report(b.String())))
	if err != nil || len(d.Anomalies) != maxAnomalies {
		t.Fatalf("%d anomalies, %v; want the cap of %d", len(d.Anomalies), err, maxAnomalies)
	}
}

func TestParseDSNToleratedForms(t *testing.T) {
	d, err := ParseDSN(bytes.NewReader(readFixture(t, "mimecast.eml")))
	if err != nil {
		t.Fatal(err)
	}
	r := d.Recipients[0]
	if len(d.Fields) != 2 || d.Fields[1] != (Field{"Reporting-MTA", "dns;relay.example.com"}) || len(r.Fields) != 6 {
		t.Errorf("mimecast per-message fields = %+v, recipient fields = %+v", d.Fields, r.Fields)
	}
	if r.FinalRecipient != (Address{"rfc/822", "xavier@example.net"}) || r.RemoteMTA != (MTA{Name: "example.net"}) || d.OriginalHeader.Get("Message-Id") != "<msg-0003@example.com>" {
		t.Errorf("mimecast recipient = %+v, original %v", r, d.OriginalHeader)
	}

	d, err = ParseDSN(bytes.NewReader(readFixture(t, "messagelabs.eml")))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Please turn on SMTP Authentication in your mail client.", "mail0.example.com [203.0.113.21]:11111 is not permitted to", "relay through this server without authentication."}
	if rp := d.Recipients[0].Diagnostic.Reply; rp == nil || rp.Code != 550 || !reflect.DeepEqual(rp.Lines, want) || len(d.Recipients[0].Fields) != 5 {
		t.Errorf("messagelabs diagnostic = %+v, fields %+v", rp, d.Recipients[0].Fields)
	}

	d, err = ParseDSN(bytes.NewReader(readFixture(t, "mcafee.eml")))
	if err != nil {
		t.Fatal(err)
	}
	r = d.Recipients[0]
	if r.FinalRecipient != (Address{}) || r.OriginalRecipient != (Address{Address: "zara@example.net"}) || r.Classify().Facts.Recipient != "zara@example.net" || len(d.Fields) != 0 {
		t.Errorf("mcafee recipient = %+v, per-message %+v", r, d.Fields)
	}

	d, err = ParseDSN(bytes.NewReader(readFixture(t, "sendgrid.eml")))
	if err != nil {
		t.Fatal(err)
	}
	r = d.Recipients[0]
	if r.FinalRecipient != (Address{"rfc822", "bella@example.net"}) || r.RemoteMTA != (MTA{"dns", "mx.example.net"}) || !d.ArrivalDate.IsZero() {
		t.Errorf("sendgrid recipient = %+v, arrival %v", r, d.ArrivalDate)
	}
	if r.Diagnostic.Type != "" || r.Diagnostic.Reply == nil || r.Diagnostic.Reply.Status.String() != "5.1.1" || r.Fields[0] != (Field{"Final-Recipient", "rfc822; <bella@example.net>"}) {
		t.Errorf("sendgrid diagnostic = %+v, fields %+v", r.Diagnostic, r.Fields)
	}

	forms := []struct {
		field string
		want  Address
	}{
		{"rfc822; a@example.net (Alice)", Address{"rfc822", "a@example.net"}},
		{"rfc822; <a@example.net> (Alice)", Address{"rfc822", "a@example.net"}},
		{"<a@example.net>", Address{"", "a@example.net"}},
		{"RFC822;a@example.net", Address{"rfc822", "a@example.net"}},
		{"utf-8; <a@example.net>", Address{"utf-8", "a@example.net"}},
		{`utf-8; <jos\x{E9}@example.net>`, Address{"utf-8", "jos\u00e9@example.net"}},
		{`utf-8; a\x{110000}b\x{41@x`, Address{"utf-8", `a\x{110000}b\x{41@x`}},
		{`utf-8; \x{1}\x{1F600}@x`, Address{"utf-8", "\\x{1}\U0001F600@x"}},
		{"x400; /C=US/ADMD= /PRMD=Example/S=Alice (x)", Address{"x400", "/C=US/ADMD= /PRMD=Example/S=Alice (x)"}},
		{"rfc822; \"a (b)\"@example.net", Address{"rfc822", "\"a (b)\"@example.net"}},
		{"rfc822; <>", Address{"rfc822", "<>"}},
		{"rfc822;alice@example.net(comment)", Address{"rfc822", "alice@example.net"}},
		{"rfc822; <alice@example.net>(comment)", Address{"rfc822", "alice@example.net"}},
		{"rfc822; (old) alice@example.net (new (nested))", Address{"rfc822", "alice@example.net"}},
		{"(x) rfc822; <a@example.net>", Address{"rfc822", "a@example.net"}},
		{"rfc822; \"a (b)\"@example.net(c)", Address{"rfc822", "\"a (b)\"@example.net"}},
		{"rfc822; a@example.net (unclosed", Address{"rfc822", "a@example.net (unclosed"}},
	}
	for _, tt := range forms {
		if got := parseAddress(tt.field); got != tt.want {
			t.Errorf("parseAddress(%q) = %+v, want %+v", tt.field, got, tt.want)
		}
	}
	mtas := []struct {
		field string
		want  MTA
	}{
		{"dns; mx.example.net (203.0.113.5)", MTA{"dns", "mx.example.net"}},
		{"dns;mx.example.net(203.0.113.5)", MTA{"dns", "mx.example.net"}},
		{"x-local-hostname; host (a)", MTA{"x-local-hostname", "host (a)"}},
	}
	for _, tt := range mtas {
		if got := parseMTA(tt.field); got != tt.want {
			t.Errorf("parseMTA(%q) = %+v, want %+v", tt.field, got, tt.want)
		}
	}
	diags := []struct {
		field string
		typ   string
		text  string
		reply bool
		typed bool
	}{
		{"smtp; 550 5.1.1 User unknown", "smtp", "550 5.1.1 User unknown", true, true},
		{"SMTP;550 5.1.1 User unknown; try again", "smtp", "550 5.1.1 User unknown; try again", true, true},
		{"x-unix; 77", "x-unix", "77", false, true},
		{"550 5.1.1 User unknown", "", "550 5.1.1 User unknown", true, false},
		{"550 5.1.1 User unknown; try again", "", "550 5.1.1 User unknown; try again", true, false},
		{"mailbox unavailable", "", "mailbox unavailable", false, false},
		{"; 550 5.1.1 User unknown", "", "550 5.1.1 User unknown", true, false},
		{"", "", "", false, false},
	}
	for _, tt := range diags {
		got, typed := parseDiagnostic(tt.field)
		if got.Type != tt.typ || got.Text != tt.text || (got.Reply != nil) != tt.reply || typed != tt.typed {
			t.Errorf("parseDiagnostic(%q) = %+v typed=%v, want type %q text %q reply %v typed %v", tt.field, got, typed, tt.typ, tt.text, tt.reply, tt.typed)
		}
	}
}

func TestParseDSNHeaders(t *testing.T) {
	d, err := ParseDSN(bytes.NewReader(readFixture(t, "returned-message.eml")))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"To":                  "bounce+0a1b2c-wendy=example.net@example.com",
		"references":          "<msg-0002@example.com>",
		"X-Failed-Recipients": "wendy@example.net",
		"Auto-Submitted":      "auto-replied",
	} {
		if got := d.Header.Get(name); got != want {
			t.Errorf("Header %s = %q, want %q", name, got, want)
		}
	}
	for name, want := range map[string]string{
		"Message-Id": "<msg-0002@example.com>",
		"X-Campaign": "2026-11",
		"Subject":    "=?utf-8?q?Novidades_de_novembro?=",
	} {
		if got := d.OriginalHeader.Get(name); got != want {
			t.Errorf("OriginalHeader %s = %q, want %q", name, got, want)
		}
	}
	if len(d.OriginalHeader) != 6 {
		t.Errorf("OriginalHeader has %d fields, want 6: %v", len(d.OriginalHeader), d.OriginalHeader)
	}

	d, err = ParseDSN(bytes.NewReader(readFixture(t, "postfix-gmail.eml")))
	if err != nil {
		t.Fatal(err)
	}
	if d.Header.Get("Subject") != "Undelivered Mail Returned to Sender" || d.OriginalHeader.Get("To") != "alice@example.net" || len(d.OriginalHeader) != 3 {
		t.Errorf("postfix headers = %v, original %v", d.Header, d.OriginalHeader)
	}

	d, err = ParseDSN(bytes.NewReader(readFixture(t, "nested.eml")))
	if err != nil {
		t.Fatal(err)
	}
	if d.Header.Get("Content-Type") == "" || d.OriginalHeader != nil {
		t.Errorf("nested headers = %v, original %v", d.Header, d.OriginalHeader)
	}

	d, err = ParseDSN(strings.NewReader("Content-Type: message/delivery-status\r\nTo: sender@example.com\r\n\r\n" + oneRecipient))
	if err != nil || d.Header.Get("To") != "sender@example.com" || d.OriginalHeader != nil {
		t.Errorf("bare delivery-status = %v, %v, %v", d, d.Header, err)
	}
}

func TestParseDSNOriginalHeader(t *testing.T) {
	third := func(header, body string) string {
		return strings.Replace(report(oneRecipient), "--b--", "--b\r\n"+header+"\r\n"+body+"\r\n--b--", 1)
	}
	const headers = "Message-ID: <m1@example.com>\r\nSubject: hello\r\n folded\r\n"
	tests := []struct {
		name  string
		in    string
		msgID string
	}{
		{"rfc822 with a body", third("Content-Type: message/rfc822\r\n", headers+"\r\nbody\r\n"), "<m1@example.com>"},
		{"rfc822-headers without a blank line", third("Content-Type: text/rfc822-headers\r\n", headers), "<m1@example.com>"},
		{"rfc822-headers with parameters", third("Content-Type: text/rfc822-headers; charset=\"utf-8\"\r\n", headers), "<m1@example.com>"},
		{"global", third("Content-Type: message/global\r\n", headers+"\r\nbody\r\n"), "<m1@example.com>"},
		{"global-headers", third("Content-Type: message/global-headers\r\n", headers), "<m1@example.com>"},
		{"upper case type", third("Content-Type: Message/RFC822\r\n", headers), "<m1@example.com>"},
		{"unparseable type parameter", third("Content-Type: text/rfc822-headers; charset\r\n", headers), "<m1@example.com>"},
		{"base64", third("Content-Type: text/rfc822-headers\r\nContent-Transfer-Encoding: base64\r\n", "TWVzc2FnZS1JRDogPG0xQGV4YW1wbGUuY29tPg0KU3ViamVjdDogaGVsbG8NCg=="), "<m1@example.com>"},
		{"quoted-printable", third("Content-Type: text/rfc822-headers\r\nContent-Transfer-Encoding: quoted-printable\r\n", "Message-ID: <m1=40example.com>\r\n"), "<m1@example.com>"},
		{"unsupported transfer encoding", third("Content-Type: text/rfc822-headers\r\nContent-Transfer-Encoding: x-uuencode\r\n", headers), ""},
		{"no third part", report(oneRecipient), ""},
		{"another type", third("Content-Type: text/plain\r\n", headers), ""},
		{"no content type", third("", headers), ""},
		{"only the next part is read", third("Content-Type: text/plain\r\n", "x\r\n--b\r\nContent-Type: message/rfc822\r\n\r\n"+headers), ""},
		{"not a header", third("Content-Type: message/rfc822\r\n", "this is not a header\r\n"), ""},
		{"empty", third("Content-Type: message/rfc822\r\n", ""), ""},
		{"header at the size limit", third("Content-Type: message/rfc822\r\n", headers+"X-Pad: "+strings.Repeat("z", MaxOriginalHeaderBytes-len(headers)-len("X-Pad: \r\n\r\n"))+"\r\n\r\nbody\r\n"), "<m1@example.com>"},
		{"header over the size limit", third("Content-Type: message/rfc822\r\n", headers+"X-Pad: "+strings.Repeat("z", MaxOriginalHeaderBytes)+"\r\n\r\nbody\r\n"), ""},
		{"many fields over the size limit", third("Content-Type: text/rfc822-headers\r\n", headers+strings.Repeat("X-Pad: "+strings.Repeat("z", 990)+"\r\n", 70)), ""},
		{"input ends inside the returned message", strings.TrimSuffix(third("Content-Type: message/rfc822\r\n", headers), "\r\n--b--\r\n"), ""},
		{"input ends at the third part boundary", strings.Replace(report(oneRecipient), "--b--\r\n", "--b\r\n", 1), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := ParseDSN(strings.NewReader(tt.in))
			if err != nil {
				t.Fatalf("ParseDSN: %v", err)
			}
			if len(d.Recipients) != 1 || d.Header.Get("Mime-Version") != "1.0" {
				t.Fatalf("recipients %d, header %v", len(d.Recipients), d.Header)
			}
			if got := d.OriginalHeader.Get("Message-Id"); got != tt.msgID || (tt.msgID == "") != (d.OriginalHeader == nil) {
				t.Fatalf("OriginalHeader = %v, want Message-ID %q", d.OriginalHeader, tt.msgID)
			}
		})
	}
}

type countingReader struct {
	r io.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

func TestParseDSNReadBound(t *testing.T) {
	head := strings.TrimSuffix(report(oneRecipient), "--b--\r\n") + "--b\r\nContent-Type: message/rfc822\r\n\r\n"
	tests := []struct {
		name string
		rest string
		max  int
		orig bool
	}{
		{"short header and a large body", "Message-ID: <m1@example.com>\r\n\r\n" + strings.Repeat("y", 2*MaxDSNBytes) + "\r\n--b--\r\n", 16 << 10, true},
		{"a body with no header", strings.Repeat("y", 2*MaxDSNBytes) + "\r\n--b--\r\n", MaxOriginalHeaderBytes + 16<<10, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cr := &countingReader{r: strings.NewReader(head + tt.rest)}
			d, err := ParseDSN(cr)
			if err != nil {
				t.Fatal(err)
			}
			if (d.OriginalHeader != nil) != tt.orig {
				t.Fatalf("OriginalHeader = %v", d.OriginalHeader)
			}
			if read := cr.n - len(head); read > tt.max {
				t.Fatalf("read %d bytes of the returned message, limit %d", read, tt.max)
			}
		})
	}
}

func TestParseDSNReaderErrorInReturnedMessage(t *testing.T) {
	boom := errors.New("disk on fire")
	in := strings.TrimSuffix(report(oneRecipient), "--b--\r\n") + "--b\r\nContent-Type: message/rfc822\r\n\r\nMessage-ID: <m1@example.com>\r\n" + strings.Repeat("X-Pad: z\r\n", 2000)
	d, err := ParseDSN(io.MultiReader(strings.NewReader(in), failingReader{boom}))
	if !errors.Is(err, boom) || d != nil {
		t.Fatalf("ParseDSN = %v, %v; want the reader's error and no result", d, err)
	}
}

func TestParseDSNRejects(t *testing.T) {
	tests := []struct {
		file string
		want error
	}{
		{"mdn.eml", ErrNotDSN},
		{"plain.eml", ErrNotDSN},
		{"no-final-recipient.eml", ErrMalformedDSN},
		{"no-status-part.eml", ErrMalformedDSN},
	}
	for _, tt := range tests {
		_, err := ParseDSN(bytes.NewReader(readFixture(t, tt.file)))
		if !errors.Is(err, tt.want) {
			t.Errorf("%s: error = %v, want %v", tt.file, err, tt.want)
		}
		if err != nil && strings.Contains(err.Error(), "example.") {
			t.Errorf("%s: error exposes content: %v", tt.file, err)
		}
	}
}

func report(statusBody string) string {
	return "MIME-Version: 1.0\r\nContent-Type: multipart/report; report-type=delivery-status; boundary=b\r\n\r\n" +
		"--b\r\nContent-Type: text/plain\r\n\r\nx\r\n" +
		"--b\r\nContent-Type: message/delivery-status\r\n\r\n" + statusBody + "\r\n--b--\r\n"
}

func base64Spaced(s string) string {
	enc := base64.StdEncoding.EncodeToString([]byte(s))
	var b strings.Builder
	for i := 0; i < len(enc); i += 16 {
		b.WriteString(enc[i:min(i+16, len(enc))])
		b.WriteString(" \t \r\n")
	}
	return b.String()
}

const oneRecipient = "Reporting-MTA: dns; mx.example.com\r\n\r\nFinal-Recipient: rfc822; a@example.net\r\nAction: failed\r\nStatus: 5.1.1\r\n"

func TestParseDSNGenerated(t *testing.T) {
	many := func(n int) string {
		var b strings.Builder
		b.WriteString("Reporting-MTA: dns; mx.example.com\r\n")
		for i := range n {
			fmt.Fprintf(&b, "\r\nFinal-Recipient: rfc822; r%d@example.net\r\nAction: failed\r\nStatus: 5.1.1\r\n", i)
		}
		return b.String()
	}
	nest := func(depth int) string {
		s := strings.TrimPrefix(report(oneRecipient), "MIME-Version: 1.0\r\n")
		for i := range depth {
			b := fmt.Sprintf("n%d", i)
			s = "Content-Type: multipart/mixed; boundary=" + b + "\r\n\r\n--" + b + "\r\n" + s + "\r\n--" + b + "--\r\n"
		}
		return "MIME-Version: 1.0\r\n" + s
	}
	parts := func(n int) string {
		var b strings.Builder
		b.WriteString("MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n")
		for range n {
			b.WriteString("--b\r\nContent-Type: text/plain\r\n\r\nx\r\n")
		}
		b.WriteString("--b\r\nContent-Type: message/delivery-status\r\n\r\n" + oneRecipient + "\r\n--b--\r\n")
		return b.String()
	}
	tests := []struct {
		name string
		in   string
		want error
		n    int
	}{
		{"one recipient", report(oneRecipient), nil, 1},
		{"recipient limit", report(many(MaxRecipients)), nil, MaxRecipients},
		{"over recipient limit", report(many(MaxRecipients + 1)), ErrTooLarge, 0},
		{"over recipient limit without per-message fields", report(strings.TrimPrefix(many(MaxRecipients+1), "Reporting-MTA: dns; mx.example.com\r\n\r\n")), ErrTooLarge, 0},
		{"line with an invalid field name continues the field before it", report(oneRecipient + "Bad Field: x\r\n"), nil, 1},
		{"invalid field name at the start of a group", report(oneRecipient + "\r\nBad Field: secret-dave@example.com\r\n"), ErrMalformedDSN, 0},
		{"line that starts with a colon at the start of a group", report(":secret-dave@example.com\r\n" + oneRecipient), ErrMalformedDSN, 0},
		{"whitespace before the colon", report(strings.ReplaceAll(oneRecipient, ": ", " : ")), nil, 1},
		{"group with neither recipient field", report(oneRecipient + "\r\nAction: failed\r\nRemote-MTA: dns; mx.example.net\r\n"), ErrMalformedDSN, 0},
		{"original recipient only", report("Original-Recipient: rfc822; a@example.net\r\nAction: failed\r\nStatus: 5.1.1\r\n"), nil, 1},
		{"two recipients in one group", report("Final-Recipient: rfc822; a@example.net\r\nAction: failed\r\nFinal-Recipient: rfc822; b@example.net\r\nAction: failed\r\n"), ErrMalformedDSN, 0},
		{"unparseable header in the part before the report", strings.Replace(report(oneRecipient), "Content-Type: text/plain\r\n", "Content-Type: text/plain\r\nsecret-erin@example.com\r\n", 1), nil, 1},
		{"unparseable header in the delivery-status part", strings.Replace(report(oneRecipient), "Content-Type: message/delivery-status\r\n", "Content-Type: message/delivery-status\r\nsecret-erin@example.com\r\n", 1), ErrMalformedDSN, 0},
		{"unparseable header in the delivery-status part of an undeclared report", strings.Replace(strings.Replace(report(oneRecipient), "report-type=delivery-status; ", "", 1), "Content-Type: message/delivery-status\r\n", "Content-Type: message/delivery-status\r\nsecret-erin@example.com\r\n", 1), ErrMalformedDSN, 0},
		{"skipped part longer than the line limit", strings.Replace(report(oneRecipient), "Content-Type: text/plain\r\n\r\nx\r\n", "Content-Type: text/plain\r\nsecret-erin@example.com\r\n\r\n"+strings.Repeat("x\r\n", maxSkippedLines+1), 1), ErrMalformedDSN, 0},
		{"repeated action with another value", report(oneRecipient + "Action: delivered\r\n"), ErrMalformedDSN, 0},
		{"repeated status with another value", report(oneRecipient + "Status: 5.7.1\r\n"), ErrMalformedDSN, 0},
		{"repeated action with the same value", report(oneRecipient + "action: FAILED\r\n"), nil, 1},
		{"repeated status with a comment", report(oneRecipient + "Status: 5.1.1 (user unknown)\r\n"), nil, 1},
		{"repeated final recipient with other spacing and domain case", report(oneRecipient + "Final-Recipient: RFC822;a@EXAMPLE.net (Alice)\r\n"), nil, 1},
		{"repeated final recipient differing in local-part case", report(oneRecipient + "Final-Recipient: rfc822; A@example.net\r\n"), ErrMalformedDSN, 0},
		{"header lines within the limit", strings.Repeat("X-A: b\r\n", MaxFields-2) + report(oneRecipient), nil, 1},
		{"header lines over the limit", strings.Repeat("X-A: b\r\n", MaxFields+1) + report(oneRecipient), ErrTooLarge, 0},
		{"base64 with spaces and tabs", strings.Replace(report(base64Spaced(oneRecipient)), "Content-Type: message/delivery-status\r\n", "Content-Type: message/delivery-status\r\nContent-Transfer-Encoding: base64\r\n", 1), nil, 1},
		{"field limit", report(oneRecipient + strings.Repeat("X-A: b\r\n", MaxFields)), ErrTooLarge, 0},
		{"exactly MaxDSNBytes", "Content-Type: message/delivery-status\r\n\r\n" + oneRecipient + strings.Repeat("\r\n", (MaxDSNBytes-len("Content-Type: message/delivery-status\r\n\r\n"+oneRecipient))/2), nil, 1},
		{"one byte over MaxDSNBytes", "Content-Type: message/delivery-status\r\n\r\n" + oneRecipient + strings.Repeat("\r\n", (MaxDSNBytes-len("Content-Type: message/delivery-status\r\n\r\n"+oneRecipient))/2) + "\n", ErrTooLarge, 0},
		{"secret transfer encoding", strings.Replace(report(oneRecipient), "Content-Type: message/delivery-status\r\n", "Content-Type: message/delivery-status\r\nContent-Transfer-Encoding: secret-bob@example.com\r\n", 1), ErrMalformedDSN, 0},
		{"secret report-type", strings.Replace(report(oneRecipient), "report-type=delivery-status", `report-type="secret alice@example.com"`, 1), ErrNotDSN, 0},
		{"nesting within limit", nest(MaxMIMEDepth - 2), nil, 1},
		{"nesting over limit", nest(MaxMIMEDepth + 1), ErrTooLarge, 0},
		{"parts within limit", parts(MaxMIMEParts - 1), nil, 1},
		{"parts over limit", parts(MaxMIMEParts + 1), ErrTooLarge, 0},
		{"large human part", strings.Replace(report(oneRecipient), "\r\nx\r\n", "\r\n"+strings.Repeat("x", MaxDSNBytes)+"\r\n", 1), ErrTooLarge, 0},
		{"large original message after the report is not read", strings.Replace(report(oneRecipient), "--b--", "--b\r\nContent-Type: message/rfc822\r\n\r\n"+strings.Repeat("y", 2*MaxDSNBytes)+"\r\n--b--", 1), nil, 1},
		{"field too large", report("Reporting-MTA: dns; mx.example.com\r\n\r\nFinal-Recipient: rfc822; a@example.net\r\nAction: failed\r\nDiagnostic-Code: smtp; 550 " + strings.Repeat("z", MaxFieldBytes) + "\r\n"), ErrTooLarge, 0},
		{"folded field too large", report("Reporting-MTA: dns; mx.example.com\r\n\r\nFinal-Recipient: rfc822; a@example.net\r\nAction: failed\r\nDiagnostic-Code: smtp; 550 a\r\n" + strings.Repeat(" "+strings.Repeat("z", 1000)+"\r\n", 70)), ErrTooLarge, 0},
		{"control character", report(strings.Replace(oneRecipient, "Status: 5.1.1", "Status: 5.1.1\x1b[2J", 1)), ErrMalformedDSN, 0},
		{"line that is not a field continues the field before it", report(oneRecipient + "garbage line\r\n"), nil, 1},
		{"line that is not a field at the start of a group", report(oneRecipient + "\r\ngarbage secret-dave@example.com\r\n"), ErrMalformedDSN, 0},
		{"continuation first", report(" continued\r\n" + oneRecipient), ErrMalformedDSN, 0},
		{"no recipients", report("Reporting-MTA: dns; mx.example.com\r\n"), ErrMalformedDSN, 0},
		{"no action", report("Final-Recipient: rfc822; a@example.net\r\nStatus: 5.1.1\r\n"), nil, 1},
		{"no final recipient after a valid group", report(oneRecipient + "\r\nAction: failed\r\nStatus: 5.1.1\r\n"), ErrMalformedDSN, 0},
		{"invalid parameter on another part", strings.Replace(report(oneRecipient), "Content-Type: text/plain\r\n", "Content-Type: text/plain; charset\r\n", 1), nil, 1},
		{"invalid parameter on the delivery-status part", strings.Replace(report(oneRecipient), "Content-Type: message/delivery-status\r\n", "Content-Type: message/delivery-status; charset\r\n", 1), nil, 1},
		{"invalid parameter on a multipart", strings.Replace(report(oneRecipient), "boundary=b\r\n", "boundary=b; secret-carol@example.com\r\n", 1), ErrMalformedDSN, 0},
		{"unparseable top-level content type", "Content-Type: text/plain charset=x\r\n\r\n" + oneRecipient, ErrNotDSN, 0},
		{"empty part", report(""), ErrMalformedDSN, 0},
		{"unsupported transfer encoding", strings.Replace(report(oneRecipient), "Content-Type: message/delivery-status\r\n", "Content-Type: message/delivery-status\r\nContent-Transfer-Encoding: x-uuencode\r\n", 1), ErrMalformedDSN, 0},
		{"invalid base64", strings.Replace(report("!!!!"), "Content-Type: message/delivery-status\r\n", "Content-Type: message/delivery-status\r\nContent-Transfer-Encoding: base64\r\n", 1), ErrMalformedDSN, 0},
		{"quoted-printable", strings.Replace(report("Reporting-MTA: dns; mx.example.com\r\n\r\nFinal-Recipient: rfc822; a@example.net\r\nAction: failed\r\nStatus: 5.1.1\r\nDiagnostic-Code: smtp; 550 5.1.1 caf=C3=A9\r\n"), "Content-Type: message/delivery-status\r\n", "Content-Type: message/delivery-status\r\nContent-Transfer-Encoding: quoted-printable\r\n", 1), nil, 1},
		{"missing boundary parameter", "MIME-Version: 1.0\r\nContent-Type: multipart/report; report-type=delivery-status\r\n\r\nx\r\n", ErrMalformedDSN, 0},
		{"truncated", strings.TrimSuffix(report(oneRecipient), "\r\n--b--\r\n"), ErrMalformedDSN, 0},
		{"empty input", "", ErrMalformedDSN, 0},
		{"no content type", "Subject: x\r\n\r\nbody\r\n", ErrNotDSN, 0},
		{"bare delivery-status", "Content-Type: message/delivery-status\r\n\r\n" + oneRecipient, nil, 1},
		{"report-type missing", strings.Replace(report(oneRecipient), "report-type=delivery-status; ", "", 1), nil, 1},
		{"feedback report", strings.Replace(report(oneRecipient), "report-type=delivery-status", "report-type=feedback-report", 1), ErrNotDSN, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := ParseDSN(strings.NewReader(tt.in))
			if !errors.Is(err, tt.want) || (tt.want == nil && err != nil) {
				t.Fatalf("error = %v, want %v", err, tt.want)
			}
			if err != nil {
				if d != nil {
					t.Fatal("partial result returned with an error")
				}
				if strings.Contains(err.Error(), "example.") || strings.Contains(err.Error(), "secret") {
					t.Fatalf("error exposes content: %v", err)
				}
				return
			}
			if len(d.Recipients) != tt.n {
				t.Fatalf("%d recipients, want %d", len(d.Recipients), tt.n)
			}
		})
	}
}

type failingReader struct{ err error }

func (f failingReader) Read([]byte) (int, error) { return 0, f.err }

func TestParseDSNReaderError(t *testing.T) {
	boom := errors.New("disk on fire")
	r := io.MultiReader(strings.NewReader(report(oneRecipient)[:80]), failingReader{boom})
	if _, err := ParseDSN(r); !errors.Is(err, boom) {
		t.Fatalf("error = %v, want the reader's error", err)
	}
}

func TestRecipientClassifyDeterministic(t *testing.T) {
	for _, tt := range dsnCases {
		d, err := ParseDSN(bytes.NewReader(readFixture(t, tt.file)))
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range d.Recipients {
			first := r.Classify()
			for range 100 {
				if !reflect.DeepEqual(r.Classify(), first) {
					t.Fatalf("%s: result changed between runs", tt.file)
				}
			}
		}
	}
}

func TestDSNSuppressionConsiderOnlyWithAddressEvidence(t *testing.T) {
	actions := []Action{ActionFailed, ActionDelayed, ActionDelivered, ActionRelayed, ActionExpanded, "unknown-action"}
	replies := []*Reply{nil, {Code: 550, Lines: []string{""}}, {Code: 452, Lines: []string{""}}, {Code: 556, Lines: []string{""}},
		{Code: 550, Status: mustStatus(t, "5.7.1"), Lines: []string{""}}, {Code: 550, Status: mustStatus(t, "5.1.1"), Lines: []string{""}},
		{Code: 452, Status: mustStatus(t, "4.2.2"), Lines: []string{""}}, {Code: 550, Status: mustStatus(t, "5.1.1"), Lines: []string{"", "5.7.1 blocked"}}}
	addressRules := map[string]bool{"x.1.recipient": true, "x.1.null-mx": true, "556.domain": true, "x.7.owner-changed": true}
	for _, a := range actions {
		subjects, details := registryBounds()
		for subject := range subjects {
			for detail := range details {
				for _, cls := range []int{0, 2, 4, 5} {
					st := Status{class: uint16(cls), subject: uint16(subject), detail: uint16(detail)}
					if cls == 0 {
						st = Status{}
					}
					for _, rp := range replies {
						res := Recipient{FinalRecipient: Address{Address: "a@example.net"}, Action: a, Status: st, Diagnostic: Diagnostic{Reply: rp}}.Classify()
						if res.Suppression != SuppressionConsider {
							continue
						}
						if a != ActionFailed || res.Failure != FailurePermanent || len(res.Conflicts) > 0 ||
							!slices.ContainsFunc(res.Basis, func(e Evidence) bool { return addressRules[e.Rule] }) {
							t.Fatalf("consider for %s %s %+v: %+v", a, st, rp, res)
						}
					}
				}
			}
		}
	}
}

func BenchmarkParseDSN(b *testing.B) {
	raw, err := os.ReadFile(filepath.Join("testdata", "dsn", "postfix-gmail.eml"))
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		d, err := ParseDSN(bytes.NewReader(raw))
		if err != nil {
			b.Fatal(err)
		}
		_ = d.Recipients[0].Classify()
	}
}

func FuzzParseDSN(f *testing.F) {
	entries, err := os.ReadDir(filepath.Join("testdata", "dsn"))
	if err != nil {
		f.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".eml") {
			b, err := os.ReadFile(filepath.Join("testdata", "dsn", e.Name()))
			if err != nil {
				f.Fatal(err)
			}
			f.Add(b)
		}
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		d, err := ParseDSN(bytes.NewReader(b))
		if err != nil {
			if !errors.Is(err, ErrNotDSN) && !errors.Is(err, ErrMalformedDSN) && !errors.Is(err, ErrTooLarge) {
				t.Fatalf("unexpected error type: %v", err)
			}
			if d != nil {
				t.Fatal("partial result with an error")
			}
			return
		}
		if len(d.Recipients) == 0 || len(d.Recipients) > MaxRecipients {
			t.Fatalf("%d recipients", len(d.Recipients))
		}
		if len(d.Anomalies) > maxAnomalies {
			t.Fatalf("%d anomalies", len(d.Anomalies))
		}
		for _, r := range d.Recipients {
			if rp := r.Diagnostic.Reply; rp != nil && (len(rp.Lines) == 0 || len(rp.Lines) > MaxReplyLines) {
				t.Fatalf("diagnostic reply with %d lines", len(rp.Lines))
			}
			res := r.Classify()
			if res.Suppression == SuppressionConsider && (r.Action != ActionFailed || res.Failure != FailurePermanent || len(res.Conflicts) > 0 ||
				(res.Category != CategoryRecipientUnknown && res.Category != CategoryDomainUnknown)) {
				t.Fatalf("consider without a clean permanent failure: %+v", res)
			}
		}
	})
}

func TestParseDSNFieldForms(t *testing.T) {
	d, err := ParseDSN(strings.NewReader(report("Reporting-MTA: mx.example.com\r\nArrival-Date: not a date\r\n\r\n" +
		"Final-Recipient: a@example.net\r\nAction: Failed (gave up)\r\nStatus: 5.1.1 (user unknown)\r\nDiagnostic-Code: smtp; mailbox unavailable\r\n")))
	if err != nil {
		t.Fatal(err)
	}
	r := d.Recipients[0]
	if d.ReportingMTA != (MTA{Name: "mx.example.com"}) || !d.ArrivalDate.IsZero() {
		t.Errorf("per-message = %+v %v", d.ReportingMTA, d.ArrivalDate)
	}
	if r.FinalRecipient != (Address{Address: "a@example.net"}) || r.Action != ActionFailed || r.Status.String() != "5.1.1" {
		t.Errorf("recipient = %+v", r)
	}
	if r.Diagnostic.Type != "smtp" || r.Diagnostic.Reply != nil || r.Diagnostic.Text != "mailbox unavailable" {
		t.Errorf("diagnostic = %+v", r.Diagnostic)
	}
}

func TestDSNConflictsWithDiagnostic(t *testing.T) {
	tests := []struct {
		name     string
		group    string
		conflict ConflictKind
		category Category
	}{
		{"status vs diagnostic enhanced code", "Status: 5.1.1\r\nDiagnostic-Code: smtp; 550 5.7.1 Blocked by policy\r\n", ConflictStatusDiagnosticMismatch, CategoryRecipientUnknown},
		{"less specific status in another subject", "Status: 5.1.0\r\nDiagnostic-Code: smtp; 550 5.7.1 Blocked by policy\r\n", ConflictStatusDiagnosticMismatch, CategoryUnknown},
		{"flattened lines with different codes", "Status: 5.1.1\r\nDiagnostic-Code: smtp; 550-5.1.1 x 550 5.7.1 blocked\r\n", ConflictLineStatusMismatch, CategoryRecipientUnknown},
		{"status comment before the code", "Status: (see below) 5.1.1\r\n", "", CategoryRecipientUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := ParseDSN(strings.NewReader(report("Final-Recipient: rfc822; a@example.net\r\nAction: failed\r\n" + tt.group)))
			if err != nil {
				t.Fatal(err)
			}
			res := d.Recipients[0].Classify()
			var kinds []ConflictKind
			for _, c := range res.Conflicts {
				kinds = append(kinds, c.Kind)
			}
			if tt.conflict == "" {
				if len(kinds) != 0 || res.Suppression != SuppressionConsider {
					t.Fatalf("got %v %s", kinds, res)
				}
			} else if !slices.Contains(kinds, tt.conflict) || res.Suppression == SuppressionConsider {
				t.Fatalf("got %v %s, want conflict %s and no consider", kinds, res, tt.conflict)
			}
			if res.Category != tt.category {
				t.Fatalf("category %s, want %s", res.Category, tt.category)
			}
		})
	}
}

func TestDiagnosticReplyFlattened(t *testing.T) {
	r := diagnosticReply("550-5.1.1 The email account that you tried to reach does not exist. Please try 550-5.1.1 double-checking. 550 5.1.1 https://support.google.com/mail/?p=NoSuchUser gsmtp")
	want := []string{"The email account that you tried to reach does not exist. Please try", "double-checking.", "https://support.google.com/mail/?p=NoSuchUser gsmtp"}
	if r == nil || r.Code != 550 || r.Status.String() != "5.1.1" || !reflect.DeepEqual(r.Lines, want) {
		t.Fatalf("diagnosticReply = %+v", r)
	}
}

func TestSplitFlattened(t *testing.T) {
	tests := []struct {
		text string
		want []string
	}{
		{"a", []string{"a"}},
		{"", []string{""}},
		{"a 550-b 550 c", []string{"a", "b", "c"}},
		{"a 550 b", []string{"a", "b"}},
		{"a 550", []string{"a 550"}},
		{"a 5501 b 550x c", []string{"a 5501 b 550x c"}},
		{"a 551-b", []string{"a 551-b"}},
		{"a 550-550-b", []string{"a", "550-b"}},
		{"a 550 550 b", []string{"a", "550 b"}},
		{"a  550-b", []string{"a ", "b"}},
		{" 550-a", []string{"", "a"}},
		{"a 550-", []string{"a", ""}},
	}
	for _, tt := range tests {
		if got := splitFlattened(tt.text, "550"); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("splitFlattened(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}

func TestDiagnosticReplyLineLimit(t *testing.T) {
	flat := func(lines int) string {
		return "550-5.1.1 a" + strings.Repeat(" 550-5.1.1 a", lines-2) + " 550 5.1.1 a"
	}
	if r := diagnosticReply(flat(MaxReplyLines)); r == nil || len(r.Lines) != MaxReplyLines {
		t.Fatalf("reply at the line limit = %+v", r)
	}
	if r := diagnosticReply(flat(MaxReplyLines + 1)); r != nil {
		t.Fatalf("reply over the line limit has %d lines, want nil", len(r.Lines))
	}
	group := "Final-Recipient: rfc822; a@example.net\r\nAction: failed\r\nStatus: 5.1.1\r\nDiagnostic-Code: smtp; 550-x" +
		strings.Repeat(" 550-a", (MaxFieldBytes-40)/6) + "\r\n"
	var b strings.Builder
	for b.Len()+len(group)+2 < MaxDSNBytes-512 {
		b.WriteString(group + "\r\n")
	}
	d, err := ParseDSN(strings.NewReader(report(b.String())))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range d.Recipients {
		if r.Diagnostic.Reply != nil || r.Diagnostic.Text == "" {
			t.Fatalf("diagnostic over the line limit = reply %v, %d bytes of text", r.Diagnostic.Reply, len(r.Diagnostic.Text))
		}
		if res := r.Classify(); res.Category != CategoryRecipientUnknown || res.Suppression != SuppressionConsider {
			t.Fatalf("classification without the diagnostic reply = %s", res)
		}
	}
}

func TestEvidenceRuleNames(t *testing.T) {
	known := map[string]bool{"first-digit": true, "action": true, "class": true, "undefined": true, "unregistered": true,
		"subject-only": true, "recipient-evaluated": true, "recipient-not-evaluated": true, "unrecognized": true}
	for _, r := range statusRules {
		known[r.id] = true
	}
	for _, r := range codeRules {
		known[r.id] = true
	}
	check := func(res Result) {
		t.Helper()
		for _, e := range res.Basis {
			if !known[e.Rule] {
				t.Fatalf("rule %q is not a table row and is not listed in the Evidence doc: %+v", e.Rule, res)
			}
		}
	}
	stages := []Stage{StageUnknown, StageConnect, StageRCPT, StageMessage, StageLMTPRecipient, Stage("bogus")}
	statuses := []Status{{}, mustStatus(t, "5.1.1"), mustStatus(t, "5.0.0"), mustStatus(t, "4.7.40"), mustStatus(t, "5.1.99"), mustStatus(t, "2.0.0")}
	for _, st := range statuses {
		for _, code := range []int{250, 451, 550, 556} {
			for _, stage := range stages {
				check(ClassifyReply(Reply{Code: code, Status: st, Lines: []string{""}}, stage))
			}
			for _, a := range []Action{"", ActionFailed, ActionDelayed, ActionDelivered, "other"} {
				check(Recipient{Action: a, Status: st}.Classify())
				check(Recipient{Action: a, Status: st, Diagnostic: Diagnostic{Reply: &Reply{Code: code, Lines: []string{""}}}}.Classify())
			}
		}
	}
}
