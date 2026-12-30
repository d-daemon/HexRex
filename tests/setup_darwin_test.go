package tests

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestSetupWithRealRex runs the built program against Rex's own checker, in
// the same sealed sandbox as checkConfig. With sockets blocked, the reload at
// the end has to fail, and can't reach the owner's running Rex.
func TestSetupWithRealRex(t *testing.T) {
	bin, err := exec.LookPath("rex")
	if err != nil {
		t.Skip("not tested: rex isn't installed")
	}
	home, _ := filepath.EvalSymlinks(t.TempDir())
	app := filepath.Join(home, `My "Apps" é\`)
	os.MkdirAll(filepath.Join(app, "lua"), 0o700)
	if out, err := exec.Command("go", "build", "-o", filepath.Join(app, "hexrex"), "../cmd/hexrex").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	plugin, _ := os.ReadFile("../lua/hexrex.lua")
	os.WriteFile(filepath.Join(app, "lua", "hexrex.lua"), plugin, 0o600)
	cfg := filepath.Join(home, ".config", "rex", "init.lua")
	os.MkdirAll(filepath.Dir(cfg), 0o700)
	original := []byte("-- mine\nrex.action{ name = 'a', title = 'A', args = {}, run = function() end }")
	os.WriteFile(cfg, original, 0o600)

	profile := fmt.Sprintf(`(version 1)(allow default)(deny network*)(deny file-write*)(allow file-write* (subpath %q) (literal "/dev/null"))`, home)
	run := func(args ...string) (string, int) {
		cmd := exec.Command("/usr/bin/sandbox-exec", append([]string{"-p", profile, filepath.Join(app, "hexrex")}, args...)...)
		cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "TMPDIR=" + home, "REX_BIN_DIR=" + filepath.Dir(bin)}
		cmd.Dir = home
		out, _ := cmd.CombinedOutput()
		return string(out), cmd.ProcessState.ExitCode()
	}
	if out, code := run("setup"); code != 2 || !strings.Contains(out, "Add --yes") {
		t.Errorf("no terminal: %d\n%s", code, out)
	}
	if out, code := run("setup", "--dry-run"); code != 0 || !strings.Contains(out, "dry run") {
		t.Errorf("dry run: %d\n%s", code, out)
	}
	out, code := run("setup", "--yes")
	if code != 1 || !strings.Contains(out, "Added.") || !strings.Contains(out, "didn't reload") {
		t.Fatalf("setup: %d\n%s", code, out)
	}
	if out, code := run("setup", "--yes"); code != 0 || !strings.Contains(out, "already set up") {
		t.Errorf("again: %d\n%s", code, out)
	}
	if out, code := run("uninstall", "--yes"); code != 1 || !strings.Contains(out, "Removed") {
		t.Errorf("uninstall: %d\n%s", code, out)
	}
	if got, _ := os.ReadFile(cfg); !bytes.Equal(got, original) {
		t.Errorf("the config came back as %q", got)
	}
	os.WriteFile(filepath.Join(app, "lua", "hexrex.lua"), []byte("error('no')"), 0o600)
	if out, code := run("setup", "--yes"); code != 1 || !strings.Contains(out, "didn't load") {
		t.Errorf("a broken plugin: %d\n%s", code, out)
	}
	if got, _ := os.ReadFile(cfg); !bytes.Equal(got, original) {
		t.Errorf("after a failure, the config is %q", got)
	}
}
