package rex

import (
	"os"
	"path/filepath"
)

const insideApp = "/Rex.app/Contents/Helpers/Rex Server.rex/Contents/MacOS/rex"

// Tests replace this.
var appFolders = []string{"/Applications"}

// FindRex returns the full path of the rex program. PATH can be very short
// when Rex starts a plugin, so it also looks inside the app.
func FindRex(opts Options) (string, error) {
	if opts.RexPath != "" {
		if canRun(opts.RexPath) {
			return opts.RexPath, nil
		}
		return "", ErrNotFound
	}
	var paths []string
	for _, dir := range append([]string{os.Getenv("REX_BIN_DIR")}, filepath.SplitList(os.Getenv("PATH"))...) {
		paths = append(paths, filepath.Join(dir, "rex"))
	}
	for _, dir := range appFolders {
		paths = append(paths, dir+insideApp)
	}
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(home, "Applications")+insideApp)
	}
	for _, p := range paths {
		if canRun(p) {
			return p, nil
		}
	}
	return "", ErrNotFound
}

func canRun(path string) bool {
	info, err := os.Stat(path)
	return err == nil && filepath.IsAbs(path) && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}
