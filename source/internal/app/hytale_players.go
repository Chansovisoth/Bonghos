package app

import (
	"database/sql"
	"errors"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/bot"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

func (r *Runner) handleHytalePlayerLine(line string, live bool) {
	name, uuid, joined := game.HytalePlayerEvent(line)
	if uuid == "" {
		return
	}
	state, err := supervisor.LoadServerState(r.app.Home, r.id)
	if err != nil || state == nil || state.StartedAt == "" {
		return
	}

	// History can rebuild membership after an upgrade or reconnect, but
	// only fresh transitions should generate a notification or player event.
	if joined {
		result, err := r.app.DB.Exec(`INSERT INTO hytale_player_sessions(instance_id, player_uuid, run_id, username)
			VALUES (?, ?, ?, ?) ON CONFLICT(instance_id, player_uuid) DO UPDATE
			SET run_id=excluded.run_id, username=excluded.username
			WHERE hytale_player_sessions.run_id <> excluded.run_id`, r.id, uuid, state.StartedAt, name)
		if err != nil {
			r.app.Logf("track Hytale join for server %d: %v", r.id, err)
			return
		}
		if rows, err := result.RowsAffected(); err != nil || rows == 0 || !live {
			return
		}
		r.recordHytaleJoin(name, uuid, time.Now().UTC())
		r.app.notifyBotEvent(bot.EventPlayerJoined, r.id, name)
		r.app.broadcastServer(r.id, "players", "joined", map[string]any{"username": name})
		r.app.broadcastServer(r.id, "overview", "players", nil)
		return
	}
	err = r.app.DB.QueryRow(`DELETE FROM hytale_player_sessions
		WHERE instance_id=? AND player_uuid=? AND run_id=? RETURNING username`, r.id, uuid, state.StartedAt).Scan(&name)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			r.app.Logf("track Hytale leave for server %d: %v", r.id, err)
		}
		return
	}
	if live {
		r.app.recordPlayerLeave(r.id, name)
		r.app.notifyBotEvent(bot.EventPlayerLeft, r.id, name)
		r.app.broadcastServer(r.id, "players", "left", map[string]any{"username": name})
		r.app.broadcastServer(r.id, "overview", "players", nil)
	}
}

// The shared players table is keyed by username. Carry history through name
// changes, and never give a new holder of a name the previous holder's row.
func (r *Runner) alignHytaleName(tx *sql.Tx, name, id, at string) error {
	if _, err := tx.Exec(`UPDATE players SET username=uuid WHERE instance_id=? AND username=?
		AND uuid<>'' AND uuid<>? AND last_seen_at<=?`, r.id, name, id, at); err != nil {
		return err
	}
	_, err := tx.Exec(`UPDATE OR IGNORE players SET username=? WHERE instance_id=? AND uuid=?
		AND username<>? AND last_seen_at<=?`, name, r.id, id, name, at)
	return err
}

func (r *Runner) recordHytaleJoin(name, uuid string, at time.Time) {
	// Coordinate with roster reconciliation like recordPlayerJoin:
	// the roster sequence bump and the write are one critical
	// section under playersMu.
	r.app.playersMu.Lock()
	defer r.app.playersMu.Unlock()
	r.app.idleJoin(r.id)
	stamp := at.UTC().Format(time.RFC3339)
	tx, err := r.app.DB.Begin()
	if err != nil {
		r.app.Logf("begin Hytale join: %v", err)
		return
	}
	defer tx.Rollback()
	if err := r.alignHytaleName(tx, name, uuid, stamp); err != nil {
		r.app.Logf("match Hytale player: %v", err)
		return
	}
	_, err = tx.Exec(`
		INSERT INTO players(instance_id, username, uuid, first_seen_at, last_seen_at, last_joined_at, current_session_started_at, is_online)
		VALUES (?, ?, ?, ?, ?, ?, ?, 1)
		ON CONFLICT(instance_id,username) DO UPDATE SET uuid=excluded.uuid,
			last_seen_at=excluded.last_seen_at, last_joined_at=excluded.last_joined_at,
			current_session_started_at=excluded.current_session_started_at, is_online=1`,
		r.id, name, uuid, stamp, stamp, stamp, stamp)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		r.app.Logf("record Hytale player on server %d: %v", r.id, err)
	}
}

func (r *Runner) loadHytaleHistory(root string) {
	r.hytaleHistory.Do(func() {
		r.hytaleSavedIDs = game.HytaleSavedPlayers(root)
		state, ps := r.State()
		var started time.Time
		if runtimeOnline(state) && ps != nil {
			started, _ = time.Parse(time.RFC3339, ps.StartedAt)
		}
		history := game.ReadHytaleHistory(root)
		if len(history) == 0 {
			return
		}
		tx, err := r.app.DB.Begin()
		if err != nil {
			return
		}
		defer tx.Rollback()
		for id, h := range history {
			last := h.Joined
			if h.Left.After(last) {
				last = h.Left
			}
			var left any
			if !h.Left.IsZero() {
				left = h.Left.Format(time.RFC3339)
			}
			if err := r.alignHytaleName(tx, h.Name, id, last.Format(time.RFC3339)); err != nil {
				r.app.Logf("match Hytale history: %v", err)
				return
			}
			// Reopening the panel or replaying a log must not add the same
			// session twice or change live membership.
			_, err = tx.Exec(`INSERT INTO players(instance_id,username,uuid,first_seen_at,last_seen_at,last_joined_at,last_left_at,observed_playtime_seconds)
				VALUES (?,?,?,?,?,?,?,?)
				ON CONFLICT(instance_id,username) DO UPDATE SET
					uuid=excluded.uuid,
					first_seen_at=min(first_seen_at,excluded.first_seen_at),
					last_seen_at=max(last_seen_at,excluded.last_seen_at),
					last_joined_at=max(coalesce(last_joined_at,''),excluded.last_joined_at),
					last_left_at=nullif(max(coalesce(last_left_at,''),coalesce(excluded.last_left_at,'')),''),
					observed_playtime_seconds=max(observed_playtime_seconds,excluded.observed_playtime_seconds)
				WHERE uuid='' OR uuid IS NULL OR uuid=excluded.uuid`, r.id, h.Name, id, h.First.Format(time.RFC3339), last.Format(time.RFC3339), h.Joined.Format(time.RFC3339), left, h.Seconds)
			if err != nil {
				r.app.Logf("recover Hytale history for server %d: %v", r.id, err)
				return
			}
			// A player may have joined or left while the panel was away
			// and already fallen outside the supervisor's replay buffer.
			if !started.IsZero() && !h.Joined.Before(started) && h.Joined.After(h.Left) && !h.Joined.After(time.Now()) {
				_, err = tx.Exec(`INSERT INTO hytale_player_sessions(instance_id, player_uuid, run_id, username)
					VALUES (?,?,?,?) ON CONFLICT(instance_id,player_uuid) DO UPDATE SET
					run_id=excluded.run_id, username=excluded.username`, r.id, id, ps.StartedAt, h.Name)
			} else if h.Left.After(h.Joined) {
				_, err = tx.Exec(`UPDATE players SET is_online=0,current_session_started_at=NULL
					WHERE instance_id=? AND uuid=? AND current_session_started_at<=?`, r.id, id, left)
				if err == nil && !started.IsZero() && !h.Left.Before(started) {
					_, err = tx.Exec(`DELETE FROM hytale_player_sessions WHERE instance_id=? AND player_uuid=? AND run_id=?`, r.id, id, ps.StartedAt)
				}
			}
			if err != nil {
				r.app.Logf("recover Hytale session for server %d: %v", r.id, err)
				return
			}
		}
		if err := tx.Commit(); err != nil {
			r.app.Logf("commit Hytale history for server %d: %v", r.id, err)
		}
	})
}

// Console history is replayed before new events on the same connection. Only
// memberships belonging to the current supervisor run can still be online.
func (r *Runner) recoverHytaleSessions(root string) {
	r.loadHytaleHistory(root)
	state, ps := r.State()
	if !runtimeOnline(state) || ps == nil || ps.StartedAt == "" {
		return
	}
	rows, err := r.app.DB.Query(`SELECT s.username,s.player_uuid,coalesce(p.last_joined_at,''),coalesce(p.is_online,0)
		FROM hytale_player_sessions s LEFT JOIN players p ON p.instance_id=s.instance_id AND p.username=s.username
		WHERE s.instance_id=? AND s.run_id=?`, r.id, ps.StartedAt)
	if err != nil {
		return
	}
	var online []string
	type session struct{ name, id, joined string }
	var missing []session
	for rows.Next() {
		var s session
		var active bool
		if err := rows.Scan(&s.name, &s.id, &s.joined, &active); err != nil {
			rows.Close()
			return
		}
		online = append(online, s.name)
		if !active {
			missing = append(missing, s)
		}
	}
	rows.Close()
	if rows.Err() != nil {
		return
	}
	started, _ := time.Parse(time.RFC3339, ps.StartedAt)
	for _, s := range missing {
		at, err := time.Parse(time.RFC3339, s.joined)
		if err != nil || at.Before(started) {
			at = time.Now().UTC()
		}
		r.recordHytaleJoin(s.name, s.id, at)
	}
	r.app.reconcileOnline(r.id, online)
	r.app.broadcastServer(r.id, "players", "list", map[string]any{"players": online})
	r.app.broadcastServer(r.id, "overview", "players", nil)
}
