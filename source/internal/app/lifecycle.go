package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/operations"
)

type LifecycleRequest struct {
	Action  string
	Servers []int64
	Release func()
}
type RunningGame struct {
	ID   int64
	Name string
}

func (a *App) RunningGames() ([]RunningGame, error) {
	servers, err := a.Instances.List()
	if err != nil {
		return nil, err
	}
	active := []RunningGame{}
	for _, server := range servers {
		if a.RunnerFor(server.ID).Online() {
			active = append(active, RunningGame{server.ID, server.DisplayName})
		}
	}
	return active, nil
}

func (a *App) handleLifecycle(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user.Role != authorization.RoleOwner || !a.hasPermission(user.Role, authorization.PermHostManage) {
		writeErr(w, 403, errors.New("Panel controls require an Owner outside monitoring mode"))
		return
	}
	if isReadMethod(r) {
		games, err := a.RunningGames()
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, games)
		return
	}
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var req struct {
		Action  string
		Servers []RunningGame
	}
	if err := readJSON(r, &req, 65536); err != nil {
		writeErr(w, 400, err)
		return
	}
	if err := a.RequestLifecycle(req.Action, req.Servers, user.ID, user.Username, remoteIP(r)); err != nil {
		writeErr(w, 409, err)
		return
	}
	writeJSON(w, 202, map[string]string{"action": req.Action})
}

// The panel loop owns the lease once it accepts the request.
func (a *App) RequestLifecycle(action string, confirmed []RunningGame, id int64, actor, remote string) error {
	if action != "restart-web" && action != "restart" && action != "shutdown" && !(id == 0 && action == "stop-web") {
		return errors.New("unknown lifecycle action")
	}
	release, err := operations.RuntimeLock(a.Home, 0, ".lifecycle.lock")
	if err != nil {
		return err
	}
	req := LifecycleRequest{Action: action, Release: release}
	defer func() {
		if release != nil {
			release()
			// If another server refused to drain, restore any already stopped.
			a.ResumeGames(context.Background(), req.Servers)
		}
	}()
	active, err := a.Operations.List(true)
	if err != nil {
		return err
	}
	if len(active) > 0 {
		return errors.New("wait for active operations to finish")
	}
	games, err := a.RunningGames()
	if err != nil {
		return err
	}
	if action != "stop-web" && action != "restart-web" && !slices.Equal(games, confirmed) {
		return errors.New("running servers changed, please review them again")
	}
	a.audit(id, actor, "bonghos_"+action, "panel", fmt.Sprint(games), remote)
	if action != "stop-web" && action != "restart-web" {
		for _, game := range games {
			runner := a.RunnerFor(game.ID)
			unlock, err := runner.acquire()
			if err != nil {
				return err
			}
			err = runner.request("control", "drain", "", time.Duration(a.Cfg.GracefulStopSeconds+10)*time.Second)
			deadline := time.Now().Add(5 * time.Second)
			for runner.Online() && time.Now().Before(deadline) {
				time.Sleep(100 * time.Millisecond)
			}
			unlock()
			if runner.Online() {
				if err == nil {
					err = errors.New("server is still running")
				}
				return fmt.Errorf("%s: %w", game.Name, err)
			}
			req.Servers = append(req.Servers, game.ID)
		}
	}
	a.Lifecycle <- req
	release = nil
	return nil
}

// RequestUpdateStop stops the panel on behalf of the Windows updater,
// which already holds .lifecycle.lock while health-checking the
// candidate. Routing this through RequestLifecycle would deadlock
// rollback against the updater's own lock. Only the local control
// channel can reach it, the same trust as the existing stop-web
// action; games keep running under their supervisors.
func (a *App) RequestUpdateStop() error {
	req := LifecycleRequest{Action: "stop-web", Release: func() {}}
	select {
	case a.Lifecycle <- req:
		a.audit(0, "Windows updater", "bonghos_stop-web", "panel", "candidate health check failed", "local")
		return nil
	default:
		return errors.New("a lifecycle transition is already pending")
	}
}

func (a *App) ResumeGames(ctx context.Context, ids []int64) {
	for _, id := range ids {
		if err := a.RunnerFor(id).Start(ctx); err != nil {
			a.Logf("restart server %d: %v", id, err)
		}
	}
}
