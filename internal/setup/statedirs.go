package setup

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/d-daemon/hexrex/internal/store"
)

var stateOption = regexp.MustCompile(`hexrex[^{}]*\{[^{}]*\bstate_dir\s*=\s*(?:"([^"\\\n]+)"|'([^'\\\n]+)')`)

// StateDirs lists the folders where HexRex may keep its files. The plugin
// chooses the folder with its state_dir option and the environment of the Rex
// server, and a shell sees neither. The first folder is the one this
// environment gives. HEXREX_STATE_DIR names one folder and rules out the rest.
func StateDirs(env Env) ([]string, error) {
	first, err := store.DirFor(env.Getenv, env.Home)
	if err != nil {
		return nil, err
	}
	dirs := []string{filepath.Clean(first)}
	if env.Getenv("HEXREX_STATE_DIR") != "" {
		return dirs, nil
	}
	add := func(dir string) {
		if dir = filepath.Clean(dir); filepath.IsAbs(dir) && !slices.ContainsFunc(dirs, func(d string) bool { return realFolder(d) == realFolder(dir) }) {
			dirs = append(dirs, dir)
		}
	}
	if cfg, err := FindConfig(env); err == nil {
		for _, m := range stateOption.FindAllStringSubmatch(withoutComments(string(cfg.Data)), -1) {
			dir := m[1] + m[2]
			if dir == "~" || strings.HasPrefix(dir, "~/") {
				dir = env.Home + dir[1:]
			}
			add(dir)
		}
	}
	if env.Home != "" {
		add(filepath.Join(env.Home, ".local", "state", "hexrex"))
	}
	return dirs, nil
}
