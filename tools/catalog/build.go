package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/d-daemon/hexrex/internal/catalog"
	"github.com/d-daemon/hexrex/internal/theme"
)

// Open licenses that aren't embedded for now. Every license upstream uses
// must be here, on catalog's list, "unknown" or "nonfree". Anything else stops
// the build, so a new spelling of "nonfree" can't slip through.
var downloadOnly = map[string]bool{
	"0BSD": true, "Zlib": true, "Vim": true, "CC-BY-SA-4.0": true,
	"GPL-2.0-only": true, "GPL-2.0-or-later": true, "GPL-3.0-only": true, "GPL-3.0-or-later": true,
	"LGPL-2.1-only": true, "LGPL-2.1-or-later": true, "LGPL-3.0-only": true, "LGPL-3.0-or-later": true,
}

const (
	unknown    = "unknown"
	nonfree    = "nonfree"
	minPopular = 40
	maxPopular = 60
)

type report struct {
	fetched                                   int
	light                                     int
	licenses                                  map[string]int
	credits                                   map[string]int
	noEntry, noTheme, pending, renamed, links []string
	newIDs, authors                           []string
	retired                                   []string
	incomplete                                []string
}

func build(ps paths, out io.Writer, notRenamed []string) error {
	var u upstream
	var over overrideFile
	var authors authorFile
	var pop popularFile
	for file, v := range map[string]any{ps.upstream: &u, ps.overrides: &over, ps.authors: &authors, ps.popular: &pop} {
		if err := readJSON(file, v); err != nil {
			return err
		}
	}
	raw, err := readPinned(ps, u)
	if err != nil {
		return err
	}
	files, err := readArchive(raw[archiveName])
	if err != nil {
		return err
	}
	licenses, err := readLicenses(raw[licensesName])
	if err != nil {
		return err
	}
	overrides, err := checkOverrides(over, files, licenses)
	if err != nil {
		return err
	}
	for n := range authors.Authors {
		if _, ok := files[n]; !ok {
			return fmt.Errorf("%s: there is no theme named %q", ps.authors, n)
		}
	}

	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	parsed := map[string]theme.Theme{}
	lower := map[string]string{}
	for _, n := range names {
		t, err := theme.ParseGhostty(n, bytes.NewReader(files[n]))
		if err != nil {
			return fmt.Errorf("%q: %w", n, err)
		}
		if other, dup := lower[strings.ToLower(n)]; dup {
			return fmt.Errorf("%q and %q differ only in case", other, n)
		}
		lower[strings.ToLower(n)] = n
		parsed[n] = t
	}
	ids, err := readIDs(ps.ids)
	if err != nil {
		return err
	}
	rep := &report{fetched: len(files), licenses: map[string]int{}, credits: map[string]int{}}
	idOf, err := ids.assign(names, parsed, notRenamed, rep)
	if err != nil {
		return err
	}

	cr := parseCredits(string(raw[creditsName]))
	f := catalog.File{Version: 1, Source: u.source(), Themes: []theme.Theme{}, Others: []catalog.Other{}, Nonfree: []string{}}
	for _, n := range names {
		t, l := parsed[n], licenses[n]
		if _, ok := licenses[n]; !ok {
			l.License = unknown
			rep.noEntry = append(rep.noEntry, t.Name)
		}
		if t.Name != n {
			rep.renamed = append(rep.renamed, t.Name)
		}
		t.ID, t.License, t.SourceURL = idOf[n], l.License, sourceLink(l.Source)
		if l.Source != "" && t.SourceURL == "" {
			rep.links = append(rep.links, t.Name)
		}
		how := ""
		switch o, a := overrides[n], authors.Authors[n]; {
		case o.ColorsCompared:
			t.License, t.Author, t.SourceURL, how = o.License, o.Author, o.Source, "override"
		case a.Author != "":
			t.Author, how = a.Author, "authors.json"
			if t.SourceURL == "" {
				t.SourceURL = goodLink(a.Source)
			}
		case cr.author(n) != "":
			t.Author, how = cr.author(n), "CREDITS.md"
		case projectOf(t.SourceURL) != "":
			t.Author, how = projectOf(t.SourceURL), "linked project"
		}
		if clean := theme.CleanText(t.Author); clean != t.Author {
			t.Author = clean
			rep.authors = append(rep.authors, clean)
		}
		rep.licenses[t.License]++
		if t.Light {
			rep.light++
		}
		switch {
		case catalog.Embeddable(t.License):
			if t.Author == "" || t.SourceURL == "" {
				rep.incomplete = append(rep.incomplete, t.Name)
				continue
			}
			rep.credits[how]++
			t.Origin = "" // set when the catalog is loaded
			f.Themes = append(f.Themes, t)
		case t.License == nonfree:
			f.Nonfree = append(f.Nonfree, t.Name)
			f.Nonfree = append(f.Nonfree, ids.IDs[t.ID].Former...)
		case t.License == unknown || downloadOnly[t.License]:
			f.Others = append(f.Others, catalog.Other{File: n, ID: t.ID, Name: t.Name, License: t.License, Author: t.Author, SourceURL: t.SourceURL})
		default:
			return fmt.Errorf("%q has a license this tool doesn't know: %q", n, t.License)
		}
	}
	if len(rep.incomplete) > 0 {
		return fmt.Errorf("these openly licensed themes lack an author or a usable link: %q", rep.incomplete)
	}
	for n := range licenses {
		if _, ok := files[n]; !ok {
			rep.noTheme = append(rep.noTheme, theme.CleanText(n))
		}
	}
	for n, o := range overrides {
		if !o.ColorsCompared {
			rep.pending = append(rep.pending, theme.CleanText(n))
		}
	}
	sort.Slice(f.Themes, func(i, j int) bool { return f.Themes[i].ID < f.Themes[j].ID })
	sort.Slice(f.Others, func(i, j int) bool { return f.Others[i].ID < f.Others[j].ID })
	sort.Strings(f.Nonfree)
	if err := applyPopular(f.Themes, pop); err != nil {
		return err
	}
	if err := checkLicenseTexts(ps, f.Themes); err != nil {
		return err
	}
	packed, err := catalog.Encode(f)
	if err != nil {
		return err
	}
	idText, err := json.MarshalIndent(ids, "", "  ")
	if err != nil {
		return err
	}
	if err := writeAll(map[string][]byte{ps.catalog: packed, ps.themes: renderThemes(f), ps.ids: append(idText, '\n')}); err != nil {
		return err
	}
	rep.print(out, f, len(packed))
	return nil
}

var dateForm = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func checkOverrides(f overrideFile, files map[string][]byte, licenses map[string]licenseEntry) (map[string]override, error) {
	out := map[string]override{}
	for _, o := range f.Overrides {
		bad := func(format string, a ...any) (map[string]override, error) {
			return nil, fmt.Errorf("license override for %q: %s", o.Theme, fmt.Sprintf(format, a...))
		}
		if _, dup := out[o.Theme]; dup {
			return bad("listed twice")
		}
		if _, ok := files[o.Theme]; !ok {
			return bad("there is no such theme")
		}
		if !catalog.Embeddable(o.License) {
			return bad("%q isn't on the list of allowed licenses", o.License)
		}
		switch l := licenses[o.Theme].License; l {
		case nonfree:
			return bad("upstream says it's nonfree")
		case "", unknown, o.License:
		default:
			return bad("upstream records a different license, %q", l)
		}
		if !dateForm.MatchString(o.Checked) {
			return bad("checked must be a date such as 2026-12-30")
		}
		if goodLink(o.Source) == "" {
			return bad("source must be an https link")
		}
		if o.ColorsCompared && theme.CleanText(o.Author) == "" {
			return bad("author is empty")
		}
		out[o.Theme] = o
	}
	return out, nil
}

func applyPopular(themes []theme.Theme, pop popularFile) error {
	at := map[string]int{}
	for i, t := range themes {
		at[t.ID] = i
	}
	n, light := len(pop.Themes), 0
	if n < minPopular || n > maxPopular {
		return fmt.Errorf("popular.json has %d themes; it needs %d to %d", n, minPopular, maxPopular)
	}
	seen, wantsPair := map[string]bool{}, map[string]bool{}
	for _, e := range pop.Themes {
		i, ok := at[e.ID]
		if !ok {
			return fmt.Errorf("popular theme %q isn't built in", e.ID)
		}
		if seen[e.ID] {
			return fmt.Errorf("popular theme %q is listed twice", e.ID)
		}
		seen[e.ID] = true
		wantsPair[e.ID] = e.Pair != ""
		if themes[i].Light {
			light++
		}
	}
	if light*3 < n {
		return fmt.Errorf("only %d of %d popular themes are light; it needs at least a third", light, n)
	}
	for rank, e := range pop.Themes {
		i := at[e.ID]
		themes[i].Rank = rank + 1
		if e.Pair == "" {
			continue
		}
		j, ok := at[e.Pair]
		if !ok || themes[i].Light == themes[j].Light {
			return fmt.Errorf("popular theme %q has a bad pair, %q: it must be built in, and light if the other is dark", e.ID, e.Pair)
		}
		themes[i].PairID = e.Pair
		if !wantsPair[e.Pair] && themes[j].PairID == "" {
			themes[j].PairID = e.ID // the highest-ranked one gets here first
		}
	}
	return nil
}

func checkLicenseTexts(ps paths, themes []theme.Theme) error {
	need := map[string]bool{}
	for _, t := range themes {
		for _, l := range strings.Split(t.License, " OR ") {
			need[l] = true
		}
	}
	for l := range need {
		if b, err := os.ReadFile(filepath.Join(ps.licenseTexts, l+".txt")); err != nil || len(b) == 0 {
			return fmt.Errorf("the text of the %s license is missing from %s", l, ps.licenseTexts)
		}
	}
	return nil
}

var markdown = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `\`, `\\`, "|", `\|`, "*", `\*`, "_", `\_`, "`", "\\`", "[", `\[`, "]", `\]`, "#", `\#`, "~", `\~`)

func renderThemes(f catalog.File) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, `# Theme credits

HexRex includes %d color themes. Each belongs to its author and keeps its own license. The colors came through [iTerm2-Color-Schemes](https://github.com/mbadolato/iTerm2-Color-Schemes) (%s), in Ghostty format. License texts are in `+"`data/licenses`"+`, and in `+"`licenses/themes`"+` in a release.

Where no person is recorded, the credit names the project the theme comes from.

If a theme is yours and you'd like the credit changed or the theme removed, please open an issue at https://github.com/d-daemon/hexrex/issues.

This file is written by `+"`tools/catalog`"+`. Don't edit it by hand.

| Theme | Author | License | Source |
|---|---|---|---|
`, len(f.Themes), markdown.Replace(f.Source.Release))
	themes := slices.Clone(f.Themes)
	sort.Slice(themes, func(i, j int) bool {
		a, b := strings.ToLower(themes[i].Name), strings.ToLower(themes[j].Name)
		return a < b || a == b && themes[i].ID < themes[j].ID
	})
	for _, t := range themes {
		link := strings.NewReplacer("<", "%3C", ">", "%3E", "|", "%7C").Replace(t.SourceURL)
		fmt.Fprintf(&b, "| %s | %s | %s | [link](<%s>) |\n", markdown.Replace(t.Name), markdown.Replace(t.Author), t.License, link)
	}
	return b.Bytes()
}

// writeAll writes every file to a temporary one first, then renames them.
func writeAll(files map[string][]byte) error {
	tmp := map[string]string{}
	defer func() {
		for _, t := range tmp {
			os.Remove(t)
		}
	}()
	for name, b := range files {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			return err
		}
		t, err := os.CreateTemp(filepath.Dir(name), ".tmp-*")
		if err != nil {
			return err
		}
		tmp[name] = t.Name()
		_, err = t.Write(b)
		if err = errors.Join(err, t.Chmod(0o644), t.Close()); err != nil {
			return err
		}
	}
	for name, t := range tmp {
		if err := os.Rename(t, name); err != nil {
			return err
		}
	}
	return nil
}

func (r *report) print(w io.Writer, f catalog.File, size int) {
	popular, light := 0, 0
	for _, t := range f.Themes {
		if t.Rank > 0 {
			popular++
			if t.Light {
				light++
			}
		}
	}
	fmt.Fprintf(w, "Upstream themes: %d (%d light)\nBuilt in: %d\nDownload only: %d\nNonfree, never offered: %d\nPopular: %d (%d light)\nCatalog size: %d bytes\n",
		r.fetched, r.light, len(f.Themes), len(f.Others), r.licenses[nonfree], popular, light, size)
	count := func(title string, m map[string]int) {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		fmt.Fprintf(w, "%s:\n", title)
		for _, k := range keys {
			fmt.Fprintf(w, "  %-20s %d\n", k, m[k])
		}
	}
	count("Licenses", r.licenses)
	count("Where credits came from", r.credits)
	list := func(title string, names []string) {
		if len(names) == 0 {
			return
		}
		sort.Strings(names)
		shown, more := names, ""
		if len(shown) > 20 {
			shown, more = shown[:20], fmt.Sprintf(" and %d more", len(names)-20)
		}
		fmt.Fprintf(w, "%s (%d): %s%s\n", title, len(names), strings.Join(shown, ", "), more)
	}
	list("Overrides waiting for a color check", r.pending)
	list("No license entry upstream", r.noEntry)
	list("License entry without a theme", r.noTheme)
	list("Names changed by cleaning", r.renamed)
	list("Authors changed by cleaning", r.authors)
	list("Links dropped", r.links)
	list("New IDs", r.newIDs)
	list("Retired IDs", r.retired)
}

// check confirms that the checked-in files still agree with each other.
func check(ps paths) error {
	var u upstream
	var over overrideFile
	var authors authorFile
	var pop popularFile
	for file, v := range map[string]any{ps.upstream: &u, ps.overrides: &over, ps.authors: &authors, ps.popular: &pop} {
		if err := readJSON(file, v); err != nil {
			return err
		}
	}
	ids, err := readIDs(ps.ids)
	if err != nil {
		return err
	}
	f, err := readCatalog(ps.catalog)
	if err != nil {
		return err
	}
	stale := func(what string) error {
		return fmt.Errorf("%s and the built catalog disagree; run the build command", what)
	}
	if f.Source != u.source() {
		return stale(ps.upstream)
	}
	byName := map[string]theme.Theme{}
	plain := slices.Clone(f.Themes)
	for i, t := range f.Themes {
		if !catalog.Embeddable(t.License) || t.Author == "" || goodLink(t.SourceURL) == "" {
			return fmt.Errorf("%q must not be built in: license %q, author %q, link %q", t.Name, t.License, t.Author, t.SourceURL)
		}
		if theme.CleanText(ids.IDs[t.ID].Name) != t.Name || ids.IDs[t.ID].Retired {
			return stale(ps.ids)
		}
		byName[t.Name] = t
		plain[i].Rank, plain[i].PairID = 0, ""
	}
	for _, o := range f.Others {
		if o.License == nonfree || catalog.Embeddable(o.License) {
			return fmt.Errorf("%q must not be a download: license %q", o.Name, o.License)
		}
		if ids.IDs[o.ID].Name != o.File || ids.IDs[o.ID].Retired {
			return stale(ps.ids)
		}
	}
	for _, o := range over.Overrides {
		t, builtIn := byName[theme.CleanText(o.Theme)]
		if builtIn != o.ColorsCompared || builtIn && (t.License != o.License || t.Author != theme.CleanText(o.Author) || t.SourceURL != o.Source) {
			return stale(ps.overrides)
		}
	}
	if err := applyPopular(plain, pop); err != nil {
		return err
	}
	if !reflect.DeepEqual(plain, f.Themes) {
		return stale(ps.popular)
	}
	if b, err := os.ReadFile(ps.themes); err != nil || !bytes.Equal(b, renderThemes(f)) {
		return stale(ps.themes)
	}
	return checkLicenseTexts(ps, f.Themes)
}
