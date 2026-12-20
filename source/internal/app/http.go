package app

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/operations"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/auth"
	"github.com/Chansovisoth/Bonghos/internal/authorization"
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

func readJSON(r *http.Request, v any, maxBytes int64) error {
	if maxBytes <= 0 {
		maxBytes = 1 << 20
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBytes))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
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
		if err != nil || hdr == "" ||
			subtle.ConstantTimeCompare([]byte(c.Value), []byte(hdr)) != 1 {
			writeErr(w, http.StatusForbidden, errors.New("CSRF verification failed"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) issueCSRF(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie(csrfCookie); err == nil && len(c.Value) == 64 {
		return c.Value
	}
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	tok := hex.EncodeToString(b)
	http.SetCookie(w, &http.Cookie{
		Name: csrfCookie, Value: tok, Path: "/",
		SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil,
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
		Secure: r.TLS != nil, Expires: expires,
	})
}

func (a *App) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/",
		HttpOnly: true, MaxAge: -1, SameSite: http.SameSiteStrictMode,
	})
}

// spaHandler serves the embedded frontend, falling back to index.html for
// client-side routes.
func (a *App) spaHandler() http.Handler {
	if a.WebFS == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<!doctype html><title>Bonghos</title><p>Frontend not embedded in this build. API is available under /api.</p>"))
		})
	}
	fileServer := http.FileServer(http.FS(a.WebFS))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" {
			p = "index.html"
		}
		if _, err := fs.Stat(a.WebFS, p); err != nil {
			// SPA fallback
			r2 := new(http.Request)
			*r2 = *r
			r2.URL.Path = "/"
			fileServer.ServeHTTP(w, r2)
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}

func remoteIP(r *http.Request) string {
	host := r.RemoteAddr
	if i := strings.LastIndex(host, ":"); i > 0 {
		host = host[:i]
	}
	return host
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
			release, err := operations.ServerLock(a.Home, inst.ID)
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
