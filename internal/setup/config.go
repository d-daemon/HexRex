package setup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const maxConfig = 4 << 20

// Config is the user's init.lua.
type Config struct {
	Path   string // where Rex looks
	Real   string // the file to edit, after following links
	Exists bool
	Mode   fs.FileMode
	Data   []byte
}

// FindConfig finds init.lua in the same order as Rex, and reads it.
func FindConfig(env Env) (Config, error) {
	var c Config
	switch custom := env.Getenv("REX_CONFIG"); {
	case custom != "":
		if custom == "~" || strings.HasPrefix(custom, "~/") {
			custom = env.Home + custom[1:]
		}
		if !filepath.IsAbs(custom) {
			return c, fmt.Errorf("REX_CONFIG must be a full path, not %q", custom)
		}
		c.Path = filepath.Clean(custom)
	case env.path("XDG_CONFIG_HOME") != "":
		c.Path = filepath.Join(env.path("XDG_CONFIG_HOME"), "rex", "init.lua")
	case filepath.IsAbs(env.Home):
		c.Path = filepath.Join(env.Home, ".config", "rex", "init.lua")
	default:
		return c, errors.New("couldn't find your home folder")
	}
	if _, err := os.Lstat(c.Path); errors.Is(err, fs.ErrNotExist) {
		c.Real = realFolder(filepath.Dir(c.Path)) + "/" + filepath.Base(c.Path)
		return c, nil
	} else if err != nil {
		return c, err
	}
	real, err := filepath.EvalSymlinks(c.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, fmt.Errorf("%s is a link to a file that doesn't exist", env.short(c.Path))
	}
	if err != nil {
		return c, err
	}
	info, err := os.Stat(real)
	if err != nil {
		return c, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxConfig {
		return c, fmt.Errorf("%s isn't a normal config file", env.short(real))
	}
	c.Real, c.Exists, c.Mode = real, true, info.Mode().Perm()
	if c.Data, err = os.ReadFile(real); err != nil {
		return c, fmt.Errorf("couldn't read %s: %w", env.short(real), err)
	}
	return c, nil
}

// realFolder follows links in the part of a path that exists.
func realFolder(dir string) string {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		return real
	}
	parent := filepath.Dir(dir)
	if parent == dir {
		return dir
	}
	return filepath.Join(realFolder(parent), filepath.Base(dir))
}
