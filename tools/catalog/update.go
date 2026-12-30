package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
)

const (
	upstreamRepo = "mbadolato/iTerm2-Color-Schemes"
)

// sites are the three addresses GitHub serves things from.
type sites struct{ api, raw, web string }

var github = sites{"https://api.github.com", "https://raw.githubusercontent.com", "https://github.com"}

var (
	releaseName = regexp.MustCompile(`^release-[0-9]{8}-[0-9]{6}-[0-9a-f]{7,40}$`)
	commitHash  = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// update points data/upstream.json at the newest upstream release. The new
// checksums only pin what was downloaded. They don't show that it's safe, so
// a person has to review the result.
func update(ps paths, at sites, transport http.RoundTripper, out io.Writer) error {
	var old upstream
	if err := readJSON(ps.upstream, &old); err != nil {
		return err
	}
	ask := func(path string, v any) error {
		b, err := get(transport, at.api+"/repos/"+upstreamRepo+path)
		if err != nil {
			return err
		}
		return json.Unmarshal(b, v)
	}
	var release struct {
		Tag string `json:"tag_name"`
	}
	if err := ask("/releases/latest", &release); err != nil {
		return fmt.Errorf("finding the newest release: %w", err)
	}
	if !releaseName.MatchString(release.Tag) {
		return fmt.Errorf("the newest release has an unexpected name: %.80q", release.Tag)
	}
	if release.Tag == old.Release {
		fmt.Fprintln(out, "Already at the newest release.")
		return nil
	}
	var commit struct {
		SHA string `json:"sha"`
	}
	if err := ask("/commits/"+release.Tag, &commit); err != nil {
		return fmt.Errorf("finding its commit: %w", err)
	}
	if !commitHash.MatchString(commit.SHA) {
		return fmt.Errorf("its commit has an unexpected name: %.80q", commit.SHA)
	}
	raw := at.raw + "/" + upstreamRepo + "/" + commit.SHA + "/"
	next := upstream{Version: old.Version, Release: release.Tag,
		ArchiveURL:  at.web + "/" + upstreamRepo + "/releases/download/" + release.Tag + "/" + archiveName,
		LicensesURL: raw + licensesName, CreditsURL: raw + creditsName}
	files := map[string][]byte{}
	for _, f := range next.files() {
		b, err := get(transport, f.url)
		if err != nil {
			return fmt.Errorf("%s: %w", f.name, err)
		}
		files[ps.cached(f.name)] = b
	}
	if _, err := readArchive(files[ps.cached(archiveName)]); err != nil {
		return err
	}
	next.ArchiveSize = int64(len(files[ps.cached(archiveName)]))
	next.ArchiveSHA256 = checksum(files[ps.cached(archiveName)])
	next.LicensesSHA256 = checksum(files[ps.cached(licensesName)])
	next.CreditsSHA256 = checksum(files[ps.cached(creditsName)])
	b, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	files[ps.upstream] = append(b, '\n')
	if err := writeAll(files); err != nil {
		return err
	}
	fmt.Fprintf(out, "Moved from %s to %s. Now run the build command.\n", old.Release, next.Release)
	return nil
}
