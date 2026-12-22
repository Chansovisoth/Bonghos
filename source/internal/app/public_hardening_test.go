package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/scheduler"
)

func TestOfficialDownloadDigestApproval(t *testing.T) {
	env := newTestEnv(t)
	a := env.app
	ctx := context.Background()
	raw := terrariaAPI + "download/pc-dedicated-server/terraria-server-1462.zip"
	old, newHash := strings.Repeat("a", 64), strings.Repeat("b", 64)
	if !officialDigestURL(raw) || officialDigestURL(raw+"?unexpected=1") {
		t.Fatal("invalid digest scope")
	}
	if err := a.checkOfficialDigest(ctx, raw, old); err != nil {
		t.Fatal(err)
	}
	if err := a.checkOfficialDigest(ctx, raw, newHash); err == nil {
		t.Fatal("accepted changed archive")
	}
	if err := a.ApproveOfficialDownload(raw, strings.Repeat("c", 64)); err == nil {
		t.Fatal("accepted a different digest")
	}
	if err := a.ApproveOfficialDownload(raw, newHash); err != nil {
		t.Fatal(err)
	}
	if err := a.checkOfficialDigest(ctx, raw, newHash); err != nil {
		t.Fatal(err)
	}
}

func TestScheduleLosesCreatorPermission(t *testing.T) {
	env := newTestEnv(t)
	a := env.app
	const pass = "correct horse battery"
	env.createUser("schedule-owner", pass, authorization.RoleOwner)
	owner, err := a.Auth.UserByName("schedule-owner")
	if err != nil {
		t.Fatal(err)
	}
	s := &scheduler.Schedule{CreatedBy: owner.ID}
	if err = a.authorizeSchedule(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	if _, err = a.DB.Exec("UPDATE users SET disabled=1 WHERE id=?", owner.ID); err != nil {
		t.Fatal(err)
	}
	if err = a.Sched.RunNow(context.Background(), s); !errors.Is(err, scheduler.ErrScheduleUnauthorized) {
		t.Fatalf("unauthorized schedule: %v", err)
	}
}

func TestViewerInventoryMinimizesLocalDetails(t *testing.T) {
	env := newTestEnv(t)
	inst := env.newServerProject(t, "inventory-view")
	const pathMarker = "private-jvm-file"
	inst.JVMConfigurationSource = pathMarker
	if err := env.app.Instances.Update(inst); err != nil {
		t.Fatal(err)
	}
	const pass = "correct horse battery"
	secret := env.createUser("limited-viewer", pass, authorization.RoleViewer)
	c := env.newClient()
	c.mustLogin("limited-viewer", pass, secret)
	for _, route := range []string{"/api/servers", fmt.Sprintf("/api/servers/%d", inst.ID), fmt.Sprintf("/api/servers/%d/overview", inst.ID)} {
		code, body := c.do(http.MethodGet, route, nil, nil)
		if code != 200 || strings.Contains(body, pathMarker) || strings.Contains(body, "\"server_directory\"") {
			t.Fatalf("%s: status %d or private inventory details", route, code)
		}
	}
	if code, _ := c.do(http.MethodPost, "/api/servers/slug-preview", map[string]string{"name": "test"}, nil); code != 403 {
		t.Fatalf("slug preview returned %d", code)
	}
}
