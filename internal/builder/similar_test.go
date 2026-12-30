package builder

import (
	"fmt"
	"slices"
	"testing"

	"github.com/d-daemon/hexrex/internal/catalog"
	"github.com/d-daemon/hexrex/internal/theme"
)

func sample(id, bg, accent string) theme.Theme {
	p, _, _ := Start(hex(bg), []theme.RGB{hex(accent)})
	t := p.Theme(id)
	t.ID, t.Origin = id, "builtin"
	return t
}

func names(m []Match) string {
	var out []string
	for _, x := range m {
		out = append(out, x.Theme.ID)
	}
	return fmt.Sprint(out)
}

func TestSimilar(t *testing.T) {
	blue, orange, light := sample("blue", "1a1b26", "7aa2f7"), sample("orange", "1a1b27", "ff9e64"), sample("light", "fafafa", "0969da")
	// Different enough that they would be listed, if they were allowed.
	mine, downloaded, copyOfBlue := sample("mine", "1a1b26", "9ece6a"), sample("downloaded", "1a1b26", "bb9af7"), blue
	mine.Origin, downloaded.Origin = "mine", "downloaded"
	copyOfBlue.ID, copyOfBlue.Rank = "blue-copy", 3
	ix := NewIndex([]theme.Theme{mine, downloaded, orange, blue, light, copyOfBlue})

	p, _, _ := Start(hex("1a1b26"), []theme.RGB{hex("7aa2f7")})
	if got := names(ix.Similar(p, 9)); got != "[blue-copy orange]" { // the popular one stands for both
		t.Errorf("blue: %s", got)
	}
	q, _, _ := Start(hex("1a1b26"), []theme.RGB{hex("ff9e64")})
	if got := names(ix.Similar(q, 9)); got != "[orange blue-copy]" {
		t.Errorf("orange: %s", got)
	}
	if got := names(ix.Similar(q, 1)); got != "[orange]" {
		t.Errorf("one: %s", got)
	}
	if got := names(ix.Similar(Blank(false), 9)); got != "[light]" {
		t.Errorf("light: %s", got)
	}
}

func realIndex(tb testing.TB) *Index {
	tb.Helper()
	c, err := catalog.Load()
	if err != nil {
		tb.Fatal(err)
	}
	return NewIndex(c.All())
}

func TestSimilarInTheCatalog(t *testing.T) {
	ix := realIndex(t)
	p, _, _ := Start(hex("2e3440"), []theme.RGB{hex("81a1c1")})
	got := ix.Similar(p, 3)
	if len(got) != 3 || !slices.ContainsFunc(got, func(m Match) bool { return m.Theme.ID == "nord" }) {
		t.Errorf("Nord's own colors gave %s", names(got))
	}
	slices.Reverse(ix.entries)
	if again := ix.Similar(p, 3); names(again) != names(got) {
		t.Errorf("the order depends on the catalog's: %s and %s", names(got), names(again))
	}
}

func BenchmarkSuggest(b *testing.B) {
	ix := realIndex(b)
	p, _, _ := Start(hex("2e3440"), []theme.RGB{hex("81a1c1")})
	for b.Loop() {
		ix.Suggest(p, Green)
	}
}
