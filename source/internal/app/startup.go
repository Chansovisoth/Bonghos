package app

import (
	"errors"
	"net/http"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
)

// startupState is the "Run Bonghos on startup" switch state. Supported
// is false with a plain Detail when this installation cannot be toggled
// from the panel (no systemd user session, another home owns the unit,
// or an unsupported platform); the switch then renders disabled.
type startupState struct {
	Supported bool   `json:"supported"`
	Enabled   bool   `json:"enabled"`
	Detail    string `json:"detail,omitempty"`
}

func (a *App) handleStartup(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user.Role != authorization.RoleOwner || !a.hasPermission(user.Role, authorization.PermHostManage) {
		writeErr(w, 403, errors.New("Panel controls require an Owner outside monitoring mode"))
		return
	}
	if isReadMethod(r) {
		writeJSON(w, 200, a.panelStartupState())
		return
	}
	if r.Method != http.MethodPut {
		methodNotAllowed(w)
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := readJSON(r, &req, 4096); err != nil {
		writeErr(w, 400, err)
		return
	}
	state, err := a.setPanelStartup(req.Enabled)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	detail := "disabled"
	if state.Enabled {
		detail = "enabled"
	}
	a.audit(user.ID, user.Username, "panel_startup_"+detail, "bonghos", "", remoteIP(r))
	writeJSON(w, 200, state)
}
