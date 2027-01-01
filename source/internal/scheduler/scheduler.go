// Package scheduler runs persistent schedules entirely in the backend —
// never in browser timers. Schedules survive restarts, use database leases
// for duplicate-run protection, and honor timezone, missed-run, offline and
// conflict policies.
package scheduler

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/security"
)

type Schedule struct {
	ID                 int64           `json:"id"`
	InstanceID         int64           `json:"instance_id"`
	Name               string          `json:"name"`
	Description        string          `json:"description"`
	Enabled            bool            `json:"enabled"`
	Timezone           string          `json:"timezone"`
	ScheduleType       string          `json:"schedule_type"`
	ScheduleExpression string          `json:"schedule_expression"`
	Action             string          `json:"action"`
	ActionPayload      json.RawMessage `json:"action_payload"`
	OfflinePolicy      string          `json:"offline_policy"`
	MissedRunPolicy    string          `json:"missed_run_policy"`
	ConflictPolicy     string          `json:"conflict_policy"`
	CreatedBy          int64           `json:"created_by,omitempty"`
	NextRunAt          string          `json:"next_run_at,omitempty"`
	LastRunAt          string          `json:"last_run_at,omitempty"`
	LastResult         string          `json:"last_result,omitempty"`
	CreatedAt          string          `json:"created_at"`
	UpdatedAt          string          `json:"updated_at"`
}

// SequenceStep is one step in a multi-step schedule (action "sequence").
type SequenceStep struct {
	OffsetSeconds int    `json:"offset_seconds"` // relative to the scheduled time (negative = before)
	Action        string `json:"action"`         // send_console_command | broadcast_message | save_all | restart_server | ...
	Payload       string `json:"payload"`
}

// Executor performs schedule actions against the running system.
type Executor interface {
	ServerOnline(id int64) bool
	StartServer(ctx context.Context, id int64) error
	StopServer(ctx context.Context, id int64) error
	RestartServer(ctx context.Context, id int64) error
	SendCommand(id int64, cmd string) error
	Broadcast(id int64, msg string) error
	SaveAll(id int64) error
	CreateBackup(ctx context.Context, instanceID int64, backupType string) error
	OperationInProgress(id int64) bool
}

type Scheduler struct {
	DB        *sql.DB
	Exec      Executor
	Log       func(format string, args ...any)
	Authorize func(context.Context, *Schedule) error
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

// ----- next-run computation --------------------------------------------------

// NextRun computes the next execution after 'after' for a schedule.
func NextRun(s *Schedule, after time.Time) (time.Time, error) {
	loc, err := time.LoadLocation(s.Timezone)
	if err != nil {
		loc = time.UTC
	}
	a := after.In(loc)
	expr := strings.TrimSpace(s.ScheduleExpression)
	switch s.ScheduleType {
	case "once":
		t, err := time.ParseInLocation("2006-01-02 15:04", expr, loc)
		if err != nil {
			return time.Time{}, fmt.Errorf("once expression must be 'YYYY-MM-DD HH:MM': %w", err)
		}
		if t.After(a) {
			return t, nil
		}
		return time.Time{}, nil // no more runs
	case "hourly":
		// expr: "MM" minute of every hour
		m, err := strconv.Atoi(expr)
		if err != nil || m < 0 || m > 59 {
			return time.Time{}, errors.New("hourly expression must be the minute (0-59)")
		}
		t := time.Date(a.Year(), a.Month(), a.Day(), a.Hour(), m, 0, 0, loc)
		for !t.After(a) {
			t = t.Add(time.Hour)
		}
		return t, nil
	case "daily":
		// expr: "HH:MM"
		hh, mm, err := parseHM(expr)
		if err != nil {
			return time.Time{}, err
		}
		t := time.Date(a.Year(), a.Month(), a.Day(), hh, mm, 0, 0, loc)
		for !t.After(a) {
			t = t.AddDate(0, 0, 1)
		}
		return t, nil
	case "weekly":
		// expr: "MON 04:00" (3-letter weekday)
		parts := strings.Fields(expr)
		if len(parts) != 2 {
			return time.Time{}, errors.New("weekly expression must be 'DAY HH:MM'")
		}
		wd, ok := weekdays[strings.ToUpper(parts[0])]
		if !ok {
			return time.Time{}, errors.New("unknown weekday")
		}
		hh, mm, err := parseHM(parts[1])
		if err != nil {
			return time.Time{}, err
		}
		t := time.Date(a.Year(), a.Month(), a.Day(), hh, mm, 0, 0, loc)
		for t.Weekday() != wd || !t.After(a) {
			t = t.AddDate(0, 0, 1)
		}
		return t, nil
	case "monthly":
		// expr: "DD HH:MM"
		parts := strings.Fields(expr)
		if len(parts) != 2 {
			return time.Time{}, errors.New("monthly expression must be 'DD HH:MM'")
		}
		dd, err := strconv.Atoi(parts[0])
		if err != nil || dd < 1 || dd > 31 {
			return time.Time{}, errors.New("day of month must be 1-31")
		}
		hh, mm, err := parseHM(parts[1])
		if err != nil {
			return time.Time{}, err
		}
		t := time.Date(a.Year(), a.Month(), dd, hh, mm, 0, 0, loc)
		for !t.After(a) || t.Day() != dd {
			t = time.Date(t.Year(), t.Month()+1, dd, hh, mm, 0, 0, loc)
		}
		return t, nil
	case "fixed_interval":
		// expr: seconds
		sec, err := strconv.Atoi(expr)
		if err != nil || sec < 60 {
			return time.Time{}, errors.New("fixed interval must be seconds >= 60")
		}
		return after.Add(time.Duration(sec) * time.Second), nil
	case "advanced_cron":
		return nextCron(expr, a)
	}
	return time.Time{}, fmt.Errorf("unknown schedule type %q", s.ScheduleType)
}

var weekdays = map[string]time.Weekday{
	"SUN": time.Sunday, "MON": time.Monday, "TUE": time.Tuesday, "WED": time.Wednesday,
	"THU": time.Thursday, "FRI": time.Friday, "SAT": time.Saturday,
}

func parseHM(s string) (int, int, error) {
	var hh, mm int
	if _, err := fmt.Sscanf(s, "%d:%d", &hh, &mm); err != nil ||
		hh < 0 || hh > 23 || mm < 0 || mm > 59 {
		return 0, 0, errors.New("time must be HH:MM")
	}
	return hh, mm, nil
}

// nextCron supports the classic 5-field cron subset:
// minute hour day-of-month month day-of-week with *, lists, ranges, steps.
func nextCron(expr string, after time.Time) (time.Time, error) {
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return time.Time{}, errors.New("cron expression needs 5 fields: m h dom mon dow")
	}
	mins, err := cronField(fields[0], 0, 59)
	if err != nil {
		return time.Time{}, fmt.Errorf("minute: %w", err)
	}
	hours, err := cronField(fields[1], 0, 23)
	if err != nil {
		return time.Time{}, fmt.Errorf("hour: %w", err)
	}
	doms, err := cronField(fields[2], 1, 31)
	if err != nil {
		return time.Time{}, fmt.Errorf("day-of-month: %w", err)
	}
	mons, err := cronField(fields[3], 1, 12)
	if err != nil {
		return time.Time{}, fmt.Errorf("month: %w", err)
	}
	dows, err := cronField(fields[4], 0, 6)
	if err != nil {
		return time.Time{}, fmt.Errorf("day-of-week: %w", err)
	}
	t := after.Truncate(time.Minute).Add(time.Minute)
	limit := after.AddDate(2, 0, 0)
	for t.Before(limit) {
		if mons[int(t.Month())] && doms[t.Day()] && dows[int(t.Weekday())] &&
			hours[t.Hour()] && mins[t.Minute()] {
			return t, nil
		}
		t = t.Add(time.Minute)
	}
	return time.Time{}, errors.New("no matching time within two years")
}

func cronField(f string, lo, hi int) (map[int]bool, error) {
	out := map[int]bool{}
	for _, part := range strings.Split(f, ",") {
		step := 1
		if base, st, ok := strings.Cut(part, "/"); ok {
			var err error
			step, err = strconv.Atoi(st)
			if err != nil || step < 1 {
				return nil, errors.New("invalid step")
			}
			part = base
		}
		start, end := lo, hi
		if part != "*" {
			if a, b, ok := strings.Cut(part, "-"); ok {
				var err error
				start, err = strconv.Atoi(a)
				if err != nil {
					return nil, errors.New("invalid range start")
				}
				end, err = strconv.Atoi(b)
				if err != nil {
					return nil, errors.New("invalid range end")
				}
			} else {
				v, err := strconv.Atoi(part)
				if err != nil {
					return nil, errors.New("invalid value")
				}
				start, end = v, v
			}
		}
		if start < lo || end > hi || start > end {
			return nil, fmt.Errorf("value out of range %d-%d", lo, hi)
		}
		for v := start; v <= end; v += step {
			out[v] = true
		}
	}
	return out, nil
}

// ----- store -----------------------------------------------------------------

const schedCols = `id, instance_id, name, description, enabled, timezone, schedule_type,
 schedule_expression, action, action_payload_json, offline_policy, missed_run_policy,
 conflict_policy, COALESCE(created_by,0), COALESCE(next_run_at,''), COALESCE(last_run_at,''),
 last_result, created_at, updated_at`

func scanSched(row interface{ Scan(...any) error }) (*Schedule, error) {
	var s Schedule
	var enabled int
	var payload string
	err := row.Scan(&s.ID, &s.InstanceID, &s.Name, &s.Description, &enabled, &s.Timezone,
		&s.ScheduleType, &s.ScheduleExpression, &s.Action, &payload,
		&s.OfflinePolicy, &s.MissedRunPolicy, &s.ConflictPolicy, &s.CreatedBy,
		&s.NextRunAt, &s.LastRunAt, &s.LastResult, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return nil, err
	}
	s.Enabled = enabled != 0
	s.ActionPayload = json.RawMessage(payload)
	return &s, nil
}

func (sc *Scheduler) Create(s *Schedule) error {
	next, err := NextRun(s, time.Now())
	if err != nil {
		return err
	}
	nextStr := ""
	if !next.IsZero() {
		nextStr = next.UTC().Format(time.RFC3339)
	}
	if len(s.ActionPayload) == 0 {
		s.ActionPayload = json.RawMessage("{}")
	}
	res, err := sc.DB.Exec(`INSERT INTO schedules (instance_id, name, description, enabled,
		timezone, schedule_type, schedule_expression, action, action_payload_json,
		offline_policy, missed_run_policy, conflict_policy, created_by,
		created_at, updated_at, next_run_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		s.InstanceID, s.Name, s.Description, b2i(s.Enabled), s.Timezone,
		s.ScheduleType, s.ScheduleExpression, s.Action, string(s.ActionPayload),
		defStr(s.OfflinePolicy, "skip_when_offline"),
		defStr(s.MissedRunPolicy, "skip_missed_run"),
		defStr(s.ConflictPolicy, "skip"),
		nullID(s.CreatedBy), now(), now(), nullStr(nextStr))
	if err != nil {
		return err
	}
	s.ID, _ = res.LastInsertId()
	s.NextRunAt = nextStr
	return nil
}

func (sc *Scheduler) Update(s *Schedule) error {
	next, err := NextRun(s, time.Now())
	if err != nil {
		return err
	}
	nextStr := ""
	if !next.IsZero() {
		nextStr = next.UTC().Format(time.RFC3339)
	}
	_, err = sc.DB.Exec(`UPDATE schedules SET name=?, description=?, enabled=?, timezone=?,
		schedule_type=?, schedule_expression=?, action=?, action_payload_json=?,
		offline_policy=?, missed_run_policy=?, conflict_policy=?, updated_at=?, next_run_at=?, created_by=COALESCE(NULLIF(?,0),created_by)
		WHERE id=?`,
		s.Name, s.Description, b2i(s.Enabled), s.Timezone, s.ScheduleType,
		s.ScheduleExpression, s.Action, string(s.ActionPayload),
		s.OfflinePolicy, s.MissedRunPolicy, s.ConflictPolicy, now(), nullStr(nextStr), s.CreatedBy, s.ID)
	return err
}

func (sc *Scheduler) Delete(id int64) error {
	_, err := sc.DB.Exec(`DELETE FROM schedules WHERE id=?`, id)
	return err
}

func (sc *Scheduler) Get(id int64) (*Schedule, error) {
	return scanSched(sc.DB.QueryRow(`SELECT `+schedCols+` FROM schedules WHERE id=?`, id))
}

func (sc *Scheduler) List(instanceID int64) ([]*Schedule, error) {
	q := `SELECT ` + schedCols + ` FROM schedules`
	var args []any
	if instanceID > 0 {
		q += ` WHERE instance_id=?`
		args = append(args, instanceID)
	}
	q += ` ORDER BY name`
	rows, err := sc.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Schedule{}
	for rows.Next() {
		s, err := scanSched(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// ----- run loop --------------------------------------------------------------

// Run polls due schedules once per tick until ctx is cancelled. Browser
// connections are irrelevant: this runs inside the control plane.
func (sc *Scheduler) Run(ctx context.Context) {
	_, _ = sc.DB.Exec(`UPDATE schedule_runs SET status='failed',detail='interrupted: panel stopped before the outcome was recorded',finished_at=? WHERE status='running'`, now())
	sc.enqueueDue(true)
	sc.dispatchDue(ctx)
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			sc.enqueueDue(false)
			sc.dispatchDue(ctx)
		}
	}
}

func (sc *Scheduler) enqueueDue(startup bool) {
	all, err := sc.List(0)
	if err != nil {
		return
	}
	at := time.Now()
	for _, s := range all {
		if !s.Enabled || s.NextRunAt == "" {
			continue
		}
		planned, err := time.Parse(time.RFC3339, s.NextRunAt)
		if err != nil || planned.After(at) {
			continue
		}
		status, detail := "queued", ""
		if startup && s.MissedRunPolicy != "run_once_after_startup" {
			status, detail = "skipped", "missed while Bonghos was not running"
		}
		if err := sc.enqueue(s, planned, at, status, detail); err != nil && sc.Log != nil {
			sc.Log("enqueue schedule %d: %v", s.ID, err)
		}
	}
}

func (sc *Scheduler) enqueue(s *Schedule, planned, after time.Time, status, detail string) error {
	next, err := NextRun(s, after)
	if err != nil {
		return err
	}
	var nextAt any
	if !next.IsZero() {
		nextAt = next.UTC().Format(time.RFC3339)
	}
	tx, err := sc.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE schedules SET next_run_at=? WHERE id=? AND enabled=1 AND next_run_at=?`,
		nextAt, s.ID, s.NextRunAt)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil || rows == 0 {
		return err
	}
	key := fmt.Sprintf("%d@%s", s.ID, planned.UTC().Format(time.RFC3339))
	var finished any
	if status == "skipped" {
		finished = now()
	}
	_, err = tx.Exec(`INSERT INTO schedule_runs (schedule_id,lease_key,planned_at,status,detail,finished_at) VALUES (?,?,?,?,?,?) ON CONFLICT(lease_key) DO NOTHING`,
		s.ID, key, planned.UTC().Format(time.RFC3339), status, detail, finished)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (sc *Scheduler) dispatchDue(ctx context.Context) {
	rows, err := sc.DB.QueryContext(ctx, `SELECT r.lease_key,r.planned_at,r.schedule_id FROM schedule_runs r
		JOIN schedules s ON s.id=r.schedule_id WHERE r.status='queued'
		AND (r.retry_at IS NULL OR r.retry_at<=?) ORDER BY r.planned_at,r.id LIMIT 50`, now())
	if err != nil {
		return
	}
	type due struct {
		key, planned string
		id           int64
	}
	var pending []due
	for rows.Next() {
		var item due
		if rows.Scan(&item.key, &item.planned, &item.id) == nil {
			pending = append(pending, item)
		}
	}
	rows.Close()
	for _, item := range pending {
		s, err := sc.Get(item.id)
		if err != nil {
			continue
		}
		planned, err := time.Parse(time.RFC3339, item.planned)
		if err != nil {
			continue
		}
		if !s.Enabled && !strings.Contains(item.key, "@manual:") {
			sc.finish(s, item.key, "skipped", "schedule disabled")
			continue
		}
		sc.dispatch(ctx, s, planned, item.key)
	}
}

func (sc *Scheduler) dispatch(ctx context.Context, s *Schedule, planned time.Time, key string) {
	result, err := sc.DB.ExecContext(ctx, `UPDATE schedule_runs SET status='running',started_at=COALESCE(started_at,?),retry_at=NULL
		WHERE lease_key=? AND status='queued'`, now(), key)
	if err != nil {
		return
	}
	n, err := result.RowsAffected()
	if err != nil || n == 0 {
		return
	}
	go sc.execute(ctx, s, planned, key)
}

// RunNow persists a distinct manual run and uses the same policy as the timer.
func (sc *Scheduler) RunNow(ctx context.Context, s *Schedule) error {
	if err := sc.authorize(ctx, s); err != nil {
		return err
	}
	token, err := security.RandomToken(12)
	if err != nil {
		return err
	}
	planned := time.Now()
	key := fmt.Sprintf("%d@manual:%s", s.ID, token)
	_, err = sc.DB.Exec(`INSERT INTO schedule_runs(schedule_id,lease_key,planned_at,status) VALUES (?,?,?,'queued')`, s.ID, key, planned.UTC().Format(time.RFC3339))
	if err != nil {
		return err
	}
	sc.dispatch(ctx, s, planned, key)
	return nil
}

func (sc *Scheduler) finish(s *Schedule, key, status, detail string) {
	_, _ = sc.DB.Exec(`UPDATE schedule_runs SET status=?,detail=?,finished_at=?,retry_at=NULL WHERE lease_key=?`,
		status, detail, now(), key)
	_, _ = sc.DB.Exec(`UPDATE schedules SET last_run_at=?,last_result=? WHERE id=?`, now(), status, s.ID)
}

func (sc *Scheduler) execute(ctx context.Context, s *Schedule, planned time.Time, key string) {
	if sc.Exec.OperationInProgress(s.InstanceID) {
		var started string
		_ = sc.DB.QueryRow(`SELECT started_at FROM schedule_runs WHERE lease_key=?`, key).Scan(&started)
		when, _ := time.Parse(time.RFC3339, started)
		if s.ConflictPolicy == "retry_later" && time.Since(when) < 10*time.Minute {
			_, _ = sc.DB.Exec(`UPDATE schedule_runs SET status='queued',detail='waiting for conflicting operation',retry_at=? WHERE lease_key=?`,
				time.Now().Add(2*time.Minute).UTC().Format(time.RFC3339), key)
			return
		}
		sc.finish(s, key, "skipped", "conflicting operation in progress")
		return
	}
	err := sc.runAction(ctx, s, planned)
	switch {
	case err == nil:
		sc.finish(s, key, "succeeded", "")
	case errors.Is(err, ErrServerOffline), errors.Is(err, ErrScheduleUnauthorized):
		sc.finish(s, key, "skipped", err.Error())
	default:
		sc.finish(s, key, "failed", err.Error())
	}
}

// ErrServerOffline marks runs that should be recorded as skipped.
var ErrServerOffline = errors.New("server offline")
var ErrScheduleUnauthorized = errors.New("schedule owner is unavailable or no longer has scheduling permission")

func (sc *Scheduler) authorize(ctx context.Context, s *Schedule) error {
	if sc.Authorize != nil {
		return sc.Authorize(ctx, s)
	}
	return nil
}

func (sc *Scheduler) waitOnline(ctx context.Context, s *Schedule) error {
	if sc.Exec.ServerOnline(s.InstanceID) {
		return nil
	}
	switch s.OfflinePolicy {
	case "start_then_execute":
		if err := sc.Exec.StartServer(ctx, s.InstanceID); err != nil && !sc.Exec.ServerOnline(s.InstanceID) {
			return err
		}
	case "wait_until_online":
	default:
		return ErrServerOffline
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	deadline := time.NewTimer(10 * time.Minute)
	defer deadline.Stop()
	for {
		if sc.Exec.ServerOnline(s.InstanceID) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return fmt.Errorf("%w: readiness timed out", ErrServerOffline)
		case <-tick.C:
		}
	}
}

func (sc *Scheduler) runAction(ctx context.Context, s *Schedule, planned time.Time) error {
	if err := sc.authorize(ctx, s); err != nil {
		return err
	}
	var payload struct {
		Command string         `json:"command"`
		Message string         `json:"message"`
		Type    string         `json:"backup_type"`
		Steps   []SequenceStep `json:"steps"`
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if len(s.ActionPayload) > 0 {
		if err := json.Unmarshal(s.ActionPayload, &payload); err != nil {
			return err
		}
	}
	switch s.Action {
	case "send_console_command", "broadcast_message", "save_all":
		if err := sc.waitOnline(ctx, s); err != nil {
			return err
		}
		if err := sc.authorize(ctx, s); err != nil {
			return err
		}
	}

	switch s.Action {
	case "start_server":
		return sc.Exec.StartServer(ctx, s.InstanceID)
	case "stop_server":
		return sc.Exec.StopServer(ctx, s.InstanceID)
	case "restart_server":
		if s.OfflinePolicy == "start_then_execute" {
			if !sc.Exec.ServerOnline(s.InstanceID) {
				return sc.Exec.StartServer(ctx, s.InstanceID)
			}
		} else if err := sc.waitOnline(ctx, s); err != nil {
			return err
		}
		if err := sc.authorize(ctx, s); err != nil {
			return err
		}
		return sc.Exec.RestartServer(ctx, s.InstanceID)
	case "send_console_command":
		if !safeConsoleCommand(payload.Command) {
			return errors.New("command rejected by policy")
		}
		return sc.Exec.SendCommand(s.InstanceID, payload.Command)
	case "broadcast_message":
		return sc.Exec.Broadcast(s.InstanceID, payload.Message)
	case "save_all":
		return sc.Exec.SaveAll(s.InstanceID)
	case "create_backup":
		bt := payload.Type
		if bt == "" {
			bt = "full_server"
		}
		return sc.Exec.CreateBackup(ctx, s.InstanceID, bt)
	case "sequence":
		// steps ordered by offset relative to the scheduled time
		steps := payload.Steps
		for _, step := range steps {
			target := planned.Add(time.Duration(step.OffsetSeconds) * time.Second)
			if wait := time.Until(target); wait > 0 {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(wait):
				}
			}
			if step.Action == "sequence" {
				return errors.New("nested schedule sequences are unsupported")
			}
			sub := &Schedule{ID: s.ID, CreatedBy: s.CreatedBy, InstanceID: s.InstanceID, Action: step.Action, OfflinePolicy: s.OfflinePolicy,
				ActionPayload: mustJSON(map[string]string{
					"command": step.Payload, "message": step.Payload, "backup_type": step.Payload,
				})}
			if err := sc.runAction(ctx, sub, planned); err != nil {
				return fmt.Errorf("step %s: %w", step.Action, err)
			}
		}
		return nil
	}
	return fmt.Errorf("unknown action %q", s.Action)
}

// safeConsoleCommand blocks obviously dangerous console strings. Scheduled
// actions are Minecraft commands only, never Linux shell commands.
func safeConsoleCommand(cmd string) bool {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" || strings.ContainsAny(cmd, "\n\r") {
		return false
	}
	return true
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func defStr(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func nullStr(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

// RunHistory returns recent executions of a schedule.
func (sc *Scheduler) RunHistory(scheduleID int64, limit int) ([]map[string]any, error) {
	rows, err := sc.DB.Query(`SELECT planned_at, COALESCE(started_at,''), COALESCE(finished_at,''),
		status, detail FROM schedule_runs WHERE schedule_id=? ORDER BY planned_at DESC LIMIT ?`,
		scheduleID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var planned, started, finished, status, detail string
		if err := rows.Scan(&planned, &started, &finished, &status, &detail); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"planned_at": planned, "started_at": started, "finished_at": finished,
			"status": status, "detail": detail,
		})
	}
	return out, rows.Err()
}
