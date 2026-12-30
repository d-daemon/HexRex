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

func TestFormula(t *testing.T) {
	sums := filepath.Join(t.TempDir(), "checksums.txt")
	text := strings.Repeat("a", 64) + "  hexrex_darwin_arm64.tar.gz\n" + strings.Repeat("b", 64) + "  hexrex_darwin_amd64.tar.gz\n"
	if err := os.WriteFile(sums, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	// Homebrew can't read a suffix from the address. It would take the 64 in arm64 for the version.
	for version, line := range map[string]bool{"0.1.0": false, "0.1.0-beta.1": true} {
		out, err := script(t, ".", "formula.sh", version, sums)
		if err != nil || strings.Contains(out, "@VERSION@") || strings.Count(out, "/v"+version+"/hexrex_darwin_") != 2 {
			t.Errorf("%s: %v\n%s", version, err, out)
		}
		if strings.Contains(out, "\n  version \""+version+"\"\n") != line {
			t.Errorf("%s: version line should be there: %v\n%s", version, line, out)
		}
	}
	if out, err := script(t, ".", "formula.sh", "0.1", sums); err == nil {
		t.Errorf("accepted 0.1: %s", out)
	}
}
