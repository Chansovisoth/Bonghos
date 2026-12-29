package console

import (
	"bytes"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"
)

// The command goroutine and the live-line writer share one connection;
// concurrent frames must not interleave on the wire.
func TestFrameConnSerializesConcurrentWrites(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	frames := &frameConn{conn: server}
	const writers, each = 4, 25
	readErr := make(chan error, 1)
	go func() {
		for i := 0; i < writers*each; i++ {
			m, err := readFrame(client)
			if err != nil {
				readErr <- err
				return
			}
			if m.Type != "line" && m.Type != "error" {
				readErr <- errors.New("corrupt frame type " + m.Type)
				return
			}
		}
		readErr <- nil
	}()
	var wg sync.WaitGroup
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < each; i++ {
				kind := "line"
				if (w+i)%2 == 0 {
					kind = "error"
				}
				if err := frames.write(&Message{Type: kind, Line: strings.Repeat("x", 4096), Error: "boom"}); err != nil {
					t.Error(err)
					return
				}
			}
		}(w)
	}
	wg.Wait()
	if err := <-readErr; err != nil {
		t.Fatalf("reading concurrent frames: %v", err)
	}
}

func TestWriteFrameTruncatesOverlongLine(t *testing.T) {
	var buf bytes.Buffer
	if err := writeFrame(&buf, &Message{Type: "line", Line: strings.Repeat("y", 200*1024)}); err != nil {
		t.Fatal(err)
	}
	m, err := readFrame(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(m.Line, "…[truncated]") || len(m.Line) > maxFrame {
		t.Fatalf("line len %d, suffix %q", len(m.Line), m.Line[len(m.Line)-16:])
	}
}
