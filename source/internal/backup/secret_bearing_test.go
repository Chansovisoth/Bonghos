package backup

import (
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/game"
)

// B3: a secret nested inside an otherwise clean included root flags the
// whole archive, at creation and when read back.
func TestNestedSecretFlagsBackup(t *testing.T) {
	m, target, _ := scopeFixture(t, game.VanillaJava, map[string]string{
		"world/level.dat":        "overworld",
		"world/data/.env":        "api-key=<redacted>",
		"world/playerdata/a.dat": "player",
	})
	// No top-level secret in scope: only the nested .env can flag it.
	rec, err := m.Create(target, TypeWorld, "offline", "manual", 0, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !rec.SecretBearing {
		t.Error("backup with nested world/data/.env not flagged secret-bearing at creation")
	}
	got, err := m.Get(rec.BackupID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.SecretBearing {
		t.Error("backup with nested world/data/.env not flagged secret-bearing on read")
	}
	list, err := m.List(target.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v %v", list, err)
	}
	if !list[0].SecretBearing {
		t.Error("backup with nested world/data/.env not flagged secret-bearing in list")
	}
}

// B3 legacy: an archive recorded before per-entry flagging (unknown flag,
// top-level manifest only) is scanned on read and the verdict persisted.
func TestLegacyBackupSecretScanOnRead(t *testing.T) {
	m, target, _ := scopeFixture(t, game.VanillaJava, map[string]string{
		"world/level.dat": "overworld",
		"world/data/.env": "api-key=<redacted>",
	})
	rec, err := m.Create(target, TypeWorld, "offline", "manual", 0, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.DB.Exec(`UPDATE backups SET secret_bearing=NULL,
		included_paths='[{"path":"world","is_dir":true}]' WHERE backup_id=?`, rec.BackupID); err != nil {
		t.Fatal(err)
	}
	got, err := m.Get(rec.BackupID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.SecretBearing {
		t.Error("legacy backup with nested secret not flagged after scan")
	}
	var stored *int64
	if err := m.DB.QueryRow(`SELECT secret_bearing FROM backups WHERE backup_id=?`,
		rec.BackupID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored == nil || *stored != 1 {
		t.Errorf("scanned verdict not persisted: %v", stored)
	}
}
