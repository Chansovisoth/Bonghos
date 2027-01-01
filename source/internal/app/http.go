package app

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/netip"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Chansovisoth/Bonghos/internal/auth"
	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/operations"
)

const (
	sessionCookie = "bonghos_session"
	csrfCookie    = "bonghos_csrf"
	csrfHeader    = "X-Bonghos-CSRF"
)

type ctxKey int

const ctxUser ctxKey = 1

// currentUser returns the authenticated user attached by requireAuth.
func currentUser(r *http.Request) *auth.User {
	u, _ := r.Context().Value(ctxUser).(*auth.User)
	return u
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

// readJSON decodes exactly one JSON value from the whole body. The
// limit covers the entire body (trailing padding counts), a second
// value after the first is rejected, and duplicate object keys at
// any depth are rejected instead of silently keeping the last one:
// a request the panel half-understands must not be acted on.
func readJSON(r *http.Request, v any, maxBytes int64) error {
	if maxBytes <= 0 {
		maxBytes = 1 << 20
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
	if err != nil {
		return err
	}
	if int64(len(body)) > maxBytes {
		return errors.New("request body too large")
	}
	return decodeJSONBytes(body, v)
}

// decodeJSONBytes is readJSON for an already-buffered body (for
// example a multipart settings part): same strictness.
func decodeJSONBytes(body []byte, v any) error {
	if err := rejectDuplicateJSONKeys(body); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	// Nothing but whitespace may follow the single value.
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return errors.New("request body must contain a single JSON value")
		}
		return err
	}
	return nil
}

func rejectDuplicateJSONKeys(body []byte) error {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	err := scanJSONValue(dec)
	if err == io.EOF && len(bytes.TrimSpace(body)) > 0 {
		// Unfinished value: must not read as an empty body to
		// start/restart, which accept EOF as unconfirmed.
		return io.ErrUnexpectedEOF
	}
	return err
}

// foldJSONKey canonicalizes a key the way encoding/json binds
// struct fields: Unicode simple folding, not just lowercasing.
func foldJSONKey(key string) string {
	return strings.Map(func(r rune) rune {
		min := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			if f < min {
				min = f
			}
		}
		return min
	}, key)
}

func scanJSONValue(dec *json.Decoder) error {
	token, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil // scalar
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for dec.More() {
			keyToken, err := dec.Token()
			if err != nil {
				return err
			}
			key, _ := keyToken.(string)
			// Go binds struct fields case-insensitively, so
			// "confirm_admission" and "Confirm_Admission" are
			// the same field with conflicting values.
			folded := foldJSONKey(key)
			if seen[folded] {
				return errors.New("duplicate JSON key: " + key)
			}
			seen[folded] = true
			if err := scanJSONValue(dec); err != nil {
				return err
			}
		}
		_, err := dec.Token() // closing brace
		return err
	case '[':
		for dec.More() {
			if err := scanJSONValue(dec); err != nil {
				return err
			}
		}
		_, err := dec.Token() // closing bracket
		return err
	default:
		return errors.New("unexpected JSON delimiter")
	}
}

// secureHeaders sets standard security headers and a CSP suitable for the
// embedded single-page frontend.
func (a *App) secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' data: https://cdn.discordapp.com; style-src 'self' 'unsafe-inline'; "+
				"script-src 'self' https://challenges.cloudflare.com; connect-src 'self' ws: wss: https://challenges.cloudflare.com; "+
				"frame-src https://challenges.cloudflare.com; frame-ancestors 'none'; "+
				"object-src 'none'; base-uri 'none'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}

// headAsRead normalizes HEAD to GET at the routing boundary. Go's mux
// already routes HEAD to GET handlers, but handlers that dispatch on
// r.Method saw "HEAD", fell into their write branch, and wrote with
// only the GET route's permission (and no CSRF, since HEAD is exempt).
// After this, a HEAD request is indistinguishable from the GET it was
// routed as, body included: reads never write. Multi-verb handlers
// also check their write verb explicitly as defense in depth.
func headAsRead(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Download/preview/websocket GET handlers are single-verb
		// and already safe under HEAD; preserving the verb there
		// keeps ServeContent from reading and discarding bodies
		// and keeps the websocket upgrader's GET check meaningful.
		if r.Method == http.MethodHead && !headPreservedPath(r.URL.Path) {
			r2 := r.Clone(r.Context())
			r2.Method = http.MethodGet
			r2.Body = http.NoBody
			r2.ContentLength = 0
			r = r2
		}
		next.ServeHTTP(w, r)
	})
}

func headPreservedPath(path string) bool {
	return strings.HasSuffix(path, "/ws") || strings.HasSuffix(path, ".zip") ||
		strings.Contains(path, "/download") || strings.Contains(path, "/preview") ||
		strings.HasSuffix(path, "/icon")
}

// isReadMethod reports whether the request may only read.
func isReadMethod(r *http.Request) bool {
	return r.Method == http.MethodGet || r.Method == http.MethodHead
}

// methodNotAllowed refuses a verb the handler does not register.
func methodNotAllowed(w http.ResponseWriter) {
	writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
}

// apiMethodGuard turns a wrong verb on a known API route into
// 405 + Allow. The SPA catch-all would otherwise answer 404, hiding
// that the route exists. Allowed verbs are probed from the mux
// itself, so the list can never drift from the registered routes.
// It wraps the CSRF check: a wrong verb is 405 + Allow whether or
// not the request carries a CSRF token.
func apiMethodGuard(mux *http.ServeMux, next http.Handler) http.Handler {
	verbs := []string{http.MethodGet, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
			if _, pattern := mux.Handler(r); pattern == "/" || pattern == "" {
				var allow []string
				for _, verb := range verbs {
					probe := r.Clone(r.Context())
					probe.Method = verb
					if _, p := mux.Handler(probe); p != "/" && p != "" {
						allow = append(allow, verb)
						if verb == http.MethodGet {
							allow = append(allow, http.MethodHead)
						}
					}
				}
				if len(allow) > 0 {
					w.Header().Set("Allow", strings.Join(allow, ", "))
					methodNotAllowed(w)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// bodyProgressDeadline bounds how long a request body may stall
// without progress. A stalled upload previously held its disk-work
// slot (and any server lock) until the client gave up. The deadline
// refreshes on every successful read, so a slow but progressing
// upload is never cut; only silence is. Handlers that pause reading
// intentionally do not exist on the request-body path (download
// pausing is server-side), so no pause exclusion is needed here.
const bodyStallTimeout = 60 * time.Second

type progressBody struct {
	body    io.ReadCloser
	rc      *http.ResponseController
	timeout time.Duration
}

func (b *progressBody) Read(p []byte) (int, error) {
	// Only progress refreshes the deadline (set initially by the
	// middleware): resetting it on every Read would let 0-byte
	// reads push the deadline out forever.
	n, err := b.body.Read(p)
	if err == io.EOF {
		// Body fully received: clear the deadline. Re-arming it
		// here (data and EOF in one Read) would cancel the
		// request during long post-body processing, when Go's
		// background disconnect check is watching the socket.
		_ = b.rc.SetReadDeadline(time.Time{})
	} else if n > 0 && err == nil {
		_ = b.rc.SetReadDeadline(time.Now().Add(b.timeout))
	}
	return n, err
}

func (b *progressBody) Close() error { return b.body.Close() }

func bodyProgressDeadline(timeout time.Duration, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil && r.Body != http.NoBody && r.ContentLength != 0 {
			rc := http.NewResponseController(w)
			_ = rc.SetReadDeadline(time.Now().Add(timeout))
			r2 := r.Clone(r.Context())
			r2.Body = &progressBody{body: r.Body, rc: rc, timeout: timeout}
			r = r2
			// The deadline is deliberately left in place when the
			// handler returns: clearing it would let the server's
			// drain of an unread stalled body block forever. The
			// server's IdleTimeout resets the read deadline before
			// the next keep-alive request.
		}
		next.ServeHTTP(w, r)
	})
}

// csrfProtect enforces double-submit cookie CSRF on mutating requests.
func (a *App) csrfProtect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		c, err := r.Cookie(csrfCookie)
		hdr := r.Header.Get(csrfHeader)
		session, _ := r.Cookie(sessionCookie)
		if err != nil || hdr == "" || (session != nil && !hmac.Equal([]byte(hdr), []byte(a.sessionCSRF(session.Value)))) ||
			subtle.ConstantTimeCompare([]byte(c.Value), []byte(hdr)) != 1 {
			writeErr(w, http.StatusForbidden, errors.New("CSRF verification failed"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) sessionCSRF(token string) string {
	mac := hmac.New(sha256.New, a.SecretKey)
	mac.Write([]byte("bonghos/csrf/v1\x00" + token))
	return hex.EncodeToString(mac.Sum(nil))
}
func (a *App) issueCSRF(w http.ResponseWriter, r *http.Request) string {
	if session, err := r.Cookie(sessionCookie); err == nil {
		return a.writeCSRF(w, r, a.sessionCSRF(session.Value))
	}
	if c, err := r.Cookie(csrfCookie); err == nil && len(c.Value) == 64 {
		return c.Value
	}
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return a.writeCSRF(w, r, hex.EncodeToString(b))
}
func (a *App) writeCSRF(w http.ResponseWriter, r *http.Request, tok string) string {
	http.SetCookie(w, &http.Cookie{
		Name: csrfCookie, Value: tok, Path: "/",
		SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil || a.publicRequest(r),
	})
	return tok
}

// requireAuth validates the session cookie and attaches the user.
func (a *App) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, err := a.sessionUser(r)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, errors.New("authentication required"))
			return
		}
		ctx := context.WithValue(r.Context(), ctxUser, u)
		next(w, r.WithContext(ctx))
	}
}

func (a *App) sessionUser(r *http.Request) (*auth.User, error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return nil, errors.New("no session")
	}
	return a.Auth.ValidateSession(c.Value)
}

// requirePerm layers a granular permission check over requireAuth.
func (a *App) requirePerm(p authorization.Permission, next http.HandlerFunc) http.HandlerFunc {
	return a.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		if u == nil || !a.hasPermission(u.Role, p) {
			writeErr(w, http.StatusForbidden, errors.New("permission denied"))
			return
		}
		next(w, r)
	})
}

func (a *App) setSessionCookie(w http.ResponseWriter, r *http.Request, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/",
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
		Secure: r.TLS != nil || a.publicRequest(r), Expires: expires,
	})
}

func (a *App) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/",
		HttpOnly: true, MaxAge: -1, Secure: r.TLS != nil || a.publicRequest(r), SameSite: http.SameSiteStrictMode,
	})
}

// spaHandler serves the embedded frontend, falling back to index.html for
// client-side routes.
func (a *App) spaHandler() http.Handler {
	if a.WebFS == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
				writeErr(w, http.StatusNotFound, errors.New("not found"))
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<!doctype html><title>Bonghos</title><p>Frontend not embedded in this build. API is available under /api.</p>"))
		})
	}
	fileServer := http.FileServer(http.FS(a.WebFS))
	index := versionedIndex(a.WebFS)
	var gzipMu sync.Mutex
	gzipCache := map[string][]byte{}
	// Content versions are computed once per asset; the embedded FS
	// never changes for the life of the process.
	var versionMu sync.Mutex
	versionCache := map[string]string{}
	assetVersion := func(p string, data []byte) string {
		versionMu.Lock()
		defer versionMu.Unlock()
		if v, ok := versionCache[p]; ok {
			return v
		}
		if data == nil {
			var err error
			data, err = fs.ReadFile(a.WebFS, p)
			if err != nil {
				return ""
			}
		}
		v := contentVersion(data)
		versionCache[p] = v
		return v
	}
	// Only a URL whose version matches the served content may cache
	// immutably. An old page asking for its old hash after an update
	// gets the new file, but no-cache, so it cannot poison that URL.
	immutable := func(r *http.Request, p string, data []byte) bool {
		v := r.URL.Query().Get("v")
		return v != "" && v == assetVersion(p, data)
	}
	serveAsset := func(w http.ResponseWriter, r *http.Request, p string) bool {
		ext := strings.ToLower(filepath.Ext(p))
		switch ext {
		case ".js", ".css", ".json", ".html", ".svg", ".txt":
		default:
			return false
		}
		data, err := fs.ReadFile(a.WebFS, p)
		if err != nil {
			return false
		}
		// Content-hashed URLs never change, so they may cache forever,
		// but only when the hash matches what is actually served.
		// Unversioned or stale-hashed assets and the index stay
		// no-cache, so an update is picked up immediately even behind
		// a rewriting CDN.
		if immutable(r, p, data) {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		w.Header().Set("Content-Type", mime.TypeByExtension(ext))
		w.Header().Add("Vary", "Accept-Encoding")
		if acceptsGzip(r.Header.Get("Accept-Encoding")) && len(data) > 1024 {
			gzipMu.Lock()
			gz, ok := gzipCache[p]
			if !ok {
				var buf bytes.Buffer
				zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
				_, _ = zw.Write(data)
				_ = zw.Close()
				gz = buf.Bytes()
				gzipCache[p] = gz
			}
			gzipMu.Unlock()
			w.Header().Set("Content-Encoding", "gzip")
			w.Header().Set("Content-Length", strconv.Itoa(len(gz)))
			_, _ = w.Write(gz)
			return true
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		_, _ = w.Write(data)
		return true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Unknown API paths are API errors, not SPA routes. Returning
		// index.html with 200 made missing endpoints look like empty
		// success to the frontend.
		if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
			writeErr(w, http.StatusNotFound, errors.New("not found"))
			return
		}
		// Embedded assets change with the binary; never let a browser
		// heuristically cache a stale UI across an update. Origin
		// no-cache alone is not enough behind a CDN that rewrites it to
		// a multi-hour max-age (Cloudflare did), so index.html references
		// assets by content hash: a new binary means new URLs.
		w.Header().Set("Cache-Control", "no-cache")
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" {
			p = "index.html"
		}
		if p == "index.html" && index != nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(index)
			return
		}
		if _, err := fs.Stat(a.WebFS, p); err != nil {
			// SPA fallback
			if index != nil {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = w.Write(index)
				return
			}
			r2 := new(http.Request)
			*r2 = *r
			r2.URL.Path = "/"
			fileServer.ServeHTTP(w, r2)
			return
		}
		if serveAsset(w, r, p) {
			return
		}
		if immutable(r, p, nil) {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		fileServer.ServeHTTP(w, r)
	})
}

type clientIPKey struct{}

func remoteIP(r *http.Request) string {
	if ip, ok := r.Context().Value(clientIPKey{}).(string); ok {
		return ip
	}
	if peer, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		return peer.Addr().Unmap().String()
	}
	return r.RemoteAddr
}

func (a *App) publicRequest(r *http.Request) bool {
	if a.Cfg == nil || a.Cfg.PublicOrigin == "" {
		return false
	}
	name, _ := passkeyAuthority(strings.TrimPrefix(a.Cfg.PublicOrigin, "https://"))
	host, _ := passkeyAuthority(r.Host)
	// Cookie scope is host-wide, including other ports.
	return name != "" && strings.EqualFold(host, name)
}

// Keep RemoteAddr intact for the trusted LAN listener. The edge must replace
// the configured header or append the actual client to X-Forwarded-For.
func (a *App) proxyIdentity(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer, err := netip.ParseAddrPort(r.RemoteAddr)
		if err == nil && a.publicRequest(r) && a.Cfg.TrustedPeer(peer.Addr()) {
			header := a.Cfg.ClientIPHeader
			values := r.Header.Values(header)
			if len(values) == 1 {
				chain := strings.Split(values[0], ",")
				if header == "X-Forwarded-For" || (header == "CF-Connecting-IP" && len(chain) == 1) {
					for i := len(chain) - 1; i >= 0; i-- {
						addr, err := netip.ParseAddr(strings.TrimSpace(chain[i]))
						if err != nil || addr.Zone() != "" || addr.IsUnspecified() {
							break
						}
						if i == 0 || !a.Cfg.TrustedPeer(addr) {
							r = r.WithContext(context.WithValue(r.Context(), clientIPKey{}, addr.Unmap().String()))
							break
						}
					}
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

type serverTargetKey struct{}

func (a *App) serverRoute(mux *http.ServeMux, method, legacy, endpoint string,
	permission authorization.Permission, handler http.HandlerFunc) {
	target := a.requirePerm(permission, func(w http.ResponseWriter, r *http.Request) {
		inst, err := a.requestInstance(r)
		if err != nil && r.PathValue("serverID") != "" {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		if inst != nil && method != http.MethodGet &&
			(strings.HasPrefix(endpoint, "files/") || strings.HasPrefix(endpoint, "configuration/")) {
			release, err := operations.WaitServerLock(r.Context(), a.Home, inst.ID)
			if err != nil {
				writeErr(w, 409, err)
				return
			}
			defer release()
			inst, err = a.Instances.ByID(inst.ID)
			if err != nil {
				writeErr(w, http.StatusNotFound, err)
				return
			}
			if err := a.checkStorage(inst); err != nil {
				writeErr(w, 409, err)
				return
			}
		}
		handler(w, r.WithContext(context.WithValue(r.Context(), serverTargetKey{}, inst)))
	})
	mux.HandleFunc(method+" "+legacy, target)
	mux.HandleFunc(method+" /api/servers/{serverID}/"+endpoint, target)
}

func (a *App) requestServerID(r *http.Request) int64 {
	inst, _ := a.requestInstance(r)
	if inst == nil {
		return 0
	}
	return inst.ID
}

func (a *App) requestInstance(r *http.Request) (*instance.Instance, error) {
	if inst, ok := r.Context().Value(serverTargetKey{}).(*instance.Instance); ok {
		if inst == nil {
			return nil, errors.New("no active server project selected")
		}
		return inst, nil
	}
	if raw := r.PathValue("serverID"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			return nil, errors.New("invalid server ID")
		}
		return a.Instances.ByID(id)
	}
	return a.activeInstance()
}

// versionedIndex returns index.html with its script/style references
// rewritten to content-hashed URLs ("/style.css?v=<sha256[:12]>"), or nil
// if the index cannot be read. Assets themselves are served unchanged;
// the query string is ignored by the file server.
func versionedIndex(webFS fs.FS) []byte {
	raw, err := fs.ReadFile(webFS, "index.html")
	if err != nil {
		return nil
	}
	html := string(raw)
	for _, asset := range []string{"theme-init.js", "style.css", "highlight.min.js", "editor.js", "app.js"} {
		data, err := fs.ReadFile(webFS, asset)
		if err != nil {
			continue
		}
		html = strings.ReplaceAll(html, `"/`+asset+`"`, `"/`+asset+`?v=`+contentVersion(data)+`"`)
	}
	// solar-icons.json is fetched by app.js, not referenced here, so
	// its own content version rides in a meta tag. Versioning it
	// with the app.js hash would no longer earn immutable caching
	// (the hash would not match the served file) and would leave it
	// exposed to a CDN rewriting no-cache into a stale copy.
	solarVersion := ""
	if data, err := fs.ReadFile(webFS, "solar-icons.json"); err == nil {
		solarVersion = contentVersion(data)
	}
	html = strings.ReplaceAll(html, "__SOLAR_ICONS_VERSION__", solarVersion)
	return []byte(html)
}

// contentVersion is the short content hash used in asset URLs:
// the first six bytes of the SHA-256, hex encoded.
func contentVersion(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:6])
}

// acceptsGzip parses Accept-Encoding properly: a coding listed with
// q=0 is refused, not accepted, and an explicit gzip entry wins
// over the "*" wildcard.
func acceptsGzip(header string) bool {
	gzipQ, starQ := -1.0, -1.0
	for _, part := range strings.Split(header, ",") {
		fields := strings.Split(part, ";")
		coding := strings.ToLower(strings.TrimSpace(fields[0]))
		if coding != "gzip" && coding != "*" {
			continue
		}
		q := 1.0
		for _, param := range fields[1:] {
			name, value, ok := strings.Cut(strings.TrimSpace(param), "=")
			if ok && strings.EqualFold(name, "q") {
				if parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil {
					q = parsed
				}
			}
		}
		if coding == "gzip" {
			gzipQ = q
		} else {
			starQ = q
		}
	}
	if gzipQ >= 0 {
		return gzipQ > 0
	}
	return starQ > 0
}
