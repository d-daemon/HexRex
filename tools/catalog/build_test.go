package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/d-daemon/hexrex/internal/catalog"
)

func ghostty(seed int, light bool) string {
	var b strings.Builder
	for i := 0; i < 16; i++ {
		fmt.Fprintf(&b, "palette = %d=#%02x%02x%02x\n", i, seed%256, seed/256, i)
	}
	bg, fg := "#101010", "#f0f0f0"
	if light {
		bg, fg = fg, bg
	}
	fmt.Fprintf(&b, "background = %s\nforeground = %s\ncursor-color = %s\ncursor-text = %s\nselection-background = #505050\nselection-foreground = #ffffff\n", bg, fg, fg, bg)
	return b.String()
}

type entry struct {
	name, body string
	kind       byte
}

func archive(t *testing.T, entries []entry) []byte {
	t.Helper()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Mode: 0o644, Size: int64(len(e.body)), Typeflag: e.kind}
		if e.kind == 0 {
			h.Typeflag = tar.TypeReg
		}
		if h.Typeflag != tar.TypeReg {
			h.Size, h.Linkname = 0, "target"
		}
		if err := w.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			if _, err := w.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	w.Close()
	z.Close()
	return b.Bytes()
}

// project is a small, valid set of input files that a test can break.
type project struct {
	t         *testing.T
	root      string
	entries   []entry
	licenses  string
	credits   string
	overrides string
	authors   string
	popular   []popularEntry
	noText    string // leave out this license's text
}

func newProject(t *testing.T) *project {
	p := &project{t: t, root: t.TempDir(), overrides: `{"version":1,"overrides":[]}`, authors: `{"version":1,"authors":{}}`}
	var lic, names []string
	for i := 0; i < 45; i++ {
		kind, light := "Night", false
		if i%3 == 0 {
			kind, light = "Day", true
		}
		n := fmt.Sprintf("Sample %d %s", i, kind)
		p.entries = append(p.entries, entry{name: "ghostty/" + n, body: ghostty(i, light)})
		lic = append(lic, fmt.Sprintf("%s:\n  license: MIT\n  source: https://github.com/sample/themes\n", n))
		names = append(names, n)
		p.popular = append(p.popular, popularEntry{ID: catalog.MakeID(n)})
	}
	p.licenses = strings.Join(lic, "")
	p.credits = "# Credits\n\nThe " + strings.Join(names[:len(names)-1], ", ") + ", and " + names[len(names)-1] + " themes were created by [Sam Ple](https://example.com/sam)\n"
	p.popular[1].Pair = p.popular[0].ID // two dark themes share one light partner
	p.popular[2].Pair = p.popular[0].ID
	return p
}

func (p *project) add(name, license, source string, seed int) {
	p.entries = append(p.entries, entry{name: "ghostty/" + name, body: ghostty(1000+seed, false)})
	if license != "" {
		p.licenses += fmt.Sprintf("%q:\n  license: %s\n  source: %q\n", name, license, source)
	}
}

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func (p *project) write() paths {
	p.t.Helper()
	ps := newPaths(p.root)
	a := archive(p.t, p.entries)
	pop, _ := json.Marshal(popularFile{Version: 1, Themes: p.popular})
	up, _ := json.Marshal(upstream{Version: 1, Release: "r1", ArchiveURL: "https://example.com/a.tgz", ArchiveSHA256: sum(a), ArchiveSize: int64(len(a)),
		LicensesURL: "https://example.com/l.yml", LicensesSHA256: sum([]byte(p.licenses)), CreditsURL: "https://example.com/c.md", CreditsSHA256: sum([]byte(p.credits))})
	for f, b := range map[string][]byte{
		ps.cached(archiveName): a, ps.cached(licensesName): []byte(p.licenses), ps.cached(creditsName): []byte(p.credits),
		ps.overrides: []byte(p.overrides), ps.authors: []byte(p.authors), ps.popular: pop, ps.upstream: up,
	} {
		os.MkdirAll(filepath.Dir(f), 0o755)
		if err := os.WriteFile(f, b, 0o644); err != nil {
			p.t.Fatal(err)
		}
	}
	os.MkdirAll(ps.licenseTexts, 0o755)
	for _, l := range []string{"MIT", "Apache-2.0", "ISC", "BSD-2-Clause", "BSD-3-Clause", "CC0-1.0", "CC-BY-4.0", "WTFPL", "Unlicense"} {
		if l != p.noText {
			os.WriteFile(filepath.Join(ps.licenseTexts, l+".txt"), []byte(l+" text\n"), 0o644)
		}
	}
	return ps
}

func (p *project) build(opts ...string) (catalog.File, string, error) {
	p.t.Helper()
	ps := p.write()
	var report bytes.Buffer
	if err := build(ps, &report, opts); err != nil {
		return catalog.File{}, report.String(), err
	}
	return p.read(ps), report.String(), nil
}

func (p *project) read(ps paths) catalog.File {
	p.t.Helper()
	b, err := os.ReadFile(ps.catalog)
	if err != nil {
		p.t.Fatal(err)
	}
	f, err := catalog.Decode(b)
	if err != nil {
		p.t.Fatal(err)
	}
	return f
}

func (p *project) mustBuild(opts ...string) (catalog.File, string) {
	p.t.Helper()
	f, r, err := p.build(opts...)
	if err != nil {
		p.t.Fatalf("build: %v\n%s", err, r)
	}
	return f, r
}

func (p *project) mustFail(want string) {
	p.t.Helper()
	_, _, err := p.build()
	if err == nil || !strings.Contains(err.Error(), want) {
		p.t.Errorf("got error %v, want one with %q", err, want)
	}
	if _, statErr := os.Stat(newPaths(p.root).catalog); statErr == nil {
		p.t.Error("a failed build wrote a catalog")
	}
}

func find(f catalog.File, name string) (kind, id string) {
	for _, t := range f.Themes {
		if t.Name == name {
			return "built in", t.ID
		}
	}
	for _, o := range f.Others {
		if o.Name == name {
			return "download", o.ID
		}
	}
	for _, n := range f.Nonfree {
		if n == name {
			return "nonfree", ""
		}
	}
	return "", ""
}

func TestBuildSortsLicenses(t *testing.T) {
	p := newProject(t)
	want := map[string]string{}
	for i, l := range []string{"MIT", "Apache-2.0", "ISC", "BSD-2-Clause", "BSD-3-Clause", "CC0-1.0", "CC-BY-4.0", "WTFPL", "Unlicense", "MIT OR Apache-2.0", "GPL-2.0-only", "GPL-3.0-or-later", "LGPL-2.1-or-later", "CC-BY-SA-4.0", "0BSD", "Zlib", "Vim", "unknown", "nonfree"} {
		n := "Case " + strings.ReplaceAll(l, " ", "-")
		p.add(n, l, "https://github.com/some/one", i)
		switch {
		case i < 10:
			want[n] = "built in"
		case l == "nonfree":
			want[n] = "nonfree"
		default:
			want[n] = "download"
		}
	}
	p.add("No Entry", "", "", 90)
	p.licenses += "Ghost:\n  license: MIT\n  source: https://example.com\n"
	want["No Entry"] = "download"
	f, report := p.mustBuild()
	for n, w := range want {
		if got, _ := find(f, n); got != w {
			t.Errorf("%s is %q, want %q", n, got, w)
		}
	}
	if !strings.Contains(report, "No Entry") || !strings.Contains(report, "Ghost") {
		t.Error("the report should list a theme with no license entry, and an entry with no theme")
	}
	if len(f.Themes)+len(f.Others)+len(f.Nonfree) != len(p.entries) {
		t.Error("a theme went missing")
	}
}

func TestBuildStops(t *testing.T) {
	over := func(s string) string { return `{"version":1,"overrides":[` + s + `]}` }
	ok := `{"theme":"Mystery","license":"MIT","author":"Me","source":"https://example.com/x","checked":"2026-12-30","colors_compared":true}`
	for name, tc := range map[string]struct {
		change func(*project)
		want   string
	}{
		"bad color":         {func(p *project) { p.entries[3].body = strings.Replace(p.entries[3].body, "#", "#zz", 1) }, "Sample 3 Day"},
		"missing color":     {func(p *project) { p.entries[4].body = "background = #000000\n" }, "Sample 4 Night"},
		"strange license":   {func(p *project) { p.add("Odd", "Non-Free", "https://example.com", 1) }, "Non-Free"},
		"no link":           {func(p *project) { p.add("Bare", "MIT", "", 1) }, "Bare"},
		"plain http link":   {func(p *project) { p.add("Bare", "MIT", "http://example.com", 1) }, "Bare"},
		"no author":         {func(p *project) { p.add("Bare", "MIT", "https://example.com/page", 1) }, "Bare"},
		"override field":    {func(p *project) { p.overrides = over(strings.Replace(ok, `"theme"`, `"extra":1,"theme"`, 1)) }, "extra"},
		"override twice":    {func(p *project) { p.overrides = over(ok + "," + ok) }, "twice"},
		"override no theme": {func(p *project) { p.overrides = over(strings.Replace(ok, "Mystery", "Nobody", 1)) }, "Nobody"},
		"override license":  {func(p *project) { p.overrides = over(strings.Replace(ok, "MIT", "GPL-3.0-only", 1)) }, "GPL-3.0-only"},
		"override nonfree": {func(p *project) {
			p.add("Shut", "nonfree", "", 5)
			p.overrides = over(strings.Replace(ok, "Mystery", "Shut", 1))
		}, "nonfree"},
		"override conflict": {func(p *project) {
			p.add("Isc", "ISC", "https://github.com/a/b", 5)
			p.overrides = over(strings.Replace(ok, "Mystery", "Isc", 1))
		}, "ISC"},
		"override no author":  {func(p *project) { p.overrides = over(strings.Replace(ok, `"Me"`, `""`, 1)) }, "author"},
		"override date":       {func(p *project) { p.overrides = over(strings.Replace(ok, "2026-12-30", "yesterday", 1)) }, "checked"},
		"override link":       {func(p *project) { p.overrides = over(strings.Replace(ok, "https://", "http://", 1)) }, "source"},
		"popular missing":     {func(p *project) { p.popular[5].ID = "not-there" }, "not-there"},
		"popular twice":       {func(p *project) { p.popular[5].ID = p.popular[6].ID }, "twice"},
		"popular too few":     {func(p *project) { p.popular = p.popular[:39] }, "39"},
		"popular pair":        {func(p *project) { p.popular[1].Pair = p.popular[2].ID }, "pair"},
		"popular mostly dark": {func(p *project) { p.popular = append(p.popular[1:3], p.popular[4:]...) }, "light"},
		"no license text":     {func(p *project) { p.add("Zed", "WTFPL", "https://github.com/a/b", 5); p.noText = "WTFPL" }, "WTFPL"},
		"author for nobody": {func(p *project) {
			p.authors = `{"version":1,"authors":{"Nobody":{"author":"A","source":"https://example.com"}}}`
		}, "Nobody"},
		"unsafe path":         {func(p *project) { p.entries = append(p.entries, entry{name: "ghostty/../x", body: "x"}) }, "path"},
		"absolute path":       {func(p *project) { p.entries = append(p.entries, entry{name: "/ghostty/x", body: "x"}) }, "path"},
		"deep path":           {func(p *project) { p.entries = append(p.entries, entry{name: "ghostty/a/b", body: "x"}) }, "path"},
		"link":                {func(p *project) { p.entries = append(p.entries, entry{name: "ghostty/x", kind: tar.TypeSymlink}) }, "regular"},
		"repeated name":       {func(p *project) { p.entries = append(p.entries, p.entries[0]) }, "twice"},
		"same name, new case": {func(p *project) { p.add("SAMPLE 1 night", "MIT", "https://github.com/a/b", 5) }, "case"},
		"huge file": {func(p *project) {
			p.entries = append(p.entries, entry{name: "ghostty/x", body: strings.Repeat("\n", 65*1024)})
		}, "large"},
	} {
		t.Run(name, func(t *testing.T) {
			p := newProject(t)
			p.add("Mystery", "unknown", "", 77)
			tc.change(p)
			p.mustFail(tc.want)
		})
	}
}

func TestTooManyFiles(t *testing.T) {
	var e []entry
	for i := 0; i < 5001; i++ {
		e = append(e, entry{name: fmt.Sprintf("ghostty/%d", i)})
	}
	if _, err := readArchive(archive(t, e)); err == nil || !strings.Contains(err.Error(), "many") {
		t.Fatalf("got %v", err)
	}
}

func TestChangedDownloadStops(t *testing.T) {
	p := newProject(t)
	ps := p.write()
	os.WriteFile(ps.cached(licensesName), []byte(p.licenses+"\n"), 0o644)
	if err := build(ps, &bytes.Buffer{}, nil); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("got %v", err)
	}
}

func TestOverrides(t *testing.T) {
	p := newProject(t)
	p.add("Yes", "unknown", "", 1)
	p.add("Pending", "unknown", "", 2)
	p.overrides = `{"version":1,"overrides":[
	 {"theme":"Yes","license":"MIT","author":"Yve","source":"https://example.com/yes","checked":"2026-12-30","colors_compared":true,"note":"one gray differs"},
	 {"theme":"Pending","license":"MIT","author":"","source":"https://example.com/p","checked":"2026-12-30","colors_compared":false}]}`
	f, report := p.mustBuild()
	if k, _ := find(f, "Yes"); k != "built in" {
		t.Errorf("Yes is %q", k)
	}
	if k, _ := find(f, "Pending"); k != "download" {
		t.Errorf("Pending is %q", k)
	}
	if !strings.Contains(report, "Pending") {
		t.Error("the report doesn't list the pending override")
	}
	for _, th := range f.Themes {
		if th.Name == "Yes" && (th.Author != "Yve" || th.SourceURL != "https://example.com/yes" || th.License != "MIT") {
			t.Errorf("got %+v", th)
		}
	}
}

func TestUntrustedText(t *testing.T) {
	p := newProject(t)
	p.add("Evil\x1b]11;red\x07\u202e", "MIT", "https://github.com/a/b", 1)
	p.add("Link", "unknown", "https://example.com/\x1b[31m", 2)
	p.add("Long", "unknown", "https://example.com/"+strings.Repeat("x", 600), 3)
	p.credits += "\nThe " + "Evil\x1b]11;red\x07\u202e theme was created by [Bad\x1b[31m<b>|Guy](https://example.com)\n"
	f, report := p.mustBuild()
	md, _ := os.ReadFile(newPaths(p.root).themes)
	if !strings.Contains(report, "Authors changed by cleaning (1)") || !strings.Contains(report, "Names changed by cleaning (1)") {
		t.Errorf("the report should say what it cleaned:\n%s", report)
	}
	for what, s := range map[string]string{"report": report, "THEMES.md": string(md)} {
		if strings.ContainsAny(s, "\x1b\x07\u202e") || what == "THEMES.md" && strings.Contains(s, "<b>") {
			t.Errorf("%s has unsafe text", what)
		}
	}
	for _, o := range f.Others {
		if (o.Name == "Link" || o.Name == "Long") && o.SourceURL != "" {
			t.Errorf("%s kept a bad link %q", o.Name, o.SourceURL)
		}
	}
	for _, th := range f.Themes {
		if strings.ContainsAny(th.Name+th.Author+th.SourceURL, "\x1b\x07\u202e") {
			t.Errorf("unsafe text in %q", th.Name)
		}
	}
}

func TestIDs(t *testing.T) {
	p := newProject(t)
	p.add("Two Words", "MIT", "https://github.com/a/b", 1)
	p.add("Two-Words", "MIT", "https://github.com/a/b", 2)
	first, _ := p.mustBuild()
	_, a := find(first, "Two Words")
	_, b := find(first, "Two-Words")
	if a != "two-words" && b != "two-words" || a == b || !catalog.ValidID(a) || !catalog.ValidID(b) {
		t.Fatalf("IDs %q and %q", a, b)
	}
	again, _ := p.mustBuild()
	x, _ := json.Marshal(first)
	y, _ := json.Marshal(again)
	if !bytes.Equal(x, y) {
		t.Fatal("two builds of the same input differ")
	}

	// Removed: its ID is retired and never given to another theme.
	gone := append([]entry(nil), p.entries[len(p.entries)-2:]...)
	p.entries = p.entries[:len(p.entries)-2]
	cut := strings.Index(p.licenses, `"Two Words"`)
	p.licenses = p.licenses[:cut]
	p.mustBuild()
	p.add("Two_Words", "MIT", "https://github.com/a/b", 3)
	f, _ := p.mustBuild()
	if _, id := find(f, "Two_Words"); id == a || id == b {
		t.Fatalf("ID %q was reused", id)
	}

	// Back again: it gets its old ID.
	p.entries = append(p.entries, gone...)
	p.licenses += "Two Words:\n  license: MIT\n  source: https://github.com/a/b\nTwo-Words:\n  license: MIT\n  source: https://github.com/a/b\n"
	f, _ = p.mustBuild()
	if _, id := find(f, "Two Words"); id != a {
		t.Fatalf("ID changed from %q to %q", a, id)
	}
}

func TestRename(t *testing.T) {
	p := newProject(t)
	p.add("Old Name", "MIT", "https://github.com/a/b", 1)
	f, _ := p.mustBuild()
	_, id := find(f, "Old Name")
	p.entries[len(p.entries)-1].name = "ghostty/New Name"
	p.licenses = strings.Replace(p.licenses, "Old Name", "New Name", 1)
	if _, _, err := p.build(); err == nil || !strings.Contains(err.Error(), "Old Name") || !strings.Contains(err.Error(), "New Name") {
		t.Fatalf("a likely rename should stop the build: %v", err)
	}
	ps := newPaths(p.root)
	saved, _ := os.ReadFile(ps.ids)

	f, _ = p.mustBuild("New Name") // the person says it's a different theme
	if _, got := find(f, "New Name"); got == id {
		t.Fatal("a different theme got the old ID")
	}

	var m idFile
	json.Unmarshal(saved, &m)
	e := m.IDs[id]
	e.Name, e.Former = "New Name", []string{"Old Name"}
	m.IDs[id] = e
	b, _ := json.Marshal(m)
	os.WriteFile(ps.ids, b, 0o644)
	f, _ = p.mustBuild()
	if _, got := find(f, "New Name"); got != id {
		t.Fatalf("after a rename the ID is %q, want %q", got, id)
	}
}

func TestFormerNonfreeNamesStayBlocked(t *testing.T) {
	p := newProject(t)
	p.add("Shut", "nonfree", "", 1)
	f, _ := p.mustBuild()
	ps := newPaths(p.root)
	var m idFile
	b, _ := os.ReadFile(ps.ids)
	json.Unmarshal(b, &m)
	for id, e := range m.IDs {
		if e.Name == "Shut" {
			e.Former = []string{"Shut Before"}
			m.IDs[id] = e
		}
	}
	b, _ = json.Marshal(m)
	os.WriteFile(ps.ids, b, 0o644)
	f, _ = p.mustBuild()
	if k, _ := find(f, "Shut Before"); k != "nonfree" {
		t.Fatalf("got %q", k)
	}
}

func TestPopularRanksAndPairs(t *testing.T) {
	p := newProject(t)
	f, _ := p.mustBuild()
	byID := map[string]int{}
	for i, th := range f.Themes {
		byID[th.ID] = i
	}
	for i, e := range p.popular {
		if got := f.Themes[byID[e.ID]].Rank; got != i+1 {
			t.Errorf("%s has rank %d, want %d", e.ID, got, i+1)
		}
	}
	day := f.Themes[byID[p.popular[0].ID]]
	if day.PairID != p.popular[1].ID {
		t.Errorf("the shared light theme pairs with %q, want the higher-ranked %q", day.PairID, p.popular[1].ID)
	}
	if got := f.Themes[byID[p.popular[2].ID]].PairID; got != day.ID {
		t.Errorf("the second dark theme pairs with %q", got)
	}
}

func TestCheck(t *testing.T) {
	p := newProject(t)
	p.mustBuild()
	ps := newPaths(p.root)
	if err := check(ps); err != nil {
		t.Fatalf("a fresh build fails its check: %v", err)
	}
	for name, change := range map[string]struct{ file, from, to string }{
		"THEMES.md": {ps.themes, "Sam Ple", "Someone Else"},
		"popular":   {ps.popular, p.popular[7].ID, p.popular[7].ID + "x"},
		"ids":       {ps.ids, `"Sample 9 Day"`, `"Sample Nine"`},
		"upstream":  {ps.upstream, `"r1"`, `"r2"`},
		"overrides": {ps.overrides, `[]`, `[{"theme":"Sample 9 Day","license":"ISC","author":"A","source":"https://example.com","checked":"2026-12-30","colors_compared":true}]`},
	} {
		b, _ := os.ReadFile(change.file)
		if !strings.Contains(string(b), change.from) {
			t.Fatalf("%s: %q isn't in the file", name, change.from)
		}
		os.WriteFile(change.file, []byte(strings.Replace(string(b), change.from, change.to, 1)), 0o644)
		if err := check(ps); err == nil {
			t.Errorf("%s: an edited file passed", name)
		}
		os.WriteFile(change.file, b, 0o644)
	}
	os.Remove(filepath.Join(ps.licenseTexts, "MIT.txt"))
	if err := check(ps); err == nil {
		t.Error("a missing license text passed")
	}
}

func TestDiff(t *testing.T) {
	p := newProject(t)
	for i, n := range []string{"Goes", "Renamed", "Recolored", "Relicensed"} {
		p.add(n, "MIT", "https://github.com/a/b", i)
	}
	before, _ := p.mustBuild()
	after := before
	after.Themes = nil
	for _, th := range before.Themes {
		switch th.Name {
		case "Goes":
			continue
		case "Renamed":
			th.Name = "Fresh Name"
		case "Recolored":
			th.Background.R++
		case "Relicensed":
			after.Others = append(after.Others, catalog.Other{ID: th.ID, Name: th.Name, License: "GPL-3.0-only"})
			continue
		}
		after.Themes = append(after.Themes, th)
	}
	extra := before.Themes[0]
	extra.ID, extra.Name, extra.Rank = "arrives", "Arrives", 0
	after.Themes = append(after.Themes, extra)

	var out bytes.Buffer
	if lost := diff(before, after, map[string]bool{"Recolored": true}, &out); lost {
		t.Error("no popular theme was lost")
	}
	for _, want := range []string{"Added (1)", "Arrives", "Removed (1)", "Goes", "Renamed (1)", "Fresh Name", "Recolored (1)", "compare the colors again", "Relicensed (1)", "GPL-3.0-only"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the report lacks %q:\n%s", want, out.String())
		}
	}
	lostOne := before
	lostOne.Themes = before.Themes[:len(before.Themes)-1]
	for i, th := range before.Themes {
		if th.Rank == 1 {
			lostOne.Themes = append(append(lostOne.Themes[:0:0], before.Themes[:i]...), before.Themes[i+1:]...)
		}
	}
	out.Reset()
	if !diff(before, lostOne, nil, &out) || !strings.Contains(out.String(), "Popular themes lost (1)") {
		t.Errorf("one lost popular theme should be reported:\n%s", out.String())
	}
}

func TestCredits(t *testing.T) {
	c := parseCredits(`# Credits

The A One, A Two, and A Three themes were created by [Ann](https://x)

The Plain theme was created by Mark Badolato.

The B theme was adapted by [bo](https://b) from Kate's [palette](https://k).

The Wrapped theme was
created by
[Will](https://w)

The Twice theme was created by [One](https://1)

The Twice theme was created by [Two](https://2)

Thanks to C for ideas. The D theme was designed by Dee Dee, with help.
`)
	for name, want := range map[string]string{
		"A One": "Ann", "A Two": "Ann", "A Three": "Ann", "Plain": "Mark Badolato", "B": "bo", "Wrapped": "Will", "D": "Dee Dee",
		"Twice": "", "A": "", "One": "", "Nobody": "", "A Four": "",
	} {
		if got := c.author(name); got != want {
			t.Errorf("author(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestSourceLink(t *testing.T) {
	for in, want := range map[string]string{
		"https://a.com/x": "https://a.com/x", "https://a.com/x\nhttps://b.com/y": "https://a.com/x",
		"https://a.com/x http://b.com": "", "https://a.com/x and more": "", "": "", "javascript:alert(1)": "", "https://": "",
	} {
		if got := sourceLink(in); got != want {
			t.Errorf("sourceLink(%q) = %q, want %q", in, got, want)
		}
	}
}
