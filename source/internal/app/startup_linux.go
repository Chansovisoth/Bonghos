package app

import (
	"errors"
	"fmt"

	"github.com/Chansovisoth/Bonghos/internal/runtime/systemd"
)

func (a *App) panelStartupState() startupState {
	if !systemd.Available() {
		return startupState{Detail: "No systemd user session on this host. Start Bonghos with bonghos serve instead."}
	}
	if err := systemd.CheckHome(systemd.ServiceControlPlane, a.Home); err != nil {
		return startupState{Detail: "The panel service is not installed for this home. Run bonghos service repair on the host."}
	}
	enabled, err := systemd.IsEnabled(systemd.ServiceControlPlane)
	if err != nil {
		return startupState{Detail: "Could not read the panel service state on this host."}
	}
	return startupState{Supported: true, Enabled: enabled,
		Detail: "Starts with your systemd user session. Lingering starts it before login."}
}

func (a *App) setPanelStartup(enabled bool) (startupState, error) {
	state := a.panelStartupState()
	if !state.Supported {
		return state, errors.New(state.Detail)
	}
	var err error
	if enabled {
		err = systemd.Enable(systemd.ServiceControlPlane)
	} else {
		err = systemd.Disable(systemd.ServiceControlPlane)
	}
	if err != nil {
		return state, fmt.Errorf("could not change automatic startup: %w", err)
	}
	return a.panelStartupState(), nil
}
