package theme

import (
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

const maxFileSize = 64 * 1024

type namedColor struct {
	key   string
	field func(*Theme) *RGB
}

// The order is the order they are written in.
var namedColors = []namedColor{
	{"background", func(t *Theme) *RGB { return &t.Background }},
	{"foreground", func(t *Theme) *RGB { return &t.Foreground }},
	{"cursor-color", func(t *Theme) *RGB { return &t.Cursor }},
	{"cursor-text", func(t *Theme) *RGB { return &t.CursorText }},
	{"selection-background", func(t *Theme) *RGB { return &t.SelectionBG }},
	{"selection-foreground", func(t *Theme) *RGB { return &t.SelectionFG }},
}

// ParseGhostty reads a Ghostty theme file. The file doesn't hold the theme's
// name, so the caller gives it. All six named colors and palette colors 0 to
// 15 are required, and a repeated color is an error.
func ParseGhostty(name string, r io.Reader) (Theme, error) {
	t := Theme{Name: CleanText(name), License: "unknown"}
	if t.Name == "" {
		return Theme{}, errors.New("the theme has no usable name")
	}
	data, err := io.ReadAll(io.LimitReader(r, maxFileSize+1))
	if err != nil {
		return Theme{}, fmt.Errorf("reading the theme: %w", err)
	}
	if len(data) > maxFileSize {
		return Theme{}, fmt.Errorf("the theme file is too large (over %d KB)", maxFileSize/1024)
	}
	seen := map[string]bool{}
	for i, line := range strings.Split(string(data), "\n") {
		if err := t.parseLine(line, seen); err != nil {
			return Theme{}, fmt.Errorf("line %d: %w", i+1, err)
		}
	}
	for _, c := range namedColors {
		if !seen[c.key] {
			return Theme{}, fmt.Errorf("missing color: %s", c.key)
		}
	}
	for i := range t.ANSI {
		if key := paletteKey(i); !seen[key] {
			return Theme{}, fmt.Errorf("missing color: %s", key)
		}
	}
	t.Light = isLight(t.Background, t.Foreground)
	return t, nil
}

func paletteKey(i int) string { return "palette " + strconv.Itoa(i) }

func (t *Theme) parseLine(line string, seen map[string]bool) error {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return nil
	}
	key, value, ok := strings.Cut(line, "=")
	if !ok {
		return fmt.Errorf("expected key = value, found %s", quote(line))
	}
	key, value = strings.TrimSpace(key), strings.TrimSpace(value)

	if key == "palette" {
		number, color, ok := strings.Cut(value, "=")
		if !ok {
			return fmt.Errorf("expected palette = N=COLOR, found %s", quote(line))
		}
		number = strings.TrimSpace(number)
		i, err := strconv.Atoi(number)
		if err != nil || i < 0 || i > 255 || strconv.Itoa(i) != number {
			return fmt.Errorf("bad palette number %s", quote(number))
		}
		c, err := parseOnce(paletteKey(i), color, seen)
		if err != nil {
			return err
		}
		if i < len(t.ANSI) {
			t.ANSI[i] = c
			return nil
		}
		if t.Extra == nil {
			t.Extra = map[int]RGB{}
		}
		t.Extra[i] = c
		return nil
	}
	for _, n := range namedColors {
		if n.key == key {
			c, err := parseOnce(key, value, seen)
			if err != nil {
				return err
			}
			*n.field(t) = c
			return nil
		}
	}
	return nil // other Ghostty settings, such as font-size
}

func parseOnce(key, value string, seen map[string]bool) (RGB, error) {
	if seen[key] {
		return RGB{}, fmt.Errorf("%s is set twice", key)
	}
	seen[key] = true
	c, err := ParseHex(strings.TrimSpace(value))
	if err != nil {
		return RGB{}, fmt.Errorf("%s: %w", key, err)
	}
	return c, nil
}

// WriteGhostty writes the theme's colors, and nothing else, in a fixed order.
// Rex ignores a file it has already imported only if the bytes are identical.
func (t Theme) WriteGhostty(w io.Writer) error {
	extra := make([]int, 0, len(t.Extra))
	for i := range t.Extra {
		if !validExtra(i) {
			return fmt.Errorf("extra color %d is outside 16 to 255", i)
		}
		extra = append(extra, i)
	}
	sort.Ints(extra)

	var b strings.Builder
	for i, c := range t.ANSI {
		fmt.Fprintf(&b, "palette = %d=%s\n", i, c.Hex())
	}
	for _, i := range extra {
		fmt.Fprintf(&b, "palette = %d=%s\n", i, t.Extra[i].Hex())
	}
	for _, c := range namedColors {
		fmt.Fprintf(&b, "%s = %s\n", c.key, c.field(&t).Hex())
	}
	if _, err := io.WriteString(w, b.String()); err != nil {
		return fmt.Errorf("writing the theme: %w", err)
	}
	return nil
}
