package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/app"
	"github.com/Chansovisoth/Bonghos/internal/backup"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/runtime/systemd"
)

func TestDefaultAndForegroundCommands(t *testing.T) {
	cmd, args := commandAndArgs(nil)
	if cmd != "web" || !reflect.DeepEqual(args, []string{"start"}) {
		t.Fatalf("default = %q %v", cmd, args)
	}
	cmd, args = commandAndArgs([]string{"serve"})
	if cmd != "serve" || len(args) != 0 {
		t.Fatalf("explicit serve = %q %v", cmd, args)
	}
}

func TestHelpDoesNotCreateRuntime(t *testing.T) {
	home := filepath.Join(t.TempDir(), "new-home")
	for _, cmd := range []struct {
		run  func(string, []string) error
		args []string
	}{
		{cmdServer, []string{"status", "--help"}},
		{cmdBackup, []string{"restore", "--help"}},
		{cmdWeb, []string{"logs", "--help"}},
		{cmdUser, []string{"invite", "--help"}},
		{cmdUser, []string{"reset-credentials", "--help"}},
		{cmdConsole, []string{"--help"}},
		{cmdService, []string{"status", "--help"}},
	} {
		if err := cmd.run(home, cmd.args); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(home); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("help touched the runtime: %v", err)
	}
}

func TestRestoreScopeAndTarget(t *testing.T) {
	for _, tc := range []struct {
		args       []string
		ref, scope string
	}{
		{[]string{"backup-1"}, "", ""}, // omitted scope derives from archive type
		{[]string{"backup-1", "--scope", "world_only", "--server=realm"}, "realm", "world_only"},
		{[]string{"--scope=configuration_only", "--server", "2", "backup-1"}, "2", "configuration_only"},
	} {
		ref, id, scope, err := parseRestoreArgs(tc.args)
		if err != nil || ref != tc.ref || id != "backup-1" || scope != tc.scope {
			t.Fatalf("%v returned %q %q %q, error %v", tc.args, ref, id, scope, err)
		}
	}
	for _, args := range [][]string{
		{"backup-1", "--scope"}, {"backup-1", "--scope="},
		{"backup-1", "--scoe", "world_only"}, {"backup-1", "backup-2"},
		{"backup-1", "--scope=world_only", "--scope=full_server"},
		{"backup-1", "--scope", "--server", "2", "world_only"},
		{"backup-1", "--server", "2", "--server=3"},
		{"backup-1", "--server", "--scope=world_only"}, {"--scope=world_only"},
	} {
		if _, _, _, err := parseRestoreArgs(args); err == nil {
			t.Errorf("accepted invalid restore arguments %v", args)
		}
	}
}

func TestServerStatusAndBackupVerificationTarget(t *testing.T) {
	t.Setenv("BONGHOS_NO_SYSTEMD", "1")
	a, err := app.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	// The default 1 GiB reserve exceeds small CI/tmpfs volumes; this test
	// covers backup targeting, not the reserve check.
	a.Cfg.FreeSpaceReserveMB = 0
	a.Backups.RestoreReserve = 0
	java := &instance.Instance{Slug: "java", DisplayName: "Java", ServerType: game.VanillaJava}
	terraria := &instance.Instance{Slug: "terraria", DisplayName: "Terraria", ServerType: game.Terraria}
	for _, inst := range []*instance.Instance{java, terraria} {
		if err := a.Instances.Create(inst); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(inst.AbsoluteDir(a.Home), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.Instances.SetActive(java.ID); err != nil {
		t.Fatal(err)
	}
	if err := serverStatus(a, []string{"--server=terraria"}); err != nil {
		t.Fatal(err)
	}
	if id, err := a.Instances.ActiveID(); err != nil || id != java.ID {
		t.Fatalf("status changed the default server: %d, %v", id, err)
	}
	if err := os.WriteFile(filepath.Join(terraria.AbsoluteDir(a.Home), "serverconfig.txt"), []byte("port=7777\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rec, err := a.RunBackup(context.Background(), terraria, backup.TypeFull, "offline", "manual", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := backupVerify(a, []string{rec.BackupID, "--server", "java"}); err == nil || !strings.Contains(err.Error(), "backup not found for this server") {
		t.Fatalf("wrong-server backup verification: %v", err)
	}
	if err := backupVerify(a, []string{rec.BackupID, "--server=terraria"}); err != nil {
		t.Fatal(err)
	}
	if err := backupVerify(a, []string{rec.BackupID}); err != nil {
		t.Fatalf("legacy verify by backup ID: %v", err)
	}
}

func TestForceStopRejectsExtraArguments(t *testing.T) {
	// No app is provided. Rejection must happen before any server lookup.
	if err := serverForceStop(nil, []string{"--server=27", "--yes", "--stauts"}); err == nil {
		t.Fatal("accepted extra option")
	}
}

func TestWebControlsUseOnlyTheMatchingUserUnit(t *testing.T) {
	home := t.TempDir()
	bin := t.TempDir()
	log := filepath.Join(bin, "calls")
	original := systemd.Command
	systemd.Command = func(name string, args ...string) *exec.Cmd {
		return exec.Command(filepath.Join(bin, name), args...)
	}
	t.Cleanup(func() { systemd.Command = original })
	t.Setenv("BONGHOS_NO_SYSTEMD", "")
	t.Setenv("UNIT_HOME", home)
	t.Setenv("CALL_LOG", log)
	stub := `#!/bin/sh
printf '%s\n' "$*" >> "$CALL_LOG"
if [ "$2" = show ]; then printf '%s\n' "$UNIT_HOME"; fi
exit 0
`
	for _, name := range []string{"systemctl", "journalctl"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(stub), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"start"}, {"restart"}, {"status"}, {"logs", "--lines=12", "--follow"}, {"enable"}, {"disable"}, {"stop"}} {
		if err := cmdWeb(home, args); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	t.Setenv("UNIT_HOME", t.TempDir())
	if err := cmdWeb(home, []string{"stop"}); err == nil {
		t.Fatal("stopped a unit belonging to a different home")
	}
	out, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range []string{
		"--user start bonghos.service", "--user restart bonghos.service",
		"--user status --no-pager bonghos.service", "--user --unit bonghos.service --lines 12 --no-pager --follow",
		"--user enable bonghos.service", "--user disable bonghos.service",
	} {
		if !strings.Contains(string(out), args+"\n") {
			t.Errorf("did not issue %s", args)
		}
	}
	if strings.Count(string(out), "--user stop bonghos.service\n") != 1 {
		t.Fatalf("unexpected stop calls: %s", out)
	}
	if strings.Contains(string(out), "daemon-reload") {
		t.Fatal("routine web commands rewrote service definitions")
	}
}

func TestFirstRunStopsOnEOF(t *testing.T) {
	t.Setenv("BONGHOS_NO_SYSTEMD", "1")
	reader := input
	input.Reset(strings.NewReader(""))
	t.Cleanup(func() { reader.Reset(os.Stdin) })
	if err := cmdSetup(t.TempDir()); !errors.Is(err, io.EOF) {
		t.Fatalf("setup with closed input: %v", err)
	}
}
