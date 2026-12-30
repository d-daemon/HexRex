package setup

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Install is where the program and the plugin are.
type Install struct {
	Program, Plugin string
	Homebrew        bool
	Fragile         bool // in a folder that people tend to clean up
}

var cellar = regexp.MustCompile(`^(.*)/Cellar/hexrex/[^/]+/bin/hexrex$`)

// FindInstall finds the plugin that belongs to the running program.
func FindInstall(env Env) (Install, error) {
	exe, err := filepath.EvalSymlinks(env.Exe)
	if err != nil {
		return Install{}, err
	}
	folder := filepath.Dir(exe)
	in := Install{Program: exe, Plugin: filepath.Join(folder, "lua", "hexrex.lua")}
	if m := cellar.FindStringSubmatch(exe); m != nil {
		// The versioned folder goes away at the next upgrade. This one stays.
		opt := m[1] + "/opt/hexrex"
		in = Install{Program: opt + "/bin/hexrex", Plugin: opt + "/share/hexrex/lua/hexrex.lua", Homebrew: true}
	}
	for _, path := range []string{in.Program, in.Plugin} {
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			return in, fmt.Errorf("%s is missing. Install HexRex again", env.short(path))
		}
		if strings.Contains(path, "/Cellar/") {
			return in, fmt.Errorf("%s would break at the next Homebrew upgrade", env.short(path))
		}
	}
	for _, risky := range []string{realFolder(filepath.Join(env.Home, "Downloads")), realFolder(os.TempDir()), "/private/tmp"} {
		in.Fragile = in.Fragile || strings.HasPrefix(exe, risky+"/")
	}
	return in, nil
}
