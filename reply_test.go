package bounce

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestParseReply(t *testing.T) {
	tests := []struct {
		name   string
		in     string
		code   int
		status string
		lines  []string
	}{
		{"single line", "550 5.1.1 User unknown", 550, "5.1.1", []string{"User unknown"}},
		{"crlf", "250 2.0.0 OK\r\n", 250, "2.0.0", []string{"OK"}},
		{"lf", "451 4.7.1 Try again later\n", 451, "4.7.1", []string{"Try again later"}},
		{"bare code", "250", 250, "", []string{""}},
		{"bare code with space", "250 ", 250, "", []string{""}},
		{"no enhanced code", "550 Requested action not taken", 550, "", []string{"Requested action not taken"}},
		{"only enhanced code", "550 5.1.1", 550, "5.1.1", []string{""}},
		{"several spaces after code", "550 5.1.1   User unknown", 550, "5.1.1", []string{"User unknown"}},
		{"multi-digit detail", "550 5.7.606 Access denied, banned sending IP", 550, "5.7.606", []string{"Access denied, banned sending IP"}},
		{"unregistered but valid", "559 5.9.213 Something", 559, "5.9.213", []string{"Something"}},
		{"intermediate", "354 Start mail input; end with <CRLF>.<CRLF>", 354, "", []string{"Start mail input; end with <CRLF>.<CRLF>"}},
		{"leading zero is text", "550 5.01.1 x", 550, "", []string{"5.01.1 x"}},
		{"code glued to text is text", "550 5.1.1User", 550, "", []string{"5.1.1User"}},
		{"utf-8 text", "550 5.1.1 Usu\u00e1rio desconhecido", 550, "5.1.1", []string{"Usu\u00e1rio desconhecido"}},
		{"tab allowed", "550 5.1.1 a\tb", 550, "5.1.1", []string{"a\tb"}},
		{
			"multiline gmail style",
			"550-5.1.1 The email account that you tried to reach does\r\n550-5.1.1 not exist.\r\n550 5.1.1 https://support.google.com/mail/?p=NoSuchUser gsmtp\r\n",
			550, "5.1.1",
			[]string{"The email account that you tried to reach does", "not exist.", "https://support.google.com/mail/?p=NoSuchUser gsmtp"},
		},
		{"multiline without codes after first", "550-5.1.1 a\n550 b", 550, "5.1.1", []string{"a", "b"}},
		{"multiline differing code kept in text", "550-5.1.1 a\n550 5.7.1 b", 550, "5.1.1", []string{"a", "5.7.1 b"}},
		{"multiline empty continuation", "250-\n250 ok", 250, "", []string{"", "ok"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := ParseReply(tt.in)
			if err != nil {
				t.Fatalf("ParseReply: %v", err)
			}
			if r.Code != tt.code || r.Status.String() != tt.status || !reflect.DeepEqual(r.Lines, tt.lines) {
				t.Fatalf("got %d %q %q, want %d %q %q", r.Code, r.Status, r.Lines, tt.code, tt.status, tt.lines)
			}
		})
	}
}

func TestParseReplyRejects(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want error
	}{
		{"empty", "", ErrMalformedReply},
		{"only newline", "\r\n", ErrMalformedReply},
		{"short", "55", ErrMalformedReply},
		{"letters", "abc def", ErrMalformedReply},
		{"first digit 1", "150 ok", ErrMalformedReply},
		{"first digit 6", "650 nope", ErrMalformedReply},
		{"second digit over 5", "590 x", ErrMalformedReply},
		{"no separator", "550x", ErrMalformedReply},
		{"four digits", "5500 x", ErrMalformedReply},
		{"mismatched codes", "250-a\r\n251 b\r\n", ErrMalformedReply},
		{"last line continues", "250-a\r\n250-b\r\n", ErrMalformedReply},
		{"space before last line", "250 a\r\n250 b\r\n", ErrMalformedReply},
		{"bare code before last line", "250\r\n250 b", ErrMalformedReply},
		{"blank line inside", "250-a\n\n250 b", ErrMalformedReply},
		{"nul", "550 5.1.1 a\x00b", ErrMalformedReply},
		{"escape", "550 5.1.1 \x1b[31mred", ErrMalformedReply},
		{"bare cr inside", "550 a\rb", ErrMalformedReply},
		{"del", "550 a\x7f", ErrMalformedReply},
		{"too many bytes", "550 " + strings.Repeat("a", MaxReplyBytes), ErrTooLarge},
		{"too many lines", strings.Repeat("250-a\n", MaxReplyLines) + "250 b", ErrTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := ParseReply(tt.in); !errors.Is(err, tt.want) {
				t.Fatalf("ParseReply error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestParseReplyErrorOmitsContent(t *testing.T) {
	_, err := ParseReply("550-5.1.1 alice@example.com\n551 bob@example.com")
	if err == nil || strings.Contains(err.Error(), "example.com") {
		t.Fatalf("error = %v, want one that names the line and not its content", err)
	}
}

func TestReplyString(t *testing.T) {
	r, err := ParseReply("550-5.1.1 a\r\n550 5.1.1 b\r\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := r.String(); got != "550 5.1.1 a b" {
		t.Fatalf("String() = %q", got)
	}
}

func FuzzParseReply(f *testing.F) {
	for _, s := range []string{
		"550 5.1.1 User unknown",
		"250-a\r\n250 b\r\n",
		"451 4.7.1\n",
		"550-5.1.1 a\n550 5.7.1 b",
		"354 go",
		"",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		r, err := ParseReply(s)
		if err != nil {
			if !errors.Is(err, ErrMalformedReply) && !errors.Is(err, ErrTooLarge) {
				t.Fatalf("unexpected error type: %v", err)
			}
			return
		}
		if r.Code < 200 || r.Code > 559 || len(r.Lines) == 0 || len(r.Lines) > MaxReplyLines {
			t.Fatalf("invalid reply accepted: %+v", r)
		}
		res := ClassifyReply(r, StageUnknown)
		if res.Suppression == SuppressionConsider && (res.Failure != FailurePermanent || len(res.Conflicts) > 0) {
			t.Fatalf("consider without a clean permanent failure: %+v", res)
		}
		if !reflect.DeepEqual(res, ClassifyReply(r, StageUnknown)) {
			t.Fatal("classification is not deterministic")
		}
	})
}
