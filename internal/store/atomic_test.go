package store

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file")
	must(t, os.WriteFile(path, []byte("old"), 0o644))
	must(t, WriteFileAtomic(path, []byte("new")))
	if b, _ := os.ReadFile(path); string(b) != "new" || mode(t, path) != 0o600 {
		t.Errorf("%q, mode %o", b, mode(t, path))
	}
	blocked := filepath.Join(dir, "folder")
	must(t, os.MkdirAll(filepath.Join(blocked, "x"), 0o700))
	if err := WriteFileAtomic(blocked, []byte("new")); err == nil {
		t.Error("replaced a folder")
	}
	if err := WriteFileAtomic(filepath.Join(dir, "missing", "file"), nil); err == nil {
		t.Error("wrote into a missing folder")
	}
	if got := files(t, dir); len(got) != 2 {
		t.Errorf("left something behind: %v", got)
	}
}

func TestReadersSeeWholeFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	a, b := bytes.Repeat([]byte("a"), 200_000), bytes.Repeat([]byte("b"), 100_000)
	must(t, WriteFileAtomic(path, a))
	stop, done := make(chan struct{}), make(chan int)
	go func() {
		reads := 0
		for {
			got, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(got, a) && !bytes.Equal(got, b) {
				t.Errorf("saw a partly written file: %d bytes, %v", len(got), err)
			}
			reads++
			select {
			case <-stop:
				done <- reads
				return
			default:
			}
		}
	}()
	for i := 0; i < 200; i++ {
		must(t, WriteFileAtomic(path, [][]byte{a, b}[i%2]))
	}
	close(stop)
	if n := <-done; n < 2 {
		t.Errorf("only %d reads", n)
	}
}

func TestLeftoverTemporaryFile(t *testing.T) {
	dir := t.TempDir()
	must(t, open(t, dir).SetLastTab("all"))
	must(t, os.WriteFile(filepath.Join(dir, ".state-123.tmp"), []byte("{"), 0o600))
	if s := open(t, dir); s.LastTab() != "all" {
		t.Errorf("LastTab = %q", s.LastTab())
	}
}
