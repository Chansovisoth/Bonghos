package console

import (
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func TestInteractiveDetachesOnEOF(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	done := make(chan error, 1)
	go func() {
		done <- (&Client{conn: client}).Interactive(strings.NewReader(""), io.Discard)
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("console remained attached after stdin closed")
	}
}
