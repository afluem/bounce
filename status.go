package bounce

import (
	"errors"
	"fmt"
	"strconv"
)

// ErrMalformedStatus reports text that is not an enhanced status code of
// the form class.subject.detail (RFC 3463 section 2).
var ErrMalformedStatus = errors.New("bounce: malformed enhanced status code")

// Status is an enhanced mail system status code (RFC 3463), such as 5.1.1.
// The zero value means that no enhanced status code was given.
type Status struct {
	class, subject, detail uint16
}

// ParseStatus parses an enhanced status code such as "5.1.1" or "4.7.606".
// The class must be 2, 4 or 5; the subject and the detail have one to three
// digits and no leading zeros (RFC 3463 section 2). Surrounding text is not
// accepted.
func ParseStatus(s string) (Status, error) {
	st, n, ok := scanStatus(s)
	if !ok || n != len(s) {
		return Status{}, fmt.Errorf("%w: want class.subject.detail, such as 5.1.1", ErrMalformedStatus)
	}
	return st, nil
}

// scanStatus reads an enhanced status code at the start of s and reports
// how many bytes it used.
func scanStatus(s string) (Status, int, bool) {
	if len(s) < 5 || (s[0] != '2' && s[0] != '4' && s[0] != '5') || s[1] != '.' {
		return Status{}, 0, false
	}
	subject, n1, ok := scanNumber(s[2:])
	if !ok || 2+n1 >= len(s) || s[2+n1] != '.' {
		return Status{}, 0, false
	}
	detail, n2, ok := scanNumber(s[3+n1:])
	if !ok {
		return Status{}, 0, false
	}
	return Status{class: uint16(s[0] - '0'), subject: subject, detail: detail}, 3 + n1 + n2, true
}

func scanNumber(s string) (uint16, int, bool) {
	n := 0
	for n < len(s) && n < 4 && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	if n == 0 || n > 3 || (n > 1 && s[0] == '0') {
		return 0, 0, false
	}
	v, _ := strconv.Atoi(s[:n])
	return uint16(v), n, true
}

// IsZero reports whether no enhanced status code was given.
func (s Status) IsZero() bool { return s.class == 0 }

// Class returns 2 (success), 4 (persistent transient failure) or 5
// (permanent failure), or 0 for the zero Status.
func (s Status) Class() int { return int(s.class) }

// Subject returns the subject sub-code: 0 other, 1 addressing, 2 mailbox,
// 3 mail system, 4 network and routing, 5 protocol, 6 content, 7 security
// or policy (RFC 3463 section 3).
func (s Status) Subject() int { return int(s.subject) }

// Detail returns the detail sub-code.
func (s Status) Detail() int { return int(s.detail) }

// String returns the code as class.subject.detail, or "" for the zero
// Status.
func (s Status) String() string {
	if s.IsZero() {
		return ""
	}
	return fmt.Sprintf("%d.%d.%d", s.class, s.subject, s.detail)
}

// Registered reports whether subject.detail is listed in the IANA SMTP
// Enhanced Status Codes registry revision embedded in this package
// (RegistryUpdated).
func (s Status) Registered() bool {
	_, ok := registry[[2]uint16{s.subject, s.detail}]
	return ok && !s.IsZero()
}

// Title returns the registry's title for subject.detail, such as "Bad
// destination mailbox address" for 5.1.1, or "" when the code is not
// registered or the registry gives no title.
func (s Status) Title() string {
	if s.IsZero() {
		return ""
	}
	return registry[[2]uint16{s.subject, s.detail}]
}

// MarshalText encodes the Status as class.subject.detail; the zero Status
// encodes as empty text.
func (s Status) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

// UnmarshalText decodes class.subject.detail; empty text decodes as the
// zero Status.
func (s *Status) UnmarshalText(b []byte) error {
	if len(b) == 0 {
		*s = Status{}
		return nil
	}
	st, err := ParseStatus(string(b))
	if err != nil {
		return err
	}
	*s = st
	return nil
}
