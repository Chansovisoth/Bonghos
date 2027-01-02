//go:build !linux && !windows

package app

import "errors"

func (a *App) panelStartupState() startupState {
	return startupState{Detail: "Automatic startup is not managed on this platform."}
}

func (a *App) setPanelStartup(bool) (startupState, error) {
	state := a.panelStartupState()
	return state, errors.New(state.Detail)
}
