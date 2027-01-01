package download

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"
)

// C8: a body that stalls mid-download must fail at the idle timeout,
// not hold the import slot until the total timeout. The pause wait
// (WaitForTransfer) is intentional and must not count as a stall.
func TestFetchBodyStallTimesOut(t *testing.T) {
	// StallReader is exercised directly: the transport is SSRF-guarded
	// and cannot be pointed at a local test server.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pr, pw := io.Pipe()
	defer pw.Close()
	// Like a real HTTP body, the read aborts when ctx is cancelled.
	go func() { <-ctx.Done(); _ = pw.CloseWithError(ctx.Err()) }()
	go func() { _, _ = pw.Write([]byte("partial")) }()
	r := StallReader(ctx, cancel, pr, 100*time.Millisecond)
	buf := make([]byte, 64)
	if n, err := r.Read(buf); n != 7 || err != nil {
		t.Fatalf("first read n=%d err=%v", n, err)
	}
	start := time.Now()
	_, err := r.Read(buf)
	if !errors.Is(err, ErrStalled) {
		t.Fatalf("stall read err=%v, want ErrStalled", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("stall detection took too long")
	}
	select {
	case <-ctx.Done():
	default:
		t.Fatal("stall did not cancel the download context")
	}
}

func TestStallReaderPauseWaitExcluded(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	body := &slowBody{delay: 10 * time.Millisecond}
	// Pause wait (300ms) far exceeds the stall timeout (50ms); the
	// read after the pause must still succeed.
	r := ControlledReader(ctx, StallReader(ctx, cancel, body, 50*time.Millisecond),
		func(context.Context) error { time.Sleep(300 * time.Millisecond); return nil })
	buf := make([]byte, 64)
	n, err := r.Read(buf)
	if err != nil || n == 0 {
		t.Fatalf("paused read n=%d err=%v", n, err)
	}
}

type slowBody struct{ delay time.Duration }

func (b *slowBody) Read(p []byte) (int, error) {
	time.Sleep(b.delay)
	copy(p, "data")
	return 4, nil
}
