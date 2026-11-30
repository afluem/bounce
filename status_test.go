package bounce

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestParseStatus(t *testing.T) {
	tests := []struct {
		in    string
		want  string
		title string
		reg   bool
	}{
		{"5.1.1", "5.1.1", "Bad destination mailbox address", true},
		{"4.2.2", "4.2.2", "Mailbox full", true},
		{"2.0.0", "2.0.0", "Other undefined Status", true},
		{"5.7.606", "5.7.606", "", false},
		{"4.7.32", "4.7.32", "", false},
		{"5.1.10", "5.1.10", "Recipient address has null MX", true},
		{"5.999.999", "5.999.999", "", false},
	}
	for _, tt := range tests {
		st, err := ParseStatus(tt.in)
		if err != nil {
			t.Fatalf("ParseStatus(%q): %v", tt.in, err)
		}
		if st.String() != tt.want || st.Title() != tt.title || st.Registered() != tt.reg {
			t.Errorf("ParseStatus(%q) = %s %q registered=%v, want %s %q %v", tt.in, st, st.Title(), st.Registered(), tt.want, tt.title, tt.reg)
		}
	}
}

func TestParseStatusRejects(t *testing.T) {
	for _, in := range []string{
		"", "5", "5.1", "5.1.", "3.1.1", "1.1.1", "6.1.1", "5.01.1", "5.1.01",
		"5.1000.1", "5.1.1000", "5.1.1 ", " 5.1.1", "5.a.1", "5..1", "5.1.1.1", "05.1.1",
	} {
		if _, err := ParseStatus(in); !errors.Is(err, ErrMalformedStatus) {
			t.Errorf("ParseStatus(%q) error = %v, want ErrMalformedStatus", in, err)
		}
	}
}

func TestStatusZero(t *testing.T) {
	var st Status
	if !st.IsZero() || st.String() != "" || st.Registered() || st.Title() != "" || st.Class() != 0 {
		t.Fatalf("zero Status = %+v", st)
	}
}

func TestStatusText(t *testing.T) {
	type wrap struct {
		S Status `json:"s"`
	}
	b, err := json.Marshal(wrap{S: mustStatus(t, "5.7.1")})
	if err != nil || string(b) != `{"s":"5.7.1"}` {
		t.Fatalf("Marshal = %s, %v", b, err)
	}
	var w wrap
	if err := json.Unmarshal([]byte(`{"s":""}`), &w); err != nil || !w.S.IsZero() {
		t.Fatalf("Unmarshal empty = %v, %v", w.S, err)
	}
	if err := json.Unmarshal([]byte(`{"s":"4.4.7"}`), &w); err != nil || w.S.String() != "4.4.7" {
		t.Fatalf("Unmarshal = %v, %v", w.S, err)
	}
	if err := json.Unmarshal([]byte(`{"s":"9.9.9"}`), &w); !errors.Is(err, ErrMalformedStatus) {
		t.Fatalf("Unmarshal invalid error = %v", err)
	}
}

func mustStatus(t *testing.T, s string) Status {
	t.Helper()
	st, err := ParseStatus(s)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func FuzzParseStatus(f *testing.F) {
	for _, s := range []string{"5.1.1", "4.7.606", "2.0.0", "5.01.1", ""} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		st, err := ParseStatus(s)
		if err != nil {
			return
		}
		if st.String() != s {
			t.Fatalf("ParseStatus(%q).String() = %q", s, st.String())
		}
	})
}

func FuzzStatusUnmarshalText(f *testing.F) {
	for _, s := range []string{"5.1.1", "4.7.606", "2.0.0", "5.01.1", "", "5.1"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		var st Status
		if err := st.UnmarshalText([]byte(s)); err != nil {
			if !st.IsZero() {
				t.Fatalf("UnmarshalText(%q) failed but left %v", s, st)
			}
			return
		}
		b, err := st.MarshalText()
		if err != nil {
			t.Fatal(err)
		}
		var again Status
		if err := again.UnmarshalText(b); err != nil || again != st {
			t.Fatalf("round trip of %q: %v, %v", s, again, err)
		}
	})
}
