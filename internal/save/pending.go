package save

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/d-daemon/hexrex/internal/store"
)

func pendingPath(dir string) string { return filepath.Join(dir, "pending.json") }

// WritePending offers a step to the plugin, which takes it at the next Enter.
// The plugin checks every field again, in lua/hexrex.lua.
func WritePending(dir string, r Request) error {
	imports := r.Imports
	if imports == nil {
		imports = []string{} // the plugin wants a list
	}
	b, err := json.Marshal(struct {
		Version int      `json:"version"`
		BlockID string   `json:"block_id"`
		Created int64    `json:"created"`
		Imports []string `json:"imports"`
		Light   string   `json:"light"`
		Dark    string   `json:"dark"`
		Scheme  string   `json:"scheme"`
	}{1, r.BlockID, r.Created.Unix(), imports, r.Light, r.Dark, r.Scheme})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return store.WriteFileAtomic(pendingPath(dir), b)
}

// ClearPending withdraws the offer, if there is one.
func ClearPending(dir string) error {
	if err := os.Remove(pendingPath(dir)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Taken reports whether pending.json is gone.
func Taken(dir string) bool {
	_, err := os.Lstat(pendingPath(dir))
	return errors.Is(err, fs.ErrNotExist)
}

// SetEscGoesBack tells the plugin whether Esc only goes back a step in
// HexRex. Otherwise Esc closes it, and the plugin leaves Rex's key mode first.
func SetEscGoesBack(dir, blockID string, back bool) error {
	path := filepath.Join(dir, "esc-goes-back")
	if back {
		return store.WriteFileAtomic(path, []byte(blockID))
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
