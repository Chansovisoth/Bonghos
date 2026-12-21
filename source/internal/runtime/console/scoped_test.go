package console

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/host"
)

func TestDialPrefersScopedConsoleWithLegacyState(t *testing.T) {
	home := t.TempDir()
	const id = 7
	path := config.SupervisorSocket(home, id)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := config.AtomicWrite(config.SupervisorState(home, 0), []byte(`{"instance_id":7}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".token", []byte("scope-fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	listener, err := host.Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	done := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		if _, err = readFrame(conn); err == nil {
			err = writeFrame(conn, &Message{Type: "status", State: "running"})
		}
		done <- err
	}()
	client, err := Dial(home, id)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	_ = client.conn.SetDeadline(time.Now().Add(3 * time.Second))
	message, err := client.Read()
	if err != nil || message.State != "running" {
		t.Fatalf("scoped console response: %v, %v", message, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestDialTokenWindowsPathWithoutSocket(t *testing.T) {
	home := t.TempDir()
	const id = 7
	scoped := config.SupervisorSocket(home, id)
	legacy := config.SupervisorSocket(home, 0)
	if err := os.MkdirAll(filepath.Dir(scoped), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := config.AtomicWrite(config.SupervisorState(home, 0), []byte(`{"instance_id":7}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy+".token", []byte("legacy"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(scoped+".token", []byte("scoped"), 0o600); err != nil {
		t.Fatal(err)
	}
	path, token, err := dialToken(home, id)
	if err != nil || path != scoped || string(token) != "scoped" {
		t.Fatalf("scoped token: %q, %v", path, err)
	}
	if err := os.Remove(scoped + ".token"); err != nil {
		t.Fatal(err)
	}
	path, token, err = dialToken(home, id)
	if err != nil || path != legacy || string(token) != "legacy" {
		t.Fatalf("legacy token: %q, %v", path, err)
	}
	if _, _, err = dialToken(home, id+1); !os.IsNotExist(err) {
		t.Fatalf("unexpected fallback for another server: %v", err)
	}
}
