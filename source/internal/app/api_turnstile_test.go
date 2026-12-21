package app

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/auth"
	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/turnstile"
)

func TestTurnstileSettingsAreOwnerOnlyAndEnforcedAtLogin(t *testing.T) {
	env := newTestEnv(t)
	ownerSecret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	viewerSecret := env.createUser("viewer", "correct horse battery", authorization.RoleViewer)
	owner := env.newClient()
	owner.mustLogin("owner", "correct horse battery", ownerSecret)
	viewer := env.newClient()
	viewer.mustLogin("viewer", "correct horse battery", viewerSecret)

	if status, _ := viewer.do(http.MethodGet, "/api/security/turnstile", nil, nil); status != http.StatusForbidden {
		t.Fatalf("Viewer read Turnstile settings: status %d", status)
	}

	const privateKey = "private-widget-secret"
	var saved map[string]any
	status, body := owner.do(http.MethodPut, "/api/security/turnstile", map[string]any{
		"enabled": true, "site_key": "public-widget-key", "secret_key": privateKey,
	}, &saved)
	if status != http.StatusOK {
		t.Fatalf("Owner could not configure Turnstile: %d %s", status, body)
	}
	if strings.Contains(body, privateKey) || saved["secret_key"] != nil || saved["secret_configured"] != true {
		t.Fatalf("settings response exposed or lost the secret: %s", body)
	}
	var encrypted []byte
	if err := env.app.DB.QueryRow(`SELECT secret_key_enc FROM turnstile_settings WHERE id=1`).Scan(&encrypted); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encrypted), privateKey) {
		t.Fatal("Turnstile secret was stored as plaintext")
	}

	env.app.Cfg.PublicOrigin = "https://panel.example"
	verify := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(raw))
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success":  form.Get("response") == "valid-login-token" && form.Get("remoteip") == "127.0.0.1",
			"hostname": "panel.example",
			"action":   "login",
		})
	}))
	defer verify.Close()
	env.app.Turnstile.VerifyURL = verify.URL

	public := env.newClient()
	var publicConfig map[string]any
	if status, body := public.do(http.MethodGet, "/api/auth/turnstile", nil, &publicConfig); status != http.StatusOK {
		t.Fatalf("public config failed: %d %s", status, body)
	}
	if publicConfig["enabled"] != true || publicConfig["site_key"] != "public-widget-key" || publicConfig["secret_key"] != nil {
		t.Fatalf("unsafe public config: %+v", publicConfig)
	}

	nextTestPeriod(owner)
	code, err := auth.TOTPCode(ownerSecret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	credentials := map[string]string{
		"username": "owner", "password": "correct horse battery", "code": code,
	}
	if status, _ := public.do(http.MethodPost, "/api/auth/login", credentials, nil); status != http.StatusForbidden {
		t.Fatalf("login without Turnstile token returned %d", status)
	}
	credentials["turnstile_token"] = "invalid-login-token"
	if status, _ := public.do(http.MethodPost, "/api/auth/login", credentials, nil); status != http.StatusForbidden {
		t.Fatalf("login with rejected Turnstile token returned %d", status)
	}
	credentials["turnstile_token"] = "valid-login-token"
	if status, body := public.do(http.MethodPost, "/api/auth/login", credentials, nil); status != http.StatusOK {
		t.Fatalf("login with valid Turnstile token failed: %d %s", status, body)
	}
}

func mustJSON(value any) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

func TestTrustedLANLoginPolicy(t *testing.T) {
	env := newTestEnv(t)
	password := "correct horse battery"
	secret := env.createUser("owner", password, authorization.RoleOwner)
	env.app.Cfg.LANBindAddress = "192.168.100.244"
	env.app.Cfg.LANTrustedSubnet = netip.MustParsePrefix("192.168.100.0/24")
	key := "test-widget-secret"
	if _, err := env.app.Turnstile.Store.Update(turnstile.Update{Enabled: true, SiteKey: "widget", SecretKey: &key}); err != nil {
		t.Fatal(err)
	}
	handler := env.app.routes()
	const displayHost = "192.168.100.244:8080"
	const lanPeer = "192.168.100.25:12345"
	const csrf = "test-csrf"
	request := func(method, path, destination, peer, host, forwarding, body string, sendCSRF bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Host = host
		req.RemoteAddr = peer
		req = req.WithContext(context.WithValue(req.Context(), http.LocalAddrContextKey,
			&net.TCPAddr{IP: net.ParseIP(destination), Port: 8080}))
		if forwarding != "" {
			req.Header.Set(forwarding, lanPeer)
		}
		if sendCSRF {
			req.AddCookie(&http.Cookie{Name: csrfCookie, Value: csrf})
			req.Header.Set(csrfHeader, csrf)
		}
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}
	for _, tc := range []struct {
		name, destination, peer, host, forwarding string
		status                                    int
		enabled                                   bool
	}{
		{"direct", "192.168.100.244", lanPeer, displayHost, "", 200, false},
		{"public peer", "192.168.100.244", "203.0.113.2:12345", displayHost, "", 403, false},
		{"other private subnet", "192.168.100.244", "192.168.101.25:12345", displayHost, "", 403, false},
		{"wrong hostname", "192.168.100.244", lanPeer, "panel.example.com", "", 403, false},
		{"proxy header", "192.168.100.244", lanPeer, displayHost, "X-Forwarded-For", 403, false},
		{"loopback proxy", "127.0.0.1", "127.0.0.1:12345", "panel.example.com", "Cf-Connecting-Ip", 200, true},
		{"loopback with LAN host header", "127.0.0.1", "127.0.0.1:12345", displayHost, "", 200, true},
		{"spoofed LAN peer", "192.168.100.244", "203.0.113.2:12345", displayHost, "X-Forwarded-For", 403, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := request(http.MethodGet, "/api/auth/turnstile", tc.destination, tc.peer, tc.host, tc.forwarding, "", false)
			if res.Code != tc.status {
				t.Fatalf("status %d, want %d: %s", res.Code, tc.status, res.Body)
			}
			if tc.status == 200 {
				var policy turnstile.PublicConfig
				if err := json.Unmarshal(res.Body.Bytes(), &policy); err != nil || policy.Enabled != tc.enabled {
					t.Fatalf("unexpected login policy: %s", res.Body)
				}
				if res.Header().Get("Cache-Control") != "no-store" {
					t.Fatal("request-specific login policy can be cached")
				}
			}
		})
	}
	code, err := auth.TOTPCode(secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	credentials := func(code string) string {
		return mustJSON(map[string]string{"username": "owner", "password": password, "code": code})
	}
	for _, tc := range []struct {
		name, destination, peer, host, code string
		csrf                                bool
		status                              int
	}{
		{"wrong second factor", "192.168.100.244", lanPeer, displayHost, "", true, 401},
		{"no CSRF", "192.168.100.244", lanPeer, displayHost, code, false, 403},
		{"public still needs Turnstile", "127.0.0.1", "127.0.0.1:12345", "panel.example.com", code, true, 403},
		{"direct password and second factor", "192.168.100.244", lanPeer, displayHost, code, true, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := request(http.MethodPost, "/api/auth/login", tc.destination, tc.peer, tc.host, "", credentials(tc.code), tc.csrf)
			if res.Code != tc.status {
				t.Fatalf("status %d, want %d: %s", res.Code, tc.status, res.Body)
			}
		})
	}
	if res := request(http.MethodPost, "/api/auth/passkey/begin", "127.0.0.1", "127.0.0.1:12345", "panel.example.com", "", "{}", true); res.Code != 403 {
		t.Fatalf("public passkey begin without Turnstile: %d %s", res.Code, res.Body)
	}
	for range 8 {
		if _, err := env.app.DB.Exec("INSERT INTO login_attempts (identifier, attempted_at, success) VALUES (?, ?, 0)",
			"ip:192.168.100.25", time.Now().UTC().Format(time.RFC3339)); err != nil {
			t.Fatal(err)
		}
	}
	res := request(http.MethodPost, "/api/auth/login", "192.168.100.244", lanPeer, displayHost, "", credentials(code), true)
	if res.Code != http.StatusTooManyRequests {
		t.Fatalf("LAN authentication ignored the per-client rate limit: %d %s", res.Code, res.Body)
	}
}
