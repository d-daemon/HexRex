package catalog

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/d-daemon/hexrex/internal/store"
	"github.com/d-daemon/hexrex/internal/theme"
)

func ghostty(bg string) string {
	var b strings.Builder
	for i := range 16 {
		fmt.Fprintf(&b, "palette = %d=#%02x4040\n", i, i*10)
	}
	b.WriteString("palette = 20=#123456\n")
	for _, k := range []string{"foreground", "cursor-color", "cursor-text", "selection-background", "selection-foreground"} {
		b.WriteString(k + " = #eeeeee\n")
	}
	return b.String() + "background = " + bg + "\n"
}

type entry struct {
	name, body string
	kind       byte
	link       string
}

func pack(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Typeflag: e.kind, Linkname: e.link, Mode: 0o644}
		if e.kind == 0 {
			h.Typeflag, h.Size = tar.TypeReg, int64(len(e.body))
		}
		if e.kind == tar.TypeXGlobalHeader {
			h = &tar.Header{Typeflag: e.kind, PAXRecords: map[string]string{"comment": "x"}}
		}
		if err := w.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if e.kind == 0 {
			io.WriteString(w, e.body)
		}
	}
	w.Close()
	z.Close()
	return b.Bytes()
}

var goodEntries = []entry{
	{name: "ghostty/", kind: tar.TypeDir}, {name: "ghostty/One", body: ghostty("#000001")}, {name: "ghostty/Two", body: ghostty("#fffff2")},
	{name: "ghostty/Unlisted", body: "nonsense"}, {name: "ghostty/Evil", body: ghostty("#000003")}, {name: "README", body: "x"},
}

func newDown(t *testing.T, archive []byte) *Downloader {
	t.Helper()
	sum := sha256.Sum256(archive)
	c := New(File{
		Source: Source{ArchiveURL: "https://example.invalid/a.tgz", ArchiveSHA256: hex.EncodeToString(sum[:]), ArchiveSize: int64(len(archive))},
		Themes: []theme.Theme{{ID: "builtin", Name: "Builtin"}},
		Others: []Other{{File: "One", ID: "one", Name: "One", License: "unknown", PairID: "two"}, {File: "Two", ID: "two", Name: "Two", License: "GPL-3.0", Author: "Bo", SourceURL: "https://example.com"},
			{File: "Evil", ID: "evil", Name: "Evil"}},
		Nonfree: []string{"Evil"},
	})
	d, err := NewDownloader(filepath.Join(t.TempDir(), "downloads"), c)
	if err != nil {
		t.Fatal(err)
	}
	d.timeout = 3 * time.Second
	return d
}

func serve(t *testing.T, d *Downloader, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	s := httptest.NewTLSServer(h)
	t.Cleanup(s.Close)
	tr := s.Client().Transport.(*http.Transport).Clone()
	tr.DisableCompression = true
	d.transport, d.source.ArchiveURL = tr, s.URL+"/a.tgz"
	return s
}

func TestFetch(t *testing.T) {
	archive := pack(t, goodEntries...)
	d := newDown(t, archive)
	if o := d.Offer(); o.Themes != 2 || o.Bytes != int64(len(archive)) {
		t.Errorf("offer %+v", o)
	}
	var agent, cookies string
	serve(t, d, func(w http.ResponseWriter, r *http.Request) {
		agent, cookies = r.UserAgent(), r.Header.Get("Cookie")
		w.Header().Set("Content-Encoding", "gzip") // must not be unpacked on the way
		w.Write(archive)
	})
	got, err := d.Fetch(context.Background())
	if err != nil || len(got) != 2 {
		t.Fatalf("%v, %d themes", err, len(got))
	}
	two := got[1]
	if two.ID != "two" || !two.Light || two.License != "GPL-3.0" || two.Author != "Bo" || two.Origin != theme.Downloaded || two.Extra[20].Hex() != "#123456" {
		t.Errorf("%+v", two)
	}
	if agent != "hexrex" || cookies != "" {
		t.Errorf("sent %q %q", agent, cookies)
	}
	back, current, err := d.Load()
	if err != nil || !current || fmt.Sprint(back) != fmt.Sprint(got) {
		t.Errorf("read back %v %v\n%v\n%v", current, err, back, got)
	}
	file, _ := os.Stat(d.file())
	dir, _ := os.Stat(d.dir)
	if file.Mode().Perm() != 0o600 || dir.Mode().Perm() != 0o700 {
		t.Errorf("modes %v %v", file.Mode(), dir.Mode())
	}
	if b, _ := os.ReadFile(d.file()); bytes.Contains(b, []byte("Evil")) {
		t.Error("a nonfree theme reached the disk")
	}
}

func TestFetchFailures(t *testing.T) {
	archive := pack(t, goodEntries...)
	var plainHits atomic.Int32
	plain := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { plainHits.Add(1) }))
	defer plain.Close()
	changed := bytes.Clone(archive)
	changed[len(changed)/2] ^= 1
	status := func(n int) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(n) }
	}
	for name, c := range map[string]struct {
		h    http.HandlerFunc
		want error
	}{
		"one byte changed": {func(w http.ResponseWriter, _ *http.Request) { w.Write(changed) }, ErrMismatch},
		"too long":         {func(w http.ResponseWriter, _ *http.Request) { w.Write(archive); io.CopyN(w, zeros{}, 1<<30) }, ErrMismatch},
		"too short":        {func(w http.ResponseWriter, _ *http.Request) { w.Write(archive[:100]) }, ErrMismatch},
		"plain redirect":   {func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, plain.URL, 302) }, ErrUnreachable},
		"redirect loop":    {func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/again", 302) }, ErrUnreachable},
		"404":              {status(404), ErrGone},
		"500":              {status(500), ErrUnreachable},
		"dropped":          {func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, ErrUnreachable},
		"stalled":          {func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }, ErrUnreachable},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := newDown(t, archive)
			if name == "stalled" {
				d.timeout = 100 * time.Millisecond
			}
			serve(t, d, c.h)
			os.MkdirAll(d.dir, 0o700)
			os.WriteFile(d.file(), []byte("the old one"), 0o600)
			if _, err := d.Fetch(context.Background()); !errors.Is(err, c.want) {
				t.Errorf("got %v", err)
			}
			left, _ := os.ReadDir(d.dir)
			if b, _ := os.ReadFile(d.file()); string(b) != "the old one" || len(left) != 1 {
				t.Errorf("the folder changed: %q, %d files", b, len(left))
			}
		})
	}
	t.Cleanup(func() {
		if plainHits.Load() != 0 {
			t.Error("it followed a redirect to plain HTTP")
		}
	})
	d := newDown(t, archive)
	d.source.ArchiveURL = plain.URL
	if _, err := d.Fetch(context.Background()); !errors.Is(err, ErrUnreachable) {
		t.Errorf("a plain address: %v", err)
	}
	d.source.ArchiveURL = "https://name.invalid/x"
	d.transport = &http.Transport{DialContext: nil}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := d.Fetch(ctx); err == nil {
		t.Error("a canceled download worked")
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { return len(p), nil }

func TestRedirectAndCancel(t *testing.T) {
	archive := pack(t, goodEntries...)
	d := newDown(t, archive)
	n := 0
	serve(t, d, func(w http.ResponseWriter, r *http.Request) {
		if n++; n <= 5 {
			http.Redirect(w, r, fmt.Sprintf("/%d", n), 302)
			return
		}
		w.Write(archive)
	})
	if _, err := d.Fetch(context.Background()); err != nil {
		t.Errorf("five HTTPS redirects: %v", err)
	}
	d = newDown(t, archive)
	started := make(chan struct{})
	serve(t, d, func(_ http.ResponseWriter, r *http.Request) { close(started); <-r.Context().Done() })
	ctx, cancel := context.WithCancel(context.Background())
	go func() { <-started; cancel() }()
	begin := time.Now()
	if _, err := d.Fetch(ctx); err == nil || time.Since(begin) > time.Second {
		t.Errorf("%v after %v", err, time.Since(begin))
	}
}

func TestUnpackRefuses(t *testing.T) {
	good := goodEntries
	with := func(e ...entry) []byte { return pack(t, append(append([]entry{}, good...), e...)...) }
	whole := with()
	for name, c := range map[string][]byte{
		"parent":       with(entry{name: "../x"}),
		"inner parent": with(entry{name: "a/../../x"}),
		"inside dots":  with(entry{name: "ghostty/../ghostty/x"}),
		"absolute":     with(entry{name: "/etc/x"}),
		"backslash":    with(entry{name: `ghostty\x`}),
		"control":      with(entry{name: "ghostty/a\x07"}),
		"symlink":      with(entry{name: "ghostty/l", kind: tar.TypeSymlink, link: "/etc/passwd"}),
		"hard link":    with(entry{name: "ghostty/l", kind: tar.TypeLink, link: "ghostty/One"}),
		"device":       with(entry{name: "ghostty/d", kind: tar.TypeChar}),
		"pipe":         with(entry{name: "ghostty/p", kind: tar.TypeFifo}),
		"twice":        with(entry{name: "ghostty/One", body: ghostty("#000009")}),
		"large file":   with(entry{name: "ghostty/big", body: strings.Repeat("x", 64<<10+1)}),
		"cut off":      whole[:len(whole)-20],
		"not gzip":     []byte("hello"),
		"missing":      pack(t, good[1]),
		"unreadable":   pack(t, good[1], entry{name: "ghostty/Two", body: "background = nope\n"}),
	} {
		if got, err := newDown(t, whole).unpack(c); err == nil || got != nil {
			t.Errorf("%s: accepted", name)
		}
	}
	d := newDown(t, whole)
	d.limits.entries = 3
	if _, err := d.unpack(whole); err == nil {
		t.Error("too many entries: accepted")
	}
	d = newDown(t, whole)
	d.limits.total = 5000
	if _, err := d.unpack(whole); !errors.Is(err, errTooLarge) {
		t.Errorf("too much in total: %v", err)
	}
	ok := with(entry{kind: tar.TypeXGlobalHeader}, entry{name: "ghostty/sub/", kind: tar.TypeDir})
	if got, err := newDown(t, whole).unpack(ok); err != nil || len(got) != 2 {
		t.Errorf("folders and tar's own headers: %v", err)
	}
}

func TestUnpackBomb(t *testing.T) {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	w.WriteHeader(&tar.Header{Name: "ghostty/x", Typeflag: tar.TypeReg, Size: 64 << 20, Mode: 0o644})
	io.CopyN(w, zeros{}, 64<<20)
	w.Close()
	z.Close()
	d := newDown(t, b.Bytes())
	d.limits.file = 1 << 40 // so that only the total can stop it
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := d.unpack(b.Bytes())
	runtime.ReadMemStats(&after)
	if !errors.Is(err, errTooLarge) {
		t.Errorf("%d bytes that become 64 MB: %v", b.Len(), err)
	}
	// This counts everything ever allocated, so growing one 8 MB buffer comes
	// to about 40 MB. Reading all 64 MB would take several hundred.
	if used := after.TotalAlloc - before.TotalAlloc; used > 80<<20 {
		t.Errorf("used %d MB", used>>20)
	}
}

func TestStored(t *testing.T) {
	archive := pack(t, goodEntries...)
	fresh := func() *Downloader {
		d := newDown(t, archive)
		serve(t, d, func(w http.ResponseWriter, _ *http.Request) { w.Write(archive) })
		if _, err := d.Fetch(context.Background()); err != nil {
			t.Fatal(err)
		}
		return d
	}
	if got, current, err := newDown(t, archive).Load(); got != nil || current || err != nil {
		t.Errorf("no download: %v %v %v", got, current, err)
	}

	d := fresh()
	if err := d.Remove("nope"); err == nil {
		t.Error("removed an unknown theme")
	}
	if err := d.Remove("one"); err != nil {
		t.Error(err)
	}
	if got, current, _ := d.Load(); len(got) != 1 || got[0].ID != "two" || current {
		t.Errorf("after removing one: %v, current %v", got, current)
	}

	d = fresh()
	d.source.ArchiveSHA256 = strings.Repeat("0", 64)
	if got, current, err := d.Load(); len(got) != 2 || current || err != nil {
		t.Errorf("an older pin: %d %v %v", len(got), current, err)
	}
	d.builtin["one"] = true
	d.nonfree = func(n string) bool { return n == "Two" }
	if got, _, _ := d.Load(); len(got) != 0 {
		t.Errorf("now built in or nonfree: %v", got)
	}

	d = fresh()
	before, _ := os.ReadFile(d.file())
	writeFile = func(string, []byte) error { return errors.New("disk full") }
	_, err := d.Fetch(context.Background())
	writeFile = origWrite
	if after, _ := os.ReadFile(d.file()); !errors.Is(err, ErrSaving) || !bytes.Equal(before, after) {
		t.Errorf("a failed write: %v", err)
	}

	for _, bad := range []string{"{", `{"version":0}`, strings.Replace(string(before), `"id":"two"`, `"id":"one"`, 1), strings.Replace(string(before), "background", "backgrond", 1)} {
		d := fresh()
		os.WriteFile(d.file(), []byte(bad), 0o600)
		got, _, err := d.Load()
		aside, _ := os.ReadFile(d.file() + ".damaged")
		if len(got) != 0 || !errors.Is(err, errDamaged) || string(aside) != bad {
			t.Errorf("%.40q: %v", bad, err)
		}
		if _, _, err := d.Load(); err != nil {
			t.Errorf("the next start: %v", err)
		}
	}

	d = fresh()
	os.WriteFile(d.file(), []byte(`{"version":9}`), 0o600)
	if _, _, err := d.Load(); !errors.Is(err, store.ErrNewer) {
		t.Errorf("a newer file: %v", err)
	}
	if b, _ := os.ReadFile(d.file()); string(b) != `{"version":9}` {
		t.Errorf("the newer file is now %q", b)
	}

	edited := strings.NewReplacer(`"name":"One"`, `"name":"O\u001b]11;red\u0007ne"`, "https://example.com", "javascript:x").Replace(string(before))
	d = fresh()
	os.WriteFile(d.file(), []byte(edited), 0o600)
	got, _, err := d.Load()
	if err != nil || strings.ContainsAny(got[0].Name, "\x1b\x07") || got[1].SourceURL != "" {
		t.Errorf("%v %+v", err, got)
	}
}

var origWrite = writeFile

func TestDrop(t *testing.T) {
	c := New(File{Themes: []theme.Theme{{ID: "a", Name: "A"}}})
	c.Add([]theme.Theme{{ID: "b", Name: "B", Origin: theme.Downloaded}})
	c.Drop("a")
	c.Drop("b")
	c.Drop("none")
	if got := c.All(); len(got) != 1 || got[0].ID != "a" {
		t.Errorf("%v", got)
	}
}

// It needs the copy that "make catalog" leaves behind.
func TestRealArchive(t *testing.T) {
	archive, err := os.ReadFile("../../.cache/catalog/ghostty-themes.tgz")
	if err != nil {
		t.Skip("not tested: there's no cached copy of the collection")
	}
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	d, err := NewDownloader(filepath.Join(t.TempDir(), "downloads"), c)
	if err != nil {
		t.Fatal(err)
	}
	serve(t, d, func(w http.ResponseWriter, _ *http.Request) { w.Write(archive) })
	got, err := d.Fetch(context.Background())
	if err != nil || len(got) != len(c.others) {
		t.Fatalf("%v, %d of %d", err, len(got), len(c.others))
	}
	n := len(c.All())
	c.Add(got)
	if len(c.All()) != n+len(got) {
		t.Errorf("%d themes in all", len(c.All()))
	}
	for _, x := range c.All() {
		if c.IsNonfree(x.Name) || x.License == "" {
			t.Errorf("%s: %q", x.Name, x.License)
		}
	}
}
