package app

import (
	"context"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/playit"
)

func (a *App) hasPlayitDaemon() bool {
	if a.PlayitDaemonAvailable != nil {
		return a.PlayitDaemonAvailable()
	}
	return playit.DaemonAvailable(a.Home)
}

func (a *App) bootPlayit(ctx context.Context) {
	retryInterval := a.PlayitBootRetryInterval
	if retryInterval <= 0 {
		retryInterval = 30 * time.Second
	}
	missingLogged := false
	for {
		settings, err := a.Playit.Config()
		if err != nil {
			a.Logf("Playit settings could not be loaded: %v", err)
			return
		}
		shouldRun := settings.Enabled && settings.ManagementMode == playit.ManagementBonghos && settings.SecretConfigured
		if !shouldRun {
			if notice := a.runPlayitServiceReconcile(settings); notice != "" {
				a.Logf("Playit startup reconciliation: %s", notice)
			}
			return
		}
		if a.hasPlayitDaemon() {
			if missingLogged {
				a.Logf("Playit agent executable is now available; retrying startup")
			}
			if notice := a.runPlayitServiceReconcile(settings); notice != "" {
				a.Logf("Playit startup reconciliation: %s", notice)
			}
			servers, listErr := a.Instances.List()
			if listErr != nil {
				a.Logf("Playit startup could not list servers: %v", listErr)
				return
			}
			for _, server := range servers {
				a.schedulePlayitServerSync(server.ID, false)
			}
			return
		}
		if !missingLogged {
			a.Logf("Playit agent not started: official playitd executable not found; retrying in %s", retryInterval)
			missingLogged = true
		}
		timer := time.NewTimer(retryInterval)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return
		case <-timer.C:
		}
	}
}

func (a *App) startForegroundPlayit(parent context.Context) {
	a.playitRuntimeMu.Lock()
	if a.playitCancel != nil {
		a.playitRuntimeMu.Unlock()
		return
	}
	if parent == nil {
		parent = a.playitParent
	}
	if parent == nil {
		a.playitRuntimeMu.Unlock()
		return
	}
	runCtx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	a.playitRunID++
	runID := a.playitRunID
	a.playitCancel = cancel
	a.playitDone = done
	a.playitRuntimeMu.Unlock()

	go func() {
		defer close(done)
		for {
			err := playit.RunManagedAgent(runCtx, a.Home, a.Playit)
			if runCtx.Err() != nil {
				break
			}
			if err != nil {
				a.Logf("Playit agent stopped: %v; restarting in 5 seconds", err)
			} else {
				a.Logf("Playit agent exited; restarting in 5 seconds")
			}
			timer := time.NewTimer(5 * time.Second)
			select {
			case <-runCtx.Done():
				timer.Stop()
			case <-timer.C:
			}
			if runCtx.Err() != nil {
				break
			}
		}
		a.playitRuntimeMu.Lock()
		if a.playitRunID == runID {
			a.playitCancel = nil
			a.playitDone = nil
		}
		a.playitRuntimeMu.Unlock()
	}()
}

func (a *App) stopForegroundPlayit() {
	a.playitRuntimeMu.Lock()
	cancel := a.playitCancel
	done := a.playitDone
	a.playitRuntimeMu.Unlock()
	// RunManagedAgent cleans up its own socket on exit. The systemd agent
	// can still be using that same path when only the panel restarts.
	if cancel != nil {
		cancel()
		if done != nil {
			select {
			case <-done:
			case <-time.After(5 * time.Second):
			}
		}
	}
}

func (a *App) foregroundPlayitRunning() bool {
	a.playitRuntimeMu.Lock()
	defer a.playitRuntimeMu.Unlock()
	return a.playitCancel != nil
}
