package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

const familyError = "[Server thread/WARN] [minecraft/DedicatedServer]: The exception was: io.netty.channel.unix.Errors$NativeIoException: bind(..) failed: Address family not supported by protocol"

func TestDiagnosticsExplainPackFailureAndPreservePermissions(t *testing.T) {
	env := newTestEnv(t)
	inst := env.newServerProject(t, "boogaloo")
	dir := inst.AbsoluteDir(env.home)
	for file, body := range map[string]string{
		"variables.txt":     "JAVA_ARGS=\"-Xms6G -Xmx6G\"\n",
		"start.sh":          "#!/bin/bash\nsource ./variables.txt\necho \"${JAVA_ARGS}\" > user_jvm_args.txt\njava @user_jvm_args.txt nogui\n",
		"user_jvm_args.txt": "-Xms6G -Xmx6G\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, line := range []string{
		"**** FAILED TO BIND TO PORT!", familyError,
		"Perhaps a server is already running on that port?",
		"java.lang.NullPointerException: Exception stopping the server",
	} {
		env.app.handleConsoleLine(line, true)
	}
	for i := 0; i < 10; i++ {
		env.app.handleConsoleLine(familyError, false)
	}
	// Simulate a new control-plane process replaying the supervisor backlog.
	reconnected, err := New(env.home, nil)
	if err != nil {
		t.Fatal(err)
	}
	reconnected.handleConsoleLine(familyError, false)
	reconnected.Close()
	events, err := env.app.listEvents(inst.ID, 100)
	if err != nil || len(events) != 2 {
		t.Fatalf("replayed failure should have exactly a generic and a specific event: %+v, %v", events, err)
	}
	for _, e := range events {
		if e.Event == "port_in_use" {
			t.Fatal("the address-family failure was misclassified as a port conflict")
		}
		if e.Severity != SevError || e.Category != CatError {
			t.Fatalf("failure not surfaced as an error: %+v", e)
		}
	}
	for _, role := range []authorization.Role{authorization.RoleViewer, authorization.RoleMember} {
		secret := env.createUser(string(role), "correct horse battery", role)
		c := env.newClient()
		c.mustLogin(string(role), "correct horse battery", secret)
		var out struct {
			Findings []ServerEvent `json:"findings"`
		}
		status, body := c.do("GET", "/api/server/diagnostics", nil, &out)
		if status != 200 || len(out.Findings) != 1 || out.Findings[0].Event != "network_family" {
			t.Fatalf("diagnostic response: %d %s", status, body)
		}
		if !strings.Contains(body, "-Djava.net.preferIPv4Stack=true") {
			t.Fatalf("missing durable pack-specific workaround: %s", body)
		}
		if _, leaked := out.Findings[0].Detail["jvm_source"]; leaked {
			t.Fatalf("jvm_source leaked to %s: %s", role, body)
		}
		_, hasEvidence := out.Findings[0].Detail["evidence"]
		if hasEvidence != authorization.Has(role, authorization.PermConsoleView) {
			t.Fatalf("wrong evidence visibility for %s: %s", role, body)
		}
		_, body = c.do("GET", "/api/events", nil, nil)
		if role == authorization.RoleMember && strings.Contains(body, "NativeIoException") {
			t.Fatal("console evidence leaked through timeline")
		}
	}
	ownerSecret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	owner := env.newClient()
	owner.mustLogin("owner", "correct horse battery", ownerSecret)
	var ownerOut struct {
		Findings []ServerEvent `json:"findings"`
	}
	if status, body := owner.do("GET", "/api/server/diagnostics", nil, &ownerOut); status != 200 ||
		len(ownerOut.Findings) != 1 || ownerOut.Findings[0].Detail["jvm_source"] != "variables.txt" {
		t.Fatalf("owner diagnostics missing jvm_source: %d %s", status, body)
	}
	c := env.newClient()
	if status, _ := c.do("GET", "/api/server/diagnostics", nil, nil); status != 401 {
		t.Fatalf("anonymous diagnostics status = %d, want 401", status)
	}
}

func TestDiagnosticsAreScopedToInstanceAndSupervisorRun(t *testing.T) {
	env := newTestEnv(t)
	inst := env.newServerProject(t, "runs")
	writeRun := func(restart int) {
		t.Helper()
		ps := supervisor.PersistedState{InstanceID: inst.ID, StartedAt: "2026-11-27T08:00:00Z", RestartCount: restart}
		b, _ := json.Marshal(ps)
		if err := config.AtomicWrite(filepath.Join(env.home, config.FileSupState), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeRun(0)
	env.app.handleConsoleLine(familyError, true)
	secret := env.createUser("viewer", "correct horse battery", authorization.RoleViewer)
	c := env.newClient()
	c.mustLogin("viewer", "correct horse battery", secret)
	assertCount := func(want int) {
		t.Helper()
		var out struct {
			Findings []ServerEvent `json:"findings"`
		}
		status, body := c.do("GET", "/api/server/diagnostics", nil, &out)
		if status != 200 || len(out.Findings) != want {
			t.Fatalf("want %d findings, got %d: %d %s", want, len(out.Findings), status, body)
		}
	}
	assertCount(1)
	writeRun(1) // automatic restart, even within the same timestamp second
	assertCount(0)
	env.app.handleConsoleLine(familyError, true)
	assertCount(1)
	env.newServerProject(t, "other")
	assertCount(0)
	if err := env.app.Instances.SetActive(inst.ID); err != nil {
		t.Fatal(err)
	}
	assertCount(1)
	events, _ := env.app.listEvents(inst.ID, 100)
	if len(events) != 2 {
		t.Fatalf("run history was lost or duplicated: %+v", events)
	}
}

func TestDiagnosticEvidenceIsBoundedAndNotBroadcastToOverview(t *testing.T) {
	env := newTestEnv(t)
	env.newServerProject(t, "evidence")
	env.app.handleConsoleLine(familyError+strings.Repeat("x", 4000), true)
	events, _ := env.app.listEvents(0, 10)
	if len(events) != 1 {
		t.Fatalf("missing diagnostic: %+v", events)
	}
	detail := events[0].Detail
	if len([]rune(detail["evidence"].(string))) > 1501 {
		t.Fatal("evidence was not bounded")
	}
	redacted := withoutDiagnosticEvidence(detail, true)
	if redacted["evidence"] != nil || redacted["diagnostic"] == nil || detail["evidence"] == nil {
		t.Fatal("redaction must retain suggestions without mutating stored evidence")
	}
}
