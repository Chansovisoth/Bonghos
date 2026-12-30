package app

import (
	"errors"
	"net/http"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
)

// Gamerule surface: desired values live in Bonghos (desired_gamerules),
// actual values are read from the world. Saving a desired value never
// touches the world, so an imported world's rules are preserved until
// the user explicitly applies while the server is running.

type gameRuleState struct {
	minecraft.GameRule
	Desired     string `json:"desired,omitempty"`
	Actual      string `json:"actual,omitempty"`
	ActualKnown bool   `json:"actual_known"`
	Name        string `json:"console_name,omitempty"`
	Drift       bool   `json:"drift"`
}

func (a *App) gameRuleStates(inst *instance.Instance) []gameRuleState {
	profile, _ := game.Lookup(inst.ServerType)
	if !profile.MinecraftJava && profile.ID != game.Bedrock {
		return nil
	}
	desired := map[string]string{}
	if rows, err := a.DB.Query(`SELECT rule, value FROM desired_gamerules WHERE instance_id=?`, inst.ID); err == nil {
		defer rows.Close()
		for rows.Next() {
			var rule, value string
			if rows.Scan(&rule, &value) == nil {
				desired[rule] = value
			}
		}
	}
	actual := map[string]string{}
	if profile.MinecraftJava {
		actual = minecraft.ActualGameRules(inst.AbsoluteDir(a.Home))
	}
	states := make([]gameRuleState, 0, len(minecraft.GameRules()))
	for _, rule := range minecraft.GameRules() {
		state := gameRuleState{GameRule: rule, Desired: desired[rule.ID],
			Name: minecraft.GameRuleName(rule, profile.Edition(), inst.MinecraftVersion)}
		if value, ok := minecraft.ActualGameRuleValue(actual, rule); ok {
			state.Actual, state.ActualKnown = value, true
		}
		state.Drift = state.Desired != "" && state.ActualKnown && state.Desired != state.Actual
		states = append(states, state)
	}
	return states
}

func (a *App) handleGameRulesGet(w http.ResponseWriter, r *http.Request) {
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	a.fillServerVersions(inst)
	writeJSON(w, 200, map[string]any{
		"gamerules": a.gameRuleStates(inst),
		"note":      "Desired values are stored in Bonghos and never overwrite the world. Apply sends the gamerule command to the running server; actual values are read from the world (unknown until the world has saved them).",
	})
}

// handleGameRuleDesired saves or clears (empty value) one desired rule.
func (a *App) handleGameRuleDesired(w http.ResponseWriter, r *http.Request) {
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	profile, _ := game.Lookup(inst.ServerType)
	if !profile.MinecraftJava && profile.ID != game.Bedrock {
		writeErr(w, 400, errors.New("gamerules apply to Minecraft servers"))
		return
	}
	var req struct {
		Rule  string `json:"rule"`
		Value string `json:"value"`
	}
	if err := readJSON(r, &req, 4096); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	rule, ok := minecraft.LookupGameRule(req.Rule)
	if !ok {
		writeErr(w, 400, errors.New("unknown gamerule"))
		return
	}
	if req.Value == "" {
		_, err = a.DB.Exec(`DELETE FROM desired_gamerules WHERE instance_id=? AND rule=?`, inst.ID, rule.ID)
	} else {
		if err := minecraft.ValidateGameRuleValue(rule, req.Value); err != nil {
			writeErr(w, 400, err)
			return
		}
		_, err = a.DB.Exec(`INSERT INTO desired_gamerules(instance_id, rule, value, updated_at) VALUES(?,?,?,?)
			ON CONFLICT(instance_id, rule) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at`,
			inst.ID, rule.ID, req.Value, time.Now().UTC().Format(time.RFC3339))
	}
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	u := currentUser(r)
	a.auditServer(inst.ID, u.ID, u.Username, "gamerule_desired_updated", inst.Slug, rule.ID+"="+req.Value, remoteIP(r))
	a.fillServerVersions(inst)
	writeJSON(w, 200, map[string]any{"ok": true, "gamerules": a.gameRuleStates(inst)})
}

// handleGameRuleApply explicitly sends desired rules to the running
// server. It is the only path that changes world gamerules, and it
// refuses when stopped or when the version (hence rule name) is unknown.
func (a *App) handleGameRuleApply(w http.ResponseWriter, r *http.Request) {
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	profile, _ := game.Lookup(inst.ServerType)
	if !profile.MinecraftJava && profile.ID != game.Bedrock {
		writeErr(w, 400, errors.New("gamerules apply to Minecraft servers"))
		return
	}
	a.fillServerVersions(inst)
	runner := a.RunnerFor(inst.ID)
	if !runner.Online() {
		writeErr(w, 409, errors.New("start the server before applying gamerules; desired values stay saved in Bonghos"))
		return
	}
	applied := []string{}
	for _, state := range a.gameRuleStates(inst) {
		if state.Desired == "" {
			continue
		}
		command, err := minecraft.GameRuleCommand(state.GameRule, profile.Edition(), inst.MinecraftVersion, state.Desired)
		if err != nil {
			writeErr(w, 409, err)
			return
		}
		if err := runner.SendCommand(command); err != nil {
			writeErr(w, 502, err)
			return
		}
		applied = append(applied, state.ID)
	}
	u := currentUser(r)
	a.auditServer(inst.ID, u.ID, u.Username, "gamerules_applied", inst.Slug, "", remoteIP(r))
	writeJSON(w, 200, map[string]any{"ok": true, "applied": applied})
}
