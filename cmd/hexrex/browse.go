package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"

	"github.com/d-daemon/hexrex/internal/catalog"
	"github.com/d-daemon/hexrex/internal/mine"
	"github.com/d-daemon/hexrex/internal/preview"
	"github.com/d-daemon/hexrex/internal/rex"
	"github.com/d-daemon/hexrex/internal/save"
	"github.com/d-daemon/hexrex/internal/store"
	"github.com/d-daemon/hexrex/internal/theme"
	"github.com/d-daemon/hexrex/internal/ui"
)

const listLimit = 2 * time.Second // for finding the other panes

func terminal(w io.Writer) (*os.File, bool) {
	f, ok := w.(*os.File)
	return f, ok && term.IsTerminal(f.Fd())
}

func fail(stderr io.Writer, err error) int {
	fmt.Fprintln(stderr, "hexrex:", err)
	return exitFail
}

// openLocked opens the store and takes the lock.
func openLocked(stderr io.Writer) (st *store.Store, unlock func(), code int) {
	st, err := store.Open("")
	if err != nil {
		return nil, nil, fail(stderr, err)
	}
	unlock, err = st.Lock()
	if errors.Is(err, store.ErrLocked) {
		fmt.Fprintln(stderr, "HexRex is already open.")
		return nil, nil, exitFail
	}
	if err != nil {
		return nil, nil, fail(stderr, err)
	}
	return st, unlock, exitOK
}

func recoveryPath(st *store.Store) string { return filepath.Join(st.Dir(), "recovery.json") }

func browse(stdout, stderr io.Writer) int {
	out, ok := terminal(stdout)
	if !ok {
		return fail(stderr, errors.New("browsing themes needs a terminal"))
	}
	// The lock comes first. Recovery must not reset panes that another
	// HexRex is previewing.
	st, unlock, code := openLocked(stderr)
	if code != exitOK {
		return code
	}
	defer unlock()
	if err := save.ClearPending(st.Dir()); err != nil { // left by a HexRex that was killed
		return fail(stderr, err)
	}

	var notices []string
	if d := st.Damaged(); d != "" {
		notices = append(notices, "Your saved favorites were damaged. The old file is "+d)
	}
	client, rexErr := rex.New(rex.Options{ClientID: os.Getenv("HEXREX_CLIENT"), OwnBlock: os.Getenv("REX_BLOCK")})
	ctx := context.Background()
	if err := preview.Recover(ctx, client, recoveryPath(st)); err != nil {
		notices = append(notices, err.Error())
	}
	cat, err := catalog.Load()
	if err != nil {
		return fail(stderr, err)
	}
	// Extra themes are optional, so no problem with them stops HexRex.
	down, err := catalog.NewDownloader(filepath.Join(st.Dir(), "downloads"), cat)
	var extra []theme.Theme
	current := false
	if err == nil {
		extra, current, err = down.Load()
		cat.Add(extra)
	}
	if err != nil {
		notices = append(notices, err.Error())
	}
	own, err := mine.Open(st.Dir()) // it works without the files it couldn't read
	if err != nil {
		notices = append(notices, "Some of your own themes couldn't be read: "+err.Error())
	}
	if d := own.Damaged(); len(d) > 0 {
		notices = append(notices, "A theme of yours was damaged. The old file is "+d[0])
	}
	var panes []rex.Pane
	if rexErr == nil {
		short, cancel := context.WithTimeout(ctx, listLimit)
		panes, rexErr = client.PanesInWindow(short, os.Getenv("HEXREX_SESSION"), os.Getenv("HEXREX_WINDOW"))
		cancel()
	}
	if rexErr != nil {
		notices = append(notices, "Previewing in this pane only: "+rexErr.Error())
	}

	screen := ui.NewTerminal(out)
	deps := ui.Deps{
		Catalog: cat, Store: st, Preview: preview.New(panes, screen, recoveryPath(st)), Output: screen, Mine: own,
		NoColor: os.Getenv("NO_COLOR") != "", Notice: strings.Join(notices, " "),
		BlockID: os.Getenv("REX_BLOCK"), Loaded: os.Getenv("HEXREX_SESSION") != "",
	}
	if client != nil {
		deps.Rex = client
	}
	if down != nil {
		deps.Download, deps.Downloaded, deps.HasOld = down, current, len(extra) > 0 && !current
	}
	err = ui.Run(ctx, deps)
	if err != nil {
		return fail(stderr, err)
	}
	return exitOK
}

// restore cleans up after a HexRex that was killed.
func restore(stdout, stderr io.Writer) int {
	st, unlock, code := openLocked(stderr)
	if code != exitOK {
		return code
	}
	defer unlock()
	err := preview.Recover(context.Background(), nil, recoveryPath(st))
	// HexRex may have been started by hand in this very pane.
	if out, ok := terminal(stdout); ok {
		err = errors.Join(err, preview.ResetTerminal(out))
	}
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintln(stdout, "Pane colors are back to your Rex theme.")
	return exitOK
}
