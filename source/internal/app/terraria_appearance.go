package app

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
)

// storedTerrariaAppearance is one merged last-seen appearance record.
type storedTerrariaAppearance struct {
	Username   string
	UpdatedAt  string
	Appearance game.TerrariaAppearance
}

// syncTerrariaAppearances merges the TShock plugin file (when present) into
// the database and returns every stored appearance for the server, keyed by
// lower-cased username. Merging never regresses: an entry only replaces the
// stored one when its updated_at is at least as new, so restoring an old
// server folder or plugin file cannot rewind a player's look. A missing
// plugin file (vanilla Terraria) simply returns what is already stored.
func (a *App) syncTerrariaAppearances(inst *instance.Instance) (map[string]storedTerrariaAppearance, error) {
	entries, readErr := game.ReadTerrariaAppearances(inst.AbsoluteDir(a.Home))
	// A broken plugin file must not hide appearances already stored.
	for _, entry := range entries {
		data, err := json.Marshal(entry.Appearance)
		if err != nil {
			continue
		}
		updated := entry.UpdatedAt
		if updated.IsZero() {
			updated = time.Now().UTC()
		}
		if _, err := a.DB.Exec(`INSERT INTO terraria_appearances (instance_id, username, appearance_json, updated_at)
			VALUES (?, ?, ?, ?)
			ON CONFLICT (instance_id, username) DO UPDATE SET
				username = excluded.username,
				appearance_json = excluded.appearance_json,
				updated_at = excluded.updated_at
			WHERE excluded.updated_at >= terraria_appearances.updated_at`,
			inst.ID, entry.Name, string(data), updated.Format(time.RFC3339)); err != nil {
			return nil, err
		}
	}
	rows, err := a.DB.Query(`SELECT username, appearance_json, updated_at
		FROM terraria_appearances WHERE instance_id=? ORDER BY username COLLATE NOCASE`, inst.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]storedTerrariaAppearance{}
	for rows.Next() {
		var stored storedTerrariaAppearance
		var data string
		if rows.Scan(&stored.Username, &data, &stored.UpdatedAt) != nil {
			continue
		}
		if json.Unmarshal([]byte(data), &stored.Appearance) != nil {
			continue
		}
		out[strings.ToLower(stored.Username)] = stored
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	return out, readErr
}
