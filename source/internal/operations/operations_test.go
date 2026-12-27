package operations

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/config"
)

func TestWaitServerLockQueuesBehindHolder(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, config.DirRuntime), 0o700); err != nil {
		t.Fatal(err)
	}
	release, err := ServerLock(home, 1)
	if err != nil {
		t.Fatal(err)
	}
	// A different server is never blocked.
	other, err := ServerLock(home, 2)
	if err != nil {
		t.Fatalf("different server blocked: %v", err)
	}
	other()

	done := make(chan error, 1)
	go func() {
		waited, err := WaitServerLock(context.Background(), home, 1)
		if err == nil {
			waited()
		}
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("queued lock returned early: %v", err)
	case <-time.After(250 * time.Millisecond):
	}
	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("queued lock failed: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("queued lock never acquired")
	}
}

func TestWaitServerLockHonoursCancellation(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, config.DirRuntime), 0o700); err != nil {
		t.Fatal(err)
	}
	release, err := ServerLock(home, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if _, err := WaitServerLock(ctx, home, 1); err == nil {
		t.Fatal("expected cancellation")
	}
}
