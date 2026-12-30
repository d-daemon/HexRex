package store

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if dir := os.Getenv("HEXREX_TEST_HOLD_LOCK"); dir != "" {
		s, err := Open(dir)
		if err == nil {
			_, err = s.Lock()
		}
		if err != nil {
			println(err.Error())
			os.Exit(1)
		}
		os.Stdout.WriteString("locked\n")
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestLock(t *testing.T) {
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "lock"), []byte("left over"), 0o600))
	a, b := open(t, dir), open(t, dir)
	unlockA, err := a.Lock()
	must(t, err)
	start := time.Now()
	if _, err := b.Lock(); !errors.Is(err, ErrLocked) || time.Since(start) > time.Second {
		t.Fatalf("got %v after %v", err, time.Since(start))
	}
	unlockA()
	unlockB, err := b.Lock()
	must(t, err)
	unlockA() // must not release b's lock
	if _, err := a.Lock(); !errors.Is(err, ErrLocked) {
		t.Fatalf("a second unlock released someone else's lock: %v", err)
	}
	unlockB()
	if _, err := os.Stat(filepath.Join(dir, "lock")); err != nil {
		t.Error("the lock file was deleted")
	}
}

func TestLockIsFreeAfterACrash(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "HEXREX_TEST_HOLD_LOCK="+dir)
	out, err := cmd.StdoutPipe()
	must(t, err)
	must(t, cmd.Start())
	defer cmd.Process.Kill()
	if line, err := bufio.NewReader(out).ReadString('\n'); line != "locked\n" {
		t.Fatalf("the child said %q, %v", line, err)
	}
	s := open(t, dir)
	if _, err := s.Lock(); !errors.Is(err, ErrLocked) {
		t.Fatalf("got %v", err)
	}
	must(t, cmd.Process.Kill())
	cmd.Wait()
	unlock, err := s.Lock()
	must(t, err)
	unlock()
}

func TestLockReadsFreshData(t *testing.T) {
	dir := t.TempDir()
	b, a := open(t, dir), open(t, dir)
	unlock, err := a.Lock()
	must(t, err)
	_, err = a.ToggleFavorite(sample("from-a"))
	must(t, err)
	unlock()
	unlock, err = b.Lock()
	must(t, err)
	defer unlock()
	if got := ids(b.Favorites()); got != "from-a" {
		t.Errorf("b sees %q", got)
	}
}
