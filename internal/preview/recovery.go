package preview

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/d-daemon/hexrex/internal/rex"
	"github.com/d-daemon/hexrex/internal/store"
)

const (
	recoveryVersion  = 1
	maxRecoverySize  = 1 << 20
	maxRecoveryPanes = 256
	recoverDefault   = 2 * time.Second
)

type recovery struct {
	Version int      `json:"version"`
	Created int64    `json:"created"`
	Panes   []target `json:"panes"`
}

// writeRecovery saves which panes need a reset. With none, it removes the file.
func writeRecovery(path string, panes []target) error {
	if len(panes) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	b, err := json.MarshalIndent(recovery{recoveryVersion, time.Now().Unix(), panes}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return store.WriteFileAtomic(path, append(b, '\n'))
}

// Recover resets the panes that a killed HexRex left in preview colors. The
// caller must hold the store lock, so that it can't reset panes another
// HexRex is previewing. Without a deadline in ctx, it takes at most 2 seconds.
//
// The client may be nil. A process with the same ID, start time and terminal
// is still the same pane, so there's nothing to ask Rex.
func Recover(ctx context.Context, _ rex.Client, recoveryPath string) error {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, recoverDefault)
		defer cancel()
	}
	f, err := os.Open(recoveryPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	b, err := io.ReadAll(io.LimitReader(f, maxRecoverySize+1))
	f.Close()
	if err != nil {
		return err
	}
	var r recovery
	if len(b) > maxRecoverySize || json.Unmarshal(b, &r) != nil || len(r.Panes) > maxRecoveryPanes {
		aside := recoveryPath + ".damaged"
		if err := os.Rename(recoveryPath, aside); err != nil {
			return err
		}
		return fmt.Errorf("the recovery file was damaged. It's now at %s", aside)
	}
	if r.Version != recoveryVersion {
		return fmt.Errorf("%s is from another version of HexRex", recoveryPath)
	}
	failed := make([]bool, len(r.Panes))
	var wg sync.WaitGroup
	for i, t := range r.Panes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fd, err := t.open(lookup)
			if err != nil {
				failed[i] = !errors.Is(err, errGone)
				return
			}
			// A crash may have cut a code short, so end it first.
			failed[i] = abandoned(send(ctx, fd, [][]byte{[]byte(terminator + resets)}))
		}()
	}
	wg.Wait()
	var left []target
	for i, t := range r.Panes {
		if failed[i] {
			left = append(left, t)
		}
	}
	return errors.Join(writeRecovery(recoveryPath, left), stillPainted(len(left)))
}
