package rex

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func program(t *testing.T, path string, mode os.FileMode) string {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFindRex(t *testing.T) {
	old := appFolders
	t.Cleanup(func() { appFolders = old })
	root := t.TempDir()
	home, bin, path, apps := root+"/home", root+"/bin", root+"/path", root+"/Applications"
	appFolders = []string{apps}
	t.Setenv("HOME", home)
	t.Setenv("PATH", "")
	t.Setenv("REX_BIN_DIR", bin)
	expect := func(want string) {
		t.Helper()
		got, err := FindRex(Options{})
		if want == "" && !errors.Is(err, ErrNotFound) || want != "" && (err != nil || got != want) {
			t.Errorf("got %q, %v; want %q", got, err, want)
		}
	}
	expect("")
	expect2 := program(t, home+"/Applications"+insideApp, 0o755)
	expect(expect2)
	expect(program(t, apps+insideApp, 0o755))
	t.Setenv("PATH", path)
	program(t, path+"/rex", 0o644) // can't be run
	expect(apps + insideApp)
	os.Remove(path + "/rex")
	expect(program(t, path+"/rex", 0o755))
	t.Setenv("PATH", "relative:"+path)
	expect(path + "/rex")
	os.MkdirAll(bin+"/rex", 0o755) // a folder
	expect(path + "/rex")
	os.Remove(bin + "/rex")
	expect(program(t, bin+"/rex", 0o755))
	if got, err := FindRex(Options{RexPath: path + "/rex"}); err != nil || got != path+"/rex" {
		t.Errorf("RexPath: %q, %v", got, err)
	}
	if _, err := FindRex(Options{RexPath: root + "/none"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("a wrong RexPath gave %v", err)
	}
	if _, err := New(Options{RexPath: root + "/none"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("New gave %v", err)
	}
}

func TestRunPassesArgumentsExactly(t *testing.T) {
	f := newFakes(t)
	args := []string{"a b", `"q"`, "$(touch x)", "; ls", "", "é\n"}
	f.on(reply{Out: "out", Err: "bad\x1b[31m thing\x07", Code: 3}, "rex", args...)
	r, err := run(bg(t), 5*time.Second, f.opts.RexPath, args...)
	if err != nil || string(r.stdout) != "out" || r.code != 3 || strings.ContainsAny(r.stderr, "\x1b\x07") || !strings.Contains(r.stderr, "thing") {
		t.Errorf("%+v, %v", r, err)
	}
	if got := f.calls(); len(got) != 1 || !reflect.DeepEqual(got[0].Args, args) {
		t.Errorf("calls: %q", got)
	}
}

func TestRunLimits(t *testing.T) {
	f := newFakes(t)
	f.on(reply{Delay: 5 * time.Second}, "rex", "slow")
	f.on(reply{Out: "x", Child: true}, "rex", "child")
	f.on(reply{Delay: 5 * time.Second, Child: true}, "rex", "both")
	f.on(reply{Flood: 40 << 20}, "rex", "flood")
	for _, a := range []string{"slow", "both"} {
		start := time.Now()
		_, err := run(bg(t), 300*time.Millisecond, f.opts.RexPath, a)
		if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 3*time.Second {
			t.Errorf("%s: %v after %v", a, err, time.Since(start))
		}
	}
	start := time.Now()
	run(bg(t), 3*time.Second, f.opts.RexPath, "child")
	if d := time.Since(start); d > 4*time.Second {
		t.Errorf("a leftover child held the call for %v", d)
	}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(200*time.Millisecond, cancel)
	start = time.Now()
	if _, err := run(ctx, 10*time.Second, f.opts.RexPath, "slow"); !errors.Is(err, context.Canceled) || time.Since(start) > 3*time.Second {
		t.Errorf("canceling: %v after %v", err, time.Since(start))
	}
	if r, err := run(bg(t), 10*time.Second, f.opts.RexPath, "flood"); err == nil || len(r.stdout) > maxStdout {
		t.Errorf("flood: %d bytes, %v", len(r.stdout), err)
	}
	if _, err := run(bg(t), time.Second, "/no/such/program"); err == nil {
		t.Error("a missing program gave no error")
	}
}
