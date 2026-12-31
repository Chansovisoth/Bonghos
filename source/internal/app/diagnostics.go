package app

import (
	"fmt"
	"net/http"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
	"github.com/Chansovisoth/Bonghos/internal/security"
	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

// Run identity survives a panel restart and changes for supervisor restarts,
// including automatic crash recovery. A stopped run keeps its findings.
func (a *App) diagnosticRunKey(inst *instance.Instance) string {
	run := inst.LastStartedAt
	if ps, err := supervisor.LoadServerState(a.Home, inst.ID); err == nil && ps.InstanceID == inst.ID &&
		ps.StartedAt != "" {
		stateTime, _ := time.Parse(time.RFC3339Nano, ps.StartedAt)
		runTime, _ := time.Parse(time.RFC3339, run)
		if !stateTime.Before(runTime) {
			return fmt.Sprintf("%s/%d", ps.StartedAt, ps.RestartCount)
		}
	}
	return run
}

func (r *Runner) noteDiagnostic(line string, d *minecraft.Diagnostic) {
	a := r.app
	inst, err := r.server()
	if err != nil {
		return
	}
	run := a.diagnosticRunKey(inst)
	key := fmt.Sprintf("%d/%s", inst.ID, run)
	r.diagnosisMu.Lock()
	defer r.diagnosisMu.Unlock()
	if r.diagnoses == nil || r.diagnosisRun != key {
		// Replay after a panel reconnect must not create duplicate incidents.
		events, err := a.listEvents(inst.ID, 500)
		if err != nil {
			return
		}
		r.diagnosisRun = key
		r.diagnoses = map[string]bool{}
		for _, e := range events {
			if e.Detail["diagnostic"] != nil && e.Detail["run"] == run {
				r.diagnoses[e.Event] = true
			}
		}
	}
	if r.diagnoses[d.Code] {
		return
	}
	r.diagnoses[d.Code] = true
	line = security.RedactText(supervisor.SanitizeLine(line))
	evidence := []rune(line)
	if len(evidence) > 1500 {
		line = string(evidence[:1500]) + "…"
	}
	detail := map[string]any{"diagnostic": d, "evidence": line, "run": run}
	if d.Code == "network_family" {
		if jvm, err := minecraft.DetectJVMConfig(inst.AbsoluteDir(a.Home), inst.StartupScript); err == nil && jvm != nil {
			detail["jvm_source"] = jvm.SourceFile
		}
	}
	a.recordEvent(inst.ID, CatError, d.Code, SevError, d.Title, detail)
}

// Evidence is console data. Summaries and suggestions may be shown to server
// viewers, but raw log text retains the existing console-view permission.
func withoutDiagnosticEvidence(detail map[string]any, stripJVMSource bool) map[string]any {
	if detail["diagnostic"] == nil {
		return detail
	}
	copy := make(map[string]any, len(detail))
	for k, v := range detail {
		if k == "evidence" || (stripJVMSource && k == "jvm_source") {
			continue
		}
		copy[k] = v
	}
	return copy
}

// redactDiagnosticEvidence hides raw log evidence from roles without
// console view, and the JVM configuration source path from everyone
// except the owner and configuration managers. A plain server viewer
// gets the explanation and suggested steps only.
func redactDiagnosticEvidence(events []ServerEvent, canReadConsole, canSeeJVMSource bool) {
	if canReadConsole && canSeeJVMSource {
		return
	}
	for i := range events {
		if canReadConsole {
			detail := make(map[string]any, len(events[i].Detail))
			for k, v := range events[i].Detail {
				if k != "jvm_source" {
					detail[k] = v
				}
			}
			events[i].Detail = detail
		} else {
			events[i].Detail = withoutDiagnosticEvidence(events[i].Detail, !canSeeJVMSource)
		}
	}
}

func (a *App) canSeeJVMSource(r *http.Request) bool {
	u := currentUser(r)
	return u != nil && (u.Role == authorization.RoleOwner ||
		a.hasPermission(u.Role, authorization.PermConfigManage))
}

func (a *App) handleDiagnostics(w http.ResponseWriter, r *http.Request) {
	findings := []ServerEvent{}
	inst, err := a.requestInstance(r)
	if err != nil {
		writeJSON(w, 200, map[string]any{"findings": findings})
		return
	}
	events, err := a.listEvents(inst.ID, 500)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	run := a.diagnosticRunKey(inst)
	specificBind := false
	for _, e := range events {
		if e.Detail["diagnostic"] != nil && e.Detail["run"] == run {
			findings = append(findings, e)
			if e.Event == "network_family" || e.Event == "port_in_use" || e.Event == "bind_address" {
				specificBind = true
			}
		}
	}
	// The generic warning remains in the historical timeline, but its specific
	// exception takes precedence in the current run's problem summary.
	if specificBind {
		filtered := findings[:0]
		for _, e := range findings {
			if e.Event != "bind_failed" {
				filtered = append(filtered, e)
			}
		}
		findings = filtered
	}
	redactDiagnosticEvidence(findings, a.hasPermission(currentUser(r).Role, authorization.PermConsoleView), a.canSeeJVMSource(r))
	writeJSON(w, 200, map[string]any{"findings": findings})
}
