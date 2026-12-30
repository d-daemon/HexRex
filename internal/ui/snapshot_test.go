package ui

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the snapshots")

func snapshot(t *testing.T, h *harness, name string) {
	t.Helper()
	got := strings.ReplaceAll(h.screen(), "\x1b", `\x1b`) + "\n"
	path := filepath.Join("testdata", name+".txt")
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil || got != string(want) {
		t.Errorf("%s differs (%v). Got:\n%s", path, err, plain(h.screen()))
	}
}

func TestSnapshots(t *testing.T) {
	for name, size := range map[string][2]int{"120x35": {120, 35}, "80x24": {80, 24}, "50x12": {50, 12}} {
		h := newHarness(t)
		h.send(resize(size[0], size[1]))
		h.keys("down", "f", "end")
		snapshot(t, h, "dark-"+name)
		h.open("popular-light").keys("down")
		snapshot(t, h, "light-"+name)
	}
	at80 := func(change ...func(*Deps)) *harness {
		h := newHarness(t, change...)
		h.send(resize(80, 24))
		return h
	}
	snapshot(t, at80(), "first-run")
	snapshot(t, at80().keys("down", "/").typeText("aurora"), "search")
	snapshot(t, at80().keys("down", "/").typeText("xyz"), "search-none")
	snapshot(t, at80().keys("down", "c"), "compare")
	snapshot(t, at80().keys("?"), "help")
	snapshot(t, at80(func(d *Deps) { d.NoColor = true }).keys("down"), "no-color")
	small := at80()
	small.send(resize(49, 12))
	snapshot(t, small, "too-small")
}
