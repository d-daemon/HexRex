package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/d-daemon/hexrex/internal/theme"
)

const (
	downloadLimit = 60 * time.Second
	maxRedirects  = 5
)

var (
	ErrUnreachable = errors.New("couldn't reach GitHub")
	ErrGone        = errors.New("this download is no longer available")
	ErrMismatch    = errors.New("the file didn't match what HexRex expects")
	ErrContents    = errors.New("the download had unexpected contents")
	ErrSaving      = errors.New("couldn't save the themes")
)

type Offer struct {
	URL    string
	Bytes  int64
	Themes int
	Dir    string
}

type Downloader struct {
	dir     string
	source  Source
	index   map[string]Other
	nonfree func(string) bool
	builtin map[string]bool
	limits  limits

	transport http.RoundTripper
	timeout   time.Duration

	mu sync.Mutex
}

func NewDownloader(dir string, c *Catalog) (*Downloader, error) {
	s := c.source
	if s.ArchiveURL == "" || len(s.ArchiveSHA256) != 64 || s.ArchiveSize <= 0 {
		return nil, errors.New("this build of HexRex has no download")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// Without this, Go may unpack the body itself, and the checksum would
	// never match.
	transport.DisableCompression = true
	d := &Downloader{dir: dir, source: s, index: map[string]Other{}, nonfree: c.IsNonfree, builtin: map[string]bool{},
		limits: defaultLimits, transport: transport, timeout: downloadLimit}
	for _, o := range c.others {
		if !c.IsNonfree(o.Name) {
			d.index[o.File] = o
		}
	}
	for _, t := range c.themes {
		if t.Origin == theme.Builtin {
			d.builtin[t.ID] = true
		}
	}
	return d, nil
}

func (d *Downloader) Offer() Offer {
	return Offer{URL: d.source.ArchiveURL, Bytes: d.source.ArchiveSize, Themes: len(d.index), Dir: d.dir}
}

func (d *Downloader) Fetch(ctx context.Context) ([]theme.Theme, error) {
	archive, err := d.get(ctx)
	if err != nil {
		return nil, err
	}
	themes, err := d.unpack(archive)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrContents, err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.save(stored{SHA256: d.source.ArchiveSHA256, themes: themes}); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSaving, err)
	}
	return themes, nil
}

func (d *Downloader) get(ctx context.Context) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.source.ArchiveURL, nil)
	if err != nil {
		return nil, err
	}
	if req.URL.Scheme != "https" {
		return nil, fmt.Errorf("%w: the address isn't HTTPS", ErrUnreachable)
	}
	req.Header.Set("User-Agent", "hexrex") // nothing about the user
	client := http.Client{Transport: d.transport, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		r.Header.Del("Referer")
		if r.URL.Scheme != "https" {
			return errors.New("it redirects to an address that isn't HTTPS")
		}
		if len(via) > maxRedirects {
			return errors.New("too many redirects")
		}
		return nil
	}}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusGone:
		return nil, ErrGone
	default:
		return nil, fmt.Errorf("%w: status %d", ErrUnreachable, resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, d.source.ArchiveSize+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	if int64(len(b)) != d.source.ArchiveSize {
		return nil, fmt.Errorf("%w: wrong size", ErrMismatch)
	}
	if sum := sha256.Sum256(b); hex.EncodeToString(sum[:]) != d.source.ArchiveSHA256 {
		return nil, fmt.Errorf("%w: wrong checksum", ErrMismatch)
	}
	return b, nil
}
