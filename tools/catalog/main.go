// Command catalog builds the themes that ship inside HexRex from pinned
// upstream files. It isn't part of the program itself.
package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/d-daemon/hexrex/internal/catalog"
)

const usage = `Usage: go run ./tools/catalog <command>

  fetch                            download the pinned files (uses the network)
  update                           move the pins to the newest release (uses the network)
  build [-not-renamed NAME ...]    write the catalog, THEMES.md and new IDs
  check                            confirm the checked-in files agree
  diff OLD NEW                     compare two built catalogs, as Markdown
`

const (
	archiveName  = "ghostty-themes.tgz"
	licensesName = "licenses.yml"
	creditsName  = "CREDITS.md"
)

type paths struct {
	cache, upstream, overrides, authors, ids, popular, licenseTexts, catalog, themes string
}

func newPaths(root string) paths {
	data := filepath.Join(root, "data")
	return paths{
		cache:        filepath.Join(root, ".cache", "catalog"),
		upstream:     filepath.Join(data, "upstream.json"),
		overrides:    filepath.Join(data, "license-overrides.json"),
		authors:      filepath.Join(data, "authors.json"),
		ids:          filepath.Join(data, "ids.json"),
		popular:      filepath.Join(data, "popular.json"),
		licenseTexts: filepath.Join(data, "licenses"),
		catalog:      filepath.Join(root, "internal", "catalog", "catalog.json.gz"),
		themes:       filepath.Join(root, "THEMES.md"),
	}
}

func (p paths) cached(name string) string { return filepath.Join(p.cache, name) }

var errUsage = errors.New("wrong usage")

func main() {
	err := run(os.Args[1:], os.Stdout)
	if errors.Is(err, errUsage) {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "catalog:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	ps, rest := newPaths("."), args[1:]
	switch args[0] {
	case "fetch":
		if len(rest) == 0 {
			return fetch(ps, out)
		}
	case "update":
		if len(rest) == 0 {
			return update(ps, github, http.DefaultTransport, out)
		}
	case "build":
		if len(rest) == 0 {
			return build(ps, out, nil)
		}
		if rest[0] == "-not-renamed" && len(rest) > 1 {
			return build(ps, out, rest[1:])
		}
	case "check":
		if len(rest) == 0 {
			return check(ps)
		}
	case "diff":
		if len(rest) == 2 {
			return runDiff(ps, rest[0], rest[1], out)
		}
	}
	return errUsage
}

func readCatalog(file string) (catalog.File, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return catalog.File{}, err
	}
	f, err := catalog.Decode(b)
	if err != nil {
		return catalog.File{}, fmt.Errorf("%s: %w", file, err)
	}
	return f, nil
}
