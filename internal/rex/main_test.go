package rex

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// reply is what a fake program answers to one exact call.
type reply struct {
	Out, Err string
	Code     int
	Delay    time.Duration
	Child    bool // leave a child running that holds the output open
	Flood    int  // write this many bytes instead of Out
}

type call struct {
	Program string
	Args    []string
}

// TestMain lets the test binary act as rex, ps or defaults.
func TestMain(m *testing.M) {
	dir := os.Getenv("HEXREX_FAKE_DIR")
	if dir == "" {
		os.Exit(m.Run())
	}
	name := filepath.Base(os.Args[0])
	if name == "sleeper" {
		time.Sleep(5 * time.Second)
		os.Exit(0)
	}
	line, _ := json.Marshal(call{name, os.Args[1:]})
	f, err := os.OpenFile(filepath.Join(dir, "log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		os.Exit(99)
	}
	f.Write(append(line, '\n'))
	f.Close()
	b, _ := os.ReadFile(filepath.Join(dir, "replies"))
	replies := map[string]reply{}
	json.Unmarshal(b, &replies)
	r, ok := replies[key(name, os.Args[1:]...)]
	if !ok {
		os.Stderr.WriteString("unexpected call")
		os.Exit(98)
	}
	if r.Child {
		c := exec.Command(filepath.Join(dir, "sleeper"))
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		c.Start()
	}
	time.Sleep(r.Delay)
	if r.Flood > 0 {
		chunk := []byte(strings.Repeat("x", 1<<16))
		for n := 0; n < r.Flood; n += len(chunk) {
			if _, err := os.Stdout.Write(chunk); err != nil {
				os.Exit(97)
			}
		}
	}
	os.Stdout.WriteString(r.Out)
	os.Stderr.WriteString(r.Err)
	os.Exit(r.Code)
}

func key(name string, args ...string) string { return name + "\x00" + strings.Join(args, "\x00") }

type fakes struct {
	t       *testing.T
	dir     string
	replies map[string]reply
	opts    Options
}

// newFakes sets up fake programs. The real ones can't be reached: HOME and
// PATH are empty folders, and Options names the fakes.
func newFakes(t *testing.T) *fakes {
	t.Helper()
	f := &fakes{t: t, dir: t.TempDir(), replies: map[string]reply{}}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"rex", "ps", "defaults", "sleeper"} {
		if err := os.Symlink(self, filepath.Join(f.dir, n)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HEXREX_FAKE_DIR", f.dir)
	// The race detector makes a program wait a second before it exits. This
	// changes only the fakes, not the test itself.
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	t.Setenv("REX_BIN_DIR", "")
	f.opts = Options{RexPath: filepath.Join(f.dir, "rex"), PSPath: filepath.Join(f.dir, "ps"), DefaultsPath: filepath.Join(f.dir, "defaults"), Timeout: 10 * time.Second}
	return f
}

func (f *fakes) on(r reply, name string, args ...string) {
	f.t.Helper()
	f.replies[key(name, args...)] = r
	b, err := json.Marshal(f.replies)
	if err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.dir, "replies"), b, 0o600); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fakes) client() Client {
	f.t.Helper()
	c, err := New(f.opts)
	if err != nil {
		f.t.Fatal(err)
	}
	return c
}

func (f *fakes) calls() []call {
	f.t.Helper()
	b, _ := os.ReadFile(filepath.Join(f.dir, "log"))
	var out []call
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if l == "" {
			continue
		}
		var c call
		if err := json.Unmarshal([]byte(l), &c); err != nil {
			f.t.Fatal(err)
		}
		if c.Program == "defaults" && c.Args[0] != "export" && c.Args[0] != "read" {
			f.t.Errorf("a call could change settings: %v", c.Args)
		}
		out = append(out, c)
	}
	return out
}

func bg(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}
