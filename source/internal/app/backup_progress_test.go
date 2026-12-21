package app

import "testing"

func TestBackupProgressEndpoint(t *testing.T) {
	env := newTestEnv(t)
	client := updateOwner(t, env)
	progress := backupProgress{ID: "backup-7", InstanceID: 7, Kind: "backup", Stage: "archiving", Bytes: 10, Total: 100}
	env.app.backupProgress.Store(progress.InstanceID, progress)
	var current []backupProgress
	if status, body := client.do("GET", "/api/backups/progress", nil, &current); status != 200 || len(current) != 1 || current[0] != progress {
		t.Fatalf("backup progress %d %s", status, body)
	}
	env.app.backupProgress.Delete(progress.InstanceID)
	if status, body := client.do("GET", "/api/backups/progress", nil, &current); status != 200 || len(current) != 0 {
		t.Fatalf("cleared progress %d %s", status, body)
	}
}
