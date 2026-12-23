//go:build windows

package main

import (
	"context"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/app"
	"github.com/Chansovisoth/Bonghos/internal/auth"
	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/host"
	"golang.org/x/sys/windows/svc/mgr"
)

func TestWindowsReleaseRuntime(t *testing.T) {
	candidate := os.Getenv("BONGHOS_WINDOWS_SMOKE_EXE")
	if candidate == "" {
		t.Fatal("BONGHOS_WINDOWS_SMOKE_EXE must point to the Windows candidate")
	}
	base, err := os.MkdirTemp(os.Getenv("SystemDrive")+`\`, "Bonghos release ")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	exe := filepath.Join(base, "bonghos.exe")
	if err := copySmokeCandidate(candidate, exe); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(base, "Game data សាកល្បង")
	initWindowsSmokeHome(t, home)
	invoke := func(args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		output, err := exec.CommandContext(ctx, exe, append([]string{"--home", home}, args...)...).CombinedOutput()
		return strings.TrimSpace(string(output)), err
	}
	run := func(args ...string) string {
		t.Helper()
		output, err := invoke(args...)
		if err != nil {
			t.Fatalf("%v: %v: %s", args, err, output)
		}
		return output
	}
	stop := func() {
		t.Helper()
		run("web", "stop")
		for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
			if _, err := invoke("web", "status"); err != nil {
				return
			}
		}
		t.Fatal("panel process did not close its control pipe")
	}
	if got := run("version"); got != "bonghos 0.3.0" {
		t.Fatalf("unexpected version %q", got)
	}
	t.Cleanup(func() { _, _ = invoke("web", "stop") })
	run("web", "start")
	if !panelHealthy(run("web", "status")) {
		t.Fatal("portable panel is not healthy")
	}
	snapshot := filepath.Join(base, "backup.sqlite")
	run("database-snapshot", snapshot)
	if info, err := os.Stat(snapshot); err != nil || info.Size() == 0 {
		t.Fatalf("portable database snapshot is missing: %v", err)
	}
	stop()
	t.Log("Portable loopback panel, SQLite snapshot and graceful shutdown passed")

	manager, err := mgr.Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Disconnect()
	if service, err := manager.OpenService("Bonghos"); err == nil {
		service.Close()
		t.Fatal("expected a fresh runner without an existing Bonghos service")
	}
	t.Cleanup(func() {
		_, _ = invoke("web", "stop")
		_, _ = invoke("service", "uninstall")
	})
	run("service", "install")
	if host.ServiceAccess(home) == "" {
		t.Fatal("service account or configured data directory does not match")
	}
	run("web", "start")
	if !panelHealthy(run("web", "status")) {
		t.Fatal("panel started by SCM is not healthy")
	}
	stop()
	run("service", "uninstall")
	t.Log("Service registration, virtual account, loopback panel and uninstall passed")
}

func initWindowsSmokeHome(t *testing.T, home string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	a, err := app.New(home, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.Cfg.Port = port
	if err := config.Save(home, a.Cfg); err != nil {
		t.Fatal(err)
	}
	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.Auth.CreateUser("smoke-owner", "temporary windows smoke password", secret, authorization.RoleOwner); err != nil {
		t.Fatal(err)
	}
}

func copySmokeCandidate(source, destination string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.Create(destination)
	if err != nil {
		return err
	}
	_, err = io.Copy(output, input)
	if closeErr := output.Close(); err == nil {
		err = closeErr
	}
	return err
}
