package app

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/monitoring"
	ws "github.com/gorilla/websocket"
)

func TestHostPerformanceWithoutServerSelection(t *testing.T) {
	env := newTestEnv(t)
	const path = "/api/metrics/host?history=1"
	client := env.newClient()
	if status, _ := client.do(http.MethodGet, path, nil, nil); status != 401 {
		t.Fatalf("anonymous host metrics: %d", status)
	}
	secret := env.createUser("owner", "fixture account password", authorization.RoleOwner)
	client.mustLogin("owner", "fixture account password", secret)
	previous := &monitoring.Sample{
		CollectedAt:  time.Now().Add(-time.Minute).UTC().Format(time.RFC3339),
		HostMemTotal: 1024, RSSBytes: 400,
	}
	monitoring.StoreSample(env.app.DB, 200, previous)
	monitoring.StoreSample(env.app.DB, 201, previous)
	monitoring.StoreSample(env.app.DB, 0, &monitoring.Sample{
		CollectedAt: time.Now().UTC().Format(time.RFC3339), HostMemTotal: 1024,
	})
	var snapshot hostPerformanceSnapshot
	code, body := client.do(http.MethodGet, path, nil, &snapshot)
	if code != 200 || snapshot.Host == nil || len(snapshot.Servers) != 0 || len(snapshot.History) != 2 || snapshot.History[0].HostMemTotal != 1024 || snapshot.History[0].RSSBytes != 0 {
		t.Fatalf("host metrics with no projects: %d %s", code, body)
	}

	if runtime.GOOS != "windows" {
		for _, name := range []string{"first-running", "second-running"} {
			server := createScopedFixture(t, env.app, name)
			state := []byte(fmt.Sprintf(`{"instance_id":%d,"state":"running","script_pid":%d,"pgid":%d}`, server.ID, os.Getpid(), testGroupID()))
			if err := config.AtomicWrite(config.SupervisorState(env.home, server.ID), state, 0600); err != nil {
				t.Fatal(err)
			}
		}
		createScopedFixture(t, env.app, "stopped")
		code, body = client.do(http.MethodGet, path, nil, &snapshot)
		if code != 200 || len(snapshot.Servers) != 2 || snapshot.Servers[0].RSSBytes == nil || *snapshot.Servers[0].RSSBytes <= 0 || strings.Contains(body, "process_pid") {
			t.Fatalf("host metrics for two active projects: %d %s", code, body)
		}
	}

	req, _ := http.NewRequest(http.MethodGet, env.server.URL, nil)
	headers := http.Header{}
	for _, cookie := range client.http.Jar.Cookies(req.URL) {
		headers.Add("Cookie", cookie.String())
	}
	conn, _, err := ws.DefaultDialer.Dial("ws"+strings.TrimPrefix(env.server.URL, "http")+"/api/ws", headers)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err = conn.WriteJSON(map[string]any{"action": "subscribe", "topic": "host_performance", "interval_seconds": 1}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go env.app.liveMetricsLoop(ctx)
	if err = conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var event struct {
		Topic    string                  `json:"topic"`
		ServerID int64                   `json:"server_id"`
		Data     hostPerformanceSnapshot `json:"data"`
	}
	if err = conn.ReadJSON(&event); err != nil || event.Topic != "host_performance" || event.ServerID != 0 || len(event.Data.Servers) != len(snapshot.Servers) {
		t.Fatalf("host stream independent of selection: %+v %v", event, err)
	}
}
