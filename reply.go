package bounce

import (
	"errors"
	"fmt"
	"strings"
)

// Limits applied by ParseReply. A reply over either limit returns an error
// wrapping ErrTooLarge.
const (
	MaxReplyBytes = 64 << 10
	MaxReplyLines = 128
)

var (
	// ErrMalformedReply reports input that does not follow the SMTP reply
	// grammar of RFC 5321 section 4.2.
	ErrMalformedReply = errors.New("bounce: malformed SMTP reply")

	// ErrTooLarge reports input over a documented size limit.
	ErrTooLarge = errors.New("bounce: input exceeds limit")
)

// Reply is a parsed SMTP reply. It holds only what the server sent. Build
// one with ParseReply or NewReply; a literal skips their validation and
// leaves an enhanced status code inside Lines, where it is not classified.
type Reply struct {
	// Code is the three-digit reply code, such as 550.
	Code int `json:"code"`

	// Status is the enhanced status code of the first line (RFC 2034
	// section 4), or the zero Status when the reply carries none.
	Status Status `json:"status,omitzero"`

	// Lines holds the text of each line after the reply code and, when it
	// matches Status, the enhanced status code. A line whose enhanced code
	// differs from Status keeps it in its text.
	Lines []string `json:"lines"`
}

// Text returns the lines joined by a single space.
func (r Reply) Text() string { return strings.Join(r.Lines, " ") }

// String returns the reply in its single-line form, such as
// "550 5.1.1 User unknown".
func (r Reply) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%03d", r.Code)
	if !r.Status.IsZero() {
		b.WriteString(" " + r.Status.String())
	}
	if t := r.Text(); t != "" {
		b.WriteString(" " + t)
	}
	return b.String()
}

// ParseReply parses one SMTP reply, single-line or multiline, with CRLF or
// LF line endings and an optional final line ending.
//
// Every line must start with the same reply code whose first digit is 2 to
// 5 and second digit 0 to 5; every line but the last continues with "-",
// the last with a space or nothing (RFC 5321 section 4.2). Control
// characters other than horizontal tab are rejected. A syntactically valid
// code with no defined meaning, such as 559, is accepted. Errors wrap
// ErrMalformedReply or ErrTooLarge and name the line, never its content.
func ParseReply(s string) (Reply, error) {
	if len(s) > MaxReplyBytes {
		return Reply{}, fmt.Errorf("%w: reply is %d bytes, limit %d", ErrTooLarge, len(s), MaxReplyBytes)
	}
	s = strings.TrimSuffix(strings.TrimSuffix(s, "\n"), "\r")
	if s == "" {
		return Reply{}, fmt.Errorf("%w: empty input", ErrMalformedReply)
	}
	raw := strings.Split(s, "\n")
	if len(raw) > MaxReplyLines {
		return Reply{}, fmt.Errorf("%w: reply has %d lines, limit %d", ErrTooLarge, len(raw), MaxReplyLines)
	}
	var r Reply
	for i, line := range raw {
		line = strings.TrimSuffix(line, "\r")
		n := i + 1
		last := i == len(raw)-1
		if len(line) < 3 || !validCode(line[:3]) {
			return Reply{}, fmt.Errorf("%w: line %d does not start with a reply code (first digit 2-5, second 0-5)", ErrMalformedReply, n)
		}
		code := int(line[0]-'0')*100 + int(line[1]-'0')*10 + int(line[2]-'0')
		if i == 0 {
			r.Code = code
		} else if code != r.Code {
			return Reply{}, fmt.Errorf("%w: line %d has code %d, line 1 has %d", ErrMalformedReply, n, code, r.Code)
		}
		rest := line[3:]
		switch {
		case rest == "":
			if !last {
				return Reply{}, fmt.Errorf("%w: line %d has no \"-\" but is not the last line", ErrMalformedReply, n)
			}
		case rest[0] == '-':
			if last {
				return Reply{}, fmt.Errorf("%w: last line %d continues with \"-\"", ErrMalformedReply, n)
			}
			rest = rest[1:]
		case rest[0] == ' ':
			if !last {
				return Reply{}, fmt.Errorf("%w: line %d has a space after the code but is not the last line", ErrMalformedReply, n)
			}
			rest = rest[1:]
		default:
			return Reply{}, fmt.Errorf("%w: line %d has no space or \"-\" after the code", ErrMalformedReply, n)
		}
		for j := 0; j < len(rest); j++ {
			if c := rest[j]; (c < 0x20 && c != '\t') || c == 0x7f {
				return Reply{}, fmt.Errorf("%w: line %d contains control character 0x%02x", ErrMalformedReply, n, c)
			}
		}
		st, text, ok := splitStatus(rest)
		if i == 0 && ok {
			r.Status = st
		}
		if ok && st == r.Status {
			rest = text
		}
		r.Lines = append(r.Lines, rest)
	}
	return r, nil
}

// NewReply builds a Reply from a reply code and the text that followed it,
// which is how SMTP client libraries report a failed command: net/smtp
// returns a textproto.Error with Code and Msg. The lines of a multiline
// reply are separated by LF or CRLF and carry neither the code nor the "-"
// or space after it. An enhanced status code at the start of the first
// line becomes Status, as in ParseReply; a library that removed it from the
// text needs it put back in front of the first line.
//
// The code and the text are validated as ParseReply validates them, and
// its limits apply to the reply with the code restored on every line.
// Errors wrap ErrMalformedReply or ErrTooLarge and never include the text.
func NewReply(code int, text string) (Reply, error) {
	if code < 200 || code > 559 || code/10%10 > 5 {
		return Reply{}, fmt.Errorf("%w: %d is not a reply code (first digit 2-5, second 0-5)", ErrMalformedReply, code)
	}
	if len(text) > MaxReplyBytes {
		return Reply{}, fmt.Errorf("%w: reply text is %d bytes, limit %d", ErrTooLarge, len(text), MaxReplyBytes)
	}
	lines := strings.Split(strings.TrimSuffix(strings.TrimSuffix(text, "\n"), "\r"), "\n")
	if len(lines) > MaxReplyLines {
		return Reply{}, fmt.Errorf("%w: reply has %d lines, limit %d", ErrTooLarge, len(lines), MaxReplyLines)
	}
	var b strings.Builder
	for i, line := range lines {
		sep := '-'
		if i == len(lines)-1 {
			sep = ' '
		}
		fmt.Fprintf(&b, "%d%c%s\n", code, sep, line)
	}
	return ParseReply(b.String())
}

func validCode(c string) bool {
	return c[0] >= '2' && c[0] <= '5' && c[1] >= '0' && c[1] <= '5' && c[2] >= '0' && c[2] <= '9'
}

// splitStatus returns the enhanced status code at the start of text and the
// text after it and the spaces that follow it (RFC 2034 section 4).
func splitStatus(text string) (Status, string, bool) {
	st, n, ok := scanStatus(text)
	if !ok {
		return Status{}, text, false
	}
	if n == len(text) {
		return st, "", true
	}
	if text[n] != ' ' && text[n] != '\t' {
		return Status{}, text, false
	}
	return st, strings.TrimLeft(text[n:], " \t"), true
}
