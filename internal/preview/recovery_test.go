package preview

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func recoveryFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "recovery.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func gone(path string) bool { _, err := os.Lstat(path); return os.IsNotExist(err) }

func TestRecoverWithoutAFile(t *testing.T) {
	if err := Recover(context.Background(), nil, filepath.Join(t.TempDir(), "none", "recovery.json")); err != nil {
		t.Error(err)
	}
}

func TestRecoverDamagedFile(t *testing.T) {
	for name, content := range map[string]string{
		"empty": "", "half": `{"version":1,"pa`, "too large": `{"version":1}` + strings.Repeat(" ", 1<<20),
		"too many": `{"version":1,"panes":[{}` + strings.Repeat(",{}", 300) + `]}`,
	} {
		path := recoveryFile(t, content)
		if err := Recover(context.Background(), nil, path); err == nil {
			t.Errorf("%s: no error", name)
		}
		if b, err := os.ReadFile(path + ".damaged"); err != nil || string(b) != content || !gone(path) {
			t.Errorf("%s: not moved aside: %v", name, err)
		}
		if err := Recover(context.Background(), nil, path); err != nil {
			t.Errorf("%s: the second run gave %v", name, err)
		}
	}
	path := recoveryFile(t, `{"version":2}`)
	if err := Recover(context.Background(), nil, path); err == nil || gone(path) {
		t.Errorf("unknown version: %v, file gone: %v", err, gone(path))
	}
}

func TestRecoverRefusesOtherPaths(t *testing.T) {
	dir := t.TempDir()
	victim := filepath.Join(dir, "victim")
	os.WriteFile(victim, []byte("safe"), 0o600)
	os.Symlink(victim, filepath.Join(dir, "ttys001"))
	for _, tty := range []string{victim, dir + "/ttys001", "/etc/passwd", "ttys001", "/dev/../" + victim, "/dev/ttys001/../../" + victim, "/dev/null", ""} {
		path := recoveryFile(t, `{"version":1,"panes":[{"block_id":"b","tty":"`+tty+`","child_pid":1,"child_start":1}]}`)
		if err := Recover(context.Background(), nil, path); err != nil || !gone(path) {
			t.Errorf("%q: %v, file gone: %v", tty, err, gone(path))
		}
	}
	if b, _ := os.ReadFile(victim); string(b) != "safe" {
		t.Error("something was written to a regular file")
	}
}
