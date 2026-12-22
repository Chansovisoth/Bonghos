package app

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/scheduler"
)

func (a *App) authorizeSchedule(ctx context.Context, s *scheduler.Schedule) error {
	var role authorization.Role
	var disabled bool
	err := a.DB.QueryRowContext(ctx, "SELECT role,disabled FROM users WHERE id=?", s.CreatedBy).Scan(&role, &disabled)
	if errors.Is(err, sql.ErrNoRows) || disabled {
		return scheduler.ErrScheduleUnauthorized
	}
	if err != nil {
		return err
	}
	permissions, err := loadRolePermissionState(a.DB, role)
	if err != nil {
		return err
	}
	if !permissions.Permissions[authorization.PermSchedulesManage] {
		return scheduler.ErrScheduleUnauthorized
	}
	return nil
}
