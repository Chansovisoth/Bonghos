package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/config"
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

// registerWorkflow marks an offline workflow (backup, restore,
// reset, and every other lockOffline holder) as active so lifecycle
// admission can see it. It refuses once a lifecycle transition is
// pending, closing the race where a workflow starts while the panel
// is already shutting down. The returned release is idempotent.
func (a *App) registerWorkflow() (func(), error) {
	a.workflowMu.Lock()
	if a.lifecyclePending {
		a.workflowMu.Unlock()
		return nil, errors.New("panel lifecycle transition in progress; try again after it completes")
	}
	a.activeWorkflows++
	a.workflowMu.Unlock()
	// Cross-process half: the shared lifecycle lease refuses a
	// transition in another process (CLI backup vs panel shutdown)
	// and is refused by one already holding the exclusive lock.
	lease, err := operations.WorkflowLease(a.Home)
	if err != nil {
		a.workflowMu.Lock()
		a.activeWorkflows--
		a.workflowMu.Unlock()
		if errors.Is(err, operations.ErrLockBusy) {
			return nil, errors.New("panel lifecycle transition in progress; try again after it completes")
		}
		return nil, err
	}
	released := false
	return func() {
		a.workflowMu.Lock()
		defer a.workflowMu.Unlock()
		if !released {
			released = true
			a.activeWorkflows--
			lease()
		}
	}, nil
}

// registerWorkflowRecovery is registerWorkflow for startup journal
// recovery. It deliberately does NOT proceed while the Windows
// updater holds the exclusive lifecycle lease health-checking this
// candidate: recovery commits game metadata and removes journals,
// and a later rollback restoring the database snapshot would leave
// files and SQLite out of sync with no journal to reconcile.
// Recovery is deferred instead; recoveryRetryLoop runs it once the
// updater releases the lease and the candidate is accepted.
func (a *App) registerWorkflowRecovery() (func(), error) {
	// Gate on the persisted updater phase as well as the lease: if
	// the updater died after launching the candidate but before
	// recording it healthy, the lease is free yet a later
	// recover-update may still restore the pre-update database
	// snapshot. Journal recovery must wait until the update is
	// accepted (healthy/recovered) or rolled back (journal gone).
	data, err := os.ReadFile(filepath.Join(a.Home, config.DirRuntime, "update-journal.json"))
	if err == nil {
		var journal struct {
			Phase string `json:"phase"`
		}
		if json.Unmarshal(data, &journal) != nil ||
			(journal.Phase != "healthy" && journal.Phase != "recovered") {
			return nil, errors.New("panel update not yet accepted; journal recovery deferred")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return a.registerWorkflow()
}

// gateOperationCreation registers the handler as a workflow until
// its operation row exists, closing the race where lifecycle
// admission snapshots active operations while an import upload is
// still waiting for its first multipart field, then the import
// creates the operation and hands off during shutdown. Once the
// row exists, lifecycle admission sees the operation itself.
func (a *App) gateOperationCreation(w http.ResponseWriter) (func(), bool) {
	release, err := a.registerWorkflow()
	if err != nil {
		writeErr(w, 409, err)
		return nil, false
	}
	return release, true
}

func (a *App) activeWorkflowCount() int {
	a.workflowMu.Lock()
	defer a.workflowMu.Unlock()
	return a.activeWorkflows
}

// beginLifecycleTransition atomically refuses when workflows are
// active and otherwise blocks new workflows until cleared.
func (a *App) beginLifecycleTransition() error {
	a.workflowMu.Lock()
	defer a.workflowMu.Unlock()
	if a.activeWorkflows > 0 {
		return errors.New("wait for active backup, restore or other offline work to finish")
	}
	if a.lifecyclePending {
		return errors.New("a lifecycle transition is already pending")
	}
	a.lifecyclePending = true
	return nil
}

func (a *App) clearLifecycleTransition() {
	a.workflowMu.Lock()
	defer a.workflowMu.Unlock()
	a.lifecyclePending = false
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
	// Offline backup/restore/reset hold no operation row; they
	// register as workflows instead. Admitting the transition here
	// also refuses new workflows from this point, so one cannot
	// start between this check and the panel exit.
	if err := a.beginLifecycleTransition(); err != nil {
		return err
	}
	transitionAdmitted := true
	defer func() {
		if transitionAdmitted {
			a.clearLifecycleTransition()
		}
	}()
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
	// The panel loop owns the transition now; workflows stay refused
	// until it calls Release, which clears the pending flag with
	// the lock. (In production the loop then exits or builds a
	// fresh App, but Release is the honest end of the transition.)
	lockRelease := release
	req.Release = func() {
		lockRelease()
		a.clearLifecycleTransition()
	}
	a.Lifecycle <- req
	release = nil
	transitionAdmitted = false
	return nil
}

// RequestUpdateStop stops the panel on behalf of the Windows updater,
// which already holds .lifecycle.lock while health-checking the
// candidate. Routing this through RequestLifecycle would deadlock
// rollback against the updater's own lock. Only the local control
// channel can reach it, the same trust as the existing stop-web
// action; games keep running under their supervisors.
func (a *App) RequestUpdateStop() error {
	a.workflowMu.Lock()
	if a.lifecyclePending {
		a.workflowMu.Unlock()
		return errors.New("a lifecycle transition is already pending")
	}
	a.lifecyclePending = true
	a.workflowMu.Unlock()
	req := LifecycleRequest{Action: "stop-web", Release: func() { a.clearLifecycleTransition() }}
	select {
	case a.Lifecycle <- req:
		a.audit(0, "Windows updater", "bonghos_stop-web", "panel", "candidate health check failed", "local")
		return nil
	default:
		a.clearLifecycleTransition()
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
