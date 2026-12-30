package release

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"debug/macho"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestBuild(t *testing.T) {
	out := filepath.Join(t.TempDir(), "with space", "out")
	if text, err := script(t, ".", "build.sh", "1.2.3-test.4", out); err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	var names []string
	files, _ := os.ReadDir(out)
	for _, f := range files {
		names = append(names, f.Name())
	}
	if want := []string{"checksums.txt", "hexrex_darwin_amd64.tar.gz", "hexrex_darwin_arm64.tar.gz"}; !slices.Equal(names, want) {
		t.Fatalf("made %v", names)
	}
	check := exec.Command("shasum", "-a", "256", "-c", "checksums.txt")
	check.Dir = out
	if b, err := check.CombinedOutput(); err != nil {
		t.Errorf("checksums: %s", b)
	}
	for arch, cpu := range map[string]macho.Cpu{"arm64": macho.CpuArm64, "amd64": macho.CpuAmd64} {
		program := testArchive(t, filepath.Join(out, "hexrex_darwin_"+arch+".tar.gz"))
		m, err := macho.NewFile(bytes.NewReader(program))
		if err != nil || m.Cpu != cpu {
			t.Fatalf("%s: %v", arch, err)
		}
		if arch != runtime.GOARCH && !(arch == "amd64" && exec.Command("arch", "-x86_64", "/usr/bin/true").Run() == nil) {
			t.Logf("not tested: this Mac can't run the %s program", arch)
			continue
		}
		file := filepath.Join(t.TempDir(), "hexrex")
		if err := os.WriteFile(file, program, 0o700); err != nil {
			t.Fatal(err)
		}
		if b, err := exec.Command(file, "version").Output(); err != nil || string(b) != "hexrex 1.2.3-test.4\n" {
			t.Errorf("%s: %q, %v", arch, b, err)
		}
	}

	formula, err := script(t, ".", "formula.sh", "1.2.3", filepath.Join(out, "checksums.txt"))
	if err != nil || strings.Contains(formula, "@") || strings.Count(formula, "/v1.2.3/") != 2 {
		t.Errorf("formula: %v\n%s", err, formula)
	}
	sums, _ := os.ReadFile(filepath.Join(out, "checksums.txt"))
	for _, l := range strings.Split(strings.TrimSpace(string(sums)), "\n") {
		if !strings.Contains(formula, `sha256 "`+l[:64]+`"`) {
			t.Errorf("the formula lacks %s", l)
		}
	}
	if _, err := script(t, ".", "formula.sh", "1.2.3", "build.sh"); err == nil {
		t.Error("a file without checksums was accepted")
	}

	if _, err := script(t, ".", "build.sh", "1.2.3", out); err == nil {
		t.Error("it wrote into a folder that isn't empty")
	}
}

// testArchive checks what's inside, and returns the program.
func testArchive(t *testing.T, file string) (program []byte) {
	t.Helper()
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	r := tar.NewReader(z)
	var top []string
	licenses := 0
	for {
		h, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r)
		mode := int64(0o644)
		if h.Name == "hexrex" {
			mode, program = 0o755, b
		}
		if h.Typeflag != tar.TypeReg || !filepath.IsLocal(h.Name) || strings.Contains(h.Name, "._") || h.Mode != mode || h.Uid != 0 || h.Uname != "" || len(b) == 0 {
			t.Errorf("%s: bad entry %+v", filepath.Base(file), h)
		}
		if rest, ok := strings.CutPrefix(h.Name, "licenses/"); ok && strings.HasSuffix(rest, ".txt") {
			licenses++
			continue
		}
		top = append(top, h.Name)
	}
	if want := []string{"LICENSE", "THEMES.md", "hexrex", "lua/hexrex.lua"}; !slices.Equal(top, want) {
		t.Errorf("%s has %v", filepath.Base(file), top)
	}
	if licenses < 15 {
		t.Errorf("%s has only %d license texts", filepath.Base(file), licenses)
	}
	return program
}

func TestBuildRefuses(t *testing.T) {
	for _, v := range []string{"", "1", "v1.2.3", "1.2.3 x", "1.2.3'"} {
		out := filepath.Join(t.TempDir(), "out")
		if _, err := script(t, ".", "build.sh", v, out); err == nil {
			t.Errorf("version %q was accepted", v)
		}
		if _, err := os.Stat(out); err == nil {
			t.Errorf("version %q left a folder behind", v)
		}
	}
}
