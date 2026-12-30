package tests

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// checkConfig runs Rex's own checker on a draft. It can't reach a running Rex
// or anyone's settings: the home folder is temporary, the network and all
// sockets are blocked, and so is writing outside the temporary folder.
func checkConfig(t *testing.T, draft string) (string, error) {
	t.Helper()
	bin, err := exec.LookPath("rex")
	if err != nil {
		t.Skip("not tested: rex isn't installed, so its config checker can't run")
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, "draft.lua")
	if err := os.WriteFile(path, []byte(draft), 0o600); err != nil {
		t.Fatal(err)
	}
	profile := fmt.Sprintf(`(version 1)(allow default)(deny network*)(deny file-write*)(allow file-write* (subpath %q) (literal "/dev/null"))`, home)
	cmd := exec.Command("/usr/bin/sandbox-exec", "-p", profile, bin, "config", "check", path)
	cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "TMPDIR=" + home}
	cmd.Dir = home
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestRexAcceptsThePlugin(t *testing.T) {
	plugin, _ := filepath.Abs("../lua/hexrex.lua")
	for opts, bindings := range map[string]int{"": 2, `{ key = "cmd+shift+t" }`: 3} {
		out, err := checkConfig(t, fmt.Sprintf("dofile(%q).setup(%s)\n", plugin, opts))
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		for _, want := range []string{fmt.Sprintf("bindings: %d", bindings), "modes: 1", "actions: 3", "removals: 0"} {
			if !strings.Contains(out, want) {
				t.Errorf("setup(%s): no %q in\n%s", opts, want, out)
			}
		}
		if low := strings.ToLower(out); strings.Contains(low, "warning") || strings.Contains(low, "error") {
			t.Errorf("setup(%s):\n%s", opts, out)
		}
	}
	out, err := checkConfig(t, fmt.Sprintf("dofile(%q).setup{ key = 5 }\n", plugin))
	if err == nil || !strings.Contains(out, "hexrex: key must be text") {
		t.Errorf("a wrong option: %v\n%s", err, out)
	}
}

// The online docs can be ahead of the released Rex, so check that everything
// the plugin calls exists.
func TestRexHasWhatThePluginUses(t *testing.T) {
	out, err := checkConfig(t, `
for _, f in ipairs{ rex.client.queue, rex.json.decode, rex.session.view, rex.session.new_layer, rex.session.focus_block, rex.layout.block, io.open, os.remove, os.time, os.getenv } do
  assert(type(f) == "function")
end
local p = rex.json.decode('{"version":1,"imports":["/a","/b"],"light":"","created":1798560889}')
assert(p.version == 1 and #p.imports == 2 and p.imports[2] == "/b" and p.light == "" and p.created == 1798560889)
assert(#rex.json.decode('{"imports":[]}').imports == 0)
local count = 0
for _ in pairs(rex.json.decode('{"imports":["x"]}').imports) do count = count + 1 end
assert(count == 1)
local ok, value = pcall(rex.json.decode, "{")
assert(not ok or value == nil)
`)
	if err != nil {
		t.Errorf("%v\n%s", err, out)
	}
}
