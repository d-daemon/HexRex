package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"sort"
	"strconv"

	"github.com/d-daemon/hexrex/internal/catalog"
	"github.com/d-daemon/hexrex/internal/theme"
)

// idFile gives every upstream theme an ID that never changes.
type idFile struct {
	Version int                `json:"version"`
	IDs     map[string]idEntry `json:"ids"`
}

type idEntry struct {
	Name    string   `json:"name"`
	Former  []string `json:"former,omitempty"`
	Retired bool     `json:"retired,omitempty"`
	Colors  string   `json:"colors"` // short checksum, to notice renames
}

func readIDs(file string) (*idFile, error) {
	f := &idFile{Version: 1, IDs: map[string]idEntry{}}
	if err := readJSON(file, f); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	names := map[string]string{}
	for id, e := range f.IDs {
		if !catalog.ValidID(id) {
			return nil, fmt.Errorf("%s: bad ID %q", file, id)
		}
		if other, dup := names[e.Name]; dup {
			return nil, fmt.Errorf("%s: %q has two IDs, %s and %s", file, e.Name, other, id)
		}
		names[e.Name] = id
	}
	return f, nil
}

func colorSum(t theme.Theme) (string, error) {
	var b bytes.Buffer
	if err := t.WriteGhostty(&b); err != nil {
		return "", err
	}
	return checksum(b.Bytes())[:16], nil
}

// assign gives each theme its ID, making new ones and retiring old ones. If a
// new theme has the colors of a missing one, it stops, because only a person
// can tell a rename from a copy.
func (f *idFile) assign(names []string, parsed map[string]theme.Theme, notRenamed []string, rep *report) (map[string]string, error) {
	byName := map[string]string{}
	for id, e := range f.IDs {
		byName[e.Name] = id
	}
	missing := map[string][]string{} // colors to IDs
	for id, e := range f.IDs {
		if _, here := parsed[e.Name]; here || e.Retired {
			continue
		}
		missing[e.Colors] = append(missing[e.Colors], id)
		e.Retired = true
		f.IDs[id] = e
		rep.retired = append(rep.retired, id)
	}
	out := map[string]string{}
	for _, n := range names {
		sum, err := colorSum(parsed[n])
		if err != nil {
			return nil, err
		}
		id, known := byName[n]
		e := f.IDs[id]
		if !known {
			if old := missing[sum]; len(old) > 0 && !slices.Contains(notRenamed, n) {
				sort.Strings(old)
				return nil, fmt.Errorf("%q is new and has the same colors as %q, which is gone. If it was renamed, change the name of %q in ids.json and add the old name to its former list. If not, run: build -not-renamed %q",
					n, f.IDs[old[0]].Name, old[0], n)
			}
			id = f.free(catalog.MakeID(n))
			e = idEntry{Name: n}
			rep.newIDs = append(rep.newIDs, id)
		}
		e.Retired, e.Colors = false, sum
		f.IDs[id] = e
		out[n] = id
	}
	return out, nil
}

func (f *idFile) free(id string) string {
	if _, taken := f.IDs[id]; !taken {
		return id
	}
	for i := 2; ; i++ {
		if next := id + "-" + strconv.Itoa(i); !f.has(next) {
			return next
		}
	}
}

func (f *idFile) has(id string) bool { _, ok := f.IDs[id]; return ok }
