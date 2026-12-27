package app

import (
	"strings"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

// All subscribers receive the same event. Keep shared data free of host
// process identifiers and interface addresses.
func viewerRuntime(ps *supervisor.PersistedState) any {
	if ps == nil {
		return nil
	}
	return map[string]any{
		"started_at":          ps.StartedAt,
		"last_classification": ps.LastClass,
		"restart_count":       ps.RestartCount,
		"hytale_backups":      ps.HytaleBackups,
		"hytale_updates":      ps.HytaleUpdates,
		"reloads_launch":      ps.ReloadsLaunch,
		"endpoints":           viewerEndpoints(ps.Endpoints),
	}
}

func viewerEndpoints(endpoints []game.Endpoint) []map[string]any {
	out := make([]map[string]any, 0, len(endpoints))
	for _, ep := range endpoints {
		out = append(out, map[string]any{"protocol": ep.Protocol, "port": ep.Port, "end_port": ep.EndPort})
	}
	return out
}

func viewerInstance(inst *instance.Instance) map[string]any {
	return map[string]any{
		"id": inst.ID, "slug": inst.Slug, "display_name": inst.DisplayName,
		"server_type": inst.ServerType, "source_type": inst.SourceType,
		"minecraft_version": inst.MinecraftVersion, "modloader": inst.Modloader,
		"modloader_version": inst.ModloaderVersion, "game_version": inst.GameVersion,
		"external_directory": inst.ExternalDirectory, "server_directory_id": inst.ServerDirectoryID,
		"directory_missing": inst.DirectoryMissing, "folder_size_bytes": inst.FolderSizeBytes, "icon_revision": inst.IconRevision,
		"autostart_enabled": inst.AutostartEnabled, "restart_policy": inst.RestartPolicy,
		"created_at": inst.CreatedAt, "updated_at": inst.UpdatedAt,
		"last_started_at": inst.LastStartedAt, "last_stopped_at": inst.LastStoppedAt,
	}
}

func (a *App) instanceForRole(role authorization.Role, inst *instance.Instance) any {
	if a.hasPermission(role, authorization.PermConfigManage) {
		return inst
	}
	return viewerInstance(inst)
}

func viewerStatus(status map[string]any) map[string]any {
	if ps, ok := status["detail"].(*supervisor.PersistedState); ok {
		status["detail"] = viewerRuntime(ps)
	}
	if status["state"] == "waiting for storage" {
		status["reason"] = "The linked server storage is unavailable."
	}
	return status
}

func (a *App) statusForRole(role authorization.Role, id int64) map[string]any {
	status := a.status(id)
	if a.hasPermission(role, authorization.PermConfigManage) {
		return status
	}
	return viewerStatus(status)
}

func viewerAuditTarget(action, target string) string {
	if strings.HasPrefix(action, "server_directory_") {
		return "Linked server storage"
	}
	return target
}
