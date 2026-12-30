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

	"github.com/d-daemon/hexrex/internal/store"
)

const (
	recoveryVersion  = 1
	maxRecoverySize  = 1 << 20
	maxRecoveryPanes = 4096 // leftovers can add up
	recoverDefault   = 2 * time.Second
)

type recovery struct {
	Version int      `json:"version"`
	Created int64    `json:"created"`
	Panes   []target `json:"panes"`
}

func writeRecovery(path string, panes []target) error {
	if len(panes) == 0 {
		return store.RemoveFile(path)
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

var errDamaged = errors.New("damaged")

// readRecovery returns no panes if there's no file.
func readRecovery(path string) ([]target, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	b, err := io.ReadAll(io.LimitReader(f, maxRecoverySize+1))
	f.Close()
	if err != nil {
		return nil, err
	}
	var r recovery
	if len(b) > maxRecoverySize || json.Unmarshal(b, &r) != nil || len(r.Panes) > maxRecoveryPanes {
		return nil, errDamaged
	}
	if r.Version != recoveryVersion {
		return nil, fmt.Errorf("%s is from another version of HexRex", path)
	}
	return r.Panes, nil
}

// Recover resets the panes that a killed HexRex left in preview colors. The
// caller must hold the store lock, so that it can't reset panes another
// HexRex is previewing. Without a deadline in ctx, it takes at most 2 seconds.
//
// It doesn't ask Rex: a process with the same ID, start time and terminal is
// still the same pane.
func Recover(ctx context.Context, recoveryPath string) error {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, recoverDefault)
		defer cancel()
	}
	panes, err := readRecovery(recoveryPath)
	if errors.Is(err, errDamaged) {
		aside := recoveryPath + ".damaged"
		if err := os.Rename(recoveryPath, aside); err != nil {
			return err
		}
		return fmt.Errorf("the recovery file was damaged. It's now at %s", aside)
	}
	if err != nil || len(panes) == 0 {
		return err
	}
	failed := make([]bool, len(panes))
	var wg sync.WaitGroup
	for i, t := range panes {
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
	for i, t := range panes {
		if failed[i] {
			left = append(left, t)
		}
	}
	return errors.Join(writeRecovery(recoveryPath, left), stillPainted(len(left)))
}
