package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/d-daemon/hexrex/internal/catalog"
	"github.com/d-daemon/hexrex/internal/theme"
)

type fakeDownload struct {
	fetched, removed int
	err              error
	ctx              context.Context
}

func (f *fakeDownload) Offer() catalog.Offer {
	return catalog.Offer{URL: "https://github.com/mbadolato/iTerm2-Color-Schemes/releases/download/r/ghostty-themes.tgz", Bytes: 182099, Themes: 2, Dir: "/state/hexrex/downloads"}
}
func (f *fakeDownload) Fetch(ctx context.Context) ([]theme.Theme, error) {
	f.fetched++
	f.ctx = ctx
	a, b := made("aurora-extra", "Aurora Extra", false, 0), made("twin-3", "Twin", false, 0)
	a.License, a.Origin, b.Origin, b.Author = "unknown", "downloaded", "downloaded", "Cy"
	return []theme.Theme{a, b}, f.err
}
func (f *fakeDownload) Remove(string) error { f.removed++; return f.err }

func newDownloads(t *testing.T, change ...func(*Deps)) (*harness, *fakeDownload) {
	f := &fakeDownload{}
	return newHarness(t, append([]func(*Deps){func(d *Deps) { d.Download = f }}, change...)...), f
}

const offerRow = "More themes: get 2 extra themes"

func TestOfferRow(t *testing.T) {
	h, f := newDownloads(t)
	has := func(want bool, where string) {
		t.Helper()
		if got := strings.Contains(plain(h.screen()), "extra themes"); got != want {
			t.Errorf("%s: the offer shows: %v", where, got)
		}
	}
	has(false, "Popular")
	h.open("all")
	has(true, "All")
	h.open("light")
	has(false, "Light")
	h.keys("/").typeText("aurora")
	has(true, "a search in Light")
	h.keys("esc", "shift+tab", "end")
	h.sees("> " + offerRow)
	calls := h.fake.calls()
	h.keys("f", "x", "c")
	h.want("the row does nothing else", h.fake.calls(), calls)
	h.keys("enter")
	for _, s := range []string{"Download 2 extra themes?", "github.com/mbadolato/iTerm2-Color-Schemes\n", "183 KB", "/state/hexrex/downloads", "license unknown"} {
		if !strings.Contains(strings.ReplaceAll(plain(h.screen()), " \n", "\n"), s) && !strings.Contains(plain(h.screen()), strings.TrimSpace(s)) {
			t.Errorf("no %q in\n%s", s, plain(h.screen()))
		}
	}
	h.keys("enter", "space", "Y", "n")
	if h.overlay != nil || f.fetched != 0 {
		t.Errorf("only y may start it: %d", f.fetched)
	}
	h.keys("enter", "esc")
	if h.overlay != nil || f.fetched != 0 {
		t.Error("Esc should close the question")
	}
}

func TestDownload(t *testing.T) {
	h, f := newDownloads(t)
	h.open("all").keys("/").typeText("aurora")
	h.keys("down", "end", "enter", "y")
	if f.fetched != 1 || h.overlay != nil {
		t.Fatal("it didn't finish")
	}
	h.sees("Added 2 themes.")
	h.want("search and highlight", h.query+" "+h.current.ID, "aurora aurora-day")
	h.want("listed", h.listed(), "aurora-night aurora-extra aurora-day")
	if strings.Contains(plain(h.screen()), "extra themes") {
		t.Error("the offer is still there")
	}
	h.keys("home", "down").sees("License unknown, Author of Aurora Extra, downloaded")
	h.keys("esc").sees("Twin (Cy)")

	h.keys("/").typeText("aurora")
	h.keys("home", "x")
	if h.overlay != nil {
		t.Error("a built-in theme can't be deleted")
	}
	h.keys("home", "down", "f", "x").sees("Delete Aurora Extra from HexRex?")
	h.keys("enter", "n")
	if f.removed != 0 {
		t.Error("only y may delete")
	}
	h.keys("x", "y").sees("Deleted Aurora Extra.")
	h.want("listed", h.listed(), "aurora-night aurora-day")
	h.sees("Update extra themes") // which brings it back
	if len(h.st.Favorites()) != 1 {
		t.Error("the favorite is gone")
	}
}

func TestDownloadProblems(t *testing.T) {
	for _, c := range []struct {
		err   error
		text  string
		retry bool
	}{
		{catalog.ErrUnreachable, "Couldn't reach GitHub. Your other themes still work. r retry", true},
		{catalog.ErrGone, "Updating HexRex may fix it. r retry", true},
		{catalog.ErrMismatch, "so it wasn't used. r retry", true},
		{catalog.ErrContents, "The download had unexpected contents", false},
		{fmt.Errorf("%w: disk\x1b[31m full", catalog.ErrSaving), "Couldn't save the themes: disk[31m full", false},
	} {
		h, f := newDownloads(t)
		f.err = c.err
		h.open("all").keys("end", "enter", "y").sees(c.text)
		h.keys("y", "r")
		if want := map[bool]int{true: 2, false: 1}[c.retry]; f.fetched != want {
			t.Errorf("%v: fetched %d times", c.err, f.fetched)
		}
		f.err = nil
		h.keys("r")
		if got := h.overlay == nil; got != c.retry {
			t.Errorf("%v: closed: %v", c.err, got)
		}
		h.keys("esc", "up")
		if h.overlay != nil || h.current.ID == "" {
			t.Error("the list should work again")
		}
	}
}

func TestCancelDownload(t *testing.T) {
	h, f := newDownloads(t)
	h.open("all").keys("end", "enter")
	box := h.overlay.(*downloadBox)
	_, start := h.Update(press("y")) // runs later, like in the real program
	h.sees("Esc cancels")
	h.keys("n", "r", "y").sees("Downloading")
	h.keys("esc").sees("Download canceled.")
	h.sees("> " + offerRow)
	if h.quitting || h.overlay != nil {
		t.Error("Esc should go back to the list")
	}
	msg := start().(downloadedMsg)
	if f.ctx.Err() == nil {
		t.Error("the download wasn't canceled")
	}
	msg.err = errors.New("canceled")
	h.send(msg) // too late to matter
	if h.overlay != nil || box.err != nil {
		t.Error("a canceled download still reports")
	}
	h.keys("enter")
	_, start = h.Update(press("y"))
	h.Update(press("ctrl+c"))
	start()
	if f.ctx.Err() == nil {
		t.Error("quitting should cancel it")
	}
}

func TestOfferStates(t *testing.T) {
	h, _ := newDownloads(t, func(d *Deps) { d.HasOld = true })
	h.open("all").sees("Update extra themes")
	h, _ = newDownloads(t, func(d *Deps) { d.Downloaded = true })
	h.open("all")
	if len(h.actions) != 0 {
		t.Error("nothing to offer")
	}
}

func TestDownloadFits(t *testing.T) {
	h, f := newDownloads(t)
	h.open("all").keys("end", "enter")
	f.err = catalog.ErrGone
	for _, state := range []string{"question", "problem"} {
		for _, size := range [][2]int{{120, 35}, {80, 24}, {50, 12}} {
			h.Update(resize(size[0], size[1]))
			checkFits(t, h, size[0], size[1])
			if state == "question" {
				h.sees("y download   n cancel")
				snapshot(t, h, fmt.Sprintf("download-%dx%d", size[0], size[1]))
			}
		}
		h.keys("y")
	}
}
