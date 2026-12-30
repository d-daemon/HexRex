package catalog

import (
	"reflect"
	"testing"

	"github.com/d-daemon/hexrex/internal/theme"
)

func made(id, name, author string, light bool, rank int, pair string) theme.Theme {
	return theme.Theme{ID: id, Name: name, Author: author, Light: light, Rank: rank, PairID: pair, License: "MIT", SourceURL: "https://example.com/" + id, Extra: map[int]theme.RGB{20: {R: 1}}}
}

func testFile() File {
	return File{
		Version: 1,
		Source:  Source{Release: "r1", ArchiveURL: "https://example.com/a.tgz", ArchiveSHA256: "00", ArchiveSize: 5},
		Themes: []theme.Theme{
			made("example-night", "Example Night", "Ann", false, 1, "example-day"),
			made("example-day", "Example Day", "Ann", true, 2, "example-night"),
			made("night-example", "night example", "Bo", false, 0, ""),
			made("rose", "Rosé Garden", "Café Noir", false, 3, "missing"),
			made("zed-2", "Zed", "Two", true, 0, ""),
			made("zed", "Zed", "One", false, 0, ""),
		},
		Others:  []Other{{File: "Other One", ID: "other-one", Name: "Other One", License: "unknown", Author: "Cy", SourceURL: "https://example.com/o"}},
		Nonfree: []string{"Monokai Pro", "Pro"},
	}
}

func testCatalog(t *testing.T) *Catalog {
	t.Helper()
	b, err := Encode(testFile())
	if err != nil {
		t.Fatal(err)
	}
	f, err := Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	return New(f)
}

func ids(themes []theme.Theme) []string {
	out := []string{}
	for _, t := range themes {
		out = append(out, t.ID)
	}
	return out
}

func TestLoadRealFile(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.All()) < 500 {
		t.Fatalf("only %d themes", len(c.All()))
	}
	for _, th := range c.All() {
		if !Embeddable(th.License) || th.Author == "" || th.SourceURL == "" || !ValidID(th.ID) || th.Origin != "builtin" {
			t.Errorf("%q: license %q, author %q, link %q, ID %q, origin %q", th.Name, th.License, th.Author, th.SourceURL, th.ID, th.Origin)
		}
		if c.IsNonfree(th.Name) {
			t.Errorf("%q is both built in and nonfree", th.Name)
		}
	}
	for _, o := range c.others {
		if c.IsNonfree(o.Name) || !ValidID(o.ID) {
			t.Errorf("bad download entry %+v", o)
		}
	}
	for _, n := range []string{"Espresso", "Grass", "Homebrew", "Man Page", "Monokai Classic", "Monokai Pro", "Monokai Pro Light", "Monokai Pro Light Sun", "Monokai Pro Machine", "Monokai Pro Octagon", "Monokai Pro Ristretto", "Monokai Pro Spectrum", "Novel", "Ocean", "Pro", "Red Sands", "Terminal Basic", "Terminal Basic Dark"} {
		if !c.IsNonfree(n) {
			t.Errorf("%q isn't blocked", n)
		}
	}
	if e, ok := c.ByID("ember"); !ok || e.License != "MIT" || e.Author != "Mark Badolato" {
		t.Errorf("Ember = %+v, %v", e, ok)
	}
}

func TestDecodeErrors(t *testing.T) {
	good, err := Encode(testFile())
	if err != nil {
		t.Fatal(err)
	}
	future := testFile()
	future.Version = 2
	wrong, _ := Encode(future)
	badID := testFile()
	badID.Themes[0].ID = "../up"
	unsafe, _ := Encode(badID)
	for name, b := range map[string][]byte{"empty": nil, "text": []byte("hello"), "cut short": good[:len(good)/2], "future version": wrong, "unsafe ID": unsafe} {
		if _, err := Decode(b); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestAllByIDPopularPair(t *testing.T) {
	c := testCatalog(t)
	if got, want := ids(c.All()), []string{"example-day", "example-night", "night-example", "rose", "zed", "zed-2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("All = %v", got)
	}
	if got, want := ids(c.Popular()), []string{"example-night", "example-day", "rose"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Popular = %v", got)
	}
	if p, ok := c.Pair("example-night"); !ok || p.ID != "example-day" {
		t.Errorf("Pair = %v, %v", p.ID, ok)
	}
	for _, id := range []string{"night-example", "rose", "nope"} {
		if _, ok := c.Pair(id); ok {
			t.Errorf("%s has a pair", id)
		}
	}
	if _, ok := c.ByID("nope"); ok {
		t.Error("found a theme that doesn't exist")
	}
}

func TestResultsAreCopies(t *testing.T) {
	c := testCatalog(t)
	a := c.All()
	a[0].Name = "changed"
	a[0].Extra[20] = theme.RGB{G: 9}
	one, _ := c.ByID("example-day")
	one.Extra[20] = theme.RGB{G: 9}
	if b := c.All(); b[0].Name != "Example Day" || b[0].Extra[20] != (theme.RGB{R: 1}) {
		t.Fatal("the catalog changed")
	}
}

func TestIsNonfree(t *testing.T) {
	c := testCatalog(t)
	for name, want := range map[string]bool{" monokai  PRO ": true, "pro": true, "Monokai Example": false, "Pro Max": false, "": false} {
		if c.IsNonfree(name) != want {
			t.Errorf("IsNonfree(%q) = %v", name, !want)
		}
	}
}

func TestAdd(t *testing.T) {
	c := testCatalog(t)
	dl := func(id, name string, r uint8) theme.Theme {
		return theme.Theme{ID: id, Name: name, Origin: "downloaded", License: "unknown", Background: theme.RGB{R: r}}
	}
	c.Add([]theme.Theme{
		dl("", "Other One", 1),
		dl("", "Never Heard Of It", 1),
		dl("", "Monokai Pro", 1),
		dl("monokai-pro", "MONOKAI pro", 1),
		dl("zed", "Fake Zed", 1),
		dl("../up", "Unsafe", 1),
		{ID: "own", Name: "Own", Origin: "mine"},
	})
	o, ok := c.ByID("other-one")
	if !ok || o.Author != "Cy" || o.SourceURL != "https://example.com/o" || o.License != "unknown" || o.Origin != "downloaded" {
		t.Fatalf("got %+v, %v", o, ok)
	}
	if n := len(c.All()); n != 7 {
		t.Fatalf("%d themes, want 7: %v", n, ids(c.All()))
	}
	if z, _ := c.ByID("zed"); z.Name != "Zed" {
		t.Error("a download replaced a built-in theme")
	}
	c.Add([]theme.Theme{dl("other-one", "Other One", 2)})
	if o, _ := c.ByID("other-one"); o.Background.R != 2 || len(c.All()) != 7 {
		t.Error("the newer download should replace the older one")
	}
}

func TestMakeID(t *testing.T) {
	for in, want := range map[string]string{
		"Tokyo Night": "tokyo-night", "Dracula+": "dracula-plus", "Dracula+ High Contrast": "dracula-plus-high-contrast", "Rosé Pine": "rose-pine", "Łowicz (Dark)": "lowicz-dark",
		"  --x__y  ": "x-y", "🌵": "theme", "C++": "c-plus-plus", "0x96f": "0x96f",
	} {
		if got := MakeID(in); got != want || !ValidID(got) {
			t.Errorf("MakeID(%q) = %q, want %q", in, got, want)
		}
	}
	long := MakeID("a very long name that goes on and on and on, and then goes on for quite a while longer")
	if !ValidID(long) {
		t.Errorf("%q isn't valid", long)
	}
	for _, bad := range []string{"", "-a", "a-", "a--b", "A", "a/b", "..", "a b", "é"} {
		if ValidID(bad) {
			t.Errorf("ValidID(%q) = true", bad)
		}
	}
}
