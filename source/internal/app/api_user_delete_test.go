package app

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/backup"
	"github.com/Chansovisoth/Bonghos/internal/scheduler"
)

func TestDeleteUserWithReferences(t *testing.T) {
	env := newTestEnv(t)
	const password = "correct horse battery"
	ownerSecret := env.createUser("owner", password, authorization.RoleOwner)
	adminSecret := env.createUser("admin", password, authorization.RoleAdmin)
	ownerUser, err := env.app.Auth.UserByName("owner")
	if err != nil {
		t.Fatal(err)
	}
	adminUser, err := env.app.Auth.UserByName("admin")
	if err != nil {
		t.Fatal(err)
	}
	owner := env.newClient()
	owner.mustLogin("owner", password, ownerSecret)
	admin := env.newClient()
	admin.mustLogin("admin", password, adminSecret)

	usedInvite, err := env.app.Auth.CreateInvitation(ownerUser.ID, authorization.RoleAdmin, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	usedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := env.app.DB.Exec("UPDATE invitations SET used_by=?, used_at=? WHERE id=?", adminUser.ID, usedAt, usedInvite.ID); err != nil {
		t.Fatal(err)
	}
	authoredInvite, err := env.app.Auth.CreateInvitation(adminUser.ID, authorization.RoleViewer, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	inst := env.newServerProject(t, "account-removal")
	op, err := env.app.Operations.Create("backup", inst.ID, adminUser.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	record, err := env.app.RunBackup(t.Context(), inst, backup.TypeFull, "offline", "manual", adminUser.ID)
	if err != nil {
		t.Fatal(err)
	}
	schedule := &scheduler.Schedule{
		InstanceID: inst.ID, Name: "Save", Enabled: true, Timezone: "UTC",
		ScheduleType: "fixed_interval", ScheduleExpression: "60",
		Action: "save_all", CreatedBy: adminUser.ID,
	}
	if err := env.app.Sched.Create(schedule); err != nil {
		t.Fatal(err)
	}

	status, body := owner.do(http.MethodDelete, fmt.Sprintf("/api/users/%d", adminUser.ID), nil, nil)
	if status != http.StatusOK {
		t.Fatalf("delete user: %d %s", status, body)
	}
	if _, err := env.app.Auth.UserByID(adminUser.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("deleted account lookup returned %v, want sql.ErrNoRows", err)
	}
	if status, _ := admin.do(http.MethodGet, "/api/auth/me", nil, nil); status != http.StatusUnauthorized {
		t.Errorf("deleted account still signed in: %d", status)
	}
	if _, _, err := env.app.Auth.CheckInvitation(authoredInvite.Token); err == nil {
		t.Error("invitation from deleted user is still valid")
	}
	var invitePreserved bool
	if err := env.app.DB.QueryRow("SELECT used_at=? AND used_by IS NULL FROM invitations WHERE id=?", usedAt, usedInvite.ID).Scan(&invitePreserved); err != nil || !invitePreserved {
		t.Errorf("used invitation was not preserved as consumed: %t, %v", invitePreserved, err)
	}
	if op, err := env.app.Operations.Get(op.ID); err != nil || op.CreatedBy != 0 {
		t.Errorf("operation was not retained without the creator: %+v, %v", op, err)
	}
	if record, err := env.app.Backups.Get(record.BackupID); err != nil || record.TriggeredBy != 0 {
		t.Errorf("backup was not retained without the creator: %+v, %v", record, err)
	}
	if schedule, err := env.app.Sched.Get(schedule.ID); err != nil || schedule.Enabled || schedule.CreatedBy != 0 || schedule.NextRunAt != "" {
		t.Errorf("schedule was not retained and disabled: %+v, %v", schedule, err)
	}
}
