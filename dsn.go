package bounce

import (
	"bufio"
	"cmp"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Limits applied by ParseDSN. Input over a limit returns an error wrapping
// ErrTooLarge and no partial result, except for MaxOriginalHeaderBytes.
const (
	// MaxDSNBytes bounds the bytes read from the reader. Reading stops after
	// the delivery-status part and the header of the returned message that
	// may follow it. The body of the returned message is read at most as
	// far as the read-ahead of the internal buffers (a few KiB) and is
	// never buffered.
	MaxDSNBytes = 4 << 20
	// MaxOriginalHeaderBytes bounds the header of the returned message. A
	// longer header is not an error: DSN.OriginalHeader stays nil.
	MaxOriginalHeaderBytes = 64 << 10
	// MaxMIMEDepth bounds multipart nesting.
	MaxMIMEDepth = 8
	// MaxMIMEParts bounds the parts examined in one multipart entity.
	MaxMIMEParts = 64
	// MaxRecipients bounds the recipient groups in one DSN.
	MaxRecipients = 1000
	// MaxFieldBytes bounds one unfolded DSN field.
	MaxFieldBytes = 64 << 10
	// MaxFields bounds the fields in one delivery-status part, across all
	// groups, and the lines of the notification's header.
	MaxFields = 10000
)

var (
	// ErrNotDSN reports a message that is not a delivery status
	// notification: no message/delivery-status or
	// message/global-delivery-status part, or a report of another type,
	// such as a message disposition notification (RFC 8098).
	ErrNotDSN = errors.New("bounce: not a delivery status notification")

	// ErrMalformedDSN reports a delivery status notification whose MIME
	// structure or fields cannot be parsed (RFC 3464, RFC 6522).
	ErrMalformedDSN = errors.New("bounce: malformed delivery status notification")
)

// Action is the Action field of a DSN recipient (RFC 3464 section 2.3.3),
// lowercased. A value outside the constants is kept as sent, lowercased.
type Action string

// Actions defined by RFC 3464 section 2.3.3.
const (
	ActionFailed    Action = "failed"    // final: the message could not be delivered
	ActionDelayed   Action = "delayed"   // not final: the reporting MTA is still trying
	ActionDelivered Action = "delivered" // final: delivered to the recipient's mailbox
	ActionRelayed   Action = "relayed"   // handed to a system that sends no further DSNs
	ActionExpanded  Action = "expanded"  // delivered to an alias or list and expanded
)

// AnomalyKind names a deviation from RFC 3464 or RFC 6522 that ParseDSN
// tolerated.
type AnomalyKind string

// Anomaly kinds.
const (
	// AnomalyPartSkipped: a MIME part before the delivery-status part has
	// a header or a Content-Type that cannot be parsed, and was skipped.
	AnomalyPartSkipped AnomalyKind = "part_skipped"
	// AnomalyFieldSyntax: a line of the delivery-status part is not a
	// well-formed field. It has whitespace between the field name and the
	// colon, or it is neither a field nor a folded line and was read as a
	// continuation of the field before it.
	AnomalyFieldSyntax AnomalyKind = "field_syntax"
	// AnomalyGrouping: no empty line separates the per-message fields from
	// the fields of the first recipient.
	AnomalyGrouping AnomalyKind = "grouping"
	// AnomalyMissingField: a field that RFC 3464 requires is absent:
	// Reporting-MTA, Final-Recipient (Original-Recipient then identifies
	// the recipient), Action or Status.
	AnomalyMissingField AnomalyKind = "missing_field"
	// AnomalyInvalidValue: a value cannot be read as RFC 3464 defines it: a
	// Status that is not an enhanced status code, a date that does not
	// parse, or a Diagnostic-Code without a type.
	AnomalyInvalidValue AnomalyKind = "invalid_value"
)

// Anomaly is one deviation that ParseDSN tolerated instead of rejecting
// the notification. Detail names the part, the line, the recipient group
// or the field, never its content. Anomalies do not change a
// classification.
type Anomaly struct {
	Kind   AnomalyKind `json:"kind"`
	Detail string      `json:"detail"`
}

// Field is one DSN field as sent, with folded lines joined by a space.
type Field struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Address is a typed address field, such as "rfc822; alice@example.com".
// Type is lowercased. For the rfc822 type, the utf-8 type and a value
// without a type, Address is the address without the angle brackets around
// it and without a comment after it. For the utf-8 type (RFC 6533), each
// \x{HEX} sequence is also decoded to its character, so
// "utf-8; jos\x{E9}@example.net" gives "jos\u00e9@example.net". For any
// other type it is kept as sent. The value as sent is in Fields.
type Address struct {
	Type    string `json:"type,omitempty"`
	Address string `json:"address"`
}

// MTA is a typed MTA name field, such as "dns; mx.example.com". A comment
// after the name, such as an IP address in parentheses, is not part of
// Name; the value as sent is in Fields.
type MTA struct {
	Type string `json:"type,omitempty"`
	Name string `json:"name"`
}

// Diagnostic is the Diagnostic-Code field of a DSN recipient.
type Diagnostic struct {
	// Type is the diagnostic type, lowercased, such as "smtp" or
	// "x-postfix".
	Type string `json:"type,omitempty"`
	// Text is the diagnostic after the type, with folded lines joined.
	Text string `json:"text,omitempty"`
	// Reply is the SMTP reply in Text when Text starts with a valid reply
	// code and Type is "smtp" or the field has no type; nil otherwise. A
	// multiline reply that the reporting MTA flattened into one line is
	// split back into lines at each later occurrence of the same reply
	// code; one that splits into more than MaxReplyLines lines is not
	// parsed and Reply is nil.
	Reply *Reply `json:"reply,omitempty"`
}

// DSN is a parsed delivery status notification: the header of the
// notification, the per-message fields, one entry per recipient (RFC 3464
// section 2), and the header of the returned message when the report
// carries it.
type DSN struct {
	// Header is the header of the notification message itself, with field
	// names in canonical form. Its To field is the address the
	// notification was sent to, which holds the VERP token of a sender
	// that uses one; some reporting MTAs also set References, In-Reply-To
	// or X-Failed-Recipients. Values are kept as sent: RFC 2047 words are
	// not decoded and control characters are not removed.
	Header mail.Header `json:"header,omitempty"`

	ReportingMTA       MTA         `json:"reporting_mta,omitzero"`
	DSNGateway         MTA         `json:"dsn_gateway,omitzero"`
	ReceivedFromMTA    MTA         `json:"received_from_mta,omitzero"`
	OriginalEnvelopeID string      `json:"original_envelope_id,omitempty"`
	ArrivalDate        time.Time   `json:"arrival_date,omitzero"`
	Fields             []Field     `json:"fields"`
	Recipients         []Recipient `json:"recipients"`

	// Anomalies lists the deviations from RFC 3464 and RFC 6522 that were
	// tolerated while reading this notification, in the order found; at
	// most 64 are kept. It is empty for a notification that follows both.
	Anomalies []Anomaly `json:"anomalies,omitempty"`

	// OriginalHeader is the header of the returned message (RFC 6522
	// section 3), such as its Message-ID, with values kept as sent like
	// those of Header. It is read from the part that follows the
	// delivery-status part when that part is message/rfc822,
	// text/rfc822-headers, message/global or message/global-headers, and
	// is nil when there is no such part, when its header cannot be parsed
	// or when it is longer than MaxOriginalHeaderBytes. The body of the
	// returned message is not read.
	OriginalHeader mail.Header `json:"original_header,omitempty"`
}

// Recipient is one per-recipient group of a DSN.
type Recipient struct {
	OriginalRecipient Address `json:"original_recipient,omitzero"`
	// FinalRecipient is the Final-Recipient field; the zero Address when
	// the group has none and OriginalRecipient identifies the recipient.
	FinalRecipient Address `json:"final_recipient"`
	// Action is the Action field; "" when the group has none, as in the
	// reports Haraka sends for a failure without a remote reply.
	Action Action `json:"action"`
	// Status is the Status field; the zero Status when it is missing or
	// not a valid enhanced status code, whose raw value stays in Fields.
	Status          Status     `json:"status,omitzero"`
	RemoteMTA       MTA        `json:"remote_mta,omitzero"`
	Diagnostic      Diagnostic `json:"diagnostic,omitzero"`
	LastAttemptDate time.Time  `json:"last_attempt_date,omitzero"`
	WillRetryUntil  time.Time  `json:"will_retry_until,omitzero"`
	FinalLogID      string     `json:"final_log_id,omitempty"`
	// Fields holds every field of the group in order, including those
	// above and extension fields such as X-Postfix-Sender.
	Fields []Field `json:"fields"`
}

// Classify classifies the recipient's outcome. Action decides whether it
// is a failure: delivered, relayed and expanded are FailureNone, delayed is
// FailureTemporary, and failed takes its permanence from the Status class
// (RFC 3464 allows failed with a 4.x.x Status: the reporting MTA gave up on
// a transient condition, so Retry is RetryUnknown). A missing Action or one
// outside the constants is FailureUnknown. The Category comes from
// Status or, when Status is missing or less specific in the same class
// (such as 5.0.0), from the enhanced code in Diagnostic-Code. Without a
// valid Status, the reply code in Diagnostic-Code stands in for its class.
//
// For Action delayed, Retry is RetryWait: the reporting MTA is still
// retrying until WillRetryUntil, and sending again would duplicate the
// message. Action relayed is FailureNone with any Status: RFC 3464 section
// 2.3.3 allows a failure Status when information was lost in relaying.
func (r Recipient) Classify() Result {
	return classify(input{
		reply:     r.Diagnostic.Reply,
		dsn:       true,
		action:    r.Action,
		status:    r.Status,
		recipient: cmp.Or(r.FinalRecipient.Address, r.OriginalRecipient.Address),
	})
}

// ParseDSN reads one RFC 5322 message and parses the delivery status
// notification in it: a multipart/report (RFC 6522) with a
// message/delivery-status part (RFC 3464), or the RFC 6533
// global-delivery-status equivalents. The report may be nested in other
// multipart entities; message/rfc822 parts are never entered. A part
// that is not multipart and whose Content-Type cannot be parsed is skipped.
// The header of the notification and, when the next part holds it, the
// header of the returned message are kept for matching the notification to
// the message that was sent.
//
// Errors wrap ErrNotDSN, ErrMalformedDSN or ErrTooLarge and name the line
// or part, never its content; an error returned by r is returned
// unchanged.
//
// Deviations that leave the recipients readable are tolerated and listed
// in DSN.Anomalies: a missing Reporting-MTA, Action or Status, an invalid
// Status, a group identified by Original-Recipient alone, fields with
// whitespace before the colon, unfolded continuation lines, and a part
// whose header cannot be parsed. A recipient group with neither
// Final-Recipient nor Original-Recipient is malformed.
func ParseDSN(r io.Reader) (*DSN, error) {
	lr := &limitReader{r: r, left: MaxDSNBytes}
	hl := &headerLines{r: lr, left: MaxFields}
	msg, err := mail.ReadMessage(bufio.NewReader(hl))
	if hl.exceeded {
		return nil, fmt.Errorf("%w: the notification header has over %d lines", ErrTooLarge, MaxFields)
	}
	if err != nil {
		return nil, lr.wrap(err, "message header")
	}
	an := &anomalies{}
	w := walker{lr: lr, an: an}
	found, err := w.find(textproto.MIMEHeader(msg.Header), msg.Body, 0)
	if err != nil {
		return nil, err
	}
	if !found {
		if w.declared {
			return nil, fmt.Errorf("%w: multipart/report declares delivery-status but has no delivery-status part", ErrMalformedDSN)
		}
		if w.skipped > 0 {
			return nil, fmt.Errorf("%w: no delivery-status part among the parts whose header can be parsed", ErrMalformedDSN)
		}
		switch w.otherReport {
		case "":
		case "disposition-notification", "feedback-report":
			return nil, fmt.Errorf("%w: report-type is %s", ErrNotDSN, w.otherReport)
		default:
			return nil, fmt.Errorf("%w: multipart/report of another report-type", ErrNotDSN)
		}
		return nil, fmt.Errorf("%w: no message/delivery-status part", ErrNotDSN)
	}
	d, err := parseDeliveryStatus(w.status, an)
	if err != nil {
		return nil, err
	}
	d.Header, d.OriginalHeader, d.Anomalies = msg.Header, w.original, an.list
	return d, nil
}

type limitReader struct {
	r        io.Reader
	left     int64
	exceeded bool
	err      error
}

var errLimit = errors.New("limit")

func (l *limitReader) Read(p []byte) (int, error) {
	if l.left <= 0 {
		var one [1]byte
		n, err := l.r.Read(one[:])
		if n > 0 {
			l.exceeded = true
			return 0, errLimit
		}
		if err != nil && err != io.EOF {
			l.err = err
		}
		return 0, err
	}
	if int64(len(p)) > l.left {
		p = p[:l.left]
	}
	n, err := l.r.Read(p)
	l.left -= int64(n)
	if err != nil && err != io.EOF {
		l.err = err
	}
	return n, err
}

func (l *limitReader) wrap(err error, where string) error {
	switch {
	case l.exceeded:
		return fmt.Errorf("%w: message is over %d bytes before the end of the delivery-status part", ErrTooLarge, MaxDSNBytes)
	case l.err != nil:
		return l.err
	case errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF):
		return fmt.Errorf("%w: %s ends early", ErrMalformedDSN, where)
	}
	return fmt.Errorf("%w: cannot parse %s", ErrMalformedDSN, where)
}

type headerLines struct {
	r        io.Reader
	left     int
	done     bool
	empty    bool
	exceeded bool
}

func (h *headerLines) Read(p []byte) (int, error) {
	if h.exceeded {
		return 0, errLimit
	}
	n, err := h.r.Read(p)
	if h.done {
		return n, err
	}
	for i, c := range p[:n] {
		switch c {
		case '\r':
		case '\n':
			if h.empty {
				h.done = true
				return n, err
			}
			h.empty = true
			if h.left--; h.left < 0 {
				h.exceeded = true
				return i, errLimit
			}
		default:
			h.empty = false
		}
	}
	return n, err
}

type walker struct {
	lr          *limitReader
	declared    bool
	otherReport string
	status      []byte
	statusDepth int
	original    mail.Header
	an          *anomalies
	skipped     int
}

func (w *walker) find(h textproto.MIMEHeader, body io.Reader, depth int) (bool, error) {
	ct := h.Get("Content-Type")
	if ct == "" {
		return false, nil
	}
	mt, params, err := mime.ParseMediaType(ct)
	if err != nil {
		mt, params = bareMediaType(ct), nil
		if strings.HasPrefix(mt, "multipart/") {
			return false, fmt.Errorf("%w: invalid Content-Type at MIME depth %d", ErrMalformedDSN, depth)
		}
		if mt != "message/delivery-status" && mt != "message/global-delivery-status" {
			w.an.add(AnomalyPartSkipped, "a part at MIME depth %d has a Content-Type that cannot be parsed", depth)
		}
	}
	switch {
	case mt == "message/delivery-status" || mt == "message/global-delivery-status":
		data, err := w.decode(h, body)
		if err != nil {
			return false, err
		}
		w.status, w.statusDepth = data, depth
		return true, nil
	case strings.HasPrefix(mt, "multipart/"):
		if depth >= MaxMIMEDepth {
			return false, fmt.Errorf("%w: MIME nesting deeper than %d", ErrTooLarge, MaxMIMEDepth)
		}
		if mt == "multipart/report" {
			switch rt := strings.ToLower(params["report-type"]); rt {
			case "delivery-status", "global-delivery-status":
				w.declared = true
			case "":
			default:
				if w.otherReport == "" {
					w.otherReport = rt
				}
				return false, nil
			}
		}
		boundary := params["boundary"]
		if boundary == "" {
			return false, fmt.Errorf("%w: %s at MIME depth %d has no boundary", ErrMalformedDSN, mt, depth)
		}
		mr := multipart.NewReader(body, boundary)
		parts, skipping := 0, false
		for {
			p, err := mr.NextRawPart()
			if errors.Is(err, io.EOF) {
				return false, nil
			}
			if err != nil && (w.lr.exceeded || w.lr.err != nil || errors.Is(err, io.ErrUnexpectedEOF) || w.skipped >= maxSkippedLines) {
				return false, w.lr.wrap(err, fmt.Sprintf("part %d at MIME depth %d", parts+1, depth+1))
			}
			if err == nil || !skipping {
				parts++
			}
			if parts > MaxMIMEParts {
				return false, fmt.Errorf("%w: more than %d parts at MIME depth %d", ErrTooLarge, MaxMIMEParts, depth+1)
			}
			if err != nil {
				if !skipping {
					w.an.add(AnomalyPartSkipped, "part %d at MIME depth %d has a header that cannot be parsed", parts, depth+1)
				}
				skipping = true
				w.skipped++
				continue
			}
			skipping = false
			found, err := w.find(p.Header, p, depth+1)
			if err != nil {
				return false, err
			}
			if found {
				if w.statusDepth == depth+1 {
					err = w.readOriginal(mr)
				}
				return err == nil, err
			}
		}
	}
	return false, nil
}

func (w *walker) readOriginal(mr *multipart.Reader) error {
	p, err := mr.NextRawPart()
	if err != nil {
		return w.lr.err
	}
	ct := p.Header.Get("Content-Type")
	mt, _, err := mime.ParseMediaType(ct)
	if err != nil {
		mt = bareMediaType(ct)
	}
	switch mt {
	case "message/rfc822", "text/rfc822-headers", "message/global", "message/global-headers":
	default:
		return nil
	}
	body, ok := transferDecoder(p.Header, p)
	if !ok {
		return nil
	}
	lim := &io.LimitedReader{R: body, N: MaxOriginalHeaderBytes + 1}
	br := bufio.NewReader(lim)
	msg, err := mail.ReadMessage(br)
	if w.lr.err != nil {
		return w.lr.err
	}
	if err == nil && len(msg.Header) > 0 && (lim.N > 0 || br.Buffered() > 0) {
		w.original = msg.Header
	}
	return nil
}

func transferDecoder(h textproto.MIMEHeader, body io.Reader) (io.Reader, bool) {
	switch strings.ToLower(strings.TrimSpace(h.Get("Content-Transfer-Encoding"))) {
	case "", "7bit", "8bit", "binary":
		return body, true
	case "quoted-printable":
		return quotedprintable.NewReader(body), true
	case "base64":
		return base64.NewDecoder(base64.StdEncoding, base64Alphabet{body}), true
	}
	return nil, false
}

type base64Alphabet struct{ r io.Reader }

func (b base64Alphabet) Read(p []byte) (int, error) {
	for {
		n, err := b.r.Read(p)
		kept := 0
		for _, c := range p[:n] {
			if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '+' || c == '/' || c == '=' {
				p[kept] = c
				kept++
			}
		}
		if kept > 0 || err != nil || n == 0 {
			return kept, err
		}
	}
}

func bareMediaType(ct string) string {
	ct = strings.TrimSpace(ct)
	if i := strings.IndexAny(ct, "; \t"); i >= 0 {
		ct = ct[:i]
	}
	return strings.ToLower(ct)
}

func (w *walker) decode(h textproto.MIMEHeader, body io.Reader) ([]byte, error) {
	body, ok := transferDecoder(h, body)
	if !ok {
		return nil, fmt.Errorf("%w: unsupported Content-Transfer-Encoding on the delivery-status part", ErrMalformedDSN)
	}
	data, err := io.ReadAll(body)
	if err != nil {
		if w.lr.exceeded || w.lr.err != nil {
			return nil, w.lr.wrap(err, "delivery-status part")
		}
		var corrupt base64.CorruptInputError
		if errors.As(err, &corrupt) {
			return nil, fmt.Errorf("%w: invalid base64 in the delivery-status part", ErrMalformedDSN)
		}
		return nil, w.lr.wrap(err, "delivery-status part")
	}
	return data, nil
}

type rawField struct {
	name  string
	value string
}

const (
	maxAnomalies    = 64
	maxSkippedLines = 10000
)

type anomalies struct {
	list []Anomaly
}

func (a *anomalies) add(kind AnomalyKind, format string, args ...any) {
	if len(a.list) < maxAnomalies {
		a.list = append(a.list, Anomaly{Kind: kind, Detail: fmt.Sprintf(format, args...)})
	}
}

func parseDeliveryStatus(data []byte, an *anomalies) (*DSN, error) {
	groups, err := readGroups(string(data), an)
	if err != nil {
		return nil, err
	}
	if len(groups) == 0 {
		return nil, fmt.Errorf("%w: the delivery-status part has no fields", ErrMalformedDSN)
	}
	d := &DSN{Fields: []Field{}, Recipients: []Recipient{}}
	perMessage := groups[0]
	if hasField(groups[0], "Final-Recipient") || hasField(groups[0], "Original-Recipient") {
		n := perMessagePrefix(groups[0])
		perMessage, groups[0] = groups[0][:n], groups[0][n:]
		if n > 0 {
			an.add(AnomalyGrouping, "per-message fields and the fields of recipient group 1 are not separated by an empty line")
		}
	} else {
		groups = groups[1:]
	}
	for _, f := range perMessage {
		d.Fields = append(d.Fields, Field{Name: f.name, Value: f.value})
		switch {
		case strings.EqualFold(f.name, "Reporting-MTA") && d.ReportingMTA.Name == "":
			d.ReportingMTA = parseMTA(f.value)
		case strings.EqualFold(f.name, "DSN-Gateway") && d.DSNGateway.Name == "":
			d.DSNGateway = parseMTA(f.value)
		case strings.EqualFold(f.name, "Received-From-MTA") && d.ReceivedFromMTA.Name == "":
			d.ReceivedFromMTA = parseMTA(f.value)
		case strings.EqualFold(f.name, "Original-Envelope-Id") && d.OriginalEnvelopeID == "":
			d.OriginalEnvelopeID = f.value
		case strings.EqualFold(f.name, "Arrival-Date") && d.ArrivalDate.IsZero():
			var ok bool
			if d.ArrivalDate, ok = parseDate(f.value); !ok {
				an.add(AnomalyInvalidValue, "Arrival-Date is not a date")
			}
		}
	}
	if d.ReportingMTA.Name == "" {
		an.add(AnomalyMissingField, "no Reporting-MTA field")
	}
	if len(groups) == 0 {
		return nil, fmt.Errorf("%w: no recipient fields", ErrMalformedDSN)
	}
	if len(groups) > MaxRecipients {
		return nil, fmt.Errorf("%w: %d recipient groups, limit %d", ErrTooLarge, len(groups), MaxRecipients)
	}
	for i, g := range groups {
		rcpt, err := parseRecipient(g, i+1, an)
		if err != nil {
			return nil, fmt.Errorf("%w: recipient group %d %s", ErrMalformedDSN, i+1, err.Error())
		}
		d.Recipients = append(d.Recipients, rcpt)
	}
	return d, nil
}

func perMessagePrefix(g []rawField) int {
	known := false
	for i, f := range g {
		switch strings.ToLower(f.name) {
		case "reporting-mta", "dsn-gateway", "received-from-mta", "original-envelope-id", "arrival-date":
			known = true
		case "original-recipient", "final-recipient", "action", "status", "remote-mta", "diagnostic-code",
			"last-attempt-date", "final-log-id", "will-retry-until":
			if known {
				return i
			}
			return 0
		}
	}
	return 0
}

func readGroups(s string, an *anomalies) ([][]rawField, error) {
	var groups [][]rawField
	var cur []rawField
	var folds [][]string
	flush := func() {
		if len(cur) > 0 {
			for i := range cur {
				cur[i].value = strings.TrimSpace(strings.Join(folds[i], " "))
			}
			groups = append(groups, cur)
		}
		cur, folds = nil, nil
	}
	size, fields, n := 0, 0, -1
	spaced, unfolded := false, false
	for line := range strings.Lines(s) {
		n++
		line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		for j := 0; j < len(line); j++ {
			if c := line[j]; (c < 0x20 && c != '\t') || c == 0x7f {
				return nil, fmt.Errorf("%w: line %d of the delivery-status part contains control character 0x%02x", ErrMalformedDSN, n+1, c)
			}
		}
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		folded := line[0] == ' ' || line[0] == '\t'
		colon, name := strings.IndexByte(line, ':'), ""
		if !folded && colon > 0 {
			name = strings.TrimRight(line[:colon], " \t")
		}
		if folded || name == "" || !validFieldName(name) {
			if len(cur) == 0 {
				if folded {
					return nil, fmt.Errorf("%w: line %d of the delivery-status part continues no field", ErrMalformedDSN, n+1)
				}
				return nil, fmt.Errorf("%w: line %d of the delivery-status part is not a field", ErrMalformedDSN, n+1)
			}
			if !folded && !unfolded {
				unfolded = true
				an.add(AnomalyFieldSyntax, "line %d of the delivery-status part is not a field; it and any later such line continue the field before them", n+1)
			}
			size += len(line)
			if size > MaxFieldBytes {
				return nil, fmt.Errorf("%w: field ending at line %d is over %d bytes", ErrTooLarge, n+1, MaxFieldBytes)
			}
			last := len(folds) - 1
			folds[last] = append(folds[last], strings.TrimSpace(line))
			continue
		}
		if len(name) != colon && !spaced {
			spaced = true
			an.add(AnomalyFieldSyntax, "line %d of the delivery-status part has whitespace before the colon; later such lines are not listed", n+1)
		}
		size = len(line)
		if size > MaxFieldBytes {
			return nil, fmt.Errorf("%w: field at line %d is over %d bytes", ErrTooLarge, n+1, MaxFieldBytes)
		}
		fields++
		if fields > MaxFields {
			return nil, fmt.Errorf("%w: more than %d fields in the delivery-status part", ErrTooLarge, MaxFields)
		}
		cur = append(cur, rawField{name: name})
		folds = append(folds, []string{line[colon+1:]})
		if len(groups) > MaxRecipients+1 {
			return nil, fmt.Errorf("%w: more than %d recipient groups", ErrTooLarge, MaxRecipients)
		}
	}
	flush()
	if len(groups) > MaxRecipients+1 {
		return nil, fmt.Errorf("%w: more than %d recipient groups", ErrTooLarge, MaxRecipients)
	}
	return groups, nil
}

func validFieldName(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] <= ' ' || s[i] > '~' {
			return false
		}
	}
	return true
}

func hasField(g []rawField, name string) bool {
	for _, f := range g {
		if strings.EqualFold(f.name, name) {
			return true
		}
	}
	return false
}

func parseRecipient(g []rawField, group int, an *anomalies) (Recipient, error) {
	r := Recipient{Fields: make([]Field, 0, len(g))}
	var haveFinal, haveAction, haveStatus, haveDiag bool
	first := map[string]string{}
	date := func(dst *time.Time, f rawField) {
		var ok bool
		if *dst, ok = parseDate(f.value); !ok {
			an.add(AnomalyInvalidValue, "recipient group %d has a %s that is not a date", group, textproto.CanonicalMIMEHeaderKey(f.name))
		}
	}
	for _, f := range g {
		r.Fields = append(r.Fields, Field{Name: f.name, Value: f.value})
		name := strings.ToLower(f.name)
		switch name {
		case "final-recipient", "action", "status":
			value := canonicalValue(name, f.value)
			if prev, ok := first[name]; ok && prev != value {
				return Recipient{}, fmt.Errorf("repeats %s with a different value", textproto.CanonicalMIMEHeaderKey(f.name))
			}
			first[name] = value
		}
		switch {
		case name == "final-recipient" && !haveFinal:
			haveFinal = true
			r.FinalRecipient = parseAddress(f.value)
		case name == "original-recipient" && r.OriginalRecipient.Address == "":
			r.OriginalRecipient = parseAddress(f.value)
		case name == "action" && !haveAction:
			haveAction = true
			r.Action = Action(strings.ToLower(firstToken(f.value)))
		case name == "status" && !haveStatus:
			haveStatus = true
			st, err := ParseStatus(firstToken(f.value))
			if err != nil {
				an.add(AnomalyInvalidValue, "recipient group %d has a Status that is not an enhanced status code", group)
			}
			r.Status = st
		case name == "remote-mta" && r.RemoteMTA.Name == "":
			r.RemoteMTA = parseMTA(f.value)
		case name == "diagnostic-code" && !haveDiag:
			haveDiag = true
			var typed bool
			if r.Diagnostic, typed = parseDiagnostic(f.value); !typed {
				an.add(AnomalyInvalidValue, "recipient group %d has a Diagnostic-Code without a type", group)
			}
		case name == "last-attempt-date" && r.LastAttemptDate.IsZero():
			date(&r.LastAttemptDate, f)
		case name == "will-retry-until" && r.WillRetryUntil.IsZero():
			date(&r.WillRetryUntil, f)
		case name == "final-log-id" && r.FinalLogID == "":
			r.FinalLogID = f.value
		}
	}
	if r.FinalRecipient.Address == "" {
		if r.OriginalRecipient.Address == "" {
			return Recipient{}, errors.New("has no Final-Recipient")
		}
		an.add(AnomalyMissingField, "recipient group %d has no Final-Recipient; Original-Recipient identifies the recipient", group)
	}
	if r.Action == "" {
		an.add(AnomalyMissingField, "recipient group %d has no Action", group)
	}
	if !haveStatus {
		an.add(AnomalyMissingField, "recipient group %d has no Status", group)
	}
	return r, nil
}

func canonicalValue(name, v string) string {
	switch name {
	case "final-recipient":
		a := parseAddress(v)
		if a.Type == "" || a.Type == "rfc822" || a.Type == "utf-8" {
			if at := strings.LastIndexByte(a.Address, '@'); at >= 0 {
				return a.Type + ";" + a.Address[:at] + strings.ToLower(a.Address[at:])
			}
		}
		return a.Type + ";" + a.Address
	case "action":
		return strings.ToLower(firstToken(v))
	case "status":
		if st, err := ParseStatus(firstToken(v)); err == nil {
			return st.String()
		}
		return firstToken(v)
	}
	return v
}

func splitTyped(v string) (string, string) {
	typ, val, ok := strings.Cut(v, ";")
	if !ok {
		return "", strings.TrimSpace(v)
	}
	return strings.ToLower(removeComments(typ)), strings.TrimSpace(val)
}

func parseAddress(v string) Address {
	typ, addr := splitTyped(v)
	if typ == "" || typ == "rfc822" || typ == "utf-8" {
		addr = stripComments(addr)
		if len(addr) > 2 && addr[0] == '<' && addr[len(addr)-1] == '>' {
			addr = strings.TrimSpace(addr[1 : len(addr)-1])
		}
	}
	if typ == "utf-8" {
		addr = decodeEmbeddedUnicode(addr)
	}
	return Address{Type: typ, Address: addr}
}

// decodeEmbeddedUnicode replaces each RFC 6533 EmbeddedUnicodeChar,
// "\x{" HEXPOINT "}" with 2 to 6 hexadecimal digits, by the character it
// names. A sequence that does not name a valid character is kept as is.
func decodeEmbeddedUnicode(s string) string {
	if !strings.Contains(s, `\x{`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		if strings.HasPrefix(s[i:], `\x{`) {
			if end := strings.IndexByte(s[i+3:], '}'); end >= 2 && end <= 6 {
				if v, err := strconv.ParseUint(s[i+3:i+3+end], 16, 32); err == nil && utf8.ValidRune(rune(v)) {
					b.WriteRune(rune(v))
					i += 3 + end + 1
					continue
				}
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func parseMTA(v string) MTA {
	typ, name := splitTyped(v)
	if typ == "" || typ == "dns" {
		name = stripComments(name)
	}
	return MTA{Type: typ, Name: name}
}

type commentSpan struct{ start, end int }

func comments(s string) ([]commentSpan, bool) {
	var spans []commentSpan
	depth, start, quoted := 0, 0, false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && (quoted || depth > 0):
			i++
		case quoted:
			if c == '"' {
				quoted = false
			}
		case c == '"' && depth == 0:
			quoted = true
		case c == '(':
			if depth == 0 {
				start = i
			}
			depth++
		case c == ')' && depth > 0:
			if depth--; depth == 0 {
				spans = append(spans, commentSpan{start, i + 1})
			}
		}
	}
	return spans, depth == 0 && !quoted
}

func stripComments(s string) string {
	spans, ok := comments(s)
	if !ok {
		return s
	}
	end := len(s)
	for i := len(spans) - 1; i >= 0 && strings.TrimSpace(s[spans[i].end:end]) == ""; i-- {
		end = spans[i].start
	}
	begin := 0
	for _, sp := range spans {
		if sp.start >= end || strings.TrimSpace(s[begin:sp.start]) != "" {
			break
		}
		begin = sp.end
	}
	if begin >= end {
		return strings.TrimSpace(s)
	}
	return strings.TrimSpace(s[begin:end])
}

func removeComments(s string) string {
	spans, ok := comments(s)
	if !ok {
		return strings.TrimSpace(s)
	}
	var b strings.Builder
	last := 0
	for _, sp := range spans {
		b.WriteString(s[last:sp.start])
		last = sp.end
	}
	b.WriteString(s[last:])
	return strings.TrimSpace(b.String())
}

func firstToken(v string) string {
	for {
		v = strings.TrimLeft(v, " \t")
		if !strings.HasPrefix(v, "(") {
			break
		}
		end := strings.IndexByte(v, ')')
		if end < 0 {
			return ""
		}
		v = v[end+1:]
	}
	if i := strings.IndexAny(v, " \t("); i >= 0 {
		return v[:i]
	}
	return v
}

func parseDate(v string) (time.Time, bool) {
	t, err := mail.ParseDate(v)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func parseDiagnostic(v string) (Diagnostic, bool) {
	typ, text, ok := strings.Cut(v, ";")
	typ = strings.ToLower(strings.TrimSpace(typ))
	if !ok || typ == "" || strings.ContainsAny(typ, " \t") {
		if !ok || typ != "" {
			text = v
		}
		d := Diagnostic{Text: strings.TrimSpace(text)}
		d.Reply = diagnosticReply(d.Text)
		return d, false
	}
	d := Diagnostic{Type: typ, Text: strings.TrimSpace(text)}
	if typ == "smtp" {
		d.Reply = diagnosticReply(d.Text)
	}
	return d, true
}

func diagnosticReply(text string) *Reply {
	if r, err := ParseReply(text); err == nil {
		return &r
	}
	if len(text) < 4 || !validCode(text[:3]) || (text[3] != ' ' && text[3] != '-') {
		return nil
	}
	segs := splitFlattened(text[4:], text[:3])
	if len(segs) > MaxReplyLines {
		return nil
	}
	code := int(text[0]-'0')*100 + int(text[1]-'0')*10 + int(text[2]-'0')
	r := &Reply{Code: code}
	for i, seg := range segs {
		st, rest, ok := splitStatus(seg)
		if i == 0 && ok {
			r.Status = st
		}
		if ok && st == r.Status {
			seg = rest
		}
		r.Lines = append(r.Lines, seg)
	}
	return r
}

// splitFlattened splits the text of a multiline reply that was joined into
// one line at each later " <code>-" or " <code> " marker.
func splitFlattened(text, code string) []string {
	var out []string
	marker := " " + code
	start, from := 0, 0
	for {
		i := strings.Index(text[from:], marker)
		if i < 0 {
			return append(out, text[start:])
		}
		i += from
		end := i + len(marker)
		if end < len(text) && (text[end] == '-' || text[end] == ' ') {
			out = append(out, text[start:i])
			start, from = end+1, end+1
		} else {
			from = i + 1
		}
	}
}
