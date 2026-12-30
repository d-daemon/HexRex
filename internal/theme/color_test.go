package theme

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseHexAccepts(t *testing.T) {
	want := RGB{0x1a, 0x1b, 0x26}
	for _, in := range []string{"#1a1b26", "1a1b26", "#1A1B26"} {
		got, err := ParseHex(in)
		if err != nil || got != want {
			t.Errorf("ParseHex(%q) = %v, %v", in, got, err)
		}
	}
}

func TestParseHexRejects(t *testing.T) {
	for _, in := range []string{"", "#", "#fff", "#1a1b2", "#1a1b2600", "##1a1b26", "#1a1b2g", "red", " #1a1b26", "#1a1b26 ", "+1a1b2", "#١٢٣", "#１２３４５６"} {
		if got, err := ParseHex(in); err == nil || got != (RGB{}) {
			t.Errorf("ParseHex(%q) = %v, %v; want an error", in, got, err)
		}
	}
}

func TestParseHexErrorIsShortAndQuoted(t *testing.T) {
	_, err := ParseHex("\x1b]11;red\x07" + strings.Repeat("x", 500))
	if err == nil || strings.ContainsAny(err.Error(), "\x1b\x07") || len(err.Error()) > 120 {
		t.Fatalf("got %q", err)
	}
}

func TestHex(t *testing.T) {
	if got := (RGB{0, 10, 255}).Hex(); got != "#000aff" {
		t.Fatalf("got %q", got)
	}
	for i := 0; i < 256; i++ {
		c := RGB{uint8(i), uint8(255 - i), uint8(i * 7)}
		if got, err := ParseHex(c.Hex()); err != nil || got != c {
			t.Fatalf("%v came back as %v, %v", c, got, err)
		}
	}
}

func TestRGBJSON(t *testing.T) {
	b, err := json.Marshal(RGB{0, 10, 255})
	if err != nil || string(b) != `"#000aff"` {
		t.Fatalf("got %s, %v", b, err)
	}
	var c RGB
	if err := json.Unmarshal(b, &c); err != nil || c != (RGB{0, 10, 255}) {
		t.Fatalf("got %v, %v", c, err)
	}
	if err := json.Unmarshal([]byte(`"red"`), &c); err == nil {
		t.Fatal("a bad color was accepted")
	}
}
