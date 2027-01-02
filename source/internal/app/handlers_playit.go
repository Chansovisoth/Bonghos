package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/auth"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/operations"
	"github.com/Chansovisoth/Bonghos/internal/playit"
	"github.com/Chansovisoth/Bonghos/internal/runtime/systemd"
)

type playitServerKey struct{}
type playitHostKey struct{}

func (a *App) playitRequest(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := a.activeInstanceIDQuiet()
		if value := r.URL.Query().Get("server_id"); value != "" {
			selected, err := strconv.ParseInt(value, 10, 64)
			if err != nil || selected <= 0 {
				writeErr(w, http.StatusBadRequest, errors.New("invalid Playit server"))
				return
			}
			if _, err := a.Instances.ByID(selected); err != nil {
				writeErr(w, http.StatusNotFound, errors.New("Playit server not found"))
				return
			}
			id = selected
		} else if r.URL.Query().Get("scope") == "host" {
			id = 0
			r = r.WithContext(context.WithValue(r.Context(), playitHostKey{}, true))
		}
		next(w, r.WithContext(context.WithValue(r.Context(), playitServerKey{}, id)))
	}
}

func (a *App) playitStore(ctx context.Context) (*playit.Store, int64) {
	id, pinned := ctx.Value(playitServerKey{}).(int64)
	if !pinned {
		id = a.activeInstanceIDQuiet()
	}
	return a.Playit.ForServer(id), id
}

type playitPayload struct {
	playit.Config
	Servers          []integrationServer  `json:"servers"`
	Connections      []playitConnection   `json:"connections,omitempty"`
	Tunnels          []playitTunnel       `json:"tunnels,omitempty"`
	NamedTunnels     []playit.NamedTunnel `json:"named_tunnels,omitempty"`
	Detections       []playit.Detection   `json:"detections"`
	AgentOnline      bool                 `json:"agent_online"`
	AgentPhase       string               `json:"agent_phase,omitempty"`
	AgentVersion     string               `json:"agent_version,omitempty"`
	AgentError       string               `json:"agent_error,omitempty"`
	CanManageTunnels bool                 `json:"can_manage_tunnels"`
	AccountStatus    string               `json:"account_status,omitempty"`
	TunnelStatus     string               `json:"tunnel_status,omitempty"`
	Notice           string               `json:"notice,omitempty"`
	DaemonAvailable  bool                 `json:"daemon_available"`
	ManagedState     string               `json:"managed_state,omitempty"`
}

type playitConnection struct {
	TunnelType       playit.TunnelType `json:"tunnel_type,omitempty"`
	TargetMode       string            `json:"target_mode,omitempty"`
	ForwardingPaused bool              `json:"forwarding_paused,omitempty"`
	ServerID         int64             `json:"server_id"`
	TunnelID         string            `json:"tunnel_id,omitempty"`
	Name             string            `json:"name,omitempty"`
	PublicAddress    string            `json:"public_address,omitempty"`
	LocalPort        int               `json:"local_port"`
	Status           string            `json:"status,omitempty"`
	Pending          bool              `json:"pending,omitempty"`
	External         bool              `json:"external,omitempty"`
}

type playitTunnel struct {
	TunnelType    playit.TunnelType `json:"tunnel_type,omitempty"`
	ID            string            `json:"id"`
	Name          string            `json:"name,omitempty"`
	PublicAddress string            `json:"public_address,omitempty"`
	Status        string            `json:"status"`
	LocalPort     int               `json:"local_port,omitempty"`
	Assignable    bool              `json:"assignable"`
}

type remotePlayitTunnel struct {
	data    playit.TunnelData
	pending bool
}

func playitTunnelConfigPort(tunnel playit.TunnelData) int {
	for _, field := range tunnel.AgentConfig.Fields {
		if field.Name != "local_port" {
			continue
		}
		port, err := strconv.Atoi(strings.TrimSpace(field.Value))
		if err == nil && port > 0 && port <= 65535 {
			return port
		}
	}
	return 0
}

func playitTunnelOriginMatches(tunnel playit.TunnelData, port int) bool {
	if configured := playitTunnelConfigPort(tunnel); configured > 0 && configured != port {
		return false
	}
	for _, field := range tunnel.AgentConfig.Fields {
		if field.Name == "local_ip" {
			switch strings.ToLower(strings.TrimSpace(field.Value)) {
			case "", "127.0.0.1", "localhost":
				return true
			default:
				return false
			}
		}
	}
	return true
}

func isManagedPlayitTunnel(tunnel playit.TunnelData, localPort int, pending bool, kind playit.TunnelType) bool {
	if tunnel.ID == "" {
		return false
	}
	managedName := strings.EqualFold(strings.TrimSpace(tunnel.Name), kind.DefaultName())
	if pending {
		// Pending run data does not expose the local agent configuration. A
		// unique matching tunnel on this linked agent is still safe to adopt;
		// an untyped pending tunnel must retain Bonghos's generated name.
		return tunnel.TunnelType == kind || (tunnel.TunnelType == "" && managedName)
	}
	if tunnel.TunnelType != "" && tunnel.TunnelType != kind {
		return false
	}
	configuredPort := playitTunnelConfigPort(tunnel)
	if configuredPort == 0 {
		return managedName
	}
	if localPort > 0 && configuredPort != localPort {
		return false
	}
	return tunnel.TunnelType == kind || managedName
}

func discoverManagedPlayitTunnel(data playit.RunData, localPort int, excluded map[string]bool, kind playit.TunnelType) (remotePlayitTunnel, bool, bool) {
	candidates := make([]remotePlayitTunnel, 0, 2)
	seen := make(map[string]bool)
	consider := func(tunnel playit.TunnelData, pending bool) {
		if seen[tunnel.ID] || excluded[tunnel.ID] || !kind.Valid() || !isManagedPlayitTunnel(tunnel, localPort, pending, kind) {
			return
		}
		seen[tunnel.ID] = true
		candidates = append(candidates, remotePlayitTunnel{data: tunnel, pending: pending})
	}
	for _, tunnel := range data.Tunnels {
		consider(tunnel, false)
	}
	for _, tunnel := range data.Pending {
		consider(tunnel, true)
	}
	if len(candidates) == 1 {
		return candidates[0], true, false
	}
	return remotePlayitTunnel{}, false, len(candidates) > 1
}

func findPlayitTunnel(data playit.RunData, tunnelID string) (remotePlayitTunnel, bool) {
	for _, tunnel := range data.Tunnels {
		if tunnel.ID == tunnelID {
			return remotePlayitTunnel{data: tunnel}, true
		}
	}
	for _, tunnel := range data.Pending {
		if tunnel.ID == tunnelID {
			return remotePlayitTunnel{data: tunnel, pending: true}, true
		}
	}
	return remotePlayitTunnel{}, false
}

func playitTunnelDisplay(remote remotePlayitTunnel) (string, string) {
	if remote.pending {
		if remote.data.StatusMessage != "" {
			return remote.data.StatusMessage, ""
		}
		return "pending", ""
	}
	if remote.data.DisabledReason != "" {
		return remote.data.DisabledReason, ""
	}
	if remote.data.StatusMessage != "" {
		return remote.data.StatusMessage, ""
	}
	return "configured", remote.data.DisplayAddress
}

func assignablePlayitTunnel(remote remotePlayitTunnel) bool {
	kind := remoteTunnelType(remote.data)
	return kind.Valid() && !remote.pending && isManagedPlayitTunnel(remote.data, 0, false, kind)
}

func remoteTunnelType(data playit.TunnelData) playit.TunnelType {
	if data.TunnelType == "" {
		for _, kind := range []playit.TunnelType{playit.Java, playit.Bedrock, playit.Hytale, playit.Terraria} {
			if strings.EqualFold(strings.TrimSpace(data.Name), kind.DefaultName()) {
				return kind
			}
		}
	}
	return data.TunnelType
}

func cachePlayitTunnel(store *playit.Store, payload *playitPayload, remote remotePlayitTunnel, localPort int) error {
	if payload.ForwardingPaused {
		payload.TunnelStatus = "paused"
		return nil
	}
	status, address := playitTunnelDisplay(remote)
	if !remote.pending && !playitTunnelOriginMatches(remote.data, localPort) {
		status = "Forwarding mismatch"
		address = ""
	}
	if err := store.SaveTunnel(remote.data.ID, address, localPort); err != nil {
		return err
	}
	payload.TunnelID = remote.data.ID
	payload.TunnelStatus = status
	payload.PublicAddress = address
	return nil
}

func (a *App) playitPayload(ctx context.Context, refresh bool) (playitPayload, error) {
	store, serverID := a.playitStore(ctx)
	config, err := store.Config()
	if err != nil {
		return playitPayload{}, err
	}
	servers, err := a.integrationServers()
	if err != nil {
		return playitPayload{}, err
	}
	payload := playitPayload{Config: config, Servers: servers, Detections: playit.DetectExisting(ctx), DaemonAvailable: a.hasPlayitDaemon()}
	if serverID == 0 {
		names := make(map[string]string)
		if config.SecretConfigured && config.AgentID != "" {
			tunnels, err := a.Playit.NamedTunnels(config.AgentID)
			if err != nil {
				return playitPayload{}, err
			}
			portTargets, err := a.Playit.PortTargets(config.AgentID)
			if err != nil {
				return playitPayload{}, err
			}
			for _, target := range portTargets {
				payload.Connections = append(payload.Connections, playitConnection{
					TunnelType: target.TunnelType, TunnelID: target.TunnelID, Name: target.Name, PublicAddress: target.PublicAddress,
					LocalPort: target.Port, TargetMode: "port", Status: "configured",
				})
			}
			for _, tunnel := range tunnels {
				if tunnel.TunnelID == "" {
					payload.NamedTunnels = append(payload.NamedTunnels, tunnel)
				} else {
					names[tunnel.TunnelID] = tunnel.Name
				}
			}
		}
		for i, server := range servers {
			row, err := a.Playit.ForServer(server.ID).Config()
			if err != nil {
				return playitPayload{}, err
			}
			if row.TunnelID != "" || row.PublicAddress != "" {
				payload.Connections = append(payload.Connections, playitConnection{
					TunnelType: row.TunnelType, ServerID: server.ID, TunnelID: row.TunnelID, Name: names[row.TunnelID], PublicAddress: row.PublicAddress,
					LocalPort: row.LocalPort, External: row.External, ForwardingPaused: row.ForwardingPaused,
				})
			} else if config.SecretConfigured && config.ManagementMode == playit.ManagementBonghos {
				if port, err := a.playitListenerPort(server.ID); err == nil {
					payload.Servers[i].LocalAddress = "127.0.0.1:" + strconv.Itoa(port)
				}
			}
		}
	}
	if serverID > 0 && config.TunnelID == "" && config.PublicAddress == "" {
		if port, err := a.playitLocalPort(serverID); err == nil {
			payload.LocalPort = port
		}
	}
	if systemd.Available() {
		payload.ManagedState = systemd.State(systemd.ServicePlayit)
	}
	if config.ManagementMode == playit.ManagementBonghos && config.SecretConfigured {
		status := a.PlayitStatus(ctx)
		payload.AgentOnline = status.Running
		payload.AgentPhase = status.Phase
		payload.AgentVersion = status.Version
		payload.AgentError = status.Error
		if !payload.DaemonAvailable {
			payload.AgentPhase = "unavailable"
			payload.AgentError = "The official Playit agent is not installed or executable"
		} else if status.Phase == "stopped" && payload.ManagedState == "failed" {
			payload.AgentPhase = "error"
			payload.AgentError = "The managed Playit service failed; check bonghos-playit.service logs"
		}
		if status.AgentID != "" && status.AgentID != config.AgentID {
			_ = a.Playit.SaveAgent(status.AgentID)
			payload.AgentID = status.AgentID
		}
		if a.foregroundPlayitRunning() {
			filtered := payload.Detections[:0]
			for _, detection := range payload.Detections {
				if detection.Kind == "process" && strings.EqualFold(detection.Name, "playitd") {
					continue
				}
				filtered = append(filtered, detection)
			}
			payload.Detections = append(filtered, playit.Detection{
				Kind: "bonghos", Name: "Bonghos foreground agent", State: status.Phase, ExternallyManaged: false,
			})
		}
	}
	agentRunning := config.Enabled && payload.AgentOnline
	explicitHost, _ := ctx.Value(playitHostKey{}).(bool)
	canListTunnels := serverID == 0 && (len(servers) > 0 || explicitHost)
	if !refresh || config.External || config.ManagementMode != playit.ManagementBonghos || !config.SecretConfigured || (!agentRunning && !canListTunnels) {
		return payload, nil
	}
	secret, err := a.Playit.Secret()
	if err != nil {
		return payload, nil
	}
	data, err := a.PlayitAPI.RunData(ctx, secret)
	if err != nil {
		a.Logf("Playit status refresh failed: %v", err)
		payload.Notice = "Playit account status is temporarily unavailable"
		return payload, nil
	}
	payload.AccountStatus = data.Permissions.AccountStatus
	payload.CanManageTunnels = data.CanManageTunnels("")
	if data.AgentID != "" && data.AgentID != config.AgentID {
		_ = a.Playit.SaveAgent(data.AgentID)
		payload.AgentID = data.AgentID
	}
	if canListTunnels {
		var allocations map[string]playit.TunnelAllocation
		excluded := make(map[string]bool)
		if payload.CanManageTunnels {
			allocations = a.loadPlayitAllocations(ctx, &payload, secret)
			excluded, err = a.Playit.ExcludedTunnelIDs(0)
			if err != nil {
				return playitPayload{}, err
			}
		} else {
			// A dashboard-managed tunnel can be repointed outside Bonghos.
			// Show its current origin without adopting or overwriting saved targets.
			payload.NamedTunnels = nil
			external := payload.Connections[:0]
			for _, row := range payload.Connections {
				if row.External {
					external = append(external, row)
				}
			}
			payload.Connections = external
		}
		for _, row := range payload.Connections {
			excluded[row.TunnelID] = true
		}
		addTunnel := func(remote remotePlayitTunnel) {
			id := remote.data.ID
			if id == "" || excluded[id] {
				return
			}
			excluded[id] = true
			status, address := playitTunnelDisplay(remote)
			payload.Tunnels = append(payload.Tunnels, playitTunnel{
				TunnelType: remoteTunnelType(remote.data), ID: id, Name: remote.data.Name, PublicAddress: address, Status: status,
				LocalPort:  playitTunnelConfigPort(remote.data),
				Assignable: payload.CanManageTunnels && assignablePlayitTunnel(remote),
			})
		}
		for _, tunnel := range data.Tunnels {
			addTunnel(remotePlayitTunnel{data: tunnel})
		}
		for _, tunnel := range data.Pending {
			addTunnel(remotePlayitTunnel{data: tunnel, pending: true})
		}
		for i := range payload.Connections {
			row := &payload.Connections[i]
			if row.External {
				continue
			}
			allocation, allocated := allocations[row.TunnelID]
			remote, found := findPlayitTunnel(data, row.TunnelID)
			status, address := "missing", ""
			if found {
				if remote.data.Name != "" {
					row.Name = remote.data.Name
				}
				row.Pending = remote.pending
				status, address = playitTunnelDisplay(remote)
				if !remote.pending && !playitTunnelOriginMatches(remote.data, row.LocalPort) {
					status, address = "Forwarding mismatch", ""
				}
			}
			if row.ForwardingPaused || row.TargetMode == "port" {
				if row.ForwardingPaused || (allocated && allocation.Active != nil && !*allocation.Active) {
					status = "paused"
				} else if !found && (allocated || allocations == nil) {
					status = "configured"
				}
				if address == "" {
					address = row.PublicAddress
				}
				if address == "" && allocated {
					address = allocation.PublicAddress()
				}
			} else if !agentRunning {
				continue
			}
			row.Status = status
			if address != row.PublicAddress {
				if err := a.Playit.CacheTargetAddress(payload.AgentID, row.TunnelID, row.ServerID, row.LocalPort, address); err != nil {
					return playitPayload{}, err
				}
				row.PublicAddress = address
			}
		}
		return payload, nil
	}
	if !payload.CanManageTunnels && config.TunnelID == "" {
		return payload, nil
	}
	if config.TunnelID == "" {
		port := config.LocalPort
		if serverID > 0 {
			unlock, lockErr := operations.RuntimeLock(a.Home, 0, ".start.lock")
			if lockErr != nil {
				payload.Notice = "A server is starting. Refresh to check the tunnel again."
				return payload, nil
			}
			defer unlock()
			port, err = a.playitLocalPort(serverID)
			if err != nil {
				payload.Notice = err.Error()
				return payload, nil
			}
			if err := a.checkPlayitRunningListener(serverID, port); err != nil {
				payload.Notice = err.Error()
				return payload, nil
			}
		}
		payload.LocalPort = port
		remote, found, ambiguous := a.discoverPlayitTunnel(data, serverID, port)
		if found {
			if err := cachePlayitTunnel(store, &payload, remote, port); err != nil {
				return playitPayload{}, err
			}
			a.Logf("Playit adopted remote Bonghos tunnel %s", remote.data.ID)
			a.audit(0, "system", "playit_tunnel_adopted", remote.data.ID, "discovered during status refresh", "")
		} else if ambiguous {
			payload.Notice = "Multiple tunnels match this port. Choose the tunnel in Playit settings."
		} else if len(data.Tunnels)+len(data.Pending) > 0 {
			payload.Notice = "Playit has tunnels, but none match the selected server port"
		}
		return payload, nil
	}
	remote, found := findPlayitTunnel(data, config.TunnelID)
	if found {
		if err := cachePlayitTunnel(store, &payload, remote, config.LocalPort); err != nil {
			return playitPayload{}, err
		}
	} else if config.ForwardingPaused {
		payload.TunnelStatus = "paused"
	} else {
		payload.TunnelStatus = "missing"
		payload.PublicAddress = ""
		if err := store.SaveTunnel(config.TunnelID, "", config.LocalPort); err != nil {
			return playitPayload{}, err
		}
	}
	return payload, nil
}

func (a *App) reconcilePlayitService(config playit.Config) string {
	shouldRun := config.Enabled && config.ManagementMode == playit.ManagementBonghos && config.SecretConfigured
	if !shouldRun {
		a.stopForegroundPlayit()
	}
	if !systemd.Available() {
		if !shouldRun {
			return ""
		}
		if !a.hasPlayitDaemon() {
			return "Install the official Playit agent before starting the managed tunnel"
		}
		a.startForegroundPlayit(nil)
		return ""
	}
	if err := systemd.CheckHome(systemd.ServicePlayit, a.Home); err != nil {
		if shouldRun && a.hasPlayitDaemon() {
			a.startForegroundPlayit(nil)
			return "Install or repair Bonghos services to run Playit in its own service"
		}
		return ""
	}
	if !shouldRun {
		if systemd.IsActive(systemd.ServicePlayit) {
			if err := systemd.Stop(systemd.ServicePlayit); err != nil {
				return "Playit settings were saved, but the managed agent could not be stopped"
			}
		}
		playit.CleanupRuntime(a.Home)
		return ""
	}
	if !a.hasPlayitDaemon() {
		return "Install the official Playit agent, then repair Bonghos services"
	}
	a.stopForegroundPlayit()
	if err := systemd.Start(systemd.ServicePlayit); err != nil {
		_ = systemd.Stop(systemd.ServicePlayit)
		a.startForegroundPlayit(nil)
		return "The Playit service is unavailable, so the agent is running inside Bonghos; run bonghos service repair to restore the separate service"
	}
	return ""
}

func (a *App) runPlayitServiceReconcile(config playit.Config) string {
	if a.PlayitServiceReconcile != nil {
		return a.PlayitServiceReconcile(config)
	}
	return a.reconcilePlayitService(config)
}

func (a *App) handlePlayitGet(w http.ResponseWriter, r *http.Request) {
	a.playitMu.Lock()
	defer a.playitMu.Unlock()
	payload, err := a.playitPayload(r.Context(), true)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errors.New("could not load Playit settings"))
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func (a *App) handlePlayitUpdate(w http.ResponseWriter, r *http.Request) {
	actor := currentUser(r)
	a.playitMu.Lock()
	defer a.playitMu.Unlock()
	var req struct {
		Enabled        bool   `json:"enabled"`
		AccountMode    string `json:"account_mode"`
		ManagementMode string `json:"management_mode"`
		PublicAddress  string `json:"public_address"`
		LocalPort      int    `json:"local_port"`
	}
	if err := readJSON(r, &req, 1<<16); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid request"))
		return
	}
	if req.AccountMode != playit.AccountModeAccount && req.AccountMode != playit.AccountModeGuest {
		writeErr(w, http.StatusBadRequest, errors.New("Playit account mode must be account or guest"))
		return
	}
	var (
		config playit.Config
		err    error
	)
	if req.Enabled && req.ManagementMode == playit.ManagementBonghos {
		unlock, err := operations.WaitRuntimeLock(r.Context(), a.Home, 0, ".start.lock")
		if err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
		defer unlock()
		if err := a.checkPlayitAssignments(); err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
	}
	if req.ManagementMode == playit.ManagementExternal && strings.TrimSpace(req.PublicAddress) != "" {
		if req.LocalPort == 0 {
			req.LocalPort = 25565
		}
		store, _ := a.playitStore(r.Context())
		config, err = store.SaveExternalConfig(req.Enabled, req.PublicAddress, req.LocalPort, actor.ID)
	} else {
		config, err = a.Playit.SetPreference(req.Enabled, req.AccountMode, req.ManagementMode, actor.ID)
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	notice := a.runPlayitServiceReconcile(config)
	a.audit(actor.ID, actor.Username, "playit_settings_updated", "networking",
		fmt.Sprintf("enabled=%t", config.Enabled), remoteIP(r))
	payload, payloadErr := a.playitPayload(r.Context(), false)
	if payloadErr != nil {
		writeJSON(w, http.StatusOK, config)
		return
	}
	payload.Notice = notice
	writeJSON(w, http.StatusOK, payload)
	if config.Enabled && config.ManagementMode == playit.ManagementBonghos && config.SecretConfigured {
		_, serverID := a.playitStore(r.Context())
		if serverID > 0 {
			a.schedulePlayitServerSync(serverID, false)
		} else {
			for _, row := range payload.Connections {
				a.schedulePlayitServerSync(row.ServerID, false)
			}
		}
	}
}

func (a *App) handlePlayitClaimStart(w http.ResponseWriter, r *http.Request) {
	actor := currentUser(r)
	a.playitMu.Lock()
	defer a.playitMu.Unlock()
	store, _ := a.playitStore(r.Context())
	var req struct {
		AccountMode string `json:"account_mode"`
	}
	if err := readJSON(r, &req, 1<<16); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid request"))
		return
	}
	if req.AccountMode != playit.AccountModeAccount && req.AccountMode != playit.AccountModeGuest {
		writeErr(w, http.StatusBadRequest, errors.New("Playit account mode must be account or guest"))
		return
	}
	current, err := store.Config()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errors.New("could not load the Playit account"))
		return
	}
	if current.ClaimPending {
		writeErr(w, http.StatusConflict, errors.New("finish or cancel the pending Playit setup"))
		return
	}
	if current.SecretConfigured && current.AccountMode == playit.AccountModeAccount && req.AccountMode == playit.AccountModeGuest {
		writeErr(w, http.StatusConflict, errors.New("log out of the linked Playit account to use Guest"))
		return
	}
	if !a.hasPlayitDaemon() {
		writeErr(w, http.StatusConflict, errors.New("install the official Playit agent before linking it to Bonghos"))
		return
	}
	if err := a.preparePlayitClaim(); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	codeBytes := make([]byte, 5)
	if _, err := rand.Read(codeBytes); err != nil {
		writeErr(w, http.StatusInternalServerError, errors.New("could not create a Playit claim"))
		return
	}
	code := hex.EncodeToString(codeBytes)
	if _, err := a.PlayitAPI.ClaimSetup(r.Context(), code); err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	config, err := store.BeginClaim(req.AccountMode, code, actor.ID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	a.audit(actor.ID, actor.Username, "playit_claim_started", "networking", req.AccountMode, remoteIP(r))
	go a.autoPollPlayitClaim(actor)
	writeJSON(w, http.StatusOK, config)
}

// pollPlayitClaim advances a pending claim once. Callers hold playitMu.
func (a *App) pollPlayitClaim(ctx context.Context, actor *auth.User, remote string) (map[string]any, int, error) {
	code, accountMode, serverID, err := a.Playit.Claim()
	if err != nil {
		return nil, http.StatusConflict, err
	}
	ctx = context.WithValue(ctx, playitServerKey{}, serverID)
	store := a.Playit.ForServer(serverID)
	if err := a.preparePlayitClaim(); err != nil {
		return nil, http.StatusConflict, err
	}
	state, err := a.PlayitAPI.ClaimSetup(ctx, code)
	if err != nil {
		return nil, http.StatusBadGateway, err
	}
	switch state {
	case "WaitingForUserVisit", "WaitingForUser":
		return map[string]any{"state": "waiting", "claim_url": "https://playit.gg/claim/" + code}, http.StatusOK, nil
	case "UserRejected":
		_ = a.Playit.CancelClaim()
		return map[string]any{"state": "rejected"}, http.StatusOK, nil
	case "UserAccepted":
		// continue below
	default:
		return nil, http.StatusBadGateway, errors.New("Playit returned an unknown claim state")
	}
	secret, err := a.PlayitAPI.ClaimExchange(ctx, code)
	if err != nil {
		return nil, http.StatusBadGateway, err
	}
	var accountStatus, agentID string
	if serverID == 0 {
		data, err := a.PlayitAPI.RunData(ctx, secret)
		if err != nil || data.AgentID == "" || data.Permissions.AccountStatus == "" {
			_ = a.Playit.CancelClaim()
			return nil, http.StatusBadGateway, errors.New("Playit could not verify the new agent. Start setup again")
		}
		accountStatus = strings.ToLower(data.Permissions.AccountStatus)
		agentID = data.AgentID
		if (accountStatus == "guest") != (accountMode == playit.AccountModeGuest) {
			_ = a.Playit.CancelClaim()
			return nil, http.StatusConflict, errors.New("the Playit account used in the browser does not match the setup tab")
		}
	}
	oldConfig, err := store.Config()
	if err != nil {
		return nil, http.StatusInternalServerError, errors.New("could not load the Playit account")
	}
	if notice := a.stopPlayitForAccountChange(oldConfig); notice != "" {
		_ = a.Playit.CancelClaim()
		return nil, http.StatusConflict, errors.New(notice)
	}
	config, err := store.CompleteVerifiedClaim(secret, agentID, actor.ID)
	if err != nil {
		a.runPlayitServiceReconcile(oldConfig)
		return nil, http.StatusInternalServerError, errors.New("could not save the Playit agent")
	}
	notice := a.runPlayitServiceReconcile(config)
	a.audit(actor.ID, actor.Username, "playit_claim_completed", "networking", config.AccountMode, remote)
	payload, payloadErr := a.playitPayload(ctx, false)
	if payloadErr == nil {
		payload.Notice = notice
		payload.AccountStatus = accountStatus
		if serverID > 0 {
			a.schedulePlayitServerSync(serverID, true)
		}
		return map[string]any{"state": "complete", "config": payload}, http.StatusOK, nil
	}
	if serverID > 0 {
		a.schedulePlayitServerSync(serverID, true)
	}
	return map[string]any{"state": "complete", "config": config}, http.StatusOK, nil
}

func (a *App) handlePlayitClaimPoll(w http.ResponseWriter, r *http.Request) {
	a.playitMu.Lock()
	defer a.playitMu.Unlock()
	result, status, err := a.pollPlayitClaim(r.Context(), currentUser(r), remoteIP(r))
	if err != nil {
		writeErr(w, status, err)
		return
	}
	writeJSON(w, status, result)
}

// autoPollPlayitClaim completes an approved claim even if the user closes
// the settings page; claims expire after 20 minutes.
func (a *App) autoPollPlayitClaim(actor *auth.User) {
	deadline := time.Now().Add(20 * time.Minute)
	for time.Now().Before(deadline) {
		time.Sleep(3 * time.Second)
		a.playitMu.Lock()
		result, _, err := a.pollPlayitClaim(context.Background(), actor, "")
		a.playitMu.Unlock()
		if err != nil || result["state"] != "waiting" {
			return
		}
	}
}

func (a *App) preparePlayitClaim() error {
	version, err := playit.DaemonVersion(a.Home)
	if err != nil {
		// Tests and specialized clients may supply a trusted version override.
		if strings.TrimSpace(a.PlayitAPI.AgentVersion) != "" {
			return nil
		}
		return errors.New("could not read the installed Playit agent version; ensure playit-cli and playitd come from the official Playit package")
	}
	a.PlayitAPI.AgentVersion = version
	return nil
}

func (a *App) stopPlayitForAccountChange(config playit.Config) string {
	if config.Enabled && config.ManagementMode == playit.ManagementBonghos && config.SecretConfigured {
		config.Enabled = false
		if notice := a.runPlayitServiceReconcile(config); notice != "" {
			return notice
		}
		if a.foregroundPlayitRunning() {
			return "The previous Playit agent is still stopping. Try again once it has stopped"
		}
	}
	return ""
}

func (a *App) handlePlayitClaimCancel(w http.ResponseWriter, r *http.Request) {
	a.playitMu.Lock()
	defer a.playitMu.Unlock()
	if err := a.Playit.CancelClaim(); err != nil {
		writeErr(w, http.StatusInternalServerError, errors.New("could not cancel Playit setup"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) handlePlayitAccountLogout(w http.ResponseWriter, r *http.Request) {
	a.playitMu.Lock()
	defer a.playitMu.Unlock()
	store, _ := a.playitStore(r.Context())
	current, err := store.Config()
	if err != nil || !current.SecretConfigured || current.AccountMode != playit.AccountModeAccount {
		writeErr(w, http.StatusConflict, errors.New("no Playit account is linked"))
		return
	}
	if notice := a.stopPlayitForAccountChange(current); notice != "" {
		writeErr(w, http.StatusConflict, errors.New(notice))
		return
	}
	actor := currentUser(r)
	config, err := store.LogoutAccount(actor.ID)
	if err != nil {
		a.runPlayitServiceReconcile(current)
		writeErr(w, http.StatusInternalServerError, errors.New("could not log out of Playit"))
		return
	}
	notice := a.runPlayitServiceReconcile(config)
	a.audit(actor.ID, actor.Username, "playit_account_logged_out", "networking", "", remoteIP(r))
	payload, err := a.playitPayload(r.Context(), false)
	if err != nil {
		writeJSON(w, http.StatusOK, config)
		return
	}
	payload.Notice = notice
	if config.Enabled && config.SecretConfigured && config.ManagementMode == playit.ManagementBonghos {
		for _, row := range payload.Connections {
			if row.TunnelID != "" {
				a.schedulePlayitServerSync(row.ServerID, false)
			}
		}
	}
	writeJSON(w, http.StatusOK, payload)
}

func (a *App) playitLocalPort(serverID int64) (int, error) {
	port, err := a.playitListenerPort(serverID)
	if err != nil {
		return 0, err
	}
	config, err := a.Playit.ForServer(serverID).Config()
	if err != nil {
		return 0, err
	}
	kind := a.playitServerType(serverID)
	if config.TunnelID != "" && config.TunnelType != kind {
		return 0, errors.New("this tunnel belongs to a different game type")
	}
	return port, a.Playit.CheckTargetPort(config.AgentID, config.TunnelID, serverID, port, kind)
}

func playitGameType(profile game.Profile) playit.TunnelType {
	if profile.MinecraftJava {
		return playit.Java
	}
	if profile.ID == game.Bedrock {
		return playit.Bedrock
	}
	if profile.ID == game.Terraria {
		return playit.Terraria
	}
	if profile.ID == game.Hytale {
		return playit.Hytale
	}
	return ""
}

func (a *App) playitServerType(id int64) playit.TunnelType {
	if id == 0 {
		return playit.Java
	}
	inst, err := a.Instances.ByID(id)
	if err != nil {
		return ""
	}
	profile, _ := game.Lookup(inst.ServerType)
	return playitGameType(profile)
}

func playitEndpointType(e game.Endpoint) playit.TunnelType {
	if e.Protocol == "udp" {
		return playit.Hytale
	}
	if e.Protocol == "tcp" {
		return playit.Java
	}
	return ""
}

func (a *App) playitListenerPort(serverID int64) (int, error) {
	inst, err := a.Instances.ByID(serverID)
	if err != nil {
		return 0, errors.New("select a game server for this Playit tunnel")
	}
	profile, err := game.Lookup(inst.ServerType)
	if err != nil || !playitGameType(profile).Valid() {
		return 0, errors.New("managed Playit tunnels require Minecraft Java, Minecraft Bedrock, Terraria or Hytale")
	}
	if err := a.checkStorage(inst); err != nil {
		return 0, err
	}
	if playitGameType(profile) == playit.Bedrock {
		// The managed Bedrock preset is playit's UDP tunnel, which
		// carries RakNet. NetherNet needs playit's experimental
		// NetherNet tunnel plus WaterdogPE, not a plain UDP forward.
		props, err := game.ReadSettings(inst.AbsoluteDir(a.Home), profile)
		if err != nil {
			return 0, err
		}
		if !strings.EqualFold(strings.TrimSpace(props["transport"]), "raknet") {
			return 0, errors.New("managed Bedrock (UDP) tunnels need transport=raknet; NetherNet needs Playit's NetherNet tunnel plus WaterdogPE, which Bonghos does not manage yet")
		}
	}
	endpoints, err := a.playitEndpoints(inst, profile)
	if err != nil {
		return 0, err
	}
	if len(endpoints) == 0 || !playitLoopback(endpoints[0]) || endpoints[0].Protocol != playitGameType(profile).Protocol() {
		return 0, errors.New("the game listener must accept connections on 127.0.0.1 for the managed tunnel")
	}
	return endpoints[0].Port, nil
}

func playitLoopback(endpoint game.Endpoint) bool {
	return playitEndpointType(endpoint).Valid() && (endpoint.Address == "" || endpoint.Address == "0.0.0.0" ||
		endpoint.Address == "127.0.0.1" || endpoint.Address == "::")
}

// Prefer the supervisor's endpoints for a running game. Properties on disk
// may already describe the next launch while the current process is listening
// on its old ports.
func (a *App) playitEndpoints(inst *instance.Instance, profile game.Profile) ([]game.Endpoint, error) {
	state, snapshot := a.RunnerFor(inst.ID).State()
	if runtimeOnline(state) && snapshot != nil && len(snapshot.Endpoints) != 0 {
		return snapshot.Endpoints, nil
	}
	return profile.Endpoints(inst.AbsoluteDir(a.Home))
}

func (a *App) checkPlayitRunningListener(serverID int64, port int) error {
	kind := a.playitServerType(serverID)
	if !kind.Valid() {
		return errors.New("unsupported Playit target")
	}
	servers, err := a.Instances.List()
	if err != nil {
		return err
	}
	for _, server := range servers {
		if server.ID == serverID || !a.RunnerFor(server.ID).Online() {
			continue
		}
		profile, err := game.Lookup(server.ServerType)
		if err != nil {
			return err
		}
		endpoints, err := a.playitEndpoints(server, profile)
		if err != nil {
			return err
		}
		for _, endpoint := range endpoints {
			if playitLoopback(endpoint) && endpoint.Protocol == kind.Protocol() && endpoint.Port <= port && port <= endpoint.LastPort() {
				return fmt.Errorf("running server %s is using port %d", server.DisplayName, port)
			}
		}
	}
	return nil
}

func (a *App) checkPlayitAssignments() error {
	assignments, err := a.Playit.ManagedPorts()
	if err != nil {
		return err
	}
	for serverID, port := range assignments {
		if err := a.checkPlayitRunningListener(serverID, port); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) discoverPlayitTunnel(data playit.RunData, serverID int64, port int) (remotePlayitTunnel, bool, bool) {
	excluded, err := a.Playit.ExcludedTunnelIDs(serverID)
	if err != nil {
		return remotePlayitTunnel{}, false, true
	}
	servers, err := a.Instances.List()
	if err != nil {
		return remotePlayitTunnel{}, false, true
	}
	multiple := len(servers) > 1
	if multiple {
		// A pending tunnel has no known local listener. Only a single-server
		// installation can associate such legacy provider state by inference.
		data.Pending = nil
	}
	for _, remote := range data.Tunnels {
		if !playitTunnelOriginMatches(remote, port) || (multiple && playitTunnelConfigPort(remote) != port) {
			excluded[remote.ID] = true
		}
	}
	return discoverManagedPlayitTunnel(data, port, excluded, a.playitServerType(serverID))
}

func playitTunnelIDs(data playit.RunData) map[string]bool {
	ids := make(map[string]bool, len(data.Tunnels)+len(data.Pending))
	for _, tunnel := range data.Tunnels {
		ids[tunnel.ID] = true
	}
	for _, tunnel := range data.Pending {
		ids[tunnel.ID] = true
	}
	return ids
}

func (a *App) recoverCreatedPlayitTunnel(ctx context.Context, secret string, before playit.RunData, localPort int, name string, kind playit.TunnelType) (remotePlayitTunnel, bool) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	excluded := playitTunnelIDs(before)
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	for {
		data, err := a.PlayitAPI.RunData(ctx, secret)
		if err == nil {
			if name != "" {
				for _, tunnel := range append(data.Tunnels, data.Pending...) {
					if tunnel.Name != name {
						excluded[tunnel.ID] = true
					}
				}
			}
			if remote, found, ambiguous := discoverManagedPlayitTunnel(data, localPort, excluded, kind); found && !ambiguous {
				return remote, true
			}
		}
		select {
		case <-ctx.Done():
			return remotePlayitTunnel{}, false
		case <-ticker.C:
		}
	}
}

func (a *App) waitForConfiguredPlayitTunnel(ctx context.Context, secret, tunnelID string) (remotePlayitTunnel, bool) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	for {
		if data, err := a.PlayitAPI.RunData(ctx, secret); err == nil {
			if remote, found := findPlayitTunnel(data, tunnelID); found {
				return remote, true
			}
		}
		select {
		case <-ctx.Done():
			return remotePlayitTunnel{}, false
		case <-ticker.C:
		}
	}
}

// Check the current credential before pausing forwarding or changing local
// assignments. Being able to run an agent does not grant tunnel write access.
func (a *App) playitTunnelAccess(w http.ResponseWriter, r *http.Request, secret, agentID string) (playit.RunData, bool) {
	data, err := a.PlayitAPI.RunData(r.Context(), secret)
	if err != nil {
		status := http.StatusBadGateway
		var providerErr *playit.ProviderError
		if errors.As(err, &providerErr) {
			status = http.StatusConflict
		}
		writeErr(w, status, err)
		return data, false
	}
	if data.AgentID == "" || (agentID != "" && data.AgentID != agentID) {
		writeErr(w, http.StatusConflict, errors.New("refresh Playit settings to verify the linked agent"))
		return data, false
	}
	if !data.Permissions.IsSelfManaged {
		writeErr(w, http.StatusForbidden, errors.New("Manage tunnels for this agent directly on Playit.gg."))
		return data, false
	}
	return data, true
}

func (a *App) handlePlayitNamedTunnel(w http.ResponseWriter, r *http.Request) {
	a.playitMu.Lock()
	defer a.playitMu.Unlock()
	config, err := a.Playit.ForServer(0).Config()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errors.New("could not load Playit settings"))
		return
	}
	if !config.SecretConfigured || config.AgentID == "" || config.ManagementMode != playit.ManagementBonghos || config.ClaimPending {
		writeErr(w, http.StatusConflict, errors.New("finish setting up the Playit agent first"))
		return
	}
	secret, err := a.Playit.Secret()
	if err != nil {
		writeErr(w, http.StatusConflict, errors.New("could not access the Playit agent credentials"))
		return
	}
	if _, ok := a.playitTunnelAccess(w, r, secret, config.AgentID); !ok {
		return
	}
	if r.Method != http.MethodPost && r.Method != http.MethodDelete {
		methodNotAllowed(w)
		return
	}
	if r.Method == http.MethodDelete {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			writeErr(w, http.StatusBadRequest, errors.New("invalid unassigned tunnel"))
			return
		}
		tunnel, err := a.Playit.PendingNamedTunnel(config.AgentID, id)
		if err != nil {
			writeErr(w, http.StatusNotFound, errors.New("unassigned tunnel not found"))
			return
		}
		if tunnel.ReservedID != "" {
			if err := a.PlayitAPI.DeleteTunnel(r.Context(), secret, tunnel.ReservedID); err != nil && !playit.IsProviderError(err, "TunnelNotFound") {
				writeErr(w, http.StatusBadGateway, err)
				return
			}
		}
		if err := a.Playit.DeletePendingNamedTunnel(config.AgentID, id); err != nil {
			writeErr(w, http.StatusInternalServerError, errors.New("could not remove the unassigned tunnel"))
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var req struct {
		Name       string            `json:"name"`
		TunnelType playit.TunnelType `json:"tunnel_type"`
	}
	if err := readJSON(r, &req, 1<<12); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid tunnel name"))
		return
	}
	tunnel, err := a.Playit.AddNamedTunnel(config.AgentID, req.Name, req.TunnelType)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	remoteID, err := a.PlayitAPI.ReserveGameTunnel(r.Context(), secret, config.AgentID, tunnel.Name, tunnel.TunnelType)
	if err != nil {
		_ = a.Playit.DeletePendingNamedTunnel(config.AgentID, tunnel.ID)
		// Playit reports an offline agent as a version problem; name the
		// real cause when Bonghos can see the agent is not running.
		if (playit.IsProviderError(err, "AgentVersionTooOld") || playit.IsProviderError(err, "AgentVersionUnknown")) &&
			!a.PlayitStatus(r.Context()).Running {
			writeErr(w, http.StatusConflict, errors.New("The Playit agent is offline; wait for it to come online in Bonghos, then create the tunnel"))
			return
		}
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	if err := a.Playit.ReserveNamedTunnel(config.AgentID, tunnel.ID, remoteID); err != nil {
		_ = a.PlayitAPI.DeleteTunnel(r.Context(), secret, remoteID)
		_ = a.Playit.DeletePendingNamedTunnel(config.AgentID, tunnel.ID)
		writeErr(w, http.StatusInternalServerError, errors.New("could not save the reserved Playit tunnel"))
		return
	}
	tunnel.Reserved = true
	writeJSON(w, http.StatusCreated, tunnel)
}

func (a *App) loadPlayitAllocations(ctx context.Context, payload *playitPayload, secret string) map[string]playit.TunnelAllocation {
	needed := false
	for _, tunnel := range payload.NamedTunnels {
		needed = needed || tunnel.Reserved
	}
	for _, row := range payload.Connections {
		needed = needed || row.TargetMode == "port" || (row.ForwardingPaused && row.PublicAddress == "")
	}
	if !needed || payload.AgentID == "" {
		return nil
	}
	allocations, err := a.PlayitAPI.TunnelAllocations(ctx, secret, payload.AgentID)
	if err != nil {
		payload.Notice = "Playit tunnel addresses are temporarily unavailable"
		return nil
	}
	byID := make(map[string]playit.TunnelAllocation, len(allocations))
	for _, allocation := range allocations {
		byID[allocation.ID] = allocation
	}
	for i := range payload.NamedTunnels {
		tunnel := &payload.NamedTunnels[i]
		tunnel.PublicAddress = byID[tunnel.ReservedID].PublicAddress()
	}
	return byID
}

func (a *App) handlePlayitTunnel(w http.ResponseWriter, r *http.Request) {
	actor := currentUser(r)
	a.playitMu.Lock()
	defer a.playitMu.Unlock()
	store, serverID := a.playitStore(r.Context())
	namedID := r.URL.Query().Get("named_tunnel_id")
	selectedID := strings.TrimSpace(r.URL.Query().Get("tunnel_id"))
	explicitAssignment := namedID != "" || selectedID != ""
	config, err := store.Config()
	if err == nil && config.External {
		writeErr(w, http.StatusConflict, errors.New("remove this server's external address before creating a managed tunnel"))
		return
	}
	if err != nil || config.ClaimPending || config.ManagementMode != playit.ManagementBonghos || !config.SecretConfigured ||
		(!config.Enabled && !explicitAssignment) {
		writeErr(w, http.StatusConflict, errors.New("link a Playit agent first"))
		return
	}
	secret, err := a.Playit.Secret()
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	if !explicitAssignment {
		status := a.waitForPlayitReady(r.Context(), 15*time.Second)
		if !status.Running {
			message := status.Error
			if message == "" {
				message = "The Playit agent is still starting; wait a moment and try again"
			}
			writeErr(w, http.StatusConflict, errors.New(message))
			return
		}
	}
	unlock, err := operations.WaitRuntimeLock(r.Context(), a.Home, 0, ".start.lock")
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	defer unlock()
	port, err := a.playitLocalPort(serverID)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	if err := a.checkPlayitRunningListener(serverID, port); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}

	data, ok := a.playitTunnelAccess(w, r, secret, config.AgentID)
	if !ok {
		return
	}
	_ = a.Playit.SaveAgent(data.AgentID)
	kind := a.playitServerType(serverID)
	tunnelID := config.TunnelID
	action := "playit_tunnel_updated"
	var namedTunnel playit.NamedTunnel
	var assignedAddress string
	if namedID != "" {
		id, idErr := strconv.ParseInt(namedID, 10, 64)
		if idErr != nil || id < 1 || r.URL.Query().Get("server_id") == "" || serverID == 0 {
			writeErr(w, http.StatusBadRequest, errors.New("choose an unassigned tunnel and a game server"))
			return
		}
		if tunnelID != "" {
			writeErr(w, http.StatusConflict, errors.New("choose a game server without a Playit tunnel"))
			return
		}
		namedTunnel, err = a.Playit.PendingNamedTunnel(data.AgentID, id)
		if err != nil {
			writeErr(w, http.StatusConflict, errors.New("this named tunnel is no longer available for assignment"))
			return
		}
		if namedTunnel.TunnelType != kind {
			writeErr(w, 409, errors.New("choose a tunnel for this game type"))
			return
		}
		if namedTunnel.ReservedID != "" {
			tunnelID = namedTunnel.ReservedID
			if err = a.PlayitAPI.UpdateTunnelPort(r.Context(), secret, tunnelID, port); err == nil {
				// Enable the configured tunnel in Playit. Bonghos still controls whether its local agent runs.
				err = a.PlayitAPI.SetTunnelEnabled(r.Context(), secret, tunnelID, true)
			}
		} else {
			tunnelID, err = a.PlayitAPI.CreateGameTunnel(r.Context(), secret, data.AgentID, namedTunnel.Name, kind, port)
			if err != nil {
				if recovered, ok := a.recoverCreatedPlayitTunnel(r.Context(), secret, data, port, namedTunnel.Name, kind); ok {
					tunnelID, err = recovered.data.ID, nil
				}
			}
		}
		action = "playit_tunnel_created"
		if err == nil && !config.Enabled {
			allocations, _ := a.PlayitAPI.TunnelAllocations(r.Context(), secret, data.AgentID)
			for _, allocation := range allocations {
				if allocation.ID == tunnelID {
					assignedAddress = allocation.PublicAddress()
					break
				}
			}
		}
	} else if selected := selectedID; selected != "" {
		if r.URL.Query().Get("server_id") == "" || serverID == 0 || (tunnelID != "" && tunnelID != selected) {
			writeErr(w, http.StatusConflict, errors.New("choose a game server without a Playit tunnel"))
			return
		}
		excluded, lookupErr := a.Playit.ExcludedTunnelIDs(serverID)
		if lookupErr != nil {
			writeErr(w, http.StatusInternalServerError, errors.New("could not verify Playit tunnel assignments"))
			return
		}
		remote, found := findPlayitTunnel(data, selected)
		if !found || excluded[selected] || !assignablePlayitTunnel(remote) || remoteTunnelType(remote.data) != kind {
			writeErr(w, http.StatusConflict, errors.New("this Playit tunnel is no longer available for assignment"))
			return
		}
		if !playitTunnelOriginMatches(remote.data, port) || playitTunnelConfigPort(remote.data) != port {
			err = a.PlayitAPI.UpdateTunnelPort(r.Context(), secret, selected, port)
		}
		tunnelID = selected
		_, assignedAddress = playitTunnelDisplay(remote)
		action = "playit_tunnel_adopted"
	} else if tunnelID == "" {
		remote, found, ambiguous := a.discoverPlayitTunnel(data, serverID, port)
		if ambiguous {
			writeErr(w, http.StatusConflict, errors.New("multiple Bonghos Playit tunnels already exist; remove duplicates in Playit.gg, then refresh"))
			return
		}
		if found {
			tunnelID = remote.data.ID
			action = "playit_tunnel_adopted"
		} else {
			tunnelID, err = a.PlayitAPI.CreateGameTunnel(r.Context(), secret, data.AgentID, kind.DefaultName(), kind, port)
			action = "playit_tunnel_created"
			if err != nil {
				if recovered, ok := a.recoverCreatedPlayitTunnel(r.Context(), secret, data, port, "", kind); ok {
					tunnelID = recovered.data.ID
					err = nil
					action = "playit_tunnel_recovered"
				}
			}
		}
	} else if remote, found := findPlayitTunnel(data, tunnelID); found && config.LocalPort == port &&
		(remote.pending || playitTunnelOriginMatches(remote.data, port)) {
		// The connection is already correct. Refreshing should be harmless and
		// must not send a schema update that can fail on otherwise healthy
		// Playit agents.
		_, config.PublicAddress = playitTunnelDisplay(remote)
		action = "playit_tunnel_refreshed"
	} else {
		err = a.PlayitAPI.UpdateTunnelPort(r.Context(), secret, tunnelID, port)
		if playit.IsProviderError(err, "TunnelNotFound") {
			if clearErr := store.ClearTunnel(); clearErr != nil {
				writeErr(w, http.StatusInternalServerError, errors.New("could not clear the missing Playit tunnel"))
				return
			}
			tunnelID, err = a.PlayitAPI.CreateGameTunnel(r.Context(), secret, data.AgentID, kind.DefaultName(), kind, port)
			action = "playit_tunnel_recreated"
			if err != nil {
				if recovered, ok := a.recoverCreatedPlayitTunnel(r.Context(), secret, data, port, "", kind); ok {
					tunnelID = recovered.data.ID
					err = nil
					action = "playit_tunnel_recovered"
				}
			}
		}
	}
	if err != nil {
		a.Logf("Playit tunnel %s failed: %v", action, err)
		status := http.StatusBadGateway
		var providerErr *playit.ProviderError
		if errors.As(err, &providerErr) {
			status = http.StatusConflict
		}
		writeErr(w, status, err)
		return
	}
	publicAddress := config.PublicAddress
	if action == "playit_tunnel_created" || action == "playit_tunnel_recreated" || action == "playit_tunnel_adopted" || action == "playit_tunnel_recovered" {
		publicAddress = assignedAddress
	}
	if namedTunnel.ID != 0 {
		err = a.Playit.AssignNamedTunnel(data.AgentID, namedTunnel.ID, serverID, tunnelID, publicAddress, port)
	} else {
		err = store.SaveTunnel(tunnelID, publicAddress, port)
	}
	if err != nil {
		if namedTunnel.ReservedID != "" {
			_ = a.PlayitAPI.SetTunnelEnabled(r.Context(), secret, namedTunnel.ReservedID, false)
		}
		writeErr(w, http.StatusInternalServerError, errors.New("could not save the Playit tunnel"))
		return
	}
	a.audit(actor.ID, actor.Username, action, tunnelID, "local port "+strconv.Itoa(port), remoteIP(r))
	payload, _ := a.playitPayload(r.Context(), true)
	writeJSON(w, http.StatusOK, payload)
}

func (a *App) waitForPlayitReady(ctx context.Context, timeout time.Duration) playit.AgentStatus {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	for {
		status := a.PlayitStatus(ctx)
		if status.Running || status.Error != "" || status.Phase == "has_invalid_secret" || status.Phase == "disabled_over_limit" {
			return status
		}
		select {
		case <-ctx.Done():
			return status
		case <-deadline.C:
			return status
		case <-ticker.C:
		}
	}
}

// schedulePlayitTunnelSync keeps a configured managed tunnel pointed at the
// active project's current server-port. It is deliberately best-effort: a
// Playit outage must never prevent project selection or game server startup.
func (a *App) schedulePlayitTunnelSync() {
	a.schedulePlayitServerSync(a.activeInstanceIDQuiet(), false)
}

func (a *App) schedulePlayitServerSync(serverID int64, create bool) {
	if serverID <= 0 {
		return
	}
	settings, err := a.Playit.ForServer(serverID).Config()
	if err != nil || !settings.Enabled || settings.ManagementMode != playit.ManagementBonghos || !settings.SecretConfigured ||
		(!create && settings.TunnelID == "") {
		return
	}
	a.playitRuntimeMu.Lock()
	parent := a.playitParent
	a.playitRuntimeMu.Unlock()
	if parent == nil {
		parent = context.Background()
	}
	a.playitSyncMu.Lock()
	if a.playitSyncPending == nil {
		a.playitSyncPending = make(map[int64]bool)
	}
	a.playitSyncPending[serverID] = a.playitSyncPending[serverID] || create
	if a.playitSyncRunning {
		a.playitSyncMu.Unlock()
		return
	}
	a.playitSyncRunning = true
	a.playitSyncMu.Unlock()
	go a.drainPlayitSync(parent)
}

func (a *App) drainPlayitSync(parent context.Context) {
	for {
		a.playitSyncMu.Lock()
		var serverID int64
		var create bool
		for serverID, create = range a.playitSyncPending {
			delete(a.playitSyncPending, serverID)
			break
		}
		if serverID == 0 || parent.Err() != nil {
			clear(a.playitSyncPending)
			a.playitSyncRunning = false
			a.playitSyncMu.Unlock()
			return
		}
		a.playitSyncMu.Unlock()

		ctx, cancel := context.WithTimeout(context.WithValue(parent, playitServerKey{}, serverID), 90*time.Second)
		for attempt := 0; attempt < 4 && ctx.Err() == nil; attempt++ {
			changed, err := a.syncPlayitServerPort(ctx, create)
			if err == nil {
				if changed {
					a.Logf("Playit tunnel synchronized for server %d", serverID)
				}
				break
			}
			a.Logf("Playit tunnel sync for server %d attempt %d failed: %v", serverID, attempt+1, err)
			select {
			case <-ctx.Done():
			case <-time.After(time.Duration(1<<attempt) * time.Second):
			}
		}
		cancel()
	}
}

func (a *App) syncPlayitTunnelPort(ctx context.Context) (bool, error) {
	return a.syncPlayitServerPort(ctx, true)
}

func (a *App) syncPlayitServerPort(ctx context.Context, allowCreate bool) (bool, error) {
	if _, serverID := a.playitStore(ctx); !allowCreate && serverID > 0 {
		return a.syncPlayitTarget(ctx, serverID)
	}
	if status := a.waitForPlayitReady(ctx, 30*time.Second); !status.Running {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if status.Error != "" {
			return false, errors.New(status.Error)
		}
		return false, errors.New("the Playit agent is still starting")
	}
	a.playitMu.Lock()
	defer a.playitMu.Unlock()
	store, serverID := a.playitStore(ctx)
	config, err := store.Config()
	if err != nil || !config.Enabled || config.External || config.ManagementMode != playit.ManagementBonghos || !config.SecretConfigured {
		return false, err
	}
	if config.TunnelID == "" && !allowCreate {
		return false, nil
	}
	unlock, err := operations.WaitRuntimeLock(ctx, a.Home, 0, ".start.lock")
	if err != nil {
		return false, err
	}
	defer unlock()
	port, err := a.playitLocalPort(serverID)
	if err != nil {
		return false, err
	}
	if err := a.checkPlayitRunningListener(serverID, port); err != nil {
		return false, err
	}

	secret, err := a.Playit.Secret()
	if err != nil {
		return false, err
	}
	data, err := a.PlayitAPI.RunData(ctx, secret)
	if err != nil || !data.CanManageTunnels(config.AgentID) {
		return false, err
	}
	kind := a.playitServerType(serverID)
	if config.TunnelID == "" {
		remote, found, ambiguous := a.discoverPlayitTunnel(data, serverID, port)
		if ambiguous {
			return false, errors.New("multiple Bonghos Playit tunnels exist; remove duplicates in Playit.gg")
		}
		if found {
			_, address := playitTunnelDisplay(remote)
			if err := store.SaveTunnel(remote.data.ID, address, port); err != nil {
				return false, err
			}
			a.audit(0, "system", "playit_tunnel_adopted", remote.data.ID, "discovered during automatic synchronization", "")
			return true, nil
		}

		tunnelID, createErr := a.PlayitAPI.CreateGameTunnel(ctx, secret, data.AgentID, kind.DefaultName(), kind, port)
		if createErr != nil {
			if recovered, ok := a.recoverCreatedPlayitTunnel(ctx, secret, data, port, "", kind); ok {
				remote = recovered
				tunnelID = recovered.data.ID
				createErr = nil
			}
		}
		if createErr != nil {
			return false, createErr
		}
		address := ""
		if remote.data.ID == "" {
			if activated, ok := a.waitForConfiguredPlayitTunnel(ctx, secret, tunnelID); ok {
				remote = activated
			}
		}
		if remote.data.ID != "" && (remote.pending || playitTunnelOriginMatches(remote.data, port)) {
			_, address = playitTunnelDisplay(remote)
		}
		if err := store.SaveTunnel(tunnelID, address, port); err != nil {
			return false, err
		}
		a.audit(0, "system", "playit_tunnel_created", tunnelID, "created during automatic synchronization", "")
		return true, nil
	}
	if config.LocalPort == port {
		remote, found := findPlayitTunnel(data, config.TunnelID)
		if !found {
			remote, found = a.waitForConfiguredPlayitTunnel(ctx, secret, config.TunnelID)
		}
		if !found {
			if clearErr := store.ClearTunnel(); clearErr != nil {
				return false, clearErr
			}
			tunnelID, createErr := a.PlayitAPI.CreateGameTunnel(ctx, secret, data.AgentID, kind.DefaultName(), kind, port)
			if createErr != nil {
				if recovered, ok := a.recoverCreatedPlayitTunnel(ctx, secret, data, port, "", kind); ok {
					tunnelID = recovered.data.ID
					createErr = nil
				}
			}
			if createErr != nil {
				return false, createErr
			}
			if err := store.SaveTunnel(tunnelID, "", port); err != nil {
				return false, err
			}
			a.audit(0, "system", "playit_tunnel_recreated", tunnelID, "recreated during automatic synchronization", "")
			return true, nil
		}
		if remote.pending || playitTunnelOriginMatches(remote.data, port) {
			_, address := playitTunnelDisplay(remote)
			if err := store.SaveTunnel(config.TunnelID, address, port); err != nil {
				return false, err
			}
			return address != config.PublicAddress, nil
		}
	}
	if err := a.PlayitAPI.UpdateTunnelPort(ctx, secret, config.TunnelID, port); err != nil {
		if playit.IsProviderError(err, "TunnelNotFound") {
			if clearErr := store.ClearTunnel(); clearErr != nil {
				return false, clearErr
			}
			return false, errors.New("the configured Playit tunnel no longer exists; create a new tunnel in Settings")
		}
		return false, err
	}
	if err := store.SaveTunnel(config.TunnelID, "", port); err != nil {
		return false, err
	}
	return true, nil
}

func (a *App) handlePlayitTunnelAssignment(w http.ResponseWriter, r *http.Request) {
	actor := currentUser(r)
	a.playitMu.Lock()
	defer a.playitMu.Unlock()

	var req struct {
		SourceID int64  `json:"source_server_id"`
		TunnelID string `json:"tunnel_id"`
	}
	targetStore, targetID := a.playitStore(r.Context())
	if err := readJSON(r, &req, 1<<12); err != nil || req.SourceID <= 0 || req.SourceID == targetID ||
		targetID <= 0 || r.URL.Query().Get("server_id") == "" || strings.TrimSpace(req.TunnelID) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("choose a different game server for this tunnel"))
		return
	}
	source, sourceErr := a.Playit.ForServer(req.SourceID).Config()
	target, targetErr := targetStore.Config()
	if sourceErr != nil || targetErr != nil {
		writeErr(w, http.StatusInternalServerError, errors.New("could not load the Playit assignments"))
		return
	}
	if target.TunnelID == req.TunnelID && !target.External {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if !source.SecretConfigured || source.ClaimPending || source.ManagementMode != playit.ManagementBonghos ||
		source.External || source.TunnelID != req.TunnelID {
		writeErr(w, http.StatusConflict, errors.New("the current Playit tunnel assignment is no longer available"))
		return
	}
	occupied, err := a.Playit.HasManagedTunnel(targetID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errors.New("could not verify the destination server"))
		return
	}
	if occupied || target.External {
		writeErr(w, http.StatusConflict, errors.New("the destination server already has a Playit tunnel"))
		return
	}
	secret, err := a.Playit.Secret()
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	unlock, err := operations.WaitRuntimeLock(r.Context(), a.Home, 0, ".start.lock")
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	defer unlock()
	port, err := a.playitListenerPort(targetID)
	if err == nil {
		if source.TunnelType != a.playitServerType(targetID) {
			err = errors.New("choose a server of the same game type")
		} else {
			err = a.Playit.CheckTargetPort(source.AgentID, req.TunnelID, targetID, port, source.TunnelType)
		}
	}
	if err == nil {
		err = a.checkPlayitRunningListener(targetID, port)
	}
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}

	data, ok := a.playitTunnelAccess(w, r, secret, source.AgentID)
	if !ok {
		return
	}
	remote, found := findPlayitTunnel(data, req.TunnelID)
	_, address := playitTunnelDisplay(remote)
	if !source.Enabled && address == "" {
		address = source.PublicAddress
	}
	if !found || remote.pending || address == "" || !playitTunnelOriginMatches(remote.data, source.LocalPort) {
		writeErr(w, http.StatusConflict, errors.New("the tunnel must be configured for its current server before it can be moved"))
		return
	}

	portChanged := port != source.LocalPort
	restorePort := func() bool {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
		defer cancel()
		if err := a.PlayitAPI.UpdateTunnelPort(ctx, secret, req.TunnelID, source.LocalPort); err != nil {
			a.Logf("Playit tunnel reassignment could not restore the original port: %v", err)
			return false
		}
		return true
	}
	if portChanged {
		if err := a.PlayitAPI.UpdateTunnelPort(r.Context(), secret, req.TunnelID, port); err != nil {
			var providerErr *playit.ProviderError
			if !errors.As(err, &providerErr) && !restorePort() {
				err = errors.New("the reassignment could not be confirmed or undone in Playit; refresh the tunnel to check its forwarding")
			}
			writeErr(w, http.StatusBadGateway, err)
			return
		}
	}
	if err := a.Playit.MoveTunnel(req.SourceID, targetID, req.TunnelID, address, port); err != nil {
		message := "could not save the new tunnel assignment"
		if portChanged && !restorePort() {
			message = "the new assignment could not be saved and Playit did not restore the original port; refresh the tunnel to check its forwarding"
		}
		writeErr(w, http.StatusInternalServerError, errors.New(message))
		return
	}
	a.auditServer(targetID, actor.ID, actor.Username, "playit_tunnel_reassigned", req.TunnelID,
		fmt.Sprintf("from server %d to local port %d", req.SourceID, port), remoteIP(r))
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) handlePlayitTunnelDelete(w http.ResponseWriter, r *http.Request) {
	actor := currentUser(r)
	a.playitMu.Lock()
	defer a.playitMu.Unlock()
	store, _ := a.playitStore(r.Context())
	config, err := store.Config()
	if err != nil || config.TunnelID == "" || !config.SecretConfigured || config.ManagementMode != playit.ManagementBonghos {
		writeErr(w, http.StatusConflict, errors.New("Playit tunnel is not configured"))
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
	err = a.PlayitAPI.DeleteTunnel(r.Context(), secret, config.TunnelID)
	if err != nil && !playit.IsProviderError(err, "TunnelNotFound") {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	if err := store.ClearTunnel(); err != nil {
		writeErr(w, http.StatusInternalServerError, errors.New("could not clear the Playit tunnel"))
		return
	}
	a.audit(actor.ID, actor.Username, "playit_tunnel_deleted", config.TunnelID, "", remoteIP(r))
	// Return the state committed by this request. Playit's run-data can remain
	// stale briefly after deletion; refreshing here could immediately re-adopt
	// the tunnel we just cleared.
	payload, _ := a.playitPayload(r.Context(), false)
	writeJSON(w, http.StatusOK, payload)
}

func (a *App) handlePlayitExternal(w http.ResponseWriter, r *http.Request) {
	a.playitMu.Lock()
	defer a.playitMu.Unlock()
	store, serverID := a.playitStore(r.Context())
	if r.URL.Query().Get("server_id") == "" || serverID == 0 {
		writeErr(w, http.StatusBadRequest, errors.New("select a game server for this external address"))
		return
	}
	if r.Method != http.MethodPut && r.Method != http.MethodDelete {
		methodNotAllowed(w)
		return
	}
	var err error
	if r.Method == http.MethodDelete {
		err = store.ClearExternalRoute()
	} else {
		var req struct {
			PublicAddress string `json:"public_address"`
			LocalPort     int    `json:"local_port"`
		}
		if err := readJSON(r, &req, 1<<12); err != nil {
			writeErr(w, http.StatusBadRequest, errors.New("invalid external Playit address"))
			return
		}
		err = store.SaveExternalRoute(req.PublicAddress, req.LocalPort)
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	actor := currentUser(r)
	a.auditServer(serverID, actor.ID, actor.Username, "playit_external_updated", "networking", r.Method, remoteIP(r))
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) handlePlayitGuestLogin(w http.ResponseWriter, r *http.Request) {
	actor := currentUser(r)
	a.playitMu.Lock()
	defer a.playitMu.Unlock()
	config, err := a.Playit.Config()
	if err != nil || !config.SecretConfigured || config.ManagementMode != playit.ManagementBonghos || config.AccountMode != playit.AccountModeGuest {
		writeErr(w, http.StatusConflict, errors.New("a linked Playit guest account is required"))
		return
	}
	secret, err := a.Playit.Secret()
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	url, err := a.PlayitAPI.GuestLogin(r.Context(), secret)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	a.audit(actor.ID, actor.Username, "playit_guest_login_created", "networking", "", remoteIP(r))
	writeJSON(w, http.StatusOK, map[string]string{"url": url})
}

func (a *App) handlePlayitRefresh(w http.ResponseWriter, r *http.Request) {
	a.playitMu.Lock()
	defer a.playitMu.Unlock()
	payload, err := a.playitPayload(r.Context(), true)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errors.New("could not refresh Playit status"))
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func (a *App) handlePlayitAgentName(w http.ResponseWriter, r *http.Request) {
	config, err := a.Playit.Config()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errors.New("could not load Playit settings"))
		return
	}
	if config.ManagementMode != playit.ManagementBonghos || !config.SecretConfigured {
		writeErr(w, http.StatusConflict, errors.New("link a Bonghos-managed Playit agent first"))
		return
	}
	name := config.AgentName
	if secret, err := a.Playit.Secret(); err == nil && config.AgentID != "" {
		if tunnels, err := a.PlayitAPI.TunnelAllocations(r.Context(), secret, config.AgentID); err == nil {
			for _, tunnel := range tunnels {
				origin := tunnel.Origin
				if origin.Data.AgentID != config.AgentID || (origin.Kind != "agent" && origin.Kind != "managed") {
					continue
				}
				if remoteName := strings.TrimSpace(origin.Data.AgentName); remoteName != "" {
					name = remoteName
					break
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"agent_name": name})
}

func (a *App) handlePlayitAgentRename(w http.ResponseWriter, r *http.Request) {
	actor := currentUser(r)
	a.playitMu.Lock()
	defer a.playitMu.Unlock()
	var req struct {
		Name string `json:"name"`
	}
	if err := readJSON(r, &req, 1<<16); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid request"))
		return
	}
	name, err := playit.NormalizeAgentName(req.Name)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	config, err := a.Playit.Config()
	if err != nil || config.ManagementMode != playit.ManagementBonghos || !config.SecretConfigured {
		writeErr(w, http.StatusConflict, errors.New("link a Bonghos-managed Playit agent first"))
		return
	}
	secret, err := a.Playit.Secret()
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	agentID := config.AgentID
	if agentID == "" {
		data, runErr := a.PlayitAPI.RunData(r.Context(), secret)
		if runErr != nil {
			a.Logf("Playit agent lookup before rename failed: %v", runErr)
			writeErr(w, http.StatusBadGateway, runErr)
			return
		}
		agentID = data.AgentID
		if agentID == "" {
			writeErr(w, http.StatusBadGateway, errors.New("Playit did not return an agent identifier"))
			return
		}
		_ = a.Playit.SaveAgent(agentID)
	}
	if err := a.PlayitAPI.RenameAgent(r.Context(), secret, agentID, name); err != nil {
		status := http.StatusBadGateway
		if playit.IsProviderError(err, "InvalidName") {
			status = http.StatusBadRequest
		} else {
			var providerErr *playit.ProviderError
			if errors.As(err, &providerErr) {
				status = http.StatusConflict
			}
		}
		a.Logf("Playit agent rename failed: %v", err)
		writeErr(w, status, err)
		return
	}
	if err := a.Playit.SaveAgentName(name); err != nil {
		writeErr(w, http.StatusInternalServerError, errors.New("Playit renamed the agent, but Bonghos could not save the name"))
		return
	}
	a.audit(actor.ID, actor.Username, "playit_agent_renamed", agentID, name, remoteIP(r))
	payload, payloadErr := a.playitPayload(r.Context(), false)
	if payloadErr != nil {
		writeErr(w, http.StatusInternalServerError, errors.New("could not reload Playit settings"))
		return
	}
	writeJSON(w, http.StatusOK, payload)
}
