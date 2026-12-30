package supervisor

import (
	"bufio"
	"context"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/host"
)

func TestReadConsoleLineDrainsOverlongLine(t *testing.T) {
	// A line far beyond the old 1 MiB scanner cap must be truncated, not
	// stop the reader: the following line still arrives.
	input := strings.Repeat("x", 2<<20) + "\nnext line\npartial"
	r := bufio.NewReaderSize(strings.NewReader(input), 32*1024)
	line, ok := readConsoleLine(r)
	if !ok || len(line) > maxRawConsoleLine+len(" …[truncated]") || !strings.HasSuffix(line, "…[truncated]") {
		t.Fatalf("overlong line: ok=%v len=%d", ok, len(line))
	}
	if line, ok = readConsoleLine(r); !ok || line != "next line" {
		t.Fatalf("line after overlong = %q, %v", line, ok)
	}
	if line, ok = readConsoleLine(r); !ok || line != "partial" {
		t.Fatalf("partial final line = %q, %v", line, ok)
	}
	if _, ok = readConsoleLine(r); ok {
		t.Fatal("expected EOF")
	}
}

func TestReadConsoleLineCarriageReturnRedraw(t *testing.T) {
	r := bufio.NewReader(strings.NewReader("progress 10%\rprogress 100%\r\n"))
	line, ok := readConsoleLine(r)
	if !ok || line != "progress 100%" {
		t.Fatalf("redraw line = %q, %v", line, ok)
	}
}

// The wrapper exits while a same-group child inherits stdout. wait must
// kill the group instead of blocking on console EOF forever.
func TestWaitKillsGroupHoldingConsole(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("pipe/job variant covered by the bounded wait")
	}
	cmd := exec.Command("sh", "-c", "sleep 30 & echo started; exit 0")
	host.Detach(cmd)
	cleanup, err := prepareJob(cmd, New(Config{}))
	if err != nil {
		t.Fatal(err)
	}
	tty, output, err := startConsole(cmd, true)
	if err != nil {
		t.Fatal(err)
	}
	s := &Supervisor{
		cfg:       Config{ServerDir: t.TempDir()},
		state:     StateStarting,
		cmd:       cmd,
		tty:       tty,
		closeJob:  cleanup,
		scriptPID: cmd.Process.Pid,
		subs:      map[chan string]bool{},
	}
	s.pgid, _ = group(cmd.Process.Pid)
	done := make(chan struct{})
	s.readerDone = done
	go func() {
		defer close(done)
		defer output.Close()
		s.readConsole(output)
	}()
	result := make(chan int, 1)
	go func() {
		code, _ := s.wait(context.Background())
		result <- code
	}()
	select {
	case code := <-result:
		if code != 0 {
			t.Fatalf("wait exit code = %d", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("wait hung on a child holding the console pipe")
	}
}
