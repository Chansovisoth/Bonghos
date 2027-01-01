package app

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/auth"
	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/files"
)

func TestCustomizedDelegationAndInvitationBinding(t *testing.T) {
	e := newTestEnv(t)
	const pass = "correct horse battery"
	o := e.newClient()
	o.mustLogin("owner", pass, e.createUser("owner", pass, authorization.RoleOwner))
	c := e.newClient()
	c.mustLogin("admin", pass, e.createUser("admin", pass, authorization.RoleAdmin))
	e.createUser("viewer", pass, authorization.RoleViewer)
	s := e.app.Auth
	viewer, _ := s.UserByName("viewer")
	admin, _ := s.UserByName("admin")
	inv, err := s.CreateInvitation(admin.ID, authorization.RoleMember, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	stale, err := s.BeginEnrollment(inv.Token, "newuser")
	if err != nil {
		t.Fatal(err)
	}
	secret, err := s.BeginEnrollment(inv.Token, "newuser")
	if err != nil {
		t.Fatal(err)
	}
	var lastCode string
	activate := func(user, key string) error {
		lastCode = mustTOTP(t, key)
		_, _, err := s.ActivateInvitation(inv.Token, user, pass, key, lastCode)
		return err
	}
	if activate("newuser", stale) == nil || activate("other", secret) == nil {
		t.Fatal("unbound enrollment")
	}
	shared := []string{string(authorization.PermServerView)}
	elevated := append(shared, string(authorization.PermFilesManage))
	if n, b := putRolePermissions(o, "member", elevated, 0, nil); n != 200 {
		t.Fatal(n, b)
	}
	for _, url := range []string{"/api/users/invite", "/api/users/" + itoa(viewer.ID) + "/role"} {
		if n, b := c.do("POST", url, map[string]string{"role": "member"}, nil); n != 403 {
			t.Fatal(n, b)
		}
	}
	if err := activate("newuser", secret); !errors.Is(err, auth.ErrGrantDenied) {
		t.Fatal(err)
	}
	if n, b := putRolePermissions(o, "member", shared, 1, nil); n != 200 {
		t.Fatal(n, b)
	}
	if err := activate("newuser", secret); err != nil {
		t.Fatal(err)
	}
	enrolledCode := lastCode
	if err := activate("newuser", secret); err == nil {
		t.Fatal("reused invite")
	}
	if _, err := s.Login("newuser", pass, enrolledCode, "127.0.0.1"); err == nil {
		t.Fatal("replayed enrollment code")
	}
}

func TestProxyCookieAndIdentity(t *testing.T) {
	cfg := config.Default()
	cfg.PublicOrigin = "https://panel.example"
	cfg.TrustedProxies = "127.0.0.1,::1"
	cfg.ClientIPHeader = "X-Forwarded-For"
	if err := cfg.ValidateProxy(); err != nil {
		t.Fatal(err)
	}
	a := &App{Cfg: cfg}
	for _, tc := range []struct {
		host, peer, forwarded, want string
		secure                      bool
	}{
		{"panel.example", "127.0.0.1:80", "192.0.2.7, 192.0.2.1, ::1", "192.0.2.1", true},
		{"panel.example", "192.0.2.2:80", "192.0.2.7", "192.0.2.2", true},
		{"panel.example", "127.0.0.1:80", "192.0.2.7, invalid", "127.0.0.1", true},
		{"localhost:8080", "127.0.0.1:80", "192.0.2.7", "127.0.0.1", false},
	} {
		req := httptest.NewRequest("GET", "http://"+tc.host+"/", nil)
		req.RemoteAddr = tc.peer
		req.Header.Set(cfg.ClientIPHeader, tc.forwarded)
		req.Header.Set("X-Forwarded-Proto", "https")
		rec := httptest.NewRecorder()
		a.proxyIdentity(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if got := remoteIP(r); got != tc.want {
				t.Errorf("client = %q want %q", got, tc.want)
			}
			a.issueCSRF(w, r)
			a.setSessionCookie(w, r, "sample", time.Now())
			a.clearSessionCookie(w, r)
		})).ServeHTTP(rec, req)
		if len(rec.Result().Cookies()) != 3 {
			t.Fatal("missing cookies")
		}
		for _, cookie := range rec.Result().Cookies() {
			if cookie.Secure != tc.secure {
				t.Fatal(tc.host, cookie.Name)
			}
		}
	}
}

func TestCredentialLifecycle(t *testing.T) {
	e := newTestEnv(t)
	s := e.app.Auth
	key, _ := auth.GenerateTOTPSecret()
	const pass = "correct horse battery"
	u, codes, err := s.CreateUser("player", pass, key, authorization.RoleViewer)
	if err != nil {
		t.Fatal(err)
	}
	if len(codes[0]) != 23 {
		t.Fatal("short code")
	}
	login := func(p, code string) bool { _, err := s.Login(u.Username, p, code, "192.0.2.3"); return err == nil }
	if login("incorrect", codes[0]) {
		t.Fatal("bad password")
	}
	if err := s.SetDisabled(u.ID, true); err != nil {
		t.Fatal(err)
	}
	if login(pass, codes[0]) {
		t.Fatal("disabled")
	}
	if err := s.SetDisabled(u.ID, false); err != nil {
		t.Fatal(err)
	}
	if !login(pass, codes[0]) || login(pass, codes[0]) {
		t.Fatal("recovery consumption")
	}
	code := mustTOTP(t, key)
	if !login(pass, code) || login(pass, code) {
		t.Fatal("step replay")
	}
	legacy := "a1234-abcde"
	if _, err := s.DB.Exec("INSERT INTO recovery_codes(user_id,code_hash) VALUES(?,?)", u.ID, auth.HashToken(legacy)); err != nil {
		t.Fatal(err)
	}
	if !login(pass, legacy) {
		t.Fatal("legacy code")
	}
}

func TestPasskeyQuotaAndSessionCSRF(t *testing.T) {
	a := &App{}
	for i := 0; i < 16; i++ {
		if _, err := a.putPasskeyFlow(passkeyFlow{Kind: "login", ClientIP: "a", ExpiresAt: time.Now().Add(time.Minute)}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.putPasskeyFlow(passkeyFlow{Kind: "login", ClientIP: "a"}); err == nil {
		t.Fatal("quota")
	}
	if _, err := a.putPasskeyFlow(passkeyFlow{Kind: "login", ClientIP: "b"}); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"before", "after"} {
		r := httptest.NewRequest("POST", "/", nil)
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: "after"})
		r.AddCookie(&http.Cookie{Name: csrfCookie, Value: a.sessionCSRF(token)})
		r.Header.Set(csrfHeader, a.sessionCSRF(token))
		w := httptest.NewRecorder()
		a.csrfProtect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })).ServeHTTP(w, r)
		if (w.Code == 204) != (token == "after") {
			t.Fatal(w.Code)
		}
	}
}

func TestStagingAndDownloadLimits(t *testing.T) {
	a := &App{Cfg: config.Default()}
	src, dest := t.TempDir(), filepath.Join(t.TempDir(), "server")
	if err := os.WriteFile(filepath.Join(src, "test.txt"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	a.Cfg.FreeSpaceReserveMB = 0
	a.Cfg.MaxArchiveBytes = 4
	if err := a.stageImport(t.Context(), src, dest); !errors.Is(err, files.ErrTooLarge) {
		t.Fatal(err)
	}
	if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("partial import")
	}
	for _, limit := range []files.Limits{a.archiveLimits(), {FreeSpaceReserve: 1 << 62}} {
		f, err := os.CreateTemp(t.TempDir(), "download")
		if err != nil {
			t.Fatal(err)
		}
		if err := writeProjectZip(httptest.NewRequest("GET", "/", nil), f, src, "", limit, true); err == nil {
			t.Error("ZIP exceeded budget")
		}
		f.Close()
	}
	a.Cfg.MaxArchiveBytes = 5
	if err := a.stageImport(t.Context(), src, dest); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentLoginBudget(t *testing.T) {
	e := newTestEnv(t)
	// Leave one reservation. No parallel request may enter verification twice.
	for i := 0; i < 7; i++ {
		if _, err := e.app.DB.Exec("INSERT INTO login_attempts(identifier,attempted_at,success) VALUES(?,?,0)", "ip:192.0.2.4", time.Now().UTC().Format(time.RFC3339)); err != nil {
			t.Fatal(err)
		}
	}
	results := make(chan error, 8)
	for range 8 {
		go func() { _, err := e.app.Auth.Login("unknown", "incorrect", "invalid", "192.0.2.4"); results <- err }()
	}
	verified := 0
	for range 8 {
		err := <-results
		if errors.Is(err, auth.ErrInvalidCredentials) {
			verified++
		} else if !errors.Is(err, auth.ErrRateLimited) {
			t.Fatal(err)
		}
	}
	if verified != 1 {
		t.Fatal(verified)
	}
}

func TestIdleSessionsAndFailedLoginAudit(t *testing.T) {
	e := newTestEnv(t)
	e.createUser("actor", "correct horse battery", authorization.RoleMember)
	c := e.newClient()
	if status, _ := c.do("POST", "/api/auth/login", map[string]string{"username": "actor", "password": "invalid", "code": "invalid"}, nil); status != 401 {
		t.Fatal(status)
	}
	s := e.app.Auth
	var n int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE action='login_failed' AND username='' AND detail=''").Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	u, err := s.UserByName("actor")
	if err != nil {
		t.Fatal(err)
	}
	sess, err := s.CreateSession(u, "127.0.0.1", "test")
	if err != nil {
		t.Fatal(err)
	}
	s.Idle = time.Minute
	if _, err := s.ValidateSession(sess.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("UPDATE sessions SET last_seen_at=?", time.Now().UTC().Add(-2*time.Minute).Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ValidateSession(sess.Token); err == nil {
		t.Fatal("idle HTTP session")
	}
	if _, err := s.SessionRole(sess.Token, u.ID); err == nil {
		t.Fatal("idle websocket session")
	}
}
