package host

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWindowsIPCAndLocks(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Private សាកល្បង")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := PrivateDir(dir, ""); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "test.pipe")
	l, err := Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		c, err := l.Accept()
		if err == nil {
			defer c.Close()
			c.Write([]byte("ok"))
		}
	}()
	c, err := Dial(path, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	data := make([]byte, 2)
	if _, err := io.ReadFull(c, data); err != nil || string(data) != "ok" {
		t.Fatal(err)
	}
	lock := filepath.Join(dir, "test.lock")
	f, err := os.Create(lock)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := os.OpenFile(lock, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	if err = TryShared(f); err != nil {
		t.Fatal(err)
	}
	if err = TryLock(g); !errors.Is(err, Busy) {
		t.Fatal("expected lock contention", err)
	}
	f.Close()
	if err = TryLock(g); err != nil {
		t.Fatal(err)
	}
}
