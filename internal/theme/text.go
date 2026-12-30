package theme

import (
	"strings"
	"unicode"
)

const maxTextLength = 80 // characters

// CleanText makes an untrusted name or author safe to show in a terminal. It
// removes control and invisible format characters, turns any run of
// whitespace into one space, and limits the length.
//
// The result is not safe as a file name: it can be empty, be "..", contain a
// slash, or be too long in bytes. Don't use it on links, because cutting a
// link breaks it.
func CleanText(s string) string {
	var b strings.Builder
	n, space := 0, false
	for _, r := range strings.ToValidUTF8(s, "") {
		if unicode.IsSpace(r) {
			space = n > 0
			continue
		}
		if unicode.In(r, unicode.Cc, unicode.Cf) {
			continue
		}
		if space {
			// A space only counts if a character still fits after it.
			if n+2 > maxTextLength {
				break
			}
			b.WriteByte(' ')
			n++
			space = false
		}
		if n == maxTextLength {
			break
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}
