package app

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/gorilla/websocket"
)

func TestLiveMetricsStreamForSelectedServer(t *testing.T) {
	env := newTestEnv(t)
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	client := env.newClient()
	client.mustLogin("owner", "correct horse battery", secret)
	server := createScopedFixture(t, env.app, "metrics-stream")
	req, _ := http.NewRequest("GET", env.server.URL, nil)
	headers := http.Header{}
	for _, cookie := range client.http.Jar.Cookies(req.URL) {
		headers.Add("Cookie", cookie.String())
	}
	url := fmt.Sprintf("ws%s/api/servers/%d/ws", strings.TrimPrefix(env.server.URL, "http"), server.ID)
	conn, _, err := websocket.DefaultDialer.Dial(url, headers)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, topic := range []string{"performance", "overview_performance"} {
		if err := conn.WriteJSON(map[string]any{"action": "subscribe", "topic": topic, "interval_seconds": 1}); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go env.app.liveMetricsLoop(ctx)
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for seen["performance"] < 2 || seen["overview_performance"] < 2 {
		var event struct {
			Topic    string `json:"topic"`
			ServerID int64  `json:"server_id"`
			Type     string `json:"type"`
			Data     struct {
				HostMemTotal int64 `json:"host_mem_total"`
			} `json:"data"`
		}
		if err := conn.ReadJSON(&event); err != nil {
			t.Fatal(err)
		}
		if event.ServerID != server.ID || event.Type != "sample" || event.Data.HostMemTotal <= 0 {
			t.Fatalf("unexpected event: %+v", event)
		}
		seen[event.Topic]++
	}
}
