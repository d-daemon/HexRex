package save

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/d-daemon/hexrex/internal/store"
	"github.com/d-daemon/hexrex/internal/theme"
)

const maxFileName = 100 // bytes

// FileName is what Rex will show as the theme's name.
func FileName(t theme.Theme) string {
	name := strings.NewReplacer("/", "-", ":", "-").Replace(theme.CleanText(t.Name))
	name = strings.TrimLeft(name, ". ")
	if len(name) > maxFileName {
		cut := maxFileName
		for !utf8.RuneStart(name[cut]) {
			cut--
		}
		name = name[:cut]
	}
	if name = strings.TrimSpace(name); name == "" {
		return t.ID
	}
	return name
}

// writeTheme writes themes/<id>/<Name> in the state folder. The plugin
// accepts no other place.
func writeTheme(dir string, t theme.Theme) (string, error) {
	if t.ID == "" || t.ID == "." || t.ID == ".." || strings.ContainsAny(t.ID, "/\x00") {
		return "", fmt.Errorf("%q can't be used as a theme ID", t.ID)
	}
	var b bytes.Buffer
	if err := t.WriteGhostty(&b); err != nil {
		return "", err
	}
	folder := filepath.Join(dir, store.ThemesDir, t.ID)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(folder, FileName(t))
	return path, store.WriteFileAtomic(path, b.Bytes())
}
