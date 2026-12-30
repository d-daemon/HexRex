package ui

import (
	"regexp"
	"strings"
	"testing"

	"github.com/d-daemon/hexrex/internal/theme"
)

func TestTextOnAccent(t *testing.T) {
	dark := made("d", "D", false, 0)
	for accent, want := range map[theme.RGB]string{gray(220): "34;7", gray(30): "44"} { // reverse draws in the background color
		dark.ANSI[4] = accent
		if got := accentCode(dark, true, false); got != want {
			t.Errorf("accent %v: %q, want %q", accent, got, want)
		}
	}
	if got := accentCode(dark, false, false); got != "7" {
		t.Errorf("original colors: %q", got)
	}
	if got := accentCode(dark, true, true); got != "7" {
		t.Errorf("no color: %q", got)
	}
}

func TestSwatches(t *testing.T) {
	th := made("d", "D", false, 0)
	th.ANSI[3] = theme.RGB{R: 1, G: 2, B: 3}
	s := swatches(th, 0, 16)
	if !strings.Contains(s, "\x1b[48;2;1;2;3m  ") || strings.Contains(s, "38;") || strings.TrimSpace(plain(s)) != "" || width(s) != 32 {
		t.Errorf("%q", s)
	}
}

func TestNoColor(t *testing.T) {
	h := newHarness(t, func(d *Deps) { d.NoColor = true })
	h.keys("down", "f")
	h.want("the preview still works", h.fake.calls(), "show aurora-day")
	codes := regexp.MustCompile(`\x1b\[([0-9;]*)m`)
	for _, size := range [][2]int{{120, 35}, {80, 24}, {50, 12}} {
		h.send(resize(size[0], size[1]))
		for _, m := range codes.FindAllStringSubmatch(h.screen(), -1) {
			if m[1] != "" && m[1] != "1" && m[1] != "7" {
				t.Errorf("color code %q", m[1])
			}
		}
		h.sees("#fafafa") // the background, as text
	}
}

func TestLowContrast(t *testing.T) {
	th := made("d", "D", false, 0)
	if lowContrast(th) {
		t.Error("a readable theme is marked")
	}
	th.ANSI[0], th.ANSI[7], th.ANSI[8] = th.Background, th.Background, th.Background
	if lowContrast(th) {
		t.Error("colors 0, 7 and 8 shouldn't count")
	}
	th.ANSI[6] = gray(80)
	if !lowContrast(th) {
		t.Error("missed a faint color")
	}
}
