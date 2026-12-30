package store

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"syscall"
)

// ErrLocked means another copy of HexRex holds the lock.
var ErrLocked = errors.New("HexRex is already open")

// Lock takes the lock without waiting, then reads the state again, because
// another copy may have changed it. The system releases the lock if HexRex
// crashes. Calling unlock more than once is safe.
func (s *Store) Lock() (unlock func(), err error) {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return nil, err
	}
	// Never delete this file. Two copies could then each lock their own.
	f, err := os.OpenFile(filepath.Join(s.dir, LockFile), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err == nil {
		err = s.reload()
	} else if errors.Is(err, syscall.EWOULDBLOCK) {
		err = ErrLocked
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	var once sync.Once
	return func() { once.Do(func() { f.Close() }) }, nil
}

// InUse reports whether a HexRex holds the lock of a state folder. Unlike
// Lock, it creates and changes nothing.
func InUse(dir string) bool {
	f, err := os.Open(filepath.Join(dir, LockFile))
	if err != nil {
		return false
	}
	defer f.Close() // this also releases the lock
	return errors.Is(syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB), syscall.EWOULDBLOCK)
}

func (s *Store) reload() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, broken, err := load(s.file())
	if err != nil {
		return err
	}
	s.st, s.broken = st, broken
	if !broken {
		return nil
	}
	if len(st.favorites)+len(st.recents) > 0 || st.lastTab != "" {
		return s.write(st) // moves the damaged file, then saves what's good
	}
	return s.moveDamaged()
}
