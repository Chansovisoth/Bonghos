package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
)

// bedrockHotSnapshot runs the BDS save-hold protocol and returns a
// truncated-copy snapshot root (containing worlds/<level>/), plus a
// cleanup func. Saving is always resumed: on success right after the
// copy (before archiving), on any failure immediately, and if the
// panel itself crashes the .resume-save marker lets watchRuntimes
// reconcile with `save resume` once the server is running again.
// The marker is written before `save hold` is sent and removed only
// after BDS confirms the resume.
func (a *App) bedrockHotSnapshot(ctx context.Context, runner *Runner, inst *instance.Instance) (string, func(), error) {
	dir := inst.AbsoluteDir(a.Home)
	props, _ := game.ReadSettings(dir, mustProfile(inst.ServerType))
	level := props["level-name"]
	if level == "" {
		level = "Bedrock level"
	}
	marker := config.ServerRuntimePath(a.Home, runner.id, ".resume-save")
	if err := config.AtomicWrite(marker, []byte("save resume"), 0o600); err != nil {
		return "", nil, err
	}
	resumed := false
	resume := func() error {
		if resumed {
			return nil
		}
		if _, err := runner.requestMessage("command_wait", "save resume", "Changes to the world are resumed", 47*time.Second); err != nil {
			// Marker stays: reconciliation retries while running.
			return err
		}
		resumed = true
		_ = os.Remove(marker)
		return nil
	}
	fail := func(err error) (string, func(), error) {
		if resumeErr := resume(); resumeErr != nil {
			a.Logf("bedrock hot backup: save resume failed for %s: %v (marker kept for reconciliation)", inst.Slug, resumeErr)
		}
		return "", nil, err
	}
	if _, err := runner.requestMessage("command_wait", "save hold", "Saving...", 47*time.Second); err != nil {
		return fail(fmt.Errorf("Bedrock did not confirm save hold: %w", err))
	}
	var saveFiles []minecraft.SaveHoldFile
	deadline := time.Now().Add(3 * time.Minute)
	for {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		msg, err := runner.requestMessage("bedrock_save_query", "", "", 35*time.Second)
		if err != nil {
			return fail(fmt.Errorf("Bedrock save query failed: %w", err))
		}
		parsed, ready, err := minecraft.ParseSaveQueryLines(msg.Lines)
		if err != nil {
			return fail(err)
		}
		if ready {
			saveFiles = parsed
			break
		}
		if time.Now().After(deadline) {
			return fail(errors.New("Bedrock save preparation did not finish within 3 minutes; saving was resumed, retry the backup"))
		}
		select {
		case <-ctx.Done():
			return fail(ctx.Err())
		case <-time.After(time.Second):
		}
	}
	staging := filepath.Join(a.Home, config.DirStaging)
	if err := os.MkdirAll(staging, 0o700); err != nil {
		return fail(err)
	}
	snapshot, err := os.MkdirTemp(staging, "bedrock-hot-")
	if err != nil {
		return fail(err)
	}
	cleanup := func() { _ = files.RemoveTree(snapshot) }
	if err := minecraft.CopySaveHoldSnapshot(dir, snapshot, level, saveFiles); err != nil {
		cleanup()
		return fail(err)
	}
	// Inactive levels are not loaded, so copy them plainly while the
	// hold is still on: the backup must contain every world it claims.
	if err := minecraft.CopyInactiveBedrockWorlds(ctx, dir, snapshot, level, a.archiveLimits().MaxBytes); err != nil {
		cleanup()
		return fail(err)
	}
	// Copy is consistent now; resume before the (slower) archive step
	// so players are never held longer than the copy takes.
	if err := resume(); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("snapshot copied but Bedrock did not confirm save resume: %w (Bonghos will keep retrying while the server runs)", err)
	}
	return snapshot, cleanup, nil
}

func mustProfile(id string) game.Profile {
	p, _ := game.Lookup(id)
	return p
}

// handleBedrockPacks toggles or reorders one custom Bedrock pack.
// Activation edits worlds/<level>/world_<kind>_packs.json and takes
// effect on next start.
func (a *App) handleBedrockPacks(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	if inst.ServerType != game.Bedrock {
		writeErr(w, 409, errors.New("packs are a Bedrock feature"))
		return
	}
	var req struct {
		Path   string `json:"path"`
		Action string `json:"action"` // activate | deactivate | move_up | move_down
	}
	if err := readJSON(r, &req, 1<<14); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	if err := a.checkStorage(inst); err != nil {
		writeErr(w, 409, err)
		return
	}
	dir := inst.AbsoluteDir(a.Home)
	switch req.Action {
	case "activate":
		err = minecraft.SetBedrockPackActive(dir, req.Path, true)
	case "deactivate":
		err = minecraft.SetBedrockPackActive(dir, req.Path, false)
	case "move_up":
		err = minecraft.MoveBedrockPack(dir, req.Path, -1)
	case "move_down":
		err = minecraft.MoveBedrockPack(dir, req.Path, 1)
	default:
		writeErr(w, 400, errors.New("action must be activate, deactivate, move_up or move_down"))
		return
	}
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	a.auditServer(inst.ID, u.ID, u.Username, "bedrock_pack_"+req.Action, inst.Slug, req.Path, remoteIP(r))
	writeJSON(w, 200, map[string]any{
		"ok": true, "restart_required": true,
		"bedrock_packs": minecraft.ReadBedrockPacks(dir),
	})
}

// handleBedrockScale applies a named scale preset in one atomic
// properties write. Values are validated against the editor catalog
// first so a preset can never write a value the editor would refuse.
func (a *App) handleBedrockScale(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	if inst.ServerType != game.Bedrock {
		writeErr(w, 409, errors.New("scale presets are a Bedrock feature"))
		return
	}
	var req struct {
		Preset string `json:"preset"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	var preset *minecraft.BedrockScalePreset
	for _, candidate := range minecraft.BedrockScalePresets() {
		if candidate.ID == req.Preset {
			found := candidate
			preset = &found
		}
	}
	if preset == nil {
		writeErr(w, 400, errors.New("unknown scale preset"))
		return
	}
	dir := inst.AbsoluteDir(a.Home)
	current, _ := game.ReadSettings(dir, mustProfile(inst.ServerType))
	for key, value := range preset.Properties {
		if err := game.ValidateEditorPropertyForVersion(inst.ServerType, key, value,
			u.Role == authorization.RoleOwner, inst.MinecraftVersion, current); err != nil {
			writeErr(w, 400, err)
			return
		}
	}
	if _, err := minecraft.ApplyBedrockScalePreset(dir, req.Preset); err != nil {
		writeErr(w, 409, err)
		return
	}
	a.auditServer(inst.ID, u.ID, u.Username, "bedrock_scale_preset", inst.Slug, req.Preset, remoteIP(r))
	writeJSON(w, 200, map[string]any{
		"ok": true, "restart_required": true, "preset": preset.ID,
		"properties": preset.Properties,
	})
}
