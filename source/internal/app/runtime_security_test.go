package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/backup"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/operations"
)

func TestCustomServerDirectoryValidation(t *testing.T) {
	e := newTestEnv(t)
	parent := t.TempDir()
	requested := filepath.Join(parent, "custom-server")
	resolved, err := e.app.validateCustomServerDirectory(requested)
	if err != nil || resolved != requested {
		t.Fatalf("valid custom path: %q, %v", resolved, err)
	}
	if _, err := e.app.validateCustomServerDirectory("relative/server"); err == nil {
		t.Fatal("accepted a relative custom server path")
	}
	if _, err := e.app.validateCustomServerDirectory(filepath.Join(e.home, config.DirSystem, "server")); err == nil {
		t.Fatal("accepted a path inside private Bonghos storage")
	}
	if err := os.Mkdir(requested, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := e.app.validateCustomServerDirectory(requested); err == nil {
		t.Fatal("accepted an existing server path")
	}

	server := e.newServerProject(t, "custom-path-overlap")
	if _, err := e.app.validateCustomServerDirectory(filepath.Join(server.AbsoluteDir(e.home), "nested")); err == nil {
		t.Fatal("accepted a path nested inside another server")
	}
}

func TestServerStreamUsesCurrentRole(t *testing.T) {
	e := newTestEnv(t)
	server := createScopedFixture(t, e.app, "socket-roles")
	u := "operator"
	password := "correct horse battery"
	owner := e.newClient()
	owner.mustLogin("owner", password, e.createUser("owner", password, authorization.RoleOwner))
	grants := append(authorization.Permissions(authorization.RoleAdmin), string(authorization.PermConsoleUse))
	if status, body := putRolePermissions(owner, "admin", grants, 0, nil); status != http.StatusOK {
		t.Fatalf("grant console access: %d %s", status, body)
	}
	secret := e.createUser(u, password, authorization.RoleAdmin)
	c := e.newClient()
	c.mustLogin(u, password, secret)
	req, _ := http.NewRequest(http.MethodGet, e.server.URL, nil)
	headers := http.Header{}
	for _, cookie := range c.http.Jar.Cookies(req.URL) {
		headers.Add("Cookie", cookie.String())
	}
	addr := fmt.Sprintf("ws%s/api/servers/%d/ws", strings.TrimPrefix(e.server.URL, "http"), server.ID)
	conn, _, err := websocket.DefaultDialer.Dial(addr, headers)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	subscribe := func(topic string) {
		t.Helper()
		if err := conn.WriteJSON(map[string]string{"action": "subscribe", "topic": topic}); err != nil {
			t.Fatal(err)
		}
	}
	awaitTopic := func(topic string) {
		t.Helper()
		deadline := time.Now().Add(time.Second)
		for e.app.Hub.ServerSubscriberCount(server.ID, topic) == 0 {
			if time.Now().After(deadline) {
				t.Fatalf("subscription %q was not registered", topic)
			}
			time.Sleep(time.Millisecond)
		}
	}
	subscribe("activity")
	awaitTopic("activity")
	subscribe("console_auth")
	awaitTopic("console_auth")
	uRec, err := e.app.Auth.UserByName(u)
	if err != nil {
		t.Fatal(err)
	}
	// A role change from another process cannot signal this hub directly.
	if err := e.app.Auth.SetRole(uRec.ID, authorization.RoleViewer); err != nil {
		t.Fatal(err)
	}
	subscribe("unknown")
	subscribe("schedules")
	subscribe("overview")
	awaitTopic("overview")
	if e.app.Hub.ServerSubscriberCount(server.ID, "unknown") != 0 || e.app.Hub.ServerSubscriberCount(server.ID, "schedules") != 0 {
		t.Fatal("a Viewer registered a restricted topic")
	}
	e.app.broadcastServer(server.ID, "activity", "audit", map[string]string{"private": "fixture"})
	e.app.broadcastServer(server.ID, "console_auth", "line", map[string]string{"line": "operator fixture"})
	e.app.broadcastServer(server.ID, "overview", "status", nil)
	var event struct{ Topic string }
	if err := conn.ReadJSON(&event); err != nil || event.Topic != "overview" {
		t.Fatalf("expected only overview after demotion, got %+v, %v", event, err)
	}
	if code, body := c.do("POST", "/api/auth/logout", nil, nil); code != 200 {
		t.Fatalf("logout %d %s", code, body)
	}
	if _, _, err := conn.ReadMessage(); err == nil {
		t.Fatal("logout left the socket open")
	}
}

func TestViewerCannotReadBackupOrImportDetails(t *testing.T) {
	e := newTestEnv(t)
	server := e.newServerProject(t, "backup-privacy")
	rec, err := e.app.RunBackup(context.Background(), server, backup.TypeFull, "offline", "manual", 0)
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(filepath.Join(e.home, rec.ArchivePath))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("backup mode %o", fi.Mode().Perm())
	}
	op, err := e.app.Operations.Create("import-url", server.ID, 0, map[string]string{"url": "https://example.com/?token=secret-fixture"})
	if err != nil {
		t.Fatal(err)
	}
	e.app.Operations.Finish(op.ID, "failed", "download failed with token=secret-fixture")
	c := e.newClient()
	const password = "correct horse battery"
	secret := e.createUser("viewer", password, authorization.RoleViewer)
	c.mustLogin("viewer", password, secret)
	prefix := fmt.Sprintf("/api/servers/%d", server.ID)
	if code, body := c.do("GET", prefix+"/overview", nil, nil); code != 200 || strings.Contains(body, "last_backup") {
		t.Fatalf("viewer overview %d %s", code, body)
	}
	// A failed setup operation is visible only to its creator or an
	// import manager, so the viewer does not even see it redacted.
	if code, body := c.do("GET", prefix+"/operations", nil, nil); code != 200 || strings.Contains(body, "secret-fixture") || strings.Contains(body, op.ID) {
		t.Fatalf("viewer operations %d %s", code, body)
	}
}

func TestRestoreAsNewPreservesRetainedServerDirectory(t *testing.T) {
	e := newTestEnv(t)
	server := e.newServerProject(t, "archive-source")
	rec, err := e.app.RunBackup(context.Background(), server, backup.TypeFull, "offline", "manual", 0)
	if err != nil {
		t.Fatal(err)
	}
	retained := filepath.Join(e.home, instance.DirectoryFor(server.ServerType, "kept-world"))
	if err := os.MkdirAll(retained, 0o700); err != nil {
		t.Fatal(err)
	}
	keptFile := filepath.Join(retained, "world.txt")
	if err := os.WriteFile(keptFile, []byte("existing world"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := e.newClient()
	const password = "correct horse battery"
	secret := e.createUser("owner", password, authorization.RoleOwner)
	c.mustLogin("owner", password, secret)
	addr := fmt.Sprintf("/api/servers/%d/backups/%s/restore-as-new", server.ID, rec.BackupID)
	if code, body := c.do("POST", addr, map[string]string{"display_name": "Kept World"}, nil); code != 409 {
		t.Fatalf("restore-as-new %d %s", code, body)
	}
	kept, err := os.ReadFile(keptFile)
	if err != nil || string(kept) != "existing world" {
		t.Fatalf("retained files changed: %s %v", kept, err)
	}
	if code, body := c.do("POST", addr, map[string]string{"display_name": "New World"}, nil); code != 201 {
		t.Fatalf("restore-as-new to fresh location %d %s", code, body)
	}
}

func TestSecondPanelCannotRecoverActiveOperations(t *testing.T) {
	a, err := New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	op, err := a.Operations.Create("import-url", 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	release, err := operations.RuntimeLock(a.Home, 0, ".panel.lock")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := a.Serve(context.Background()); !errors.Is(err, operations.ErrLockBusy) {
		t.Fatalf("duplicate serve: %v", err)
	}
	got, err := a.Operations.Get(op.ID)
	if err != nil || got.Stage != operations.StageQueued {
		t.Fatalf("operation was changed by duplicate panel: %+v %v", got, err)
	}
}

func TestOfflineBackupRejectsAnInFlightSupervisor(t *testing.T) {
	e := newTestEnv(t)
	server := e.newServerProject(t, "offline-lease")
	release, err := operations.RuntimeLock(e.home, server.ID, ".supervisor.lock")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.app.RunBackup(context.Background(), server, backup.TypeFull, "offline", "manual", 0); !errors.Is(err, operations.ErrLockBusy) {
		release()
		t.Fatalf("offline backup started under a supervisor lease: %v", err)
	}
	release()
	if _, err := e.app.RunBackup(context.Background(), server, backup.TypeFull, "offline", "manual", 0); err != nil {
		t.Fatal(err)
	}
}
