// Command review makes the 20 themes that the owner looks at before a release
// with the theme builder. It writes them to a folder of their own.
//
//	go run ./tools/review <folder>
//	HEXREX_STATE_DIR=<folder> hexrex
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/d-daemon/hexrex/internal/builder"
	"github.com/d-daemon/hexrex/internal/mine"
	"github.com/d-daemon/hexrex/internal/store"
	"github.com/d-daemon/hexrex/internal/theme"
)

// The inputs never change, so a new version of the builder can be compared
// with the old one. The mix is our own judgment.
var inputs = []struct {
	name, background string
	accents          []string
}{
	{"Dark, blue", "1a1b26", []string{"7aa2f7"}},
	{"Dark, green", "1d2021", []string{"8ec07c"}},
	{"Dark, orange", "1f1a17", []string{"fe8019"}},
	{"Dark, pink", "191724", []string{"eb6f92"}},
	{"Dark, purple", "0f0f14", []string{"bd93f9"}},
	{"Dark, yellow", "2d2a2e", []string{"ffd866"}},
	{"Dark, blue and orange", "0d1117", []string{"58a6ff", "f0883e"}},
	{"Dark, green and purple", "22272e", []string{"57ab5a", "b083f0"}},
	{"Dark, teal and red", "002b36", []string{"2aa198", "dc322f"}},
	{"Dark, pink and yellow", "2b213a", []string{"ff7edb", "fede5d"}},
	{"Light, blue", "ffffff", []string{"0969da"}},
	{"Light, green", "fbf1c7", []string{"79740e"}},
	{"Light, red", "faf4ed", []string{"b4637a"}},
	{"Light, purple", "eff1f5", []string{"8839ef"}},
	{"Light, blue and orange", "fafafa", []string{"4078f2", "c18401"}},
	{"Light, teal and pink", "f7f7f7", []string{"0a7e8c", "c2185b"}},
	{"Light, green and purple", "f4f0d9", []string{"5da111", "8b4cc2"}},
	{"Gray accent", "1c1c1c", []string{"a8a8a8"}},
	{"Red and green, hard to tell apart", "1e1e1e", []string{"cc6655", "6f9a4a"}},
	{"Mid-tone background", "777777", []string{"1d3f8f"}},
}

func themes(now time.Time) ([]mine.Entry, error) {
	var out []mine.Entry
	for i, in := range inputs {
		bg, err := theme.ParseHex(in.background)
		if err != nil {
			return nil, err
		}
		var accents []theme.RGB
		for _, a := range in.accents {
			c, err := theme.ParseHex(a)
			if err != nil {
				return nil, err
			}
			accents = append(accents, c)
		}
		p, _, err := builder.Start(bg, accents)
		if err != nil {
			return nil, err
		}
		out = append(out, mine.Entry{
			ID: fmt.Sprintf("mine-%016x", i+1), Name: fmt.Sprintf("%02d %s", i+1, in.name), Palette: p, AutoFill: true,
			Updated: now.Add(-time.Duration(i) * time.Minute), // the list shows the newest first
		})
	}
	return out, nil
}

// write refuses folders that hold anyone's real themes.
func write(dir string, now time.Time) error {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	for _, getenv := range []func(string) string{os.Getenv, func(string) string { return "" }} {
		real, err := store.DirFor(getenv, home)
		if err != nil {
			return err
		}
		a, errA := os.Stat(dir)
		b, errB := os.Stat(real)
		if dir == filepath.Clean(real) || errA == nil && errB == nil && os.SameFile(a, b) {
			return errors.New("that's HexRex's real folder. Name another one")
		}
	}
	made, err := themes(now)
	if err != nil {
		return err
	}
	ours := map[string]bool{}
	for _, e := range made {
		ours[e.ID] = true
	}
	lib, err := mine.Open(dir)
	if err != nil {
		return err
	}
	for _, e := range lib.List() {
		if !ours[e.ID] {
			return fmt.Errorf("that folder has other themes, such as %q. Name another one", e.Name)
		}
	}
	for _, e := range made {
		if err := lib.Save(e); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	if len(os.Args) != 2 || os.Args[1] == "" || os.Args[1][0] == '-' {
		fmt.Fprintln(os.Stderr, "usage: go run ./tools/review <folder>")
		os.Exit(2)
	}
	if err := write(os.Args[1], time.Now()); err != nil {
		fmt.Fprintln(os.Stderr, "review:", err)
		os.Exit(1)
	}
	fmt.Printf("Made %d themes. To see them, start HexRex with HEXREX_STATE_DIR set to that folder, and open the Mine tab.\n", len(inputs))
}
