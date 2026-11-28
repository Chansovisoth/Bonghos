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
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var (
	ErrScheme         = errors.New("only https:// URLs are allowed (http:// requires an explicit Owner setting)")
	ErrCredentials    = errors.New("URLs with embedded usernames or passwords are rejected")
	ErrBlockedAddr    = errors.New("destination address is blocked (private, loopback, link-local or metadata range)")
	ErrTooManyHops    = errors.New("too many redirects")
	ErrTooLarge       = errors.New("download exceeds the maximum archive size")
	ErrDiskSpace      = errors.New("not enough free disk space for this download")
	ErrHostNotAllowed = errors.New("host is not on the trusted download allowlist")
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
	OnRetry           func() // called before retry backoff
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

// blockedIP reports whether an address must never be contacted.
func blockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	// Cloud metadata endpoints and other special ranges.
	blocked := []string{
		"169.254.0.0/16", // link-local incl. 169.254.169.254 metadata
		"100.64.0.0/10",  // CGNAT
		"192.0.0.0/24",   // IETF protocol assignments
		"198.18.0.0/15",  // benchmarking
		"0.0.0.0/8",
		"fd00::/8", "fc00::/7", // unique local
		"::1/128",
	}
	for _, cidr := range blocked {
		if _, n, err := net.ParseCIDR(cidr); err == nil && n.Contains(ip) {
			return true
		}
	}
	return false
}

// safeDialer resolves and vets the destination address at connect time.
// This closes DNS-rebinding gaps: the checked IP is the connected IP.
func safeDialer(o Options) *net.Dialer {
	return &net.Dialer{
		Timeout: o.ConnectTimeout,
		Control: func(network, address string, c syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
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
			// A range validator is only valid for the resource that issued it.
			req.Header.Del("Range")
			req.Header.Del("If-Range")
			req.Header.Del("Referer")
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

// Fetch streams an archive to a temporary file, retrying transient failures.
// Only a validated byte range for the same representation is appended.
func Fetch(ctx context.Context, rawURL, destDir string, o Options,
	progress func(done, total int64)) (*Result, error) {

	c := client(o)
	defer c.CloseIdleConnections()
	return fetch(ctx, rawURL, destDir, o, progress, c, time.Second)
}

type transfer struct {
	offset, total int64
	finalURL      string
	etag          string
}

func (t transfer) canResume() bool {
	return t.offset > 0 && (t.total < 0 || t.offset < t.total) && strongETag(t.etag)
}

func strongETag(tag string) bool {
	return len(tag) >= 2 && tag[0] == '"' && tag[len(tag)-1] == '"' &&
		!strings.Contains(tag[1:len(tag)-1], "\"")
}

func fetch(ctx context.Context, rawURL, destDir string, o Options, progress func(int64, int64),
	c *http.Client, retryDelay time.Duration) (*Result, error) {
	u, err := ValidateURL(rawURL, o)
	if err != nil {
		return nil, err
	}
	if o.TotalTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, o.TotalTimeout)
		defer cancel()
	}
	if err := os.MkdirAll(destDir, 0o700); err != nil {
		return nil, err
	}
	partial := filepath.Join(destDir, "download.partial")
	f, err := os.OpenFile(partial, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	defer os.Remove(partial)
	defer f.Close()

	const maxAttempts = 6
	state := transfer{total: -1}
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		retry, err := fetchAttempt(ctx, c, u.String(), f, &state, o, progress)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err == nil {
			if err := f.Sync(); err != nil {
				return nil, err
			}
			if err := f.Close(); err != nil {
				return nil, err
			}
			final := filepath.Join(destDir, "download.complete")
			if err := os.Rename(partial, final); err != nil {
				return nil, err
			}
			finalURL, _ := url.Parse(state.finalURL)
			return &Result{Path: final, Bytes: state.offset, FinalHost: finalURL.Hostname(), ContentLength: state.total}, nil
		}
		if !retry {
			return nil, err
		}
		if attempt == maxAttempts-1 {
			return nil, fmt.Errorf("download did not complete after %d attempts: %w", maxAttempts, err)
		}
		if o.OnRetry != nil {
			o.OnRetry()
		}
		timer := time.NewTimer(retryDelay << attempt)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	panic("unreachable")
}

func fetchAttempt(ctx context.Context, c *http.Client, source string, f *os.File, state *transfer,
	o Options, progress func(int64, int64)) (retry bool, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	target := source
	resuming := state.canResume()
	if resuming {
		// Validators belong to the final URL, including its query string.
		target = state.finalURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return false, errors.New("could not create download request")
	}
	req.Header.Set("User-Agent", "Bonghos/1.0 (+https://github.com/Chansovisoth/Bonghos)")
	req.Header.Set("Accept-Encoding", "identity")
	if resuming {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", state.offset))
		req.Header.Set("If-Range", state.etag)
	}
	resp, err := c.Do(req)
	if err != nil {
		// http.Client errors include the full URL, which may contain a signature.
		var wrapped *url.Error
		if errors.As(err, &wrapped) {
			err = wrapped.Err
		}
		for _, policy := range []error{ErrScheme, ErrCredentials, ErrBlockedAddr, ErrTooManyHops, ErrHostNotAllowed} {
			if errors.Is(err, policy) {
				return false, policy
			}
		}
		var network net.Error
		retry := errors.As(err, &network) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
		return retry, errors.New("could not connect to download source")
	}
	defer resp.Body.Close()

	finalURL := req.URL.String()
	if resp.Request != nil {
		finalURL = resp.Request.URL.String()
	}
	encoding := resp.Header.Get("Content-Encoding")
	identity := encoding == "" || strings.EqualFold(encoding, "identity")
	switch resp.StatusCode {
	case http.StatusOK:
		if !identity || resp.Header.Get("Content-Range") != "" {
			return false, errors.New("download source returned an unexpected archive representation")
		}
		if state.offset != 0 {
			if err := f.Truncate(0); err != nil {
				return false, err
			}
			if _, err := f.Seek(0, io.SeekStart); err != nil {
				return false, err
			}
		}
		*state = transfer{total: resp.ContentLength, finalURL: finalURL, etag: resp.Header.Get("ETag")}
	case http.StatusPartialContent:
		if !resuming {
			return false, errors.New("download source sent an unsolicited partial archive")
		}
		total, valid := resumeTotal(resp.Header.Get("Content-Range"), resp.ContentLength, *state)
		if !valid || !identity || finalURL != state.finalURL || resp.Header.Get("ETag") != state.etag {
			state.etag = "" // The next request restarts from the original URL.
			return true, errors.New("download source returned an invalid resume response")
		}
		state.total = total
	default:
		statusErr := fmt.Errorf("remote download returned HTTP %d", resp.StatusCode)
		switch resp.StatusCode {
		case http.StatusRequestTimeout, http.StatusTooManyRequests, http.StatusInternalServerError,
			http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			return true, statusErr
		case http.StatusRequestedRangeNotSatisfiable, http.StatusPreconditionFailed, http.StatusForbidden, http.StatusNotFound:
			if resuming {
				state.etag = ""
				return true, statusErr
			}
		}
		return false, statusErr
	}
	if o.MaxBytes > 0 && state.total > o.MaxBytes {
		return false, ErrTooLarge
	}
	if err := checkSpace(filepath.Dir(f.Name()), state.total-state.offset, o); err != nil {
		return false, err
	}
	if progress != nil {
		progress(state.offset, state.total)
	}
	return copyResponse(resp.Body, f, state, o, progress, cancel)
}

// resumeTotal accepts only a range covering the entire requested suffix.
func resumeTotal(header string, length int64, state transfer) (int64, bool) {
	rangeSpec, ok := strings.CutPrefix(header, "bytes ")
	if !ok {
		return 0, false
	}
	span, size, ok := strings.Cut(rangeSpec, "/")
	start, end, split := strings.Cut(span, "-")
	nStart, startErr := strconv.ParseInt(start, 10, 64)
	nEnd, endErr := strconv.ParseInt(end, 10, 64)
	total, totalErr := strconv.ParseInt(size, 10, 64)
	valid := ok && split && startErr == nil && endErr == nil && totalErr == nil &&
		nStart == state.offset && total > nStart && nEnd == total-1 &&
		(state.total < 0 || state.total == total) && (length < 0 || length == total-nStart)
	return total, valid
}

func copyResponse(body io.Reader, f *os.File, state *transfer, o Options, progress func(int64, int64),
	cancel context.CancelFunc) (retry bool, err error) {
	buf := make([]byte, 1<<20)
	lastSpaceCheck := time.Now()
	for {
		var idle *time.Timer
		if o.IdleTimeout > 0 {
			idle = time.AfterFunc(o.IdleTimeout, cancel)
		}
		n, readErr := body.Read(buf)
		if idle != nil {
			idle.Stop()
		}
		if n > 0 {
			if o.MaxBytes > 0 && int64(n) > o.MaxBytes-state.offset {
				return false, ErrTooLarge
			}
			if state.total >= 0 && int64(n) > state.total-state.offset {
				return false, errors.New("download exceeded the declared response size")
			}
			if _, err := f.Write(buf[:n]); err != nil {
				return false, err
			}
			state.offset += int64(n)
			if progress != nil {
				progress(state.offset, state.total)
			}
			if time.Since(lastSpaceCheck) > 10*time.Second {
				lastSpaceCheck = time.Now()
				if err := checkSpace(filepath.Dir(f.Name()), 0, o); err != nil {
					return false, err
				}
			}
		}
		if readErr == io.EOF && (state.total < 0 || state.offset == state.total) {
			return false, nil
		}
		if readErr != nil {
			return true, errors.New("download stream ended early")
		}
	}
}

func checkSpace(dir string, incoming int64, o Options) error {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return nil // cannot determine; do not block
	}
	free := int64(st.Bavail) * st.Bsize
	if free < o.FreeSpaceReserve || incoming > free-o.FreeSpaceReserve {
		return ErrDiskSpace
	}
	return nil
}
