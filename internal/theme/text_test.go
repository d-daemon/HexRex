package theme

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCleanText(t *testing.T) {
	for in, want := range map[string]string{
		"Tokyo Night":                 "Tokyo Night",
		"Rosé Pine":                   "Rosé Pine",
		"\x1b]11;red\x07Nord":         "]11;redNord",
		"a\x00b\x7fc\u0080d\u009fe":   "abcde",
		"  a\t\tb\r\n c  ":            "a b c",
		"a\u202eb\u200bc\ufeffd":      "abcd",
		"a\u2028b\u2029c":             "a b c",
		"a\xffb\xc3":                  "ab",
		"AC/DC":                       "AC/DC",
		"a \x1b b":                    "a b",
		"":                            "",
		"\x1b\u200b \t":               "",
		"\u00a0Nord\u3000Light\u00a0": "Nord Light",
	} {
		if got := CleanText(in); got != want {
			t.Errorf("CleanText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCleanTextLength(t *testing.T) {
	got := CleanText(strings.Repeat("é", 10000))
	if utf8.RuneCountInString(got) != 80 || !utf8.ValidString(got) {
		t.Fatalf("got %d characters", utf8.RuneCountInString(got))
	}
	if got := CleanText(strings.Repeat("a", 79) + " b"); got != strings.Repeat("a", 79) {
		t.Fatalf("a trailing space was left: %q", got)
	}
}

func FuzzCleanText(f *testing.F) {
	for _, s := range []string{"Nord", "\x1b[31mx", "a \u200b b", "\xff\xfe", strings.Repeat("a ", 90)} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		once := CleanText(s)
		if twice := CleanText(once); twice != once {
			t.Fatalf("%q then %q", once, twice)
		}
		if !utf8.ValidString(once) || utf8.RuneCountInString(once) > 80 || strings.ContainsAny(once, "\x1b\x07\n\r\t\x00\x7f") {
			t.Fatalf("unsafe result %q", once)
		}
	})
}
