package preview

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/d-daemon/hexrex/internal/rex"
)

func openForTest(t *testing.T, tty string) int {
	t.Helper()
	fd, err := unix.Open(tty, unix.O_WRONLY|unix.O_NOCTTY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { unix.Close(fd) })
	return fd
}

// fill writes until the terminal takes no more.
func fill(t *testing.T, fd int) {
	t.Helper()
	for refused := 0; refused < 5; {
		if _, err := unix.Write(fd, []byte("xxxxxxxx")); err != nil {
			refused++
			time.Sleep(2 * time.Millisecond)
		}
	}
}

// TestMain lets the test binary act as a small HexRex that previews nonstop.
func TestMain(m *testing.M) {
	if os.Getenv("HEXREX_TEST_PREVIEW") == "" {
		os.Exit(m.Run())
	}
	var panes []rex.Pane
	json.Unmarshal([]byte(os.Getenv("HEXREX_TEST_PREVIEW")), &panes)
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGHUP, syscall.SIGTERM, syscall.SIGINT)
	s := New(panes, io.Discard, os.Getenv("HEXREX_TEST_RECOVERY"))
	go func() {
		for i := 0; ; i++ {
			s.Show(sample(uint8(i)))
			time.Sleep(35 * time.Millisecond)
		}
	}()
	os.Stdout.WriteString("ready\n")
	<-signals
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	// The loop above keeps calling Show, so leave before it can start again.
	if s.Restore(ctx) != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

func TestSignals(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGHUP, syscall.SIGTERM, syscall.SIGINT, syscall.SIGKILL} {
		t.Run(sig.String(), func(t *testing.T) {
			t.Parallel()
			var screens []*screen
			for range 3 {
				x := newScreen(t)
				x.size.Store(256)
				x.delay.Store(int64(time.Millisecond))
				screens = append(screens, x)
			}
			panes, _ := json.Marshal(panesOf(screens...))
			path := filepath.Join(t.TempDir(), "recovery.json")
			cmd := exec.Command(os.Args[0])
			// The race detector otherwise waits a second before the exit.
			cmd.Env = append(os.Environ(), "HEXREX_TEST_PREVIEW="+string(panes), "HEXREX_TEST_RECOVERY="+path, "GORACE=atexit_sleep_ms=0")
			out, _ := cmd.StdoutPipe()
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer cmd.Process.Kill()
			bufio.NewReader(out).ReadString('\n')
			for _, x := range screens {
				x.waitFor(t, "\x1b]11;")
			}
			time.Sleep(110 * time.Millisecond)
			begin := time.Now()
			cmd.Process.Signal(sig)
			err := cmd.Wait()
			took := time.Since(begin)
			if sig == syscall.SIGKILL {
				if gone(path) {
					t.Fatal("no recovery file after a crash")
				}
				if err := Recover(context.Background(), nil, path); err != nil {
					t.Error(err)
				}
			} else if err != nil || took > 500*time.Millisecond {
				t.Errorf("exit: %v after %v", err, took)
			}
			for i, x := range screens {
				if c := read(x.settled()); !c.clean() {
					t.Errorf("pane %d has %d preview colors left", i, len(c.set))
				}
			}
			if !gone(path) {
				t.Error("the recovery file is still there")
			}
		})
	}
}
