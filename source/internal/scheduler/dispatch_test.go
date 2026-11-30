package scheduler

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/database"
	"github.com/Chansovisoth/Bonghos/internal/instance"
)

type targetCommand struct {
	id    int64
	value string
}

type recordingExecutor struct {
	commands chan targetCommand
}

func (e recordingExecutor) ServerOnline(id int64) bool                        { return id == 2 }
func (e recordingExecutor) StartServer(context.Context, int64) error          { return nil }
func (e recordingExecutor) StopServer(context.Context, int64) error           { return nil }
func (e recordingExecutor) RestartServer(context.Context, int64) error        { return nil }
func (e recordingExecutor) Broadcast(int64, string) error                     { return nil }
func (e recordingExecutor) SaveAll(int64) error                               { return nil }
func (e recordingExecutor) CreateBackup(context.Context, int64, string) error { return nil }
func (e recordingExecutor) OperationInProgress(int64) bool                    { return false }
func (e recordingExecutor) SendCommand(id int64, value string) error {
	e.commands <- targetCommand{id, value}
	return nil
}

func TestScheduleDispatchPinsIDAndLeasesOneRun(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	store := instance.Store{DB: db}
	for _, slug := range []string{"first", "second"} {
		if err := store.Create(&instance.Instance{Slug: slug, DisplayName: slug, SourceType: "test"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SetActive(1); err != nil {
		t.Fatal(err)
	}
	exec := recordingExecutor{commands: make(chan targetCommand, 10)}
	sc := &Scheduler{DB: db, Exec: exec}
	job := &Schedule{InstanceID: 2, Name: "Scoped", Enabled: true, Timezone: "UTC",
		ScheduleType: "daily", ScheduleExpression: "23:59", Action: "send_console_command",
		ActionPayload: json.RawMessage(`{"command":"say scoped"}`)}
	if err := sc.Create(job); err != nil {
		t.Fatal(err)
	}
	due := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	if _, err := db.Exec(`UPDATE schedules SET next_run_at=? WHERE id=?`, due, job.ID); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	sc.enqueueDue(false)
	sc.enqueueDue(false)
	sc.dispatchDue(ctx)
	sc.dispatchDue(ctx)
	if err := sc.RunNow(ctx, job); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		select {
		case result := <-exec.commands:
			if result.id != 2 || result.value != "say scoped" {
				t.Fatalf("wrong dispatch: %#v", result)
			}
		case <-ctx.Done():
			t.Fatal("schedule was not executed")
		}
	}
	for {
		var completed int
		if err := db.QueryRow(`SELECT COUNT(*) FROM schedule_runs WHERE status='succeeded'`).Scan(&completed); err != nil {
			t.Fatal(err)
		}
		if completed == 2 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("schedule outcomes were not recorded")
		case <-time.After(time.Millisecond):
		}
	}
	var total int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schedule_runs`).Scan(&total); err != nil || total != 2 {
		t.Fatalf("unexpected schedule runs: %d %v", total, err)
	}
}
