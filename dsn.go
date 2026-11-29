package bounce

import (
	"bufio"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"strings"
	"time"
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
	// groups.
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

// Field is one DSN field as sent, with folded lines joined by a space.
type Field struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Address is a typed address field, such as "rfc822; alice@example.com".
// Type is lowercased; Address is kept as sent, including RFC 6533 utf-8
// encodings, which are not decoded.
type Address struct {
	Type    string `json:"type,omitempty"`
	Address string `json:"address"`
}

// MTA is a typed MTA name field, such as "dns; mx.example.com".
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
	// Reply is the SMTP reply in Text when Type is "smtp" and Text starts
	// with a valid reply code; nil otherwise. A multiline reply that the
	// reporting MTA flattened into one line is split back into lines at
	// each later occurrence of the same reply code; one that splits into
	// more than MaxReplyLines lines is not parsed and Reply is nil.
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
	FinalRecipient    Address `json:"final_recipient"`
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
// For Action delayed, Retry is RetryYes because the reporting MTA is still
// retrying until WillRetryUntil; it does not ask the caller to resend.
func (r Recipient) Classify() Result {
	return classify(input{
		reply:     r.Diagnostic.Reply,
		dsn:       true,
		action:    r.Action,
		status:    r.Status,
		recipient: r.FinalRecipient.Address,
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
// unchanged. A recipient group without Final-Recipient is malformed; a
// missing Reporting-MTA, a missing Action and a missing or invalid Status
// are not.
func ParseDSN(r io.Reader) (*DSN, error) {
	lr := &limitReader{r: r, left: MaxDSNBytes}
	msg, err := mail.ReadMessage(bufio.NewReader(lr))
	if err != nil {
		return nil, lr.wrap(err, "message header")
	}
	w := walker{lr: lr}
	found, err := w.find(textproto.MIMEHeader(msg.Header), msg.Body, 0)
	if err != nil {
		return nil, err
	}
	if !found {
		if w.declared {
			return nil, fmt.Errorf("%w: multipart/report declares delivery-status but has no delivery-status part", ErrMalformedDSN)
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
	d, err := parseDeliveryStatus(w.status)
	if err != nil {
		return nil, err
	}
	d.Header, d.OriginalHeader = msg.Header, w.original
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

type walker struct {
	lr          *limitReader
	declared    bool
	otherReport string
	status      []byte
	statusDepth int
	original    mail.Header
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
		for i := 0; ; i++ {
			p, err := mr.NextRawPart()
			if errors.Is(err, io.EOF) {
				return false, nil
			}
			if err != nil {
				return false, w.lr.wrap(err, fmt.Sprintf("part %d at MIME depth %d", i+1, depth+1))
			}
			if i >= MaxMIMEParts {
				return false, fmt.Errorf("%w: more than %d parts at MIME depth %d", ErrTooLarge, MaxMIMEParts, depth+1)
			}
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
		return base64.NewDecoder(base64.StdEncoding, body), true
	}
	return nil, false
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

func parseDeliveryStatus(data []byte) (*DSN, error) {
	groups, err := readGroups(string(data))
	if err != nil {
		return nil, err
	}
	if len(groups) == 0 {
		return nil, fmt.Errorf("%w: the delivery-status part has no fields", ErrMalformedDSN)
	}
	d := &DSN{Fields: []Field{}, Recipients: []Recipient{}}
	if !hasField(groups[0], "Final-Recipient") {
		for _, f := range groups[0] {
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
				d.ArrivalDate = parseDate(f.value)
			}
		}
		groups = groups[1:]
	}
	if len(groups) == 0 {
		return nil, fmt.Errorf("%w: no recipient fields", ErrMalformedDSN)
	}
	if len(groups) > MaxRecipients {
		return nil, fmt.Errorf("%w: %d recipient groups, limit %d", ErrTooLarge, len(groups), MaxRecipients)
	}
	for i, g := range groups {
		rcpt, err := parseRecipient(g)
		if err != nil {
			return nil, fmt.Errorf("%w: recipient group %d %s", ErrMalformedDSN, i+1, err.Error())
		}
		d.Recipients = append(d.Recipients, rcpt)
	}
	return d, nil
}

func readGroups(s string) ([][]rawField, error) {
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
		if line[0] == ' ' || line[0] == '\t' {
			if len(cur) == 0 {
				return nil, fmt.Errorf("%w: line %d of the delivery-status part continues no field", ErrMalformedDSN, n+1)
			}
			size += len(line)
			if size > MaxFieldBytes {
				return nil, fmt.Errorf("%w: field ending at line %d is over %d bytes", ErrTooLarge, n+1, MaxFieldBytes)
			}
			last := len(folds) - 1
			folds[last] = append(folds[last], strings.TrimSpace(line))
			continue
		}
		colon := strings.IndexByte(line, ':')
		if colon <= 0 || !validFieldName(line[:colon]) {
			return nil, fmt.Errorf("%w: line %d of the delivery-status part is not a field", ErrMalformedDSN, n+1)
		}
		size = len(line)
		if size > MaxFieldBytes {
			return nil, fmt.Errorf("%w: field at line %d is over %d bytes", ErrTooLarge, n+1, MaxFieldBytes)
		}
		fields++
		if fields > MaxFields {
			return nil, fmt.Errorf("%w: more than %d fields in the delivery-status part", ErrTooLarge, MaxFields)
		}
		cur = append(cur, rawField{name: line[:colon]})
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

func parseRecipient(g []rawField) (Recipient, error) {
	r := Recipient{Fields: make([]Field, 0, len(g))}
	var haveFinal, haveAction, haveStatus, haveDiag bool
	first := map[string]string{}
	for _, f := range g {
		r.Fields = append(r.Fields, Field{Name: f.name, Value: f.value})
		name := strings.ToLower(f.name)
		switch name {
		case "final-recipient", "action", "status":
			if prev, ok := first[name]; ok && !strings.EqualFold(prev, f.value) {
				return Recipient{}, fmt.Errorf("repeats %s with a different value", f.name)
			}
			first[name] = f.value
		}
		switch {
		case name == "final-recipient" && !haveFinal:
			haveFinal = true
			typ, val := splitTyped(f.value)
			r.FinalRecipient = Address{Type: typ, Address: val}
		case name == "original-recipient" && r.OriginalRecipient.Address == "":
			typ, val := splitTyped(f.value)
			r.OriginalRecipient = Address{Type: typ, Address: val}
		case name == "action" && !haveAction:
			haveAction = true
			r.Action = Action(strings.ToLower(firstToken(f.value)))
		case name == "status" && !haveStatus:
			haveStatus = true
			if st, err := ParseStatus(firstToken(f.value)); err == nil {
				r.Status = st
			}
		case name == "remote-mta" && r.RemoteMTA.Name == "":
			r.RemoteMTA = parseMTA(f.value)
		case name == "diagnostic-code" && !haveDiag:
			haveDiag = true
			r.Diagnostic = parseDiagnostic(f.value)
		case name == "last-attempt-date" && r.LastAttemptDate.IsZero():
			r.LastAttemptDate = parseDate(f.value)
		case name == "will-retry-until" && r.WillRetryUntil.IsZero():
			r.WillRetryUntil = parseDate(f.value)
		case name == "final-log-id" && r.FinalLogID == "":
			r.FinalLogID = f.value
		}
	}
	if !haveFinal || r.FinalRecipient.Address == "" {
		return Recipient{}, errors.New("has no Final-Recipient")
	}
	return r, nil
}

func splitTyped(v string) (string, string) {
	typ, val, ok := strings.Cut(v, ";")
	if !ok {
		return "", strings.TrimSpace(v)
	}
	return strings.ToLower(strings.TrimSpace(typ)), strings.TrimSpace(val)
}

func parseMTA(v string) MTA {
	typ, name := splitTyped(v)
	return MTA{Type: typ, Name: name}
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

func parseDate(v string) time.Time {
	t, err := mail.ParseDate(v)
	if err != nil {
		return time.Time{}
	}
	return t
}

func parseDiagnostic(v string) Diagnostic {
	typ, text := splitTyped(v)
	d := Diagnostic{Type: typ, Text: text}
	if typ == "smtp" {
		d.Reply = diagnosticReply(text)
	}
	return d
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
