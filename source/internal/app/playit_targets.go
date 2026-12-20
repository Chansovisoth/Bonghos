package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/operations"
	"github.com/Chansovisoth/Bonghos/internal/playit"
)

// Verify the provider's disablement before another game can use this port.
func (a *App) disablePlayitForwarding(ctx context.Context, secret, agentID, tunnelID string) (playit.TunnelAllocation, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	if err := a.PlayitAPI.SetTunnelEnabled(ctx, secret, tunnelID, false); err != nil {
		return playit.TunnelAllocation{}, err
	}
	for {
		allocations, err := a.PlayitAPI.TunnelAllocations(ctx, secret, agentID)
		if err != nil {
			return playit.TunnelAllocation{}, err
		}
		for _, tunnel := range allocations {
			if tunnel.ID == tunnelID && tunnel.Active != nil && !*tunnel.Active {
				return tunnel, nil
			}
		}
		select {
		case <-ctx.Done():
			return playit.TunnelAllocation{}, errors.New("Playit did not confirm that forwarding stopped")
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func (a *App) pausePlayitServer(ctx context.Context, secret, agentID, tunnelID string) error {
	_, err := a.disablePlayitForwarding(ctx, secret, agentID, tunnelID)
	if err != nil && !playit.IsProviderError(err, "TunnelNotFound") {
		return err
	}
	return a.Playit.SetForwardingPaused(tunnelID, true)
}

func (a *App) releaseStoppedPlayitPorts(ctx context.Context, inst *instance.Instance, profile game.Profile) error {
	a.playitMu.Lock()
	defer a.playitMu.Unlock()
	unlock, err := operations.WaitRuntimeLock(ctx, a.Home, 0, ".start.lock")
	if err != nil {
		return err
	}
	defer unlock()
	endpoints, err := profile.Endpoints(inst.AbsoluteDir(a.Home))
	if err != nil {
		return err
	}
	for _, endpoint := range endpoints {
		if !playitLoopback(endpoint) {
			continue
		}
		routes, err := a.Playit.ActiveServerRoutes(inst.ID, endpoint.Port, endpoint.LastPort(), playitEndpointType(endpoint))
		if err != nil {
			return err
		}
		for _, route := range routes {
			if a.RunnerFor(route.ServerID).Online() {
				return playit.ErrReservedPort
			}
			config, err := a.Playit.ForServer(0).Config()
			if err != nil {
				return err
			}
			secret, err := a.Playit.Secret()
			if err == nil {
				// Never release a reserved port until the provider confirms the pause.
				data, accessErr := a.PlayitAPI.RunData(ctx, secret)
				if accessErr != nil {
					return accessErr
				}
				if !data.CanManageTunnels(config.AgentID) {
					return fmt.Errorf("port %d is reserved by a tunnel managed on Playit.gg", route.Port)
				}
				err = a.pausePlayitServer(ctx, secret, config.AgentID, route.TunnelID)
			}
			if err != nil {
				return fmt.Errorf("could not pause Playit forwarding on port %d: %w", route.Port, err)
			}
		}
	}
	return nil
}

func (a *App) enablePlayitServer(ctx context.Context, secret, agentID, tunnelID string) error {
	if err := a.Playit.SetForwardingPaused(tunnelID, false); err != nil {
		return err
	}
	if err := a.PlayitAPI.SetTunnelEnabled(ctx, secret, tunnelID, true); err != nil {
		recovery, cancel := context.WithTimeout(context.WithoutCancel(ctx), 6*time.Second)
		defer cancel()
		if pauseErr := a.pausePlayitServer(recovery, secret, agentID, tunnelID); pauseErr != nil {
			a.Logf("Playit forwarding could not be paused after an enable error: %v", pauseErr)
		}
		return err
	}
	return nil
}

func (a *App) syncPlayitTarget(ctx context.Context, serverID int64) (bool, error) {
	a.playitMu.Lock()
	defer a.playitMu.Unlock()
	store := a.Playit.ForServer(serverID)
	config, err := store.Config()
	if err != nil || !config.Enabled || config.External || config.ManagementMode != playit.ManagementBonghos || !config.SecretConfigured || config.TunnelID == "" {
		return false, err
	}
	unlock, err := operations.WaitRuntimeLock(ctx, a.Home, 0, ".start.lock")
	if err != nil {
		return false, err
	}
	defer unlock()
	state, _ := a.RunnerFor(serverID).State()
	if state != "running" && runtimeOnline(state) {
		return false, nil
	}
	var port int
	if state == "running" {
		port, err = a.playitLocalPort(serverID)
		if err != nil || (config.LocalPort == port && !config.ForwardingPaused) {
			return false, err
		}
		if err := a.checkPlayitRunningListener(serverID, port); err != nil {
			return false, err
		}
	} else if config.ForwardingPaused {
		return false, nil
	}
	secret, err := a.Playit.Secret()
	if err != nil {
		return false, err
	}
	data, err := a.PlayitAPI.RunData(ctx, secret)
	if err != nil || !data.CanManageTunnels(config.AgentID) {
		return false, err
	}
	if state != "running" {
		err := a.pausePlayitServer(ctx, secret, config.AgentID, config.TunnelID)
		return err == nil, err
	}
	if !config.ForwardingPaused {
		if err := a.pausePlayitServer(ctx, secret, config.AgentID, config.TunnelID); err != nil {
			return false, err
		}
	}
	if err := a.PlayitAPI.UpdateTunnelPort(ctx, secret, config.TunnelID, port); err != nil {
		return false, err
	}
	if err := store.SaveTunnel(config.TunnelID, config.PublicAddress, port); err != nil {
		return false, err
	}
	err = a.enablePlayitServer(ctx, secret, config.AgentID, config.TunnelID)
	return err == nil, err
}

func (a *App) handlePlayitTunnelTarget(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TunnelID      string `json:"tunnel_id"`
		NamedTunnelID int64  `json:"named_tunnel_id"`
		ServerID      int64  `json:"server_id"`
		LocalPort     int    `json:"local_port"`
	}
	if err := readJSON(r, &req, 1<<12); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid tunnel target"))
		return
	}
	req.TunnelID = strings.TrimSpace(req.TunnelID)
	if (req.TunnelID == "") == (req.NamedTunnelID == 0) || req.NamedTunnelID < 0 || req.ServerID < 0 ||
		(req.ServerID == 0) == (req.LocalPort == 0) || req.LocalPort < 0 || req.LocalPort > 65535 {
		writeErr(w, http.StatusBadRequest, errors.New("choose a tunnel and either a game server or a local port from 1 to 65535"))
		return
	}

	a.playitMu.Lock()
	defer a.playitMu.Unlock()
	ctx := r.Context()
	unlock, err := operations.WaitRuntimeLock(ctx, a.Home, 0, ".start.lock")
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	defer unlock()
	config, err := a.Playit.ForServer(0).Config()
	if err != nil || !config.SecretConfigured || config.AgentID == "" || config.ClaimPending || config.ManagementMode != playit.ManagementBonghos {
		writeErr(w, http.StatusConflict, errors.New("finish setting up the Playit agent first"))
		return
	}
	secret, err := a.Playit.Secret()
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	data, ok := a.playitTunnelAccess(w, r, secret, config.AgentID)
	if !ok {
		return
	}
	target := playit.TunnelTarget{TunnelID: req.TunnelID, ServerID: req.ServerID, Port: req.LocalPort}
	var old playit.TunnelTarget
	if req.NamedTunnelID > 0 {
		draft, err := a.Playit.PendingNamedTunnel(config.AgentID, req.NamedTunnelID)
		if err != nil {
			writeErr(w, http.StatusNotFound, errors.New("unassigned tunnel not found"))
			return
		}
		target.TunnelID, target.Name, target.TunnelType = draft.ReservedID, draft.Name, draft.TunnelType
	} else {
		old, err = a.Playit.FindTarget(config.AgentID, req.TunnelID)
		if errors.Is(err, sql.ErrNoRows) {
			excluded, err := a.Playit.ExcludedTunnelIDs(0)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err)
				return
			}
			remote, found := findPlayitTunnel(data, req.TunnelID)
			if excluded[req.TunnelID] || !found || !assignablePlayitTunnel(remote) {
				writeErr(w, http.StatusConflict, errors.New("this tunnel is unavailable for assignment"))
				return
			}
			target.Name, target.PublicAddress, target.TunnelType = remote.data.Name, remote.data.DisplayAddress, remoteTunnelType(remote.data)
		} else if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		} else {
			target.Name, target.PublicAddress, target.TunnelType = old.Name, old.PublicAddress, old.TunnelType
		}
	}

	running := false
	if req.ServerID > 0 {
		if target.TunnelType != a.playitServerType(req.ServerID) {
			writeErr(w, 409, errors.New("choose a server matching this tunnel’s game type"))
			return
		}
		dest, err := a.Playit.ForServer(req.ServerID).Config()
		if err == nil && (dest.External || (dest.TunnelID != "" && dest.TunnelID != target.TunnelID)) {
			err = errors.New("the destination server already has a Playit tunnel")
		}
		if err == nil && dest.TunnelID == "" {
			var linked bool
			linked, err = a.Playit.HasManagedTunnel(req.ServerID)
			if err == nil && linked {
				err = errors.New("the destination server already has a saved Playit tunnel")
			}
		}
		if err == nil {
			target.Port, err = a.playitListenerPort(req.ServerID)
		}
		state, _ := a.RunnerFor(req.ServerID).State()
		running = state == "running"
		if err == nil && running {
			err = a.checkPlayitRunningListener(req.ServerID, target.Port)
		}
		if err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
	}
	if err := a.Playit.CheckTargetPort(config.AgentID, target.TunnelID, target.ServerID, target.Port, target.TunnelType); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	if target.TunnelID == "" {
		target.TunnelID, err = a.PlayitAPI.ReserveGameTunnel(ctx, secret, config.AgentID, target.Name, target.TunnelType)
		if err == nil {
			err = a.Playit.ReserveNamedTunnel(config.AgentID, req.NamedTunnelID, target.TunnelID)
			if err != nil {
				_ = a.PlayitAPI.DeleteTunnel(ctx, secret, target.TunnelID)
			}
		}
		if err != nil {
			writeErr(w, http.StatusBadGateway, err)
			return
		}
	}
	allocation, err := a.disablePlayitForwarding(ctx, secret, config.AgentID, target.TunnelID)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	if old.ServerID != 0 {
		if err := a.Playit.SetForwardingPaused(target.TunnelID, true); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
	}
	if target.PublicAddress == "" {
		target.PublicAddress = allocation.PublicAddress()
	}
	if target.Name == "" {
		target.Name = allocation.Name
	}
	if err := a.PlayitAPI.UpdateTunnelPort(ctx, secret, target.TunnelID, target.Port); err != nil {
		writeErr(w, http.StatusBadGateway, fmt.Errorf("forwarding is paused because the target could not be updated: %w", err))
		return
	}
	if err := a.Playit.SaveTarget(config.AgentID, req.NamedTunnelID, target); err != nil {
		// Restore the original origin before any later attempt to resume it.
		if old.Port != 0 {
			recovery, cancel := context.WithTimeout(context.WithoutCancel(ctx), 6*time.Second)
			defer cancel()
			if restoreErr := a.PlayitAPI.UpdateTunnelPort(recovery, secret, target.TunnelID, old.Port); restoreErr != nil {
				a.Logf("Could not restore previous Playit origin: %v", restoreErr)
			}
		}
		writeErr(w, http.StatusInternalServerError, errors.New("could not save the tunnel target. Forwarding is paused. Try saving the target again"))
		return
	}
	actor := currentUser(r)
	a.audit(actor.ID, actor.Username, "playit_tunnel_target_updated", target.TunnelID,
		fmt.Sprintf("server_id=%d local_port=%d", target.ServerID, target.Port), remoteIP(r))
	if target.ServerID == 0 {
		err = a.PlayitAPI.SetTunnelEnabled(ctx, secret, target.TunnelID, true)
	} else if running && config.Enabled {
		err = a.enablePlayitServer(ctx, secret, config.AgentID, target.TunnelID)
	}
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]string{"tunnel_id": target.TunnelID, "notice": "Target saved. Playit could not resume forwarding. Save the target again to retry."})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"tunnel_id": target.TunnelID})
}

func (a *App) handlePlayitPortTargetDelete(w http.ResponseWriter, r *http.Request) {
	a.playitMu.Lock()
	defer a.playitMu.Unlock()
	config, err := a.Playit.ForServer(0).Config()
	if err != nil || !config.SecretConfigured || config.ClaimPending || config.ManagementMode != playit.ManagementBonghos {
		writeErr(w, http.StatusConflict, errors.New("finish setting up the Playit agent first"))
		return
	}
	target, err := a.Playit.FindTarget(config.AgentID, r.PathValue("id"))
	if err != nil || target.ServerID != 0 {
		writeErr(w, http.StatusNotFound, errors.New("local port tunnel not found"))
		return
	}
	secret, err := a.Playit.Secret()
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	if _, ok := a.playitTunnelAccess(w, r, secret, config.AgentID); !ok {
		return
	}
	if err := a.PlayitAPI.DeleteTunnel(r.Context(), secret, target.TunnelID); err != nil && !playit.IsProviderError(err, "TunnelNotFound") {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	if err := a.Playit.DeletePortTarget(config.AgentID, target.TunnelID); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	actor := currentUser(r)
	a.audit(actor.ID, actor.Username, "playit_tunnel_deleted", target.TunnelID, "", remoteIP(r))
	w.WriteHeader(http.StatusNoContent)
}
