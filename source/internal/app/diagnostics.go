package app

import (
	"fmt"
	"net/http"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

// Run identity survives a panel restart and changes for supervisor restarts,
// including automatic crash recovery. A stopped run keeps its findings.
func (a *App) diagnosticRunKey(inst *instance.Instance) string {
	run := inst.LastStartedAt
	if ps, err := supervisor.LoadPersisted(a.Home); err == nil && ps.InstanceID == inst.ID &&
		ps.StartedAt != "" && ps.StartedAt >= run {
		return fmt.Sprintf("%s/%d", ps.StartedAt, ps.RestartCount)
	}
	return run
}

func (a *App) noteDiagnostic(line string, d *minecraft.Diagnostic) {
	inst, err := a.activeInstance()
	if err != nil {
		return
	}
	run := a.diagnosticRunKey(inst)
	key := fmt.Sprintf("%d/%s", inst.ID, run)
	a.diagnosticMu.Lock()
	defer a.diagnosticMu.Unlock()
	if a.seenDiagnostics == nil || a.diagnosticRun != key {
		// Replay after a panel reconnect must not create duplicate incidents.
		events, err := a.listEvents(inst.ID, 500)
		if err != nil {
			return
		}
		a.diagnosticRun = key
		a.seenDiagnostics = map[string]bool{}
		for _, e := range events {
			if e.Detail["diagnostic"] != nil && e.Detail["run"] == run {
				a.seenDiagnostics[e.Event] = true
			}
		}
	}
	if a.seenDiagnostics[d.Code] {
		return
	}
	a.seenDiagnostics[d.Code] = true
	line = supervisor.SanitizeLine(line)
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
func withoutDiagnosticEvidence(detail map[string]any) map[string]any {
	if detail["diagnostic"] == nil {
		return detail
	}
	copy := make(map[string]any, len(detail))
	for k, v := range detail {
		if k != "evidence" {
			copy[k] = v
		}
	}
	return copy
}

func redactDiagnosticEvidence(events []ServerEvent, canReadConsole bool) {
	if !canReadConsole {
		for i := range events {
			events[i].Detail = withoutDiagnosticEvidence(events[i].Detail)
		}
	}
}

func (a *App) handleDiagnostics(w http.ResponseWriter, r *http.Request) {
	findings := []ServerEvent{}
	inst, err := a.activeInstance()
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
	redactDiagnosticEvidence(findings, authorization.Has(currentUser(r).Role, authorization.PermConsoleView))
	writeJSON(w, 200, map[string]any{"findings": findings})
}
