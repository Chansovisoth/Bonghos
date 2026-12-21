package supervisor

import (
	"bufio"
	"context"
	"fmt"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/host"
)

func TestWindowsGameConsole(t *testing.T) {
	if os.Getenv("BONGHOS_TEST_GAME") == "1" {
		scanner := bufio.NewScanner(os.Stdin)
		if scanner.Scan() && scanner.Text() == "playing" && scanner.Scan() && scanner.Text() == "save" {
			fmt.Println("saved")
			return
		}
		t.Fatal("missing console input")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWindowsGameConsole$")
	cmd.Env = append(os.Environ(), "BONGHOS_TEST_GAME=1")
	host.Detach(cmd)
	cleanup, err := prepareJob(cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	input, output, err := startConsole(cmd, true)
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	s := Supervisor{cfg: Config{Profile: game.Profile{ID: game.Terraria}}, state: StateRunning, tty: input}
	defer input.Close()
	if err = s.SendCommand("/playing"); err != nil {
		t.Fatal(err)
	}
	if err = s.SendCommand("save"); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(output)
	if !scanner.Scan() || scanner.Text() != "saved" {
		t.Fatal("no save acknowledgement", scanner.Err())
	}
	if err = cmd.Wait(); err != nil {
		t.Fatal(err)
	}
}
