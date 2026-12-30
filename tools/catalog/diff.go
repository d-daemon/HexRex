package main

import (
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/d-daemon/hexrex/internal/catalog"
	"github.com/d-daemon/hexrex/internal/theme"
)

func runDiff(ps paths, before, after string, out io.Writer) error {
	a, err := readCatalog(before)
	if err != nil {
		return err
	}
	b, err := readCatalog(after)
	if err != nil {
		return err
	}
	var over overrideFile
	if err := readJSON(ps.overrides, &over); err != nil {
		return err
	}
	overridden := map[string]bool{}
	for _, o := range over.Overrides {
		overridden[theme.CleanText(o.Theme)] = true
	}
	if diff(a, b, overridden, out) {
		return errors.New("a popular theme is gone")
	}
	return nil
}

// literal shows upstream text as code, where GitHub makes no links, mentions
// or issue references.
func literal(s string) string {
	return "`" + strings.ReplaceAll(strings.Join(strings.Fields(theme.CleanText(s)), " "), "`", "'") + "`"
}

type item struct {
	name, license, colors string
	rank                  int
}

func items(f catalog.File) map[string]item {
	out := map[string]item{}
	for _, t := range f.Themes {
		sum, _ := colorSum(t)
		out[t.ID] = item{t.Name, t.License, sum, t.Rank}
	}
	for _, o := range f.Others {
		out[o.ID] = item{name: o.Name, license: o.License}
	}
	return out
}

// diff writes what changed, and reports whether a popular theme was lost.
// Colors are compared only for themes built into both catalogs.
func diff(before, after catalog.File, overridden map[string]bool, out io.Writer) (lost bool) {
	a, b := items(before), items(after)
	groups := map[string][]string{}
	add := func(group, format string, args ...any) {
		groups[group] = append(groups[group], fmt.Sprintf(format, args...))
	}
	name := func(i item) string { return literal(i.name) }
	for id, n := range b {
		o, ok := a[id]
		if !ok {
			add("Added", "%s (%s)", name(n), literal(n.license))
			continue
		}
		if o.name != n.name {
			add("Renamed", "%s is now %s", name(o), name(n))
		}
		if o.license != n.license {
			add("Relicensed", "%s: %s is now %s", name(n), literal(o.license), literal(n.license))
		}
		if o.colors != "" && n.colors != "" && o.colors != n.colors {
			note := ""
			if overridden[n.name] {
				note = ": its license was confirmed by hand, so compare the colors again"
			}
			add("Recolored", "%s%s", name(n), note)
		}
	}
	for id, o := range a {
		n, ok := b[id]
		if !ok {
			add("Removed", "%s", name(o))
		}
		// It can also be upstream still, but no longer built in.
		if o.rank > 0 && n.colors == "" {
			add("Popular themes lost", "%s", name(o))
			lost = true
		}
	}
	for _, g := range []string{"Popular themes lost", "Added", "Removed", "Renamed", "Recolored", "Relicensed"} {
		if len(groups[g]) == 0 {
			continue
		}
		sort.Strings(groups[g])
		fmt.Fprintf(out, "## %s (%d)\n\n", g, len(groups[g]))
		for _, l := range groups[g] {
			fmt.Fprintf(out, "- %s\n", l)
		}
		fmt.Fprintln(out)
	}
	if len(groups) == 0 {
		fmt.Fprintln(out, "Nothing changed.")
	}
	return lost
}
