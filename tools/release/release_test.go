// Package release tests the release scripts.
package release

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func script(t *testing.T, dir, name string, args ...string) (string, error) {
	t.Helper()
	path, err := filepath.Abs(name)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(path, args...)
	cmd.Dir = dir
	b, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(b)), err
}

func TestCheckTag(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
		b, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, b)
		}
		return strings.TrimSpace(string(b))
	}
	git("init", "-q", "-b", "main")
	git("commit", "-q", "--allow-empty", "-m", "one")
	old := git("rev-parse", "HEAD")
	git("commit", "-q", "--allow-empty", "-m", "two")
	head := git("rev-parse", "HEAD")
	git("checkout", "-q", "-b", "side")
	git("commit", "-q", "--allow-empty", "-m", "three")
	side := git("rev-parse", "HEAD")

	for _, c := range []struct{ tag, commit, want string }{
		{"v0.1.0", head, "release"}, {"v0.1.0", old, "release"}, {"v0.1.0-beta.1", head, "prerelease"},
		{"0.1.0", head, ""}, {"v0.1", head, ""}, {"v0.1.0beta", head, ""}, {"v0.1.0+x", head, ""}, {"v0.1.0-", head, ""}, {"v0.1.0-$(id)", head, ""}, {"v0.1.0\nv", head, ""},
		{"v0.1.0", side, ""}, {"v0.1.0", "nonsense", ""}, {"", "", ""},
	} {
		got, err := script(t, dir, "check-tag.sh", c.tag, c.commit, "main")
		if c.want == "" && err == nil || c.want != "" && got != c.want {
			t.Errorf("%q: %q, %v", c.tag, got, err)
		}
	}
}

func TestCheckPins(t *testing.T) {
	sha := strings.Repeat("a1", 20)
	for text, ok := range map[string]bool{
		"      - uses: actions/checkout@" + sha + " # v7.0.1":      true,
		"    uses: ./.github/workflows/ci.yml":                     true,
		"      - uses: actions/checkout@v7":                        false,
		"      - uses: actions/checkout@" + sha:                    false,
		"      - uses: actions/checkout@" + sha[:39] + " # v7":     false,
		"      - uses: actions/checkout@main # v7":                 false,
		"      - \"uses\": actions/checkout@v7":                    false,
		"      - { uses: actions/checkout@v7 }":                    false,
		"      - uses:   actions/checkout@v7":                      false,
		"      - uses : actions/checkout@v7":                       false,
		"      - uses: docker://alpine:3":                          false,
		"      - run: echo hi":                                     false, // nothing to check is suspicious
		"      - uses: a/b@" + sha + " # v1\n      - uses: a/b@v1": false,
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "w.yml"), []byte(text+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if out, err := script(t, ".", "check-pins.sh", dir); (err == nil) != ok {
			t.Errorf("%q: %v %s", text, err, out)
		}
	}
	if out, err := script(t, "../..", "check-pins.sh"); err != nil {
		t.Errorf("HexRex's own workflows: %s", out)
	}
}
