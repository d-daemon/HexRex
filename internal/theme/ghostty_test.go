package theme

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
)

func sample(t testing.TB) string {
	t.Helper()
	b, err := os.ReadFile("testdata/sample.ghostty")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func parse(t testing.TB, text string) Theme {
	t.Helper()
	th, err := ParseGhostty("Sample", strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	return th
}

func write(t testing.TB, th Theme) string {
	t.Helper()
	var b bytes.Buffer
	if err := th.WriteGhostty(&b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestParseGhosttyFull(t *testing.T) {
	want := Theme{
		Name: "Sample", License: "unknown",
		Background: RGB{0x10, 0x20, 0x30}, Foreground: RGB{0xe0, 0xe6, 0xf0},
		Cursor: RGB{0xff, 0xcc, 0}, CursorText: RGB{0x10, 0x20, 0x30},
		SelectionBG: RGB{0x33, 0x4d, 0x66}, SelectionFG: RGB{255, 255, 255},
		Extra: map[int]RGB{16: {1, 2, 3}, 200: {10, 11, 12}},
	}
	for i, h := range strings.Fields("101f30 e05561 8cc265 d18f52 4aa5f0 c162de 42b3c2 d7dae0 5a6374 ff616e a5e075 f0a45d 4dc4ff de73ff 4cd1e0 ffffff") {
		c, err := ParseHex(h)
		if err != nil {
			t.Fatal(err)
		}
		want.ANSI[i] = c
	}
	if got := parse(t, sample(t)); !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func TestParseGhosttyForms(t *testing.T) {
	base := sample(t)
	want := parse(t, base)
	for name, text := range map[string]string{
		"no hash":       strings.ReplaceAll(base, "=#", "="),
		"bare values":   strings.ReplaceAll(base, "= #", "= "),
		"no spaces":     strings.ReplaceAll(base, " ", ""),
		"extra spaces":  strings.ReplaceAll(base, "=", "  =\t "),
		"windows lines": strings.ReplaceAll(base, "\n", "\r\n"),
		"no last line":  strings.TrimSuffix(base, "\n"),
		"comments":      "# a = comment\n\n  # another\n" + base,
		"unknown keys":  base + "font-size = 12\nfont-size = 13\npalette-generate = true\n",
	} {
		got, err := ParseGhostty("Sample", strings.NewReader(text))
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}

func TestParseGhosttyNoExtra(t *testing.T) {
	text := strings.NewReplacer("palette = 16=#010203\n", "", "palette = 200=#0a0b0c\n", "").Replace(sample(t))
	if th := parse(t, text); th.Extra != nil {
		t.Fatalf("Extra = %v, want nil", th.Extra)
	}
}

func TestParseGhosttyLight(t *testing.T) {
	text := strings.NewReplacer("background = #102030", "background = #e0e6f0", "foreground = #e0e6f0", "foreground = #102030").Replace(sample(t))
	// The replacer also touches nothing in the selection lines, which have other colors.
	if !parse(t, text).Light || parse(t, sample(t)).Light {
		t.Fatal("light and dark are mixed up")
	}
}

func TestParseGhosttyMissing(t *testing.T) {
	names := []string{"\nbackground", "\nforeground", "\ncursor-color", "\ncursor-text", "\nselection-background", "\nselection-foreground"}
	for i := 0; i < 16; i++ {
		names = append(names, fmt.Sprintf("\npalette = %d=", i))
	}
	base := "\n" + sample(t)
	for _, n := range names {
		i := strings.Index(base, n)
		if i < 0 {
			t.Fatalf("%q isn't in the sample", n)
		}
		end := i + 1 + strings.Index(base[i+1:], "\n")
		th, err := ParseGhostty("Sample", strings.NewReader(base[:i]+base[end:]))
		want := strings.TrimSuffix(strings.TrimSpace(strings.Replace(n, " = ", " ", 1)), "=")
		if err == nil || !strings.HasSuffix(err.Error(), want) || !reflect.DeepEqual(th, Theme{}) {
			t.Errorf("without %q: %v; want an error ending in %q", n, err, want)
		}
	}
}

func TestParseGhosttyErrors(t *testing.T) {
	base := sample(t) // 24 lines, so an added line is line 25
	for _, line := range []string{
		"palette = 17=red", "palette = 256=#000000", "palette = -1=#000000", "palette = x=#000000", "palette = +20=#000000",
		"palette = 020=#000000", "palette = 20", "palette = ", "palette = 3=#000000", "palette = 16=#000000", "background = #000000",
		"no equals sign", "\x1b]11;red\x07",
	} {
		th, err := ParseGhostty("Sample", strings.NewReader(base+line+"\n"))
		if err == nil || !strings.Contains(err.Error(), "line 25") || !reflect.DeepEqual(th, Theme{}) {
			t.Errorf("%q: %v", line, err)
			continue
		}
		if strings.ContainsAny(err.Error(), "\x1b\x07") {
			t.Errorf("%q: control characters in the error", line)
		}
	}
	if _, err := ParseGhostty("Sample", strings.NewReader("background = \x1b[31m"+strings.Repeat("z", 900))); err == nil || len(err.Error()) > 160 || strings.Contains(err.Error(), "\x1b") {
		t.Errorf("long or unsafe error: %v", err)
	}
}

type countingReader struct{ n int }

func (c *countingReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = '\n'
	}
	c.n += len(p)
	return len(p), nil
}

func TestParseGhosttyTooLarge(t *testing.T) {
	r := &countingReader{}
	if _, err := ParseGhostty("Big", r); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("got %v", err)
	}
	if r.n > 64*1024+1 {
		t.Fatalf("read %d bytes", r.n)
	}
	base := sample(t)
	if _, err := ParseGhostty("Exact", strings.NewReader(base+strings.Repeat("\n", 64*1024-len(base)))); err != nil {
		t.Fatalf("exactly 64 KB was refused: %v", err)
	}
}

func TestParseGhosttyName(t *testing.T) {
	for _, n := range []string{"", "  ", "\x1b\u200b"} {
		if _, err := ParseGhostty(n, strings.NewReader(sample(t))); err == nil {
			t.Errorf("name %q was accepted", n)
		}
	}
	th, err := ParseGhostty("\x1b]11;red\x07Nord", strings.NewReader(sample(t)))
	if err != nil || th.Name != "]11;redNord" {
		t.Fatalf("got %q, %v", th.Name, err)
	}
}

func TestParseGhosttyReaderError(t *testing.T) {
	boom := errors.New("boom")
	r := io.MultiReader(strings.NewReader(sample(t)), iotest.ErrReader(boom))
	if _, err := ParseGhostty("Sample", r); !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}
}

func TestWriteGhosttyGolden(t *testing.T) {
	want := sample(t)
	if got := write(t, parse(t, want)); got != want {
		t.Fatalf("got:\n%s", got)
	}
}

func TestWriteGhosttyStable(t *testing.T) {
	th := parse(t, sample(t))
	for i := 0; i < 50; i++ {
		th.Extra[30+i*4] = RGB{uint8(i), 1, 2}
	}
	first := write(t, th)
	for i := 0; i < 100; i++ {
		if write(t, th) != first {
			t.Fatal("the output changed")
		}
	}
	if got := parse(t, first); !reflect.DeepEqual(got, th) {
		t.Fatal("colors changed in a write and a read")
	}
}

func TestWriteGhosttyBadExtra(t *testing.T) {
	for _, k := range []int{-1, 0, 15, 256} {
		th := parse(t, sample(t))
		th.Extra[k] = RGB{}
		var b bytes.Buffer
		if err := th.WriteGhostty(&b); err == nil || b.Len() != 0 {
			t.Errorf("key %d: %v, wrote %d bytes", k, err, b.Len())
		}
	}
}

func TestWriteGhosttyLeavesOutText(t *testing.T) {
	th := parse(t, sample(t))
	th.Name, th.Author, th.SourceURL = "evil\nfont-size = 99\x1b", "me\x1b", "https://x\n"
	if got := write(t, th); got != sample(t) {
		t.Fatalf("got:\n%q", got)
	}
}

type failWriter struct{ err error }

func (f failWriter) Write([]byte) (int, error) { return 0, f.err }

func TestWriteGhosttyWriterError(t *testing.T) {
	boom := errors.New("boom")
	if err := parse(t, sample(t)).WriteGhostty(failWriter{boom}); !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}
}

func FuzzParseGhostty(f *testing.F) {
	f.Add(sample(f))
	f.Add("palette = 0=#000000\nbackground = #fff")
	f.Add("# x\r\n= =\n")
	f.Fuzz(func(t *testing.T, text string) {
		th, err := ParseGhostty("Fuzz", strings.NewReader(text))
		if err != nil {
			if strings.ContainsAny(err.Error(), "\x1b\x07\n\r") {
				t.Fatalf("unsafe error %q", err)
			}
			return
		}
		if got := func() Theme { a, _ := ParseGhostty("Fuzz", strings.NewReader(write(t, th))); return a }(); !reflect.DeepEqual(got, th) {
			t.Fatalf("got  %+v\nwant %+v", got, th)
		}
	})
}
