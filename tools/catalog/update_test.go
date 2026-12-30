package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/d-daemon/hexrex/internal/catalog"
)

func TestUpdate(t *testing.T) {
	const tag, commit = "release-20270101-000000-abcdef0", "abcdef0123abcdef0123abcdef0123abcdef0123"
	p := newProject(t)
	before, _ := p.mustBuild()
	ps := newPaths(p.root)
	pins, _ := os.ReadFile(ps.upstream)

	p.add("Arrives", "MIT", "https://github.com/a/b", 1)
	pages := map[string]string{
		"/api/repos/" + upstreamRepo + "/releases/latest":                        `{"tag_name":"` + tag + `"}`,
		"/api/repos/" + upstreamRepo + "/commits/" + tag:                         `{"sha":"` + commit + `"}`,
		"/web/" + upstreamRepo + "/releases/download/" + tag + "/" + archiveName: string(archive(t, p.entries)),
		"/raw/" + upstreamRepo + "/" + commit + "/" + licensesName:               p.licenses,
		"/raw/" + upstreamRepo + "/" + commit + "/" + creditsName:                p.credits,
	}
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := pages[r.URL.Path]
		if !ok {
			w.WriteHeader(404)
		}
		w.Write([]byte(body))
	}))
	defer s.Close()
	at := sites{s.URL + "/api", s.URL + "/raw", s.URL + "/web"}
	run := func() (string, error) {
		var out bytes.Buffer
		err := update(ps, at, s.Client().Transport, &out)
		return out.String(), err
	}

	for page := range pages {
		for _, bad := range []string{"", "\x00"} {
			good := pages[page]
			if bad == "" {
				delete(pages, page)
			} else if strings.HasPrefix(page, "/raw") {
				continue // any text is a possible file here; the build checks it
			} else {
				pages[page] = `{"tag_name":"v1; rm -rf /","sha":"HEAD"}`
			}
			if _, err := run(); err == nil {
				t.Errorf("no error with a bad %s", page)
			}
			pages[page] = good
			if now, _ := os.ReadFile(ps.upstream); !bytes.Equal(now, pins) {
				t.Fatalf("a failed update moved the pins (%s)", page)
			}
		}
	}

	if out, err := run(); err != nil || !strings.Contains(out, tag) {
		t.Fatalf("%q, %v", out, err)
	}
	var report, changes bytes.Buffer
	if err := build(ps, &report, nil); err != nil {
		t.Fatal(err)
	}
	if err := check(ps); err != nil {
		t.Error(err)
	}
	after := p.read(ps)
	if diff(before, after, nil, &changes) || !strings.Contains(changes.String(), "## Added (1)\n\n- `Arrives` (`MIT`)") {
		t.Errorf("report:\n%s", changes.String())
	}
	if out, err := run(); err != nil || !strings.Contains(out, "Already") {
		t.Errorf("again: %q, %v", out, err)
	}
}

func TestReportIsPlainText(t *testing.T) {
	p := newProject(t)
	before, _ := p.mustBuild()
	after := before
	after.Others = append(after.Others, catalog.Other{ID: "x", Name: "@everyone `x` [a](http://b)\n## Hi #1", License: "`@me`"})
	var out bytes.Buffer
	diff(before, after, nil, &out)
	if want := "- `@everyone 'x' [a](http://b) ## Hi #1` (`'@me'`)\n"; !strings.Contains(out.String(), want) {
		t.Errorf("got\n%s", out.String())
	}
}
