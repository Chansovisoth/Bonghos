package supervisor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/game"
)

// B5: Hytale device-code (operator) lines stay in live history for
// Console Use holders but never enter the durable console log, which
// Files Manage could otherwise read.
func TestOperatorLinesStayOutOfDurableLog(t *testing.T) {
	dir := t.TempDir()
	profile, err := game.Lookup(game.Hytale)
	if err != nil {
		t.Fatal(err)
	}
	s := &Supervisor{
		cfg:  Config{ServerDir: dir, Profile: profile},
		subs: map[chan string]bool{},
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.WriteString("Hytale Server Booted!\n" +
		"Enter code: FIXTURE-CODE\n" +
		"Or visit: https://accounts.hytale.com/device?user_code=FIXTURE-CODE\n" +
		"ordinary line\n"); err != nil {
		t.Fatal(err)
	}
	writer.Close()
	s.readConsole(reader)
	reader.Close()

	data, err := os.ReadFile(filepath.Join(dir, "logs", "bonghos-console.log"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "FIXTURE-CODE") {
		t.Errorf("durable console log contains device code:\n%s", data)
	}
	if !strings.Contains(string(data), "ordinary line") {
		t.Errorf("durable console log lost ordinary lines:\n%s", data)
	}
	history, _, cancel := s.Subscribe()
	defer cancel()
	joined := strings.Join(history, "\n")
	if !strings.Contains(joined, "FIXTURE-CODE") {
		t.Error("operator line missing from live history for Console Use")
	}
}
