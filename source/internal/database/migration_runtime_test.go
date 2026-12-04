package database

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/Chansovisoth/Bonghos/migrations"
)

func TestRuntimeMigrationPreservesExistingProjectData(t *testing.T) {
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "upgrade.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, name := range []string{"0001_initial.sql", "0002_server_events.sql"} {
		data, err := migrations.FS.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(data)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`PRAGMA user_version=2;
		INSERT INTO instances(id,slug,display_name,source_type,server_directory,external_directory,created_at,updated_at)
			VALUES (42,'old-world','Old world','external-directory-link','/mnt/worlds/old',1,'old','old');
		UPDATE active_instance SET instance_id=42 WHERE id=1;
		INSERT INTO schedules(id,instance_id,name,schedule_type,schedule_expression,action,created_at,updated_at)
			VALUES(17,42,'Backup','daily','06:10','create_backup','old','old');
		INSERT INTO schedule_runs(id,schedule_id,lease_key,planned_at,status) VALUES (19,17,'legacy-key','old','succeeded');
		INSERT INTO backups(backup_id,instance_id,instance_slug,display_name,backup_type,consistency_mode,archive_path,archive_format,created_at)
			VALUES('legacy-backup',42,'old-world','Old world','full_server','offline','backups/legacy.tar.zst','tar.zst','old');`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	var active, external, scheduleID, runID, backupServer, sequence int64
	var dir, archive string
	err = db.QueryRow(`SELECT a.instance_id,i.server_directory,i.external_directory,s.id,r.id,b.instance_id,b.archive_path,q.last_id
		FROM active_instance a JOIN instances i ON i.id=a.instance_id JOIN schedules s ON s.instance_id=i.id
		JOIN schedule_runs r ON r.schedule_id=s.id JOIN backups b ON b.instance_id=i.id CROSS JOIN instance_id_sequence q`).
		Scan(&active, &dir, &external, &scheduleID, &runID, &backupServer, &archive, &sequence)
	if err != nil {
		t.Fatal(err)
	}
	if active != 42 || external != 1 || scheduleID != 17 || runID != 19 || backupServer != 42 || sequence != 42 ||
		dir != "/mnt/worlds/old" || archive != "backups/legacy.tar.zst" {
		t.Fatalf("migration changed existing targets: active=%d directory=%q external=%d schedule=%d run=%d backup_server=%d archive=%q sequence=%d",
			active, dir, external, scheduleID, runID, backupServer, archive, sequence)
	}
}

func TestCombineRuntimeAndSettingsMigrationHistories(t *testing.T) {
	for _, history := range []string{"runtime-preview", "settings-release"} {
		t.Run(history, func(t *testing.T) {
			db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "upgrade.db")+"?_foreign_keys=on")
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			files, err := migrations.FS.ReadDir(".")
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range files {
				name := entry.Name()
				if history == "runtime-preview" {
					if name > "0002_server_events.sql" && name != "0025_server_runtime.sql" {
						continue
					}
				} else if name >= "0025" {
					continue
				}
				body, err := migrations.FS.ReadFile(name)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := db.Exec(string(body)); err != nil {
					t.Fatalf("%s: %v", name, err)
				}
			}
			if _, err := db.Exec(`
				INSERT INTO instances(id,slug,display_name,source_type,server_directory,external_directory,created_at,updated_at)
					VALUES (42,'old-world','Old world','external-directory-link','/mnt/worlds/old',1,'old','old'),
					       (43,'other','Other','existing-directory','servers/other',0,'old','old');
				UPDATE active_instance SET instance_id=42 WHERE id=1;
				INSERT INTO schedules(id,instance_id,name,schedule_type,schedule_expression,action,created_at,updated_at)
					VALUES(17,42,'Backup','daily','06:10','create_backup','old','old');
				INSERT INTO schedule_runs(id,schedule_id,lease_key,planned_at,status) VALUES (19,17,'legacy-key','old','queued');
				INSERT INTO backups(backup_id,instance_id,instance_slug,display_name,backup_type,consistency_mode,archive_path,archive_format,created_at)
					VALUES('legacy-backup',42,'old-world','Old world','full_server','offline','backups/legacy.tar.zst','tar.zst','old');
			`); err != nil {
				t.Fatal(err)
			}
			if history == "runtime-preview" {
				if _, err := db.Exec(`PRAGMA user_version=3;
					UPDATE instance_id_sequence SET last_id=91 WHERE singleton=1;
					UPDATE schedule_runs SET retry_at='next' WHERE id=19;
					INSERT INTO server_connections(instance_id,public_address) VALUES(42,'existing.example')`); err != nil {
					t.Fatal(err)
				}
			} else if _, err := db.Exec(`PRAGMA user_version=24;
				INSERT INTO notification_bots(server_id,name,provider,token_enc,destination_id,created_at,updated_at)
					VALUES(42,'Existing bot','telegram',X'CAFE','-1001111111111','','');
				INSERT INTO server_playit_tunnels(instance_id,tunnel_id,public_address,local_port)
					VALUES(42,'existing-tunnel','old.example',25565);
				UPDATE playit_settings SET agent_secret_enc=X'BEEF' WHERE id=1;
			`); err != nil {
				t.Fatal(err)
			}

			for range 2 {
				if err := Migrate(db); err != nil {
					t.Fatal(err)
				}
			}
			if version, err := Version(db); err != nil || version != 28 {
				t.Fatalf("combined schema version = %d, %v", version, err)
			}
			if err := IntegrityCheck(db); err != nil {
				t.Fatal(err)
			}
			var active, schedule, run, backup, sequence int64
			var directory, archive string
			if err := db.QueryRow(`SELECT a.instance_id, i.server_directory, s.id, r.id, b.instance_id, q.last_id, b.archive_path
				FROM active_instance a JOIN instances i ON i.id=a.instance_id JOIN schedules s ON s.instance_id=i.id
				JOIN schedule_runs r ON r.schedule_id=s.id JOIN backups b ON b.instance_id=i.id CROSS JOIN instance_id_sequence q`).
				Scan(&active, &directory, &schedule, &run, &backup, &sequence, &archive); err != nil {
				t.Fatal(err)
			}
			if active != 42 || directory != "/mnt/worlds/old" || schedule != 17 || run != 19 || backup != 42 || archive != "backups/legacy.tar.zst" {
				t.Fatalf("bad upgraded data: %d %q %d %d %d %q", active, directory, schedule, run, backup, archive)
			}
			if history == "runtime-preview" {
				var retry, address string
				if err := db.QueryRow(`SELECT retry_at,public_address FROM schedule_runs CROSS JOIN server_connections`).Scan(&retry, &address); err != nil {
					t.Fatal(err)
				}
				if sequence != 91 || retry != "next" || address != "existing.example" {
					t.Fatalf("runtime-specific state changed: %d %q %q", sequence, retry, address)
				}
			} else {
				var tunnel, botToken, agentSecret string
				if err := db.QueryRow(`SELECT server_playit_tunnels.tunnel_id,hex(token_enc),hex(agent_secret_enc)
					FROM server_playit_tunnels JOIN notification_bots ON server_id=instance_id CROSS JOIN playit_settings
					WHERE instance_id=42`).Scan(&tunnel, &botToken, &agentSecret); err != nil {
					t.Fatal(err)
				}
				if sequence != 43 || tunnel != "existing-tunnel" || botToken != "CAFE" || agentSecret != "BEEF" {
					t.Fatalf("integration state changed: sequence=%d tunnel=%q", sequence, tunnel)
				}
			}
		})
	}
}

func TestNotificationRouteMigrationPreservesEffectiveSettings(t *testing.T) {
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "routes.db")+"?_foreign_keys=on")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	files, err := migrations.FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if file.Name() >= "0028" {
			break
		}
		body, err := migrations.FS.ReadFile(file.Name())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(body)); err != nil {
			t.Fatalf("%s: %v", file.Name(), err)
		}
	}
	if _, err := db.Exec(`PRAGMA user_version=27;
		INSERT INTO instances(id,slug,display_name,source_type,server_directory,created_at,updated_at)
			VALUES(17,'world','World','existing-directory','servers/world','old','old');
		INSERT INTO notification_bots(id,server_id,name,provider,token_enc,destination_id,created_at,updated_at,notify_server_started,notify_player_joined)
			VALUES(1,17,'Old bot','telegram',X'CAFE','-100111','old','old',1,0),
			      (2,NULL,'Unassigned bot','discord',X'BEEF','123456789012345678','old','old',1,1);
		INSERT INTO notification_bot_destinations(bot_id,destination_id,thread_id,added_at,notify_server_started,notify_player_joined)
			VALUES(1,'-100111',42,'old',0,1), (2,'123456789012345678',0,'old',NULL,NULL)`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct{ bot, server, thread, started, joined int }{{1, 17, 42, 0, 1}, {2, 0, 0, 1, 1}} {
		var server, thread, started, joined int
		var addedAt string
		err := db.QueryRow(`SELECT COALESCE(r.server_id,0),r.thread_id,r.notify_server_started,r.notify_player_joined,d.added_at
			FROM notification_bot_routes r JOIN notification_bot_destinations d USING(bot_id,destination_id,thread_id)
			WHERE r.bot_id=?`, want.bot).Scan(&server, &thread, &started, &joined, &addedAt)
		if err != nil || server != want.server || thread != want.thread || started != want.started || joined != want.joined || addedAt != "old" {
			t.Fatalf("bot %d: server=%d topic=%d start=%d join=%d date=%q, %v", want.bot, server, thread, started, joined, addedAt, err)
		}
	}
	if err := IntegrityCheck(db); err != nil {
		t.Fatal(err)
	}
}
