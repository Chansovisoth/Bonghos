package app

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/monitoring"
)

func TestPerformanceDataAndStorage(t *testing.T) {
	env := newTestEnv(t)
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	client := env.newClient()
	client.mustLogin("owner", "correct horse battery", secret)
	server := createScopedFixture(t, env.app, "performance-data")
	sample := env.app.collectSample(server.ID)
	if len(sample.CPUCores) == 0 || sample.HostMemTotal <= 0 {
		t.Fatalf("host data missing: %+v", sample)
	}
	temperature := 42.5
	sample.CPUTempCelsius = &temperature
	sample.JVMXmxBytes = 4 << 30
	monitoring.StoreSample(env.app.DB, server.ID, sample)
	history, err := monitoring.History(env.app.DB, server.ID, time.Now().Add(-time.Minute), 100)
	if err != nil || len(history) != 1 {
		t.Fatalf("history: %+v %v", history, err)
	}
	if history[0].CPUTempCelsius == nil || *history[0].CPUTempCelsius != temperature || history[0].JVMXmxBytes != 4<<30 {
		t.Fatalf("telemetry lost: %+v", history[0])
	}
	var storage struct {
		DiskTotal int64 `json:"disk_total"`
		Bonghos   int64 `json:"bonghos_dir_bytes"`
		Servers   int64 `json:"server_dir_bytes"`
	}
	if status, body := client.do(http.MethodGet, "/api/metrics/storage", nil, &storage); status != http.StatusOK {
		t.Fatalf("storage: %d %s", status, body)
	}
	if storage.DiskTotal <= 0 || storage.Bonghos <= 0 || storage.Servers <= 0 {
		t.Fatalf("storage response: %+v", storage)
	}
	anon := env.newClient()
	if status, _ := anon.do(http.MethodGet, "/api/metrics/storage", nil, nil); status != http.StatusUnauthorized {
		t.Fatalf("anonymous status %d", status)
	}
}
func TestPerformanceStorageDoesNotFollowSymlinks(t *testing.T) {
	root := t.TempDir()
	external := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "servers"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "servers", "file"), []byte("1234"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(external, "file"), []byte("not counted"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(external, filepath.Join(root, "servers", "linked")); err != nil {
		t.Fatal(err)
	}
	sizes, err := dirSizes(context.Background(), root)
	if err != nil || sizes["total"] != 4 || sizes["servers"] != 4 {
		t.Fatalf("sizes=%v error=%v", sizes, err)
	}
}
