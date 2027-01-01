package app

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/auth"
	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

func batch3Owner(t *testing.T, e *testEnv) *client {
	t.Helper()
	secret := e.createUser("owner3", "correct horse battery", authorization.RoleOwner)
	c := e.newClient()
	c.mustLogin("owner3", "correct horse battery", secret)
	return c
}

func (c *client) raw(method, path string, body io.Reader, contentType string) (int, http.Header, string) {
	c.t.Helper()
	req, err := http.NewRequest(method, c.env.server.URL+path, body)
	if err != nil {
		c.t.Fatal(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if method != "GET" && method != "HEAD" && method != "OPTIONS" && c.csrf != "" {
		req.Header.Set("X-Bonghos-CSRF", c.csrf)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, string(raw)
}

// C3: a rejected multipart import (invalid settings part sent after the
// archive) must not leave an active operation or the staged archive.
func TestImportUploadRejectedSettingsCleansOperation(t *testing.T) {
	e := newTestEnv(t)
	c := batch3Owner(t, e)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("display_name", "Rejected Import")
	part, _ := mw.CreateFormFile("archive", "pack.zip")
	_, _ = part.Write([]byte("not really a zip"))
	_ = mw.WriteField("settings", "{invalid json")
	_ = mw.Close()
	status, _, body := c.raw("POST", "/api/imports/upload", &buf, mw.FormDataContentType())
	if status != 400 {
		t.Fatalf("status=%d body=%s", status, body)
	}
	active, err := e.app.Operations.List(true)
	if err != nil {
		t.Fatal(err)
	}
	if len(active) != 0 {
		t.Fatalf("rejected import left active operations: %+v", active)
	}
	uploads := filepath.Join(e.home, config.DirUploads)
	entries, _ := os.ReadDir(uploads)
	for _, entry := range entries {
		t.Fatalf("staged upload left behind: %s", entry.Name())
	}
}

// C5: readJSON is strict: one value, no duplicates, whole-body limit.
func TestReadJSONStrict(t *testing.T) {
	type req struct {
		Name string `json:"name"`
	}
	for _, tc := range []struct {
		body string
		max  int64
		ok   bool
	}{
		{`{"name":"a"}`, 1024, true},
		{"{\"name\":\"a\"} \n\t", 1024, true},
		{`{"name":"a"}{"name":"b"}`, 1024, false},              // trailing value
		{`{"name":"a","name":"b"}`, 1024, false},               // duplicate key
		{`{"name":"a"}`, 8, false},                             // over limit
		{`{"name":"a"}` + strings.Repeat(" ", 100), 16, false}, // padding counts
		{`{"unknown":1}`, 1024, false},
		{``, 1024, false},
	} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
		var out req
		err := readJSON(r, &out, tc.max)
		if tc.ok && err != nil {
			t.Errorf("readJSON(%q) err=%v, want ok", tc.body, err)
		}
		if !tc.ok && err == nil {
			t.Errorf("readJSON(%q) accepted, want error", tc.body)
		}
	}
	// Duplicate keys nested in objects are also rejected.
	r := httptest.NewRequest("POST", "/", strings.NewReader(`{"name":{"x":1,"x":2}}`))
	var anyOut map[string]any
	if err := readJSON(r, &anyOut, 1024); err == nil {
		t.Error("nested duplicate key accepted")
	}
}

// C6: admission confirmation only from a cleanly decoded body; an
// empty body is a plain (unconfirmed) start.
func TestAdmissionRequestContextStrict(t *testing.T) {
	for _, tc := range []struct {
		body      string
		ok        bool
		confirmed bool
	}{
		{``, true, false},
		{`{}`, true, false},
		{`{"confirm_admission":true}`, true, true},
		{`{"confirm_admission":true,"bogus":1}`, false, false},
		{`{"confirm_admission":true}{}`, false, false},
		{`not json`, false, false},
	} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
		ctx, ok := admissionRequestContext(httptest.NewRecorder(), r)
		if ok != tc.ok {
			t.Errorf("body %q ok=%v want %v", tc.body, ok, tc.ok)
		}
		if ok && admissionConfirmed(ctx) != tc.confirmed {
			t.Errorf("body %q confirmed=%v want %v", tc.body, admissionConfirmed(ctx), tc.confirmed)
		}
	}
}

// C9/C10: wrong method on a known API route is 405 + Allow; the icon
// 404 uses the JSON error envelope.
func TestMethodNotAllowedAndIconEnvelope(t *testing.T) {
	e := newTestEnv(t)
	c := batch3Owner(t, e)
	status, hdr, body := c.raw("OPTIONS", "/api/health", nil, "")
	if status != 405 {
		t.Fatalf("OPTIONS /api/health status=%d body=%s", status, body)
	}
	allow := hdr.Get("Allow")
	if !strings.Contains(allow, "GET") || !strings.Contains(allow, "HEAD") {
		t.Fatalf("Allow=%q, want GET and HEAD", allow)
	}
	if status, _, _ := c.raw("DELETE", "/api/health", nil, ""); status != 405 {
		t.Fatalf("DELETE /api/health status=%d, want 405", status)
	}
	if status, _, _ := c.raw("GET", "/api/definitely-not-a-route", nil, ""); status != 404 {
		t.Fatalf("unknown route status=%d, want 404", status)
	}
	inst := phase1Fixture(t, e, "iconless", game.VanillaJava, "level-name=world\n", nil)
	status, hdr, body = c.raw("GET", "/api/servers/"+itoa(inst.ID)+"/icon", nil, "")
	if status != 404 {
		t.Fatalf("icon status=%d body=%s", status, body)
	}
	if ct := hdr.Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("icon 404 content-type=%q body=%s", ct, body)
	}
	var envelope map[string]string
	if err := json.Unmarshal([]byte(body), &envelope); err != nil || envelope["error"] == "" {
		t.Fatalf("icon 404 body=%q err=%v", body, err)
	}
	// Wrong method on the icon route lists its verbs.
	status, hdr, _ = c.raw("PUT", "/api/servers/"+itoa(inst.ID)+"/icon", nil, "")
	if status != 405 || !strings.Contains(hdr.Get("Allow"), "POST") {
		t.Fatalf("PUT icon status=%d Allow=%q", status, hdr.Get("Allow"))
	}
}

// C7: a multi-file upload that fails partway publishes nothing; the
// batch is staged and validated before any file goes live.
func TestMultiFileUploadPartialPublishesNothing(t *testing.T) {
	e := newTestEnv(t)
	c := batch3Owner(t, e)
	inst := phase1Fixture(t, e, "uploadbatch", game.VanillaJava, "level-name=world\n", nil)
	root := inst.AbsoluteDir(e.home)
	if err := os.Mkdir(filepath.Join(root, "blocker"), 0o755); err != nil {
		t.Fatal(err)
	}
	upload := func(files map[string]string, order []string) (int, string) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		for _, name := range order {
			part, _ := mw.CreateFormFile("file", name)
			_, _ = part.Write([]byte(files[name]))
		}
		_ = mw.Close()
		status, _, body := c.raw("POST", "/api/servers/"+itoa(inst.ID)+"/files/upload?path=", &buf, mw.FormDataContentType())
		return status, body
	}
	// Second file's destination is a directory: the whole batch fails.
	status, body := upload(map[string]string{"a.txt": "first", "blocker": "second"}, []string{"a.txt", "blocker"})
	if status == 200 {
		t.Fatalf("batch with directory destination succeeded: %s", body)
	}
	if _, err := os.Stat(filepath.Join(root, "a.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a.txt was published by a failed batch (stat err=%v)", err)
	}
	// A clean batch publishes every file.
	status, body = upload(map[string]string{"a.txt": "first", "b.txt": "second"}, []string{"a.txt", "b.txt"})
	if status != 200 {
		t.Fatalf("clean batch status=%d body=%s", status, body)
	}
	for name, want := range map[string]string{"a.txt": "first", "b.txt": "second"} {
		got, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || string(got) != want {
			t.Fatalf("%s=%q err=%v", name, got, err)
		}
	}
}

// A7: lifecycle admission sees offline workflows (backup/restore/reset
// hold the offline lock), and new offline workflows are refused while
// a lifecycle transition is pending.
func TestLifecycleAdmissionSeesOfflineWorkflow(t *testing.T) {
	e := newTestEnv(t)
	inst := phase1Fixture(t, e, "lifecycle-wf", game.VanillaJava, "level-name=world\n", nil)
	release, err := e.app.lockOffline(inst.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.app.RequestLifecycle("shutdown", nil, 1, "owner", "127.0.0.1"); err == nil {
		release()
		t.Fatal("shutdown admitted during an offline workflow")
	}
	release()
	if err := e.app.RequestLifecycle("shutdown", nil, 1, "owner", "127.0.0.1"); err != nil {
		t.Fatalf("shutdown after workflow finished: %v", err)
	}
	// Transition pending: offline workflows must now be refused.
	if _, err := e.app.lockOffline(inst.ID); err == nil {
		t.Fatal("offline workflow admitted during lifecycle transition")
	}
	req := <-e.app.Lifecycle
	if req.Release != nil {
		req.Release()
	}
}

// A8: a running peer counts at its launch estimate, not the saved
// config. Lowering -Xmx without a restart must not free accounted RAM.
func TestAdmissionCountsLaunchEstimateForRunningPeer(t *testing.T) {
	e := newTestEnv(t)
	peer := &instance.Instance{Slug: "peer", DisplayName: "peer", ServerType: game.VanillaJava,
		SourceType: "existing-directory", ServerDirectory: instance.RelativeDirFor("peer"), JVMXmx: "8G"}
	if err := e.app.Instances.Create(peer); err != nil {
		t.Fatal(err)
	}
	// Persist a running state for this process so State() reports it.
	state := supervisor.PersistedState{
		InstanceID: peer.ID, State: supervisor.StateRunning,
		ScriptPID: os.Getpid(), ScriptIdentity: supervisor.ProcessIdentity(os.Getpid()),
		StartedAt: "2027-01-01T00:00:00Z",
	}
	data, _ := json.Marshal(state)
	statePath := config.SupervisorState(e.home, peer.ID)
	if err := os.MkdirAll(filepath.Dir(statePath), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, data, 0o640); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.app.RunnerFor(peer.ID).State(); st != "running" {
		t.Fatalf("peer state=%q, want running", st)
	}
	// Launch estimate recorded at start: 8 GiB.
	e.app.recordAdmissionBaseline(peer, admissionDecision{EstimateBytes: 8 << 30, HostBytes: 16 << 30})
	// Operator lowers saved -Xmx to 1G; the JVM still holds 8G.
	peer.JVMXmx = "1G"
	if err := e.app.Instances.Update(peer); err != nil {
		t.Fatal(err)
	}
	inst := &instance.Instance{Slug: "newcomer", DisplayName: "newcomer", ServerType: game.VanillaJava,
		SourceType: "existing-directory", ServerDirectory: instance.RelativeDirFor("newcomer"), JVMXmx: "1G"}
	if err := e.app.Instances.Create(inst); err != nil {
		t.Fatal(err)
	}
	release, decision, err := e.app.reserveAdmission(inst, true, 16<<30)
	if err != nil {
		t.Fatal(err)
	}
	release()
	if decision.UsedBytes != 8<<30 {
		t.Fatalf("used=%d MiB, want launch estimate 8192 MiB", decision.UsedBytes>>20)
	}
	// A different run (new StartedAt) must not reuse the old baseline.
	state.StartedAt = "2027-01-02T00:00:00Z"
	data, _ = json.Marshal(state)
	if err := os.WriteFile(statePath, data, 0o640); err != nil {
		t.Fatal(err)
	}
	release, decision, err = e.app.reserveAdmission(inst, true, 16<<30)
	if err != nil {
		t.Fatal(err)
	}
	release()
	if decision.UsedBytes != 1<<30 {
		t.Fatalf("used after new run=%d MiB, want saved estimate 1024 MiB", decision.UsedBytes>>20)
	}
}

// B7: account mutations recheck authorization inside the write
// transaction. An admin cannot disable/delete/revoke a target that
// has been promoted above them, even if the handler snapshot was old.
func TestAccountMutationsRecheckInTransaction(t *testing.T) {
	e := newTestEnv(t)
	s := e.app.Auth
	mk := func(name string, role authorization.Role) *auth.User {
		secret, err := auth.GenerateTOTPSecret()
		if err != nil {
			t.Fatal(err)
		}
		u, _, err := s.CreateUser(name, "correct horse battery", secret, role)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	admin := mk("admin3", authorization.RoleAdmin)
	target := mk("target3", authorization.RoleMember)
	// Promoted after the (simulated) handler snapshot.
	if err := s.SetRole(target.ID, authorization.RoleOwner); err != nil {
		t.Fatal(err)
	}
	// Another owner exists so the last-owner guard is not what saves us.
	_ = mk("owner3b", authorization.RoleOwner)
	if err := s.SetDisabledBy(admin.ID, target.ID, true); !errors.Is(err, auth.ErrGrantDenied) {
		t.Fatalf("disable promoted target err=%v, want ErrGrantDenied", err)
	}
	if err := s.DeleteUserBy(admin.ID, target.ID); !errors.Is(err, auth.ErrGrantDenied) {
		t.Fatalf("delete promoted target err=%v, want ErrGrantDenied", err)
	}
	if err := s.RevokeAllSessionsBy(admin.ID, target.ID); !errors.Is(err, auth.ErrGrantDenied) {
		t.Fatalf("revoke promoted target err=%v, want ErrGrantDenied", err)
	}
	// Demoted back: the same mutations are allowed again.
	if err := s.SetRole(target.ID, authorization.RoleMember); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDisabledBy(admin.ID, target.ID, true); err != nil {
		t.Fatalf("disable member: %v", err)
	}
	if err := s.SetDisabledBy(admin.ID, target.ID, false); err != nil {
		t.Fatalf("enable member: %v", err)
	}
	if err := s.RevokeAllSessionsBy(admin.ID, target.ID); err != nil {
		t.Fatalf("revoke member: %v", err)
	}
	if err := s.DeleteUserBy(admin.ID, target.ID); err != nil {
		t.Fatalf("delete member: %v", err)
	}
	// Self-revoke stays allowed (handler permits actor == target).
	if err := s.RevokeAllSessionsBy(admin.ID, admin.ID); err != nil {
		t.Fatalf("self revoke: %v", err)
	}
}

// C4: a stalled request body is cut by the progress deadline instead
// of holding its slot/lock indefinitely; progress refreshes it.
func TestBodyProgressDeadline(t *testing.T) {
	handler := bodyProgressDeadline(100*time.Millisecond, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(400)
			_, _ = w.Write([]byte(err.Error()))
			return
		}
		w.WriteHeader(200)
	}))
	srv := httptest.NewUnstartedServer(handler)
	srv.Config.IdleTimeout = 90 * time.Second // as in production Serve
	srv.Start()
	defer srv.Close()
	// Stalled body: send headers + partial, then nothing.
	pr, pw := io.Pipe()
	req, _ := http.NewRequest("POST", srv.URL, pr)
	req.ContentLength = 100
	done := make(chan int, 1)
	go func() {
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			done <- -1
			return
		}
		defer resp.Body.Close()
		done <- resp.StatusCode
	}()
	_, _ = pw.Write([]byte("partial"))
	select {
	case status := <-done:
		// The server cuts the stalled body; the client sees the
		// handler's 400 or a transport error from the closed
		// connection. Either proves the stall was cut.
		if status == 200 {
			t.Fatalf("stalled body status=%d, want cut", status)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("stalled body was not cut")
	}
	_ = pw.Close()
	// Slow but progressing body (chunk every 50ms, deadline 100ms)
	// completes even though total time exceeds the deadline.
	pr2, pw2 := io.Pipe()
	req2, _ := http.NewRequest("POST", srv.URL, pr2)
	go func() {
		for i := 0; i < 6; i++ {
			_, _ = pw2.Write([]byte("chunk"))
			time.Sleep(50 * time.Millisecond)
		}
		_ = pw2.Close()
	}()
	resp, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("progressing body status=%d, want 200", resp.StatusCode)
	}
}

// Codex round 1: a fully received body must not time out during
// post-body processing (data+EOF re-armed the read deadline).
func TestBodyProgressDeadlineClearsAtEOF(t *testing.T) {
	handler := bodyProgressDeadline(100*time.Millisecond, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.ReadAll(r.Body); err != nil {
			w.WriteHeader(400)
			return
		}
		time.Sleep(350 * time.Millisecond) // processing after EOF
		w.WriteHeader(200)
		_, _ = w.Write([]byte("done"))
	}))
	srv := httptest.NewUnstartedServer(handler)
	srv.Config.IdleTimeout = 90 * time.Second
	srv.Start()
	defer srv.Close()
	resp, err := http.Post(srv.URL, "application/json", strings.NewReader(`{"confirm":true}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || string(body) != "done" {
		t.Fatalf("status=%d body=%q", resp.StatusCode, body)
	}
}

// Codex round 1: case-variant duplicate keys bind to the same Go
// field, and wrong verbs are 405 even without a CSRF token.
func TestJSONCaseVariantDuplicateAndMethodGuardWithoutCSRF(t *testing.T) {
	var req struct {
		Confirm bool `json:"confirm_admission"`
	}
	if err := decodeJSONBytes([]byte(`{"confirm_admission":false,"Confirm_Admission":true}`), &req); err == nil {
		t.Fatal("case-variant duplicate accepted")
	}
	e := newTestEnv(t)
	c := batch3Owner(t, e)
	c.csrf = ""
	status, header, body := c.raw("DELETE", "/api/health", nil, "")
	if status != 405 || !strings.Contains(header.Get("Allow"), "GET") {
		t.Fatalf("DELETE health without CSRF: status=%d allow=%q body=%s", status, header.Get("Allow"), body)
	}
}

// Codex round 1: account mutations recheck the acting session and
// users.manage inside the transaction.
func TestAccountMutationRechecksSessionAndPermission(t *testing.T) {
	e := newTestEnv(t)
	s := e.app.Auth
	mk := func(name string, role authorization.Role) *auth.User {
		secret, err := auth.GenerateTOTPSecret()
		if err != nil {
			t.Fatal(err)
		}
		u, _, err := s.CreateUser(name, "correct horse battery", secret, role)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	admin := mk("adminsess", authorization.RoleAdmin)
	target := mk("targetsess", authorization.RoleMember)
	sess, err := s.CreateSession(admin, "127.0.0.1", "test")
	if err != nil {
		t.Fatal(err)
	}
	actor := auth.ActorSession{Key: auth.HashToken(sess.Token)}
	// Revoked acting session: write must not land.
	if err := s.RevokeSession(sess.Token); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDisabledBySession(admin.ID, actor, target.ID, true); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("revoked session disable err=%v", err)
	}
	if u, _ := s.UserByID(target.ID); u.Disabled {
		t.Fatal("target disabled by revoked session")
	}
	// Permission removed: hook denies, write must not land.
	sess2, err := s.CreateSession(admin, "127.0.0.1", "test")
	if err != nil {
		t.Fatal(err)
	}
	actor2 := auth.ActorSession{Key: auth.HashToken(sess2.Token)}
	orig := s.CanManageUsers
	s.CanManageUsers = func(*sql.Tx, authorization.Role) bool { return false }
	defer func() { s.CanManageUsers = orig }()
	if err := s.SetDisabledBySession(admin.ID, actor2, target.ID, true); !errors.Is(err, auth.ErrGrantDenied) {
		t.Fatalf("permission-removed disable err=%v", err)
	}
	if u, _ := s.UserByID(target.ID); u.Disabled {
		t.Fatal("target disabled after users.manage removal")
	}
	// Restored permission + live session: allowed.
	s.CanManageUsers = orig
	if err := s.SetDisabledBySession(admin.ID, actor2, target.ID, true); err != nil {
		t.Fatalf("disable with live session and permission: %v", err)
	}
}

// Codex round 1: a second RequestUpdateStop must not clear the
// first request's pending flag; lifecycle gate refuses imports
// while a transition is pending.
func TestUpdateStopAndImportGate(t *testing.T) {
	e := newTestEnv(t)
	if err := e.app.RequestUpdateStop(); err != nil {
		t.Fatal(err)
	}
	if err := e.app.RequestUpdateStop(); err == nil {
		t.Fatal("second update stop admitted")
	}
	// Pending flag still set: workflows refused.
	if _, err := e.app.registerWorkflow(); err == nil {
		t.Fatal("workflow admitted while update stop pending")
	}
	req := <-e.app.Lifecycle
	req.Release()
	release, err := e.app.registerWorkflow()
	if err != nil {
		t.Fatalf("workflow after release: %v", err)
	}
	release()
}

func TestRecoveryDeferredUntilUpdateAccepted(t *testing.T) {
	e := newTestEnv(t)
	journal := filepath.Join(e.home, config.DirRuntime, "update-journal.json")
	if err := os.MkdirAll(filepath.Dir(journal), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(journal, []byte(`{"phase":"candidate-started"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := e.app.registerWorkflowRecovery(); err == nil {
		t.Fatal("recovery ran before the panel update was accepted")
	}
	if err := os.WriteFile(journal, []byte(`{"phase":"healthy"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	release, err := e.app.registerWorkflowRecovery()
	if err != nil {
		t.Fatalf("recovery after healthy update: %v", err)
	}
	release()
}
