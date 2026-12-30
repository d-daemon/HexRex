// Package theme defines color themes and reads and writes them as Ghostty
// theme files, the format Rex imports.
package theme

import (
	"encoding/hex"
	"fmt"
	"strings"
)

// RGB is an sRGB color.
type RGB struct{ R, G, B uint8 }

// ParseHex reads exactly six hex digits, with or without a leading #.
func ParseHex(s string) (RGB, error) {
	digits := strings.TrimPrefix(s, "#")
	var c [3]byte
	if len(digits) != 6 {
		return RGB{}, fmt.Errorf("bad color %s", quote(s))
	}
	if _, err := hex.Decode(c[:], []byte(digits)); err != nil {
		return RGB{}, fmt.Errorf("bad color %s", quote(s))
	}
	return RGB{c[0], c[1], c[2]}, nil
}

// Hex returns the color as lowercase #rrggbb.
func (c RGB) Hex() string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

// MarshalText writes the color as #rrggbb, which also makes the JSON readable.
func (c RGB) MarshalText() ([]byte, error) { return []byte(c.Hex()), nil }

// UnmarshalText reads what MarshalText writes.
func (c *RGB) UnmarshalText(b []byte) error {
	v, err := ParseHex(string(b))
	if err != nil {
		return err
	}
	*c = v
	return nil
}

// quote makes untrusted text safe and short enough for an error message.
func quote(s string) string {
	const max = 32
	if r := []rune(s); len(r) > max {
		s = string(r[:max])
	}
	return fmt.Sprintf("%q", s)
}
