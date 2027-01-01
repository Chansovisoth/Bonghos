// Package download implements the SSRF-protected server-side archive
// downloader. The Linux host performs the download; the browser only creates
// the operation and monitors progress.
package download

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/host"
)

var (
	ErrScheme         = errors.New("only https:// URLs are allowed (http:// requires an explicit Owner setting)")
	ErrPort           = errors.New("only the standard port for the URL scheme is allowed")
	ErrCredentials    = errors.New("URLs with embedded usernames or passwords are rejected")
	ErrBlockedAddr    = errors.New("destination address is blocked (private, loopback, link-local or metadata range)")
	ErrTooManyHops    = errors.New("too many redirects")
	ErrTooLarge       = errors.New("download exceeds the maximum archive size")
	ErrDiskSpace      = errors.New("not enough free disk space for this download")
	ErrHostNotAllowed = errors.New("host is not on the trusted download allowlist")
	ErrStalled        = errors.New("download stalled: no data received within the idle timeout")
)

// Options configures one download.
type Options struct {
	AllowInsecureHTTP bool
	TrustedHosts      []string // empty = any public host
	MaxBytes          int64
	FreeSpaceReserve  int64 // bytes to keep free on the target filesystem
	ConnectTimeout    time.Duration
	HeaderTimeout     time.Duration
	IdleTimeout       time.Duration
	TotalTimeout      time.Duration
	MaxRedirects      int
	WaitForTransfer   func(context.Context) error
}

func DefaultOptions() Options {
	return Options{
		MaxBytes:         64 << 30,
		FreeSpaceReserve: 1 << 30,
		ConnectTimeout:   15 * time.Second,
		HeaderTimeout:    30 * time.Second,
		IdleTimeout:      60 * time.Second,
		TotalTimeout:     6 * time.Hour,
		MaxRedirects:     5,
	}
}

// ValidateURL performs the static checks (scheme, credentials, allowlist).
func ValidateURL(raw string, o Options) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !o.AllowInsecureHTTP {
			return nil, ErrScheme
		}
	case "file", "ftp", "ssh", "data", "javascript", "gopher":
		return nil, fmt.Errorf("%w (scheme %q rejected)", ErrScheme, u.Scheme)
	default:
		return nil, fmt.Errorf("%w (scheme %q rejected)", ErrScheme, u.Scheme)
	}
	if u.User != nil {
		return nil, ErrCredentials
	}
	if u.Hostname() == "" {
		return nil, errors.New("URL has no host")
	}
	if port := u.Port(); port != "" && (u.Scheme == "https" && port != "443" || u.Scheme == "http" && port != "80") {
		return nil, ErrPort
	}
	if literal, err := netip.ParseAddr(u.Hostname()); err == nil && !allowedPublicAddr(literal) {
		return nil, ErrBlockedAddr
	}
	if len(o.TrustedHosts) > 0 {
		ok := false
		for _, h := range o.TrustedHosts {
			if strings.EqualFold(h, u.Hostname()) ||
				strings.HasSuffix(strings.ToLower(u.Hostname()), "."+strings.ToLower(h)) {
				ok = true
				break
			}
		}
		if !ok {
			return nil, ErrHostNotAllowed
		}
	}
	return u, nil
}

// Special-purpose blocks are unsuitable for downloads, even when an OS
// classifies their addresses as global unicast. Reject translation and
// tunneling prefixes as a whole.
var blockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/96"), netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"), netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("3fff::/20"),
}

func allowedPublicAddr(ip netip.Addr) bool {
	if !ip.IsValid() || ip.Zone() != "" {
		return false
	}
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, prefix := range blockedPrefixes {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

func blockedIP(ip net.IP) bool {
	addr, ok := netip.AddrFromSlice(ip)
	return !ok || !allowedPublicAddr(addr)
}

// safeDialer resolves and vets the destination address at connect time.
// This closes DNS-rebinding gaps: the checked IP is the connected IP.
func safeDialer(o Options) *net.Dialer {
	return &net.Dialer{
		Timeout: o.ConnectTimeout,
		Control: func(network, address string, c syscall.RawConn) error {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			if port != "80" && port != "443" {
				return ErrPort
			}
			ip := net.ParseIP(host)
			if blockedIP(ip) {
				return ErrBlockedAddr
			}
			return nil
		},
	}
}

// client builds an HTTP client that revalidates every redirect hop.
func client(o Options) *http.Client {
	transport := &http.Transport{
		DialContext:           safeDialer(o).DialContext,
		ResponseHeaderTimeout: o.HeaderTimeout,
		IdleConnTimeout:       o.IdleTimeout,
		DisableCompression:    true,
		Proxy:                 nil, // never use environment proxies for pack downloads
	}
	return &http.Client{
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= o.MaxRedirects {
				return ErrTooManyHops
			}
			if _, err := ValidateURL(req.URL.String(), o); err != nil {
				return err
			}
			// never forward Authorization to a different host
			if len(via) > 0 && req.URL.Host != via[0].URL.Host {
				req.Header.Del("Authorization")
				req.Header.Del("Cookie")
			}
			return nil
		},
	}
}

// Result describes a completed download.
type Result struct {
	Path          string
	Bytes         int64
	FinalHost     string
	ContentLength int64 // -1 when the source did not provide a total size
}

// RedactURL removes sensitive query parameters for logging.
func RedactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "(unparseable url)"
	}
	q := u.Query()
	for k := range q {
		lk := strings.ToLower(k)
		if strings.Contains(lk, "token") || strings.Contains(lk, "key") ||
			strings.Contains(lk, "secret") || strings.Contains(lk, "sig") ||
			strings.Contains(lk, "auth") || strings.Contains(lk, "password") {
			q.Set(k, "REDACTED")
		}
	}
	u.RawQuery = q.Encode()
	u.User = nil
	return u.String()
}

type controlledReader struct {
	ctx  context.Context
	body io.Reader
	wait func(context.Context) error
}

// ControlledReader waits before reading and before handing over a chunk that
// arrived while a pause request was in flight.
func ControlledReader(ctx context.Context, body io.Reader, wait func(context.Context) error) io.Reader {
	if wait == nil {
		return body
	}
	return controlledReader{ctx: ctx, body: body, wait: wait}
}

func (r controlledReader) Read(buffer []byte) (int, error) {
	if err := r.wait(r.ctx); err != nil {
		return 0, err
	}
	n, err := r.body.Read(buffer)
	if n > 0 {
		if waitErr := r.wait(r.ctx); waitErr != nil {
			return 0, waitErr
		}
	}
	return n, err
}

type stallReader struct {
	ctx     context.Context
	cancel  context.CancelFunc
	body    io.Reader
	timeout time.Duration
}

// StallReader fails a read that makes no progress for timeout and
// cancels ctx so the transport aborts. The timer only runs while the
// underlying body read is in flight: a caller pause wait outside this
// reader (ControlledReader) is intentional and never counts as a
// stall. timeout <= 0 disables the check.
func StallReader(ctx context.Context, cancel context.CancelFunc, body io.Reader, timeout time.Duration) io.Reader {
	if timeout <= 0 || cancel == nil {
		return body
	}
	return &stallReader{ctx: ctx, cancel: cancel, body: body, timeout: timeout}
}

func (r *stallReader) Read(buffer []byte) (int, error) {
	stalled := make(chan struct{}, 1)
	timer := time.AfterFunc(r.timeout, func() {
		stalled <- struct{}{}
		r.cancel()
	})
	n, err := r.body.Read(buffer)
	if !timer.Stop() {
		// The timer fired: this read stalled (or raced the deadline
		// with data). Data already read is kept; the next read fails.
		select {
		case <-stalled:
		default:
		}
		if n == 0 {
			return 0, ErrStalled
		}
		return n, nil
	}
	return n, err
}

// Fetch streams the URL to destDir/download.partial then renames it to
// download.complete. progress receives (downloaded, total|-1).
func Fetch(ctx context.Context, rawURL, destDir string, o Options,
	progress func(done, total int64)) (*Result, error) {

	u, err := ValidateURL(rawURL, o)
	if err != nil {
		return nil, err
	}
	var cancel context.CancelFunc
	if o.TotalTimeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, o.TotalTimeout)
	} else {
		ctx, cancel = context.WithCancel(ctx)
	}
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Bonghos/1.0 (+https://github.com/Chansovisoth/Bonghos)")

	resp, err := client(o).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("remote returned %s", resp.Status)
	}

	total := resp.ContentLength // may be -1
	if total > 0 && o.MaxBytes > 0 && total > o.MaxBytes {
		return nil, ErrTooLarge
	}
	if err := checkSpace(destDir, total, o); err != nil {
		return nil, err
	}

	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return nil, err
	}
	partial := filepath.Join(destDir, "download.partial")
	f, err := os.OpenFile(partial, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	_ = f.Chmod(0o600)

	var done int64
	// IdleTimeout is a body-progress deadline, not just a pooled
	// connection timeout: a stalled body fails here instead of
	// holding its import slot until TotalTimeout. The pause wait
	// sits outside the stall reader, so pausing never trips it.
	reader := ControlledReader(ctx, StallReader(ctx, cancel, resp.Body, o.IdleTimeout), o.WaitForTransfer)
	if progress != nil {
		progress(0, total)
	}
	buf := make([]byte, 1<<20)
	lastSpaceCheck := time.Now()
	for {
		select {
		case <-ctx.Done():
			f.Close()
			os.Remove(partial)
			return nil, ctx.Err()
		default:
		}
		n, rerr := reader.Read(buf)
		if n > 0 {
			if o.MaxBytes > 0 && done+int64(n) > o.MaxBytes {
				f.Close()
				os.Remove(partial)
				return nil, ErrTooLarge
			}
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				os.Remove(partial)
				return nil, werr
			}
			done += int64(n)
			if progress != nil {
				progress(done, total)
			}
			if time.Since(lastSpaceCheck) > 10*time.Second {
				lastSpaceCheck = time.Now()
				if err := checkSpace(destDir, 0, o); err != nil {
					f.Close()
					os.Remove(partial)
					return nil, err
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			os.Remove(partial)
			return nil, rerr
		}
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	if total > 0 && done != total {
		os.Remove(partial)
		return nil, fmt.Errorf("incomplete download: got %d of %d bytes", done, total)
	}
	final := filepath.Join(destDir, "download.complete")
	if err := os.Rename(partial, final); err != nil {
		return nil, err
	}
	if progress != nil {
		progress(done, total)
	}
	finalHost := u.Hostname()
	if resp.Request != nil && resp.Request.URL != nil {
		finalHost = resp.Request.URL.Hostname()
	}
	return &Result{Path: final, Bytes: done, FinalHost: finalHost, ContentLength: total}, nil
}

func checkSpace(dir string, incoming int64, o Options) error {
	_, free, err := host.Disk(dir)
	if err != nil {
		return nil // cannot determine; do not block
	}

	need := o.FreeSpaceReserve
	if incoming > 0 {
		need += incoming
	}
	if free < need {
		return ErrDiskSpace
	}
	return nil
}
