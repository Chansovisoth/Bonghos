package app

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/operations"
	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

type hytaleUpdateStatus struct {
	Stage      string  `json:"stage,omitempty"`
	Version    string  `json:"version,omitempty"`
	Downloaded int64   `json:"bytes_processed,omitempty"`
	Total      int64   `json:"total_bytes,omitempty"`
	Percent    float64 `json:"percentage,omitempty"`
	Error      string  `json:"error,omitempty"`

	observed time.Time
}

type hytaleUpdateDetails struct {
	RollbackVersion string `json:"rollback_version,omitempty"`
	hytaleUpdateStatus
	Supported bool   `json:"supported"`
	Running   bool   `json:"running"`
	CanApply  bool   `json:"can_apply"`
	Auth      string `json:"hytale_auth,omitempty"`
}

type hytaleUpdateCheck struct {
	done   chan struct{}
	result hytaleUpdateStatus
}

var (
	hytaleDownloadCommand = regexp.MustCompile(`(?i)\[CommandManager\].* executed command: /?update download(?: --force)?$`)
	hytaleApplyCommand    = regexp.MustCompile(`(?i)\[CommandManager\].* executed command: /?update apply --confirm$`)
	hytaleUpdateAvailable = regexp.MustCompile(`^(?:Latest: |Update available: )([0-9][a-zA-Z0-9.+_-]*) (?:available$|\(current:)`)
	hytaleUpdateStaged    = regexp.MustCompile(`(?:\[UpdateService\]\s+Update ([0-9][a-zA-Z0-9.+_-]*) downloaded and extracted to staging$|\[UpdateModule\]\s+(?:WARNING|REMINDER): Staged update ([0-9][a-zA-Z0-9.+_-]*))`)
	hytaleDownloadStatus  = regexp.MustCompile(`^Downloading:\s+([0-9]+)% \(([0-9.]+) ([KMGT]?i?B) / ([0-9.]+) ([KMGT]?i?B)\)`)
	hytaleApplying        = regexp.MustCompile(`^Applying update ([0-9][a-zA-Z0-9.+_-]*)\.\.\.$`)
	hytaleStagedCancelled = regexp.MustCompile(`^Staged update [0-9][a-zA-Z0-9.+_-]* has been cancelled and deleted\.$`)
	hytaleLatestInstalled = regexp.MustCompile(`^Already running the latest version: ([0-9][a-zA-Z0-9.+_-]*)$`)
)

func canCancelHytaleUpdate(stage string) bool {
	return stage == "downloading" || stage == "staged"
}

func hytaleUpdateInProgress(stage string) bool {
	return stage == "downloading" || stage == "applying_update" || stage == "starting_after_update"
}

func parseHytaleUpdateCheck(line string) hytaleUpdateStatus {
	if strings.HasPrefix(line, "Update available: ") {
		if m := hytaleUpdateAvailable.FindStringSubmatch(line); m != nil {
			return hytaleUpdateStatus{Stage: "available", Version: m[1]}
		}
	}
	if m := hytaleLatestInstalled.FindStringSubmatch(strings.TrimSuffix(line, ".")); m != nil {
		return hytaleUpdateStatus{Stage: "up_to_date", Version: m[1]}
	}
	switch {
	case line == "Already running the latest version.", strings.HasPrefix(line, "No update available"), strings.HasPrefix(line, "Already up to date"):
		return hytaleUpdateStatus{Stage: "up_to_date"}
	case hytaleUpdateNeedsAuth(line):
		return hytaleUpdateStatus{Stage: "check_failed", Error: hytaleAuthUpdateError}
	case strings.HasPrefix(line, "Failed to check for updates"):
		return hytaleUpdateStatus{Stage: "check_failed", Error: "Hytale couldn’t check for updates. See Console for details."}
	case line == "Update commands are disabled by the server host.":
		return hytaleUpdateStatus{Stage: "check_failed", Error: "Hytale update commands are disabled on this server."}
	default:
		return hytaleUpdateStatus{}
	}
}

func hytaleReportedBytes(value, unit string) int64 {
	n, _ := strconv.ParseFloat(value, 64)
	factors := map[string]float64{"B": 1, "KiB": 1 << 10, "MiB": 1 << 20, "GiB": 1 << 30, "TiB": 1 << 40,
		"KB": 1e3, "MB": 1e6, "GB": 1e9, "TB": 1e12}
	size := n * factors[unit]
	if size < 0 || size >= 1<<63 {
		return 0
	}
	return int64(size)
}

func (r *Runner) observeHytaleUpdate(line string, live bool) {
	line = strings.TrimSpace(line)
	label := line
	if _, msg, found := strings.Cut(line, "[UpdateModule]"); found {
		label = strings.TrimSpace(msg)
	}
	checkResult := parseHytaleUpdateCheck(line)
	r.mu.Lock()
	previous := r.hytaleUpdate
	next := previous
	switch {
	case hytaleDownloadCommand.MatchString(line):
		next = hytaleUpdateStatus{Stage: "downloading", Version: previous.Version}
	case previous.Stage == "staged" && hytaleApplyCommand.MatchString(line):
		next.Stage = "applying_update"
	case hytaleDownloadStatus.MatchString(line):
		m := hytaleDownloadStatus.FindStringSubmatch(line)
		pct, _ := strconv.ParseFloat(m[1], 64)
		next = hytaleUpdateStatus{Stage: "downloading", Version: previous.Version, Percent: min(pct, 100),
			Downloaded: hytaleReportedBytes(m[2], m[3]), Total: hytaleReportedBytes(m[4], m[5])}
	case hytaleUpdateStaged.MatchString(line):
		m := hytaleUpdateStaged.FindStringSubmatch(line)
		next = hytaleUpdateStatus{Stage: "staged", Version: m[1] + m[2]}
	case strings.HasPrefix(line, "Staged: ") && len(line) <= 80 && line != "Staged: none":
		// The status command repeats this line even while an apply is in flight.
		if previous.Stage != "applying_update" && previous.Stage != "starting_after_update" {
			next = hytaleUpdateStatus{Stage: "staged", Version: strings.TrimSpace(strings.TrimPrefix(line, "Staged: "))}
		}
	case hytaleUpdateAvailable.MatchString(label):
		if !hytaleUpdateInProgress(previous.Stage) && previous.Stage != "staged" {
			m := hytaleUpdateAvailable.FindStringSubmatch(label)
			next = hytaleUpdateStatus{Stage: "available", Version: m[1]}
		}
	case hytaleApplying.MatchString(line):
		next = hytaleUpdateStatus{Stage: "applying_update", Version: hytaleApplying.FindStringSubmatch(line)[1]}
	case line == "[bonghos] Installing staged Hytale update":
		next = hytaleUpdateStatus{Stage: "applying_update", Version: previous.Version}
	case line == "[bonghos] Hytale update installed":
		next = hytaleUpdateStatus{Stage: "starting_after_update", Version: previous.Version}
	case strings.HasPrefix(line, "[bonghos] start failed:") && previous.Stage == "applying_update":
		next = hytaleUpdateStatus{Stage: "failed", Error: "The Hytale update could not be installed. Check the server console."}
	case previous.Stage == "starting_after_update" && strings.Contains(strings.ToLower(line), "hytale server booted"):
		next = hytaleUpdateStatus{Stage: "completed", Version: previous.Version}
	case hytaleUpdateNeedsAuth(line):
		next = hytaleUpdateStatus{Stage: "failed", Error: hytaleAuthUpdateError}
	case strings.HasPrefix(line, "Download failed") || strings.Contains(line, "[UpdateService] Failed to download"):
		if previous.Stage != "cancelled" {
			next = hytaleUpdateStatus{Stage: "failed", Error: "The Hytale update download failed. Check the server console."}
		}
	case strings.HasPrefix(line, "Apply failed") || strings.Contains(line, "[UpdateApplyCommand] Failed"):
		next = hytaleUpdateStatus{Stage: "failed", Error: "Hytale could not apply the update. Check the server console."}
	case line == "Download cancelled." || hytaleStagedCancelled.MatchString(line) ||
		line == "No download in progress and no staged update to cancel." ||
		strings.HasPrefix(line, "Update cancelled") || strings.HasPrefix(line, "Staged update cancelled"):
		if canCancelHytaleUpdate(previous.Stage) {
			next = hytaleUpdateStatus{Stage: "cancelled"}
		}
	case checkResult.Stage == "up_to_date":
		// The check command includes the version. The download command's
		// unversioned response ends an attempted transfer that has no update.
		if previous.Stage != "staged" && (!hytaleUpdateInProgress(previous.Stage) ||
			(previous.Stage == "downloading" && checkResult.Version == "")) {
			next = checkResult
		}
	case checkResult.Stage == "check_failed":
		if !hytaleUpdateInProgress(previous.Stage) && previous.Stage != "staged" {
			next = checkResult
		}
	default:
		r.mu.Unlock()
		return
	}
	next.observed = previous.observed
	changed := next != previous
	next.observed = time.Now()
	r.hytaleUpdate = next
	if live && checkResult.Stage != "" && r.hytaleCheck != nil {
		r.finishHytaleCheckLocked(r.hytaleCheck, checkResult)
	}
	r.mu.Unlock()
	if changed && live {
		r.publishHytaleUpdate(next)
	}
}

func (r *Runner) finishHytaleCheckLocked(check *hytaleUpdateCheck, result hytaleUpdateStatus) {
	if r.hytaleCheck != check {
		return
	}
	check.result = result
	r.hytaleCheck = nil
	close(check.done)
}

func (r *Runner) checkHytaleUpdate(ctx context.Context) hytaleUpdateStatus {
	r.mu.Lock()
	status := r.hytaleUpdate
	if hytaleUpdateInProgress(status.Stage) || status.Stage == "staged" {
		r.mu.Unlock()
		return status
	}
	check := r.hytaleCheck
	start := check == nil
	if start {
		check = &hytaleUpdateCheck{done: make(chan struct{})}
		r.hytaleCheck = check
	}
	r.mu.Unlock()
	if start {
		finish := func(message string) {
			r.mu.Lock()
			r.finishHytaleCheckLocked(check, hytaleUpdateStatus{Stage: "check_failed", Error: message})
			r.mu.Unlock()
		}
		if err := r.SendCommand("update check"); err != nil {
			finish("Couldn’t send the update check to Hytale. Check that the server is running.")
		} else {
			time.AfterFunc(15*time.Second, func() { finish("Hytale didn’t respond to the update check. See Console for details.") })
		}
	}
	select {
	case <-check.done:
		return check.result
	case <-ctx.Done():
		return hytaleUpdateStatus{}
	}
}

func (r *Runner) publishHytaleUpdate(status hytaleUpdateStatus) {
	r.app.Hub.Broadcast("servers", "hytale_update", map[string]any{"server_id": r.id, "update": status})
}

// Query the native updater once on attach and periodically during a download.
// Reads from the console are also available for updates initiated in game.
func (r *Runner) pollHytaleUpdate(state string, runtime *supervisor.PersistedState) {
	if runtime == nil {
		return
	}
	r.mu.Lock()
	status := r.hytaleUpdate
	if state == "stopped" || state == "crashed" {
		if status.Stage != "downloading" && status.Stage != "applying_update" && status.Stage != "starting_after_update" {
			r.mu.Unlock()
			return
		}
		status = hytaleUpdateStatus{Stage: "failed", Error: "The server stopped during the Hytale update."}
		r.hytaleUpdate = status
		r.mu.Unlock()
		r.publishHytaleUpdate(status)
		return
	}
	if state != "running" || r.console == nil {
		r.mu.Unlock()
		return
	}
	if r.hytaleUpdateRun == runtime.StartedAt && (status.Stage != "downloading" || time.Since(r.hytaleUpdatePoll) < 5*time.Second) {
		r.mu.Unlock()
		return
	}
	if status.Stage == "downloading" && time.Since(status.observed) >= 90*time.Second {
		status = hytaleUpdateStatus{Stage: "failed", Error: "Hytale stopped reporting download progress. Check the server console."}
		r.hytaleUpdate = status
		r.mu.Unlock()
		r.publishHytaleUpdate(status)
		return
	}
	r.hytaleUpdateRun = runtime.StartedAt
	r.hytaleUpdatePoll = time.Now()
	r.mu.Unlock()
	if inst, err := r.server(); err != nil || r.app.checkStorage(inst) != nil || !game.HytaleUpdateLayout(inst.AbsoluteDir(r.app.Home)) {
		return
	}
	_ = r.request("command", "update status", "", 4*time.Second)
}

func (a *App) handleHytaleUpdate(w http.ResponseWriter, req *http.Request) {
	if !isReadMethod(req) && req.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	inst, err := a.pathInstance(req)
	if err != nil || inst.ServerType != game.Hytale {
		writeErr(w, 404, errors.New("Hytale server not found"))
		return
	}
	if err := a.checkStorage(inst); err != nil {
		writeErr(w, 409, err)
		return
	}
	if action := req.PathValue("action"); req.Method == http.MethodPost &&
		(action == "repair-layout" || action == "rollback") {
		a.hytaleMaintenance(w, req, inst, action)
		return
	}
	dir := inst.AbsoluteDir(a.Home)
	runner := a.RunnerFor(inst.ID)
	state, runtime := runner.State()
	details := hytaleUpdateDetails{RollbackVersion: game.HytaleRollbackVersion(dir), Supported: game.HytaleUpdateLayout(dir), Running: state == "running",
		CanApply: runtime != nil && runtime.HytaleUpdates, Auth: runner.hytaleAuthForRun(runtime)}
	runner.mu.Lock()
	details.hytaleUpdateStatus = runner.hytaleUpdate
	runner.mu.Unlock()
	version := game.HytaleStagedVersion(dir)
	if version != "" && details.Stage != "downloading" && details.Stage != "applying_update" && details.Stage != "starting_after_update" {
		details.Stage, details.Version = "staged", version
	}
	if isReadMethod(req) {
		writeJSON(w, 200, details)
		return
	}
	if req.PathValue("action") == "check" {
		if details.Running && details.Supported && details.Auth != hytaleAuthRequired &&
			details.Stage != "staged" && !hytaleUpdateInProgress(details.Stage) {
			details.hytaleUpdateStatus = runner.checkHytaleUpdate(req.Context())
			state, runtime = runner.State()
			details.Running = state == "running"
			details.CanApply = runtime != nil && runtime.HytaleUpdates
			details.Auth = runner.hytaleAuthForRun(runtime)
			runner.mu.Lock()
			if status := runner.hytaleUpdate; status.Stage == "staged" || hytaleUpdateInProgress(status.Stage) {
				details.hytaleUpdateStatus = status
			}
			runner.mu.Unlock()
		}
		writeJSON(w, http.StatusOK, details)
		return
	}
	if !details.Running || !details.Supported {
		writeErr(w, 409, errors.New("start Hytale with its Server folder, Assets.zip and the official launcher to use the native updater"))
		return
	}
	if req.PathValue("action") == "cancel" {
		a.cancelHytaleUpdate(w, req, runner, dir, inst.Slug)
		return
	}
	if hytaleUpdateInProgress(details.Stage) {
		writeErr(w, 409, errors.New("a Hytale update is already in progress"))
		return
	}
	actor := currentUser(req)
	command := "update download"
	if req.PathValue("action") == "download" && details.Auth == hytaleAuthRequired {
		writeErr(w, http.StatusConflict, errors.New(hytaleAuthUpdateError))
		return
	}
	if req.PathValue("action") == "apply" {
		if !a.hasPermission(actor.Role, authorization.PermServerRestart) {
			writeErr(w, 403, errors.New("server restart permission is required"))
			return
		}
		if !details.CanApply || version == "" {
			writeErr(w, 409, errors.New("applying requires a staged update and a running supervisor that supports Hytale updates"))
			return
		}
		command = "update apply --confirm"
	} else if req.PathValue("action") != "download" || version != "" {
		writeErr(w, 409, errors.New("a Hytale update is already staged"))
		return
	}
	release, err := operations.WaitServerLock(req.Context(), a.Home, inst.ID)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer release()
	runner.mu.Lock()
	previous := runner.hytaleUpdate
	if hytaleUpdateInProgress(previous.Stage) {
		runner.mu.Unlock()
		writeErr(w, 409, errors.New("a Hytale update is already in progress"))
		return
	}
	next := hytaleUpdateStatus{Stage: "downloading", Version: details.Version, observed: time.Now()}
	if command != "update download" {
		next.Stage = "applying_update"
	}
	runner.hytaleUpdate = next
	runner.mu.Unlock()
	if err := runner.request("command", command, "", 5*time.Second); err != nil {
		runner.mu.Lock()
		if runner.hytaleUpdate == next {
			runner.hytaleUpdate = previous
		}
		runner.mu.Unlock()
		writeErr(w, 409, err)
		return
	}
	a.auditServer(inst.ID, actor.ID, actor.Username, "console_command", inst.Slug, command, remoteIP(req))
	runner.mu.Lock()
	next = runner.hytaleUpdate
	runner.mu.Unlock()
	runner.publishHytaleUpdate(next)
	writeJSON(w, http.StatusAccepted, next)
}

func (a *App) cancelHytaleUpdate(w http.ResponseWriter, req *http.Request, runner *Runner, dir, slug string) {
	release, err := operations.WaitServerLock(req.Context(), a.Home, runner.id)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	defer release()
	runner.mu.Lock()
	status := runner.hytaleUpdate
	stage := status.Stage
	if stage != "applying_update" && stage != "starting_after_update" && !canCancelHytaleUpdate(stage) {
		if version := game.HytaleStagedVersion(dir); version != "" {
			stage = "staged"
			runner.hytaleUpdate = hytaleUpdateStatus{Stage: stage, Version: version, observed: time.Now()}
		}
	}
	runner.mu.Unlock()
	if !canCancelHytaleUpdate(stage) {
		writeJSON(w, http.StatusOK, status)
		return
	}
	const command = "update cancel"
	if err := runner.request("command", command, "", 5*time.Second); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	actor := currentUser(req)
	a.auditServer(runner.id, actor.ID, actor.Username, "console_command", slug, command, remoteIP(req))
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		runner.mu.Lock()
		status := runner.hytaleUpdate
		runner.mu.Unlock()
		if status.Stage == "cancelled" {
			writeJSON(w, http.StatusOK, status)
			return
		}
		if !canCancelHytaleUpdate(status.Stage) {
			writeErr(w, http.StatusConflict, errors.New("Hytale changed update stages before cancellation was confirmed"))
			return
		}
		select {
		case <-ctx.Done():
			writeErr(w, http.StatusConflict, errors.New("Hytale did not confirm cancellation. Check the server console."))
			return
		case <-tick.C:
		}
	}
}
