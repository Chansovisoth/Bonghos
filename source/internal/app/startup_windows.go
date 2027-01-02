package app

import (
	"errors"
	"fmt"
	"os"

	"github.com/Chansovisoth/Bonghos/internal/host"
	"golang.org/x/sys/windows/svc/mgr"
)

// Windows startup is the Bonghos service registration: automatic start
// when enabled, manual start when disabled. The registration itself is
// kept either way so the switch stays reversible.
func (a *App) panelStartupState() startupState {
	manager, err := mgr.Connect()
	if err != nil {
		return startupState{Detail: "Could not reach the Windows service manager."}
	}
	defer manager.Disconnect()
	service, err := manager.OpenService("Bonghos")
	if err != nil {
		return startupState{Supported: true, Detail: "The Bonghos Windows service is not registered yet."}
	}
	defer service.Close()
	if host.ServiceAccess(a.Home) == "" {
		return startupState{Detail: "The Bonghos service belongs to a different Bonghos home."}
	}
	cfg, err := service.Config()
	if err != nil {
		return startupState{Detail: "Could not read the Bonghos service state."}
	}
	return startupState{Supported: true, Enabled: cfg.StartType == mgr.StartAutomatic,
		Detail: "Starts with Windows through the Bonghos service."}
}

func (a *App) setPanelStartup(enabled bool) (startupState, error) {
	state := a.panelStartupState()
	if !state.Supported {
		return state, errors.New(state.Detail)
	}
	manager, err := mgr.Connect()
	if err != nil {
		return state, fmt.Errorf("could not reach the Windows service manager: %w", err)
	}
	defer manager.Disconnect()
	service, err := manager.OpenService("Bonghos")
	if err != nil {
		if !enabled {
			return state, nil
		}
		exe, exeErr := os.Executable()
		if exeErr != nil {
			return state, exeErr
		}
		service, err = manager.CreateService("Bonghos", exe, mgr.Config{
			DisplayName: "Bonghos", StartType: mgr.StartAutomatic,
			ServiceStartName: "NT SERVICE\\Bonghos",
		}, "--home", a.Home, "windows-service")
		if err != nil {
			return state, fmt.Errorf("could not register the Bonghos service; run bonghos web enable from an elevated terminal: %w", err)
		}
		defer service.Close()
		return a.panelStartupState(), nil
	}
	defer service.Close()
	cfg, err := service.Config()
	if err != nil {
		return state, err
	}
	if enabled {
		cfg.StartType = mgr.StartAutomatic
	} else {
		cfg.StartType = mgr.StartManual
	}
	if err := service.UpdateConfig(cfg); err != nil {
		return state, fmt.Errorf("could not change automatic startup; run bonghos web enable from an elevated terminal: %w", err)
	}
	return a.panelStartupState(), nil
}
