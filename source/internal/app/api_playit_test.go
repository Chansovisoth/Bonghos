package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/playit"
)

func managedTunnelJSON(id, address string, port int) map[string]any {
	return map[string]any{
		"id": id, "name": playit.ManagedTunnelName, "tunnel_type": "minecraft-java", "display_address": address,
		"agent_config": map[string]any{"fields": []map[string]string{
			{"name": "local_ip", "value": "127.0.0.1"},
			{"name": "local_port", "value": strconv.Itoa(port)},
		}},
	}
}

func TestPlayitBootRetriesUntilDaemonIsAvailable(t *testing.T) {
	env := newTestEnv(t)
	if _, err := env.app.Playit.CompleteClaim("agent-secret", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := env.app.Playit.SetPreference(true, playit.AccountModeAccount, playit.ManagementBonghos, 0); err != nil {
		t.Fatal(err)
	}
	var available atomic.Bool
	env.app.PlayitDaemonAvailable = available.Load
	env.app.PlayitBootRetryInterval = 5 * time.Millisecond
	reconciled := make(chan playit.Config, 1)
	env.app.PlayitServiceReconcile = func(config playit.Config) string {
		reconciled <- config
		return ""
	}
	env.app.PlayitStatus = func(context.Context) playit.AgentStatus {
		return playit.AgentStatus{Phase: "stopped", Error: "test stop"}
	}
	ctx, cancel := context.WithCancel(context.Background())
	env.app.playitParent = ctx
	defer cancel()
	go env.app.bootPlayit(ctx)

	select {
	case <-reconciled:
		t.Fatal("Playit service was reconciled before playitd became available")
	case <-time.After(20 * time.Millisecond):
	}
	available.Store(true)
	select {
	case config := <-reconciled:
		if !config.Enabled || config.ManagementMode != playit.ManagementBonghos {
			t.Fatalf("startup reconciliation config = %+v", config)
		}
	case <-time.After(time.Second):
		t.Fatal("Playit startup did not retry after playitd became available")
	}
}

func TestPlayitSettingsAreOwnerOnlyAndExistingInstallsDefaultToManual(t *testing.T) {
	env := newTestEnv(t)
	ownerSecret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	adminSecret := env.createUser("admin", "correct horse battery", authorization.RoleAdmin)
	viewerSecret := env.createUser("viewer", "correct horse battery", authorization.RoleViewer)

	owner := env.newClient()
	owner.mustLogin("owner", "correct horse battery", ownerSecret)
	admin := env.newClient()
	admin.mustLogin("admin", "correct horse battery", adminSecret)
	viewer := env.newClient()
	viewer.mustLogin("viewer", "correct horse battery", viewerSecret)

	for role, client := range map[string]*client{"admin": admin, "viewer": viewer} {
		if status, _ := client.do(http.MethodGet, "/api/playit", nil, nil); status != http.StatusForbidden {
			t.Fatalf("%s read Playit settings: status %d", role, status)
		}
	}

	var settings map[string]any
	status, body := owner.do(http.MethodGet, "/api/playit", nil, &settings)
	if status != http.StatusOK {
		t.Fatalf("owner Playit settings: %d %s", status, body)
	}
	if settings["enabled"] != false || settings["management_mode"] != playit.ManagementNone {
		t.Fatalf("existing-install default changed networking: %s", body)
	}

	status, body = owner.do(http.MethodPut, "/api/playit", map[string]any{
		"enabled": true, "account_mode": "account", "management_mode": "external",
		"public_address": "example.gl.joinmc.link:25565", "local_port": 25565,
	}, &settings)
	if status != http.StatusOK || settings["management_mode"] != playit.ManagementExternal {
		t.Fatalf("save external Playit settings: %d %s", status, body)
	}

	var overview map[string]any
	status, body = owner.do(http.MethodGet, "/api/overview", nil, &overview)
	if status != http.StatusOK || overview["playit_address"] != "example.gl.joinmc.link:25565" {
		t.Fatalf("overview Playit address: %d %s", status, body)
	}

	status, body = owner.do(http.MethodPut, "/api/playit", map[string]any{
		"enabled": false, "account_mode": "account", "management_mode": "external",
		"public_address": "disabled.gl.joinmc.link:25565", "local_port": 25566,
	}, &settings)
	if status != http.StatusOK || settings["enabled"] != false || settings["public_address"] != "disabled.gl.joinmc.link:25565" {
		t.Fatalf("save disabled external Playit settings: %d %s", status, body)
	}
}

func TestPlayitClaimStoresSecretEncryptedAndNeverReturnsIt(t *testing.T) {
	env := newTestEnv(t)
	alpha := env.newServerProject(t, "claim-alpha")
	bravo := env.newServerProject(t, "claim-bravo")
	if err := env.app.Instances.SetActive(alpha.ID); err != nil {
		t.Fatal(err)
	}
	env.app.PlayitDaemonAvailable = func() bool { return true }
	daemon := filepath.Join(env.home, "system", "bin", "playitd")
	if err := os.WriteFile(daemon, []byte("test daemon"), 0o755); err != nil {
		t.Fatal(err)
	}
	ownerSecret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	owner := env.newClient()
	owner.mustLogin("owner", "correct horse battery", ownerSecret)

	const agentSecret = "private-playit-agent-secret"
	var setupCalls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/claim/setup":
			state := "WaitingForUserVisit"
			if setupCalls.Add(1) > 1 {
				state = "UserAccepted"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": state})
		case "/claim/exchange":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]string{"secret_key": agentSecret}})
		case "/v1/agents/rundata":
			if r.Header.Get("Authorization") != "Agent-Key "+agentSecret {
				t.Error("rundata did not receive the linked agent credential")
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{
				"agent_id": "agent-id", "tunnels": []any{}, "pending": []any{},
				"permissions": map[string]any{"is_self_managed": true, "account_status": "verified"},
			}})
		case "/login/guest":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]string{"session_key": "guest-session"}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()
	env.app.PlayitAPI = &playit.Client{BaseURL: provider.URL, HTTP: provider.Client(), AgentVersion: "1.0.10"}

	var started map[string]any
	status, body := owner.do(http.MethodPost, "/api/playit/claim", map[string]string{"account_mode": "account"}, &started)
	if status != http.StatusOK || started["claim_pending"] != true || started["claim_server_id"] != float64(alpha.ID) {
		t.Fatalf("start claim: %d %s", status, body)
	}
	claimURL, _ := started["claim_url"].(string)
	if !strings.HasPrefix(claimURL, "https://playit.gg/claim/") {
		t.Fatalf("unsafe claim URL: %q", claimURL)
	}

	if err := env.app.Instances.SetActive(bravo.ID); err != nil {
		t.Fatal(err)
	}
	var completed map[string]any
	status, body = owner.do(http.MethodPost, "/api/playit/claim/poll", map[string]any{}, &completed)
	if status != http.StatusOK || completed["state"] != "complete" {
		t.Fatalf("complete claim: %d %s", status, body)
	}
	configPayload, _ := completed["config"].(map[string]any)
	if configPayload["server_id"] != float64(alpha.ID) || configPayload["claim_server_id"] != nil {
		t.Fatalf("claim finished for the wrong project or retained its pending scope: %s", body)
	}
	if strings.Contains(body, agentSecret) || strings.Contains(body, "agent_secret") {
		t.Fatalf("claim response exposed the credential: %s", body)
	}
	var encrypted []byte
	if err := env.app.DB.QueryRow(`SELECT agent_secret_enc FROM playit_settings WHERE id=1`).Scan(&encrypted); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encrypted), agentSecret) {
		t.Fatal("Playit credential was stored as plaintext")
	}
	config, err := env.app.Playit.Config()
	if err != nil || config.Enabled || !config.SecretConfigured {
		t.Fatalf("linking while disabled changed activation state: %+v, %v", config, err)
	}
}

func TestPlayitClaimRequiresInstalledDaemon(t *testing.T) {
	env := newTestEnv(t)
	ownerSecret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	owner := env.newClient()
	owner.mustLogin("owner", "correct horse battery", ownerSecret)
	status, body := owner.do(http.MethodPost, "/api/playit/claim", map[string]string{"account_mode": "account"}, nil)
	if status != http.StatusConflict || !strings.Contains(body, "install the official Playit agent") {
		t.Fatalf("claim without daemon: %d %s", status, body)
	}
}

func TestPlayitTunnelRequiresDaemonReportedReady(t *testing.T) {
	env := newTestEnv(t)
	ownerSecret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	owner := env.newClient()
	owner.mustLogin("owner", "correct horse battery", ownerSecret)
	if _, err := env.app.Playit.CompleteClaim("agent-secret", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := env.app.Playit.SetPreference(true, playit.AccountModeAccount, playit.ManagementBonghos, 0); err != nil {
		t.Fatal(err)
	}
	env.app.PlayitStatus = func(context.Context) playit.AgentStatus {
		return playit.AgentStatus{Phase: "has_invalid_secret", Error: "The Playit agent rejected its credential"}
	}
	status, body := owner.do(http.MethodPost, "/api/playit/tunnel", map[string]any{}, nil)
	if status != http.StatusConflict || !strings.Contains(body, "rejected its credential") {
		t.Fatalf("tunnel with unready agent: %d %s", status, body)
	}
}

func TestPlayitTunnelExplainsIncompatibleAgentRegistration(t *testing.T) {
	env := newTestEnv(t)
	env.newServerProject(t, "playit-incompatible")
	ownerSecret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	owner := env.newClient()
	owner.mustLogin("owner", "correct horse battery", ownerSecret)
	if _, err := env.app.Playit.CompleteClaim("agent-secret", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := env.app.Playit.SetPreference(true, playit.AccountModeAccount, playit.ManagementBonghos, 0); err != nil {
		t.Fatal(err)
	}
	env.app.PlayitStatus = func(context.Context) playit.AgentStatus {
		return playit.AgentStatus{Phase: "running", Running: true, AgentID: "agent-id", Version: "1.0.10"}
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/agents/rundata":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{
				"agent_id": "agent-id", "tunnels": []any{}, "pending": []any{}, "permissions": map[string]any{"is_self_managed": true, "account_status": "verified"},
			}})
		case "/tunnels/create":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "fail", "data": "TunnelTypeNotSupported"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()
	env.app.PlayitAPI = &playit.Client{BaseURL: provider.URL, HTTP: provider.Client()}

	status, body := owner.do(http.MethodPost, "/api/playit/tunnel", map[string]any{}, nil)
	if status != http.StatusConflict || !strings.Contains(body, "relink the agent") {
		t.Fatalf("incompatible tunnel registration: %d %s", status, body)
	}
}

func TestPlayitRefreshAdoptsUniqueRemoteTunnelAndTracksPendingActivation(t *testing.T) {
	env := newTestEnv(t)
	ownerSecret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	owner := env.newClient()
	owner.mustLogin("owner", "correct horse battery", ownerSecret)
	if _, err := env.app.Playit.CompleteClaim("agent-secret", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := env.app.Playit.SetPreference(true, playit.AccountModeAccount, playit.ManagementBonghos, 0); err != nil {
		t.Fatal(err)
	}
	env.app.PlayitStatus = func(context.Context) playit.AgentStatus {
		return playit.AgentStatus{Phase: "running", Running: true, AgentID: "agent-id"}
	}
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		pendingTunnel := managedTunnelJSON("remote-tunnel", "", 25565)
		pendingTunnel["name"] = "Created in Playit"
		data := map[string]any{
			"agent_id": "agent-id", "tunnels": []any{},
			"pending":     []any{pendingTunnel},
			"permissions": map[string]any{"is_self_managed": true, "account_status": "verified"},
		}
		if calls.Add(1) > 1 {
			activeTunnel := managedTunnelJSON("remote-tunnel", "public.example:25565", 25565)
			activeTunnel["name"] = "Created in Playit"
			data["tunnels"] = []any{activeTunnel}
			data["pending"] = []any{}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": data})
	}))
	defer provider.Close()
	env.app.PlayitAPI = &playit.Client{BaseURL: provider.URL, HTTP: provider.Client()}

	var payload map[string]any
	status, body := owner.do(http.MethodGet, "/api/playit", nil, &payload)
	if status != http.StatusOK || payload["tunnel_id"] != "remote-tunnel" || payload["public_address"] != nil {
		t.Fatalf("adopt pending remote tunnel: %d %s", status, body)
	}
	config, err := env.app.Playit.Config()
	if err != nil || config.TunnelID != "remote-tunnel" || config.PublicAddress != "" {
		t.Fatalf("pending tunnel cache = %+v, %v", config, err)
	}

	payload = nil
	status, body = owner.do(http.MethodPost, "/api/playit/refresh", map[string]any{}, &payload)
	if status != http.StatusOK || payload["public_address"] != "public.example:25565" {
		t.Fatalf("activate pending remote tunnel: %d %s", status, body)
	}
	config, err = env.app.Playit.Config()
	if err != nil || config.PublicAddress != "public.example:25565" {
		t.Fatalf("active tunnel cache = %+v, %v", config, err)
	}
}

func TestPlayitTunnelCreateRecoversRemoteTunnelAfterIncompatibleResponse(t *testing.T) {
	env := newTestEnv(t)
	env.newServerProject(t, "playit-create-recovery")
	ownerSecret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	owner := env.newClient()
	owner.mustLogin("owner", "correct horse battery", ownerSecret)
	if _, err := env.app.Playit.CompleteClaim("agent-secret", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := env.app.Playit.SetPreference(true, playit.AccountModeAccount, playit.ManagementBonghos, 0); err != nil {
		t.Fatal(err)
	}
	env.app.PlayitStatus = func(context.Context) playit.AgentStatus {
		return playit.AgentStatus{Phase: "running", Running: true, AgentID: "agent-id"}
	}
	var runDataCalls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/agents/rundata":
			data := map[string]any{
				"agent_id": "agent-id", "tunnels": []any{}, "pending": []any{},
				"permissions": map[string]any{"is_self_managed": true, "account_status": "verified"},
			}
			if runDataCalls.Add(1) > 1 {
				data["pending"] = []any{managedTunnelJSON("recovered-tunnel", "", 25565)}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": data})
		case "/tunnels/create":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": "unexpected-response-shape"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()
	env.app.PlayitAPI = &playit.Client{BaseURL: provider.URL, HTTP: provider.Client()}

	var payload map[string]any
	status, body := owner.do(http.MethodPost, "/api/playit/tunnel", map[string]any{}, &payload)
	if status != http.StatusOK || payload["tunnel_id"] != "recovered-tunnel" {
		t.Fatalf("recover created tunnel: %d %s", status, body)
	}
	config, err := env.app.Playit.Config()
	if err != nil || config.TunnelID != "recovered-tunnel" {
		t.Fatalf("recovered tunnel cache = %+v, %v", config, err)
	}
}

func TestDiscoverManagedPlayitTunnelIsConservative(t *testing.T) {
	matching := playit.TunnelData{ID: "matching", Name: playit.ManagedTunnelName, TunnelType: "minecraft-java"}
	unrelated := playit.TunnelData{ID: "unrelated", Name: "Another app", TunnelType: "minecraft-java"}
	if remote, found, ambiguous := discoverManagedPlayitTunnel(playit.RunData{Tunnels: []playit.TunnelData{unrelated, matching}}, 25565, nil, playit.Java); !found || ambiguous || remote.data.ID != "matching" {
		t.Fatalf("unique tunnel discovery = %+v, found=%v ambiguous=%v", remote, found, ambiguous)
	}
	second := matching
	second.ID = "second"
	if _, found, ambiguous := discoverManagedPlayitTunnel(playit.RunData{Tunnels: []playit.TunnelData{matching, second}}, 25565, nil, playit.Java); found || !ambiguous {
		t.Fatalf("duplicate tunnel discovery found=%v ambiguous=%v", found, ambiguous)
	}
	if _, found, ambiguous := discoverManagedPlayitTunnel(playit.RunData{Tunnels: []playit.TunnelData{unrelated}}, 25565, nil, playit.Java); found || ambiguous {
		t.Fatalf("unrelated tunnel discovery found=%v ambiguous=%v", found, ambiguous)
	}
	var manual playit.TunnelData
	raw, err := json.Marshal(managedTunnelJSON("manual", "manual.example:25565", 25565))
	if err != nil || json.Unmarshal(raw, &manual) != nil {
		t.Fatal("could not prepare manual Playit tunnel fixture")
	}
	manual.Name = "My manually created server"
	if remote, found, ambiguous := discoverManagedPlayitTunnel(playit.RunData{Tunnels: []playit.TunnelData{manual}}, 25565, nil, playit.Java); !found || ambiguous || remote.data.ID != "manual" {
		t.Fatalf("manual matching tunnel discovery = %+v, found=%v ambiguous=%v", remote, found, ambiguous)
	}
	manual.AgentConfig.Fields[1].Value = "25566"
	if _, found, ambiguous := discoverManagedPlayitTunnel(playit.RunData{Tunnels: []playit.TunnelData{manual}}, 25565, nil, playit.Java); found || ambiguous {
		t.Fatalf("wrong-port tunnel discovery found=%v ambiguous=%v", found, ambiguous)
	}
}

func TestPlayitAgentCanBeRenamedWhileDisabled(t *testing.T) {
	env := newTestEnv(t)
	ownerSecret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	owner := env.newClient()
	owner.mustLogin("owner", "correct horse battery", ownerSecret)
	if _, err := env.app.Playit.CompleteClaim("agent-secret", 0); err != nil {
		t.Fatal(err)
	}
	if err := env.app.Playit.SaveAgent("agent-id"); err != nil {
		t.Fatal(err)
	}
	var renameCalls atomic.Int32
	var hideOrigin atomic.Bool
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/tunnels/list" {
			tunnels := []any{map[string]any{
				"origin": map[string]any{
					"type": "agent", "data": map[string]string{"agent_id": "another-agent", "agent_name": "Other agent"},
				},
			}}
			if !hideOrigin.Load() {
				tunnels = append(tunnels, map[string]any{
					"origin": map[string]any{
						"type": "agent", "data": map[string]string{"agent_id": "agent-id", "agent_name": "Original Playit name"},
					},
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{"tunnels": tunnels}})
			return
		}
		if r.URL.Path != "/agents/rename" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Agent-Key agent-secret" {
			t.Error("rename did not use the linked agent credential")
		}
		renameCalls.Add(1)
		var request map[string]string
		_ = json.NewDecoder(r.Body).Decode(&request)
		if request["agent_id"] != "agent-id" || request["name"] != "Bonghos home" {
			t.Errorf("rename request = %+v", request)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": nil})
	}))
	defer provider.Close()
	env.app.PlayitAPI = &playit.Client{BaseURL: provider.URL, HTTP: provider.Client(), AgentVersion: "1.0.10"}

	var payload map[string]any
	var name map[string]string
	status, body := owner.do(http.MethodGet, "/api/playit/agent", nil, &name)
	if status != http.StatusOK || name["agent_name"] != "Original Playit name" {
		t.Fatalf("read linked agent name: %d %s", status, body)
	}
	status, body = owner.do(http.MethodPut, "/api/playit/agent", map[string]string{"name": " Bonghos home "}, &payload)
	if status != http.StatusOK || payload["agent_name"] != "Bonghos home" || payload["enabled"] != false {
		t.Fatalf("rename disabled agent: %d %s", status, body)
	}
	hideOrigin.Store(true)
	status, body = owner.do(http.MethodGet, "/api/playit/agent", nil, &name)
	if status != http.StatusOK || name["agent_name"] != "Bonghos home" {
		t.Fatalf("read last saved name with no matching tunnel: %d %s", status, body)
	}
	status, body = owner.do(http.MethodPut, "/api/playit/agent", map[string]string{"name": "  "}, nil)
	if status != http.StatusBadRequest || renameCalls.Load() != 1 {
		t.Fatalf("invalid rename reached Playit: %d calls=%d %s", status, renameCalls.Load(), body)
	}
}

func TestPlayitAgentRenameProviderFailureIsConflict(t *testing.T) {
	env := newTestEnv(t)
	ownerSecret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	owner := env.newClient()
	owner.mustLogin("owner", "correct horse battery", ownerSecret)
	if _, err := env.app.Playit.CompleteClaim("agent-secret", 0); err != nil {
		t.Fatal(err)
	}
	if err := env.app.Playit.SaveAgent("missing-agent"); err != nil {
		t.Fatal(err)
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "fail", "data": "AgentNotFound"})
	}))
	defer provider.Close()
	env.app.PlayitAPI = &playit.Client{BaseURL: provider.URL, HTTP: provider.Client()}

	status, body := owner.do(http.MethodPut, "/api/playit/agent", map[string]string{"name": "Bonghos home"}, nil)
	if status != http.StatusConflict || !strings.Contains(body, "could not be found") {
		t.Fatalf("rename missing agent: %d %s", status, body)
	}
}

func TestPlayitRefreshHidesInactiveRemoteTunnelAddresses(t *testing.T) {
	tests := []struct {
		name       string
		tunnels    []any
		pending    []any
		wantStatus string
	}{
		{name: "missing", wantStatus: "missing"},
		{name: "disabled", tunnels: []any{map[string]any{
			"id": "managed-tunnel", "display_address": "disabled.example:25565", "disabled_reason": "account disabled",
		}}, wantStatus: "account disabled"},
		{name: "pending", pending: []any{map[string]any{
			"id": "managed-tunnel", "display_address": "pending.example:25565", "status_msg": "tunnel type not supported",
		}}, wantStatus: "tunnel type not supported"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			env := newTestEnv(t)
			ownerSecret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
			owner := env.newClient()
			owner.mustLogin("owner", "correct horse battery", ownerSecret)
			if _, err := env.app.Playit.CompleteClaim("agent-secret", 0); err != nil {
				t.Fatal(err)
			}
			if _, err := env.app.Playit.SetPreference(true, playit.AccountModeAccount, playit.ManagementBonghos, 0); err != nil {
				t.Fatal(err)
			}
			if err := env.app.Playit.SaveTunnel("managed-tunnel", "stale.example:25565", 25565); err != nil {
				t.Fatal(err)
			}
			env.app.PlayitStatus = func(context.Context) playit.AgentStatus {
				return playit.AgentStatus{Phase: "running", Running: true, AgentID: "agent-id"}
			}
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{
					"agent_id": "agent-id", "tunnels": test.tunnels, "pending": test.pending,
					"permissions": map[string]any{"is_self_managed": true, "account_status": "verified"},
				}})
			}))
			defer provider.Close()
			env.app.PlayitAPI = &playit.Client{BaseURL: provider.URL, HTTP: provider.Client()}

			var payload map[string]any
			status, body := owner.do(http.MethodGet, "/api/playit", nil, &payload)
			if _, hasAddress := payload["public_address"]; status != http.StatusOK || hasAddress || payload["tunnel_status"] != test.wantStatus {
				t.Fatalf("refresh inactive tunnel: %d %s", status, body)
			}
			config, err := env.app.Playit.Config()
			if err != nil || config.TunnelID != "managed-tunnel" || config.PublicAddress != "" {
				t.Fatalf("inactive tunnel cache = %+v, %v", config, err)
			}
			var overview map[string]any
			status, body = owner.do(http.MethodGet, "/api/overview", nil, &overview)
			if _, hasAddress := overview["playit_address"]; status != http.StatusOK || hasAddress {
				t.Fatalf("overview advertised inactive tunnel: %d %s", status, body)
			}
		})
	}
}

func TestPlayitUpdateRecreatesMissingRemoteTunnel(t *testing.T) {
	env := newTestEnv(t)
	env.newServerProject(t, "playit-recreate")
	ownerSecret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	owner := env.newClient()
	owner.mustLogin("owner", "correct horse battery", ownerSecret)
	if _, err := env.app.Playit.CompleteClaim("agent-secret", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := env.app.Playit.SetPreference(true, playit.AccountModeAccount, playit.ManagementBonghos, 0); err != nil {
		t.Fatal(err)
	}
	if err := env.app.Playit.SaveTunnel("missing-tunnel", "stale.example:25565", 25565); err != nil {
		t.Fatal(err)
	}
	env.app.PlayitStatus = func(context.Context) playit.AgentStatus {
		return playit.AgentStatus{Phase: "running", Running: true, AgentID: "agent-id"}
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/agents/rundata":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{
				"agent_id": "agent-id", "tunnels": []any{}, "pending": []any{},
				"permissions": map[string]any{"is_self_managed": true, "account_status": "verified"},
			}})
		case "/v1/tunnels/config":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "fail", "data": "TunnelNotFound"})
		case "/tunnels/create":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]string{"id": "replacement-tunnel"}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()
	env.app.PlayitAPI = &playit.Client{BaseURL: provider.URL, HTTP: provider.Client()}

	var payload map[string]any
	status, body := owner.do(http.MethodPost, "/api/playit/tunnel", map[string]any{}, &payload)
	if status != http.StatusOK || payload["tunnel_id"] != "replacement-tunnel" {
		t.Fatalf("recreate missing tunnel: %d %s", status, body)
	}
	config, err := env.app.Playit.Config()
	if err != nil || config.TunnelID != "replacement-tunnel" {
		t.Fatalf("replacement tunnel cache = %+v, %v", config, err)
	}
}

func TestPlayitTunnelCreateAndMissingRemoteDelete(t *testing.T) {
	env := newTestEnv(t)
	env.newServerProject(t, "playit-test")
	ownerSecret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	owner := env.newClient()
	owner.mustLogin("owner", "correct horse battery", ownerSecret)
	if _, err := env.app.Playit.CompleteClaim("agent-secret", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := env.app.Playit.SetPreference(true, playit.AccountModeAccount, playit.ManagementBonghos, 0); err != nil {
		t.Fatal(err)
	}
	env.app.PlayitStatus = func(context.Context) playit.AgentStatus {
		return playit.AgentStatus{Phase: "running", Running: true, AgentID: "agent-id", Version: "1.0.10"}
	}
	var updateCalls atomic.Int32
	var tunnelCreated atomic.Bool
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/agents/rundata":
			tunnels := []any{}
			if tunnelCreated.Load() {
				tunnels = []any{managedTunnelJSON("tunnel-id", "public.example:25565", 25565)}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{
				"agent_id": "agent-id", "tunnels": tunnels, "pending": []any{}, "permissions": map[string]any{"is_self_managed": true, "account_status": "verified"},
			}})
		case "/tunnels/create":
			tunnelCreated.Store(true)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]string{"id": "tunnel-id"}})
		case "/v1/tunnels/config":
			updateCalls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": nil})
		case "/tunnels/delete":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "fail", "data": "TunnelNotFound"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()
	env.app.PlayitAPI = &playit.Client{BaseURL: provider.URL, HTTP: provider.Client()}

	var payload map[string]any
	status, body := owner.do(http.MethodPost, "/api/playit/tunnel", map[string]any{}, &payload)
	if status != http.StatusOK || payload["tunnel_id"] != "tunnel-id" || payload["public_address"] != "public.example:25565" {
		t.Fatalf("create tunnel: %d %s", status, body)
	}
	updated, err := env.app.syncPlayitTunnelPort(context.Background())
	if err != nil || updated || updateCalls.Load() != 0 {
		t.Fatalf("idempotent tunnel sync = %v, calls=%d, err=%v", updated, updateCalls.Load(), err)
	}
	payload = nil
	status, body = owner.do(http.MethodDelete, "/api/playit/tunnel", nil, &payload)
	_, hasTunnelID := payload["tunnel_id"]
	if status != http.StatusOK || hasTunnelID {
		t.Fatalf("delete missing remote tunnel: %d %s", status, body)
	}
	config, err := env.app.Playit.Config()
	if err != nil || config.TunnelID != "" || config.PublicAddress != "" {
		t.Fatalf("local tunnel state was not cleared: %+v, %v", config, err)
	}
}

func TestPlayitAutomaticSyncAdoptsExistingRemoteTunnel(t *testing.T) {
	env := newTestEnv(t)
	env.newServerProject(t, "playit-auto-adopt")
	if _, err := env.app.Playit.CompleteClaim("agent-secret", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := env.app.Playit.SetPreference(true, playit.AccountModeAccount, playit.ManagementBonghos, 0); err != nil {
		t.Fatal(err)
	}
	env.app.PlayitStatus = func(context.Context) playit.AgentStatus {
		return playit.AgentStatus{Phase: "running", Running: true, AgentID: "agent-id"}
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{
			"agent_id": "agent-id",
			"tunnels":  []any{managedTunnelJSON("startup-tunnel", "startup.example:25565", 25565)},
			"pending":  []any{}, "permissions": map[string]any{"is_self_managed": true, "account_status": "verified"},
		}})
	}))
	defer provider.Close()
	env.app.PlayitAPI = &playit.Client{BaseURL: provider.URL, HTTP: provider.Client()}

	updated, err := env.app.syncPlayitTunnelPort(context.Background())
	if err != nil || !updated {
		t.Fatalf("automatic adoption updated=%v err=%v", updated, err)
	}
	config, err := env.app.Playit.Config()
	if err != nil || config.TunnelID != "startup-tunnel" || config.PublicAddress != "startup.example:25565" {
		t.Fatalf("automatically adopted tunnel = %+v, %v", config, err)
	}
}

func TestPlayitAutomaticSyncCreatesMissingTunnel(t *testing.T) {
	env := newTestEnv(t)
	env.newServerProject(t, "playit-auto-create")
	if _, err := env.app.Playit.CompleteClaim("agent-secret", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := env.app.Playit.SetPreference(true, playit.AccountModeGuest, playit.ManagementBonghos, 0); err != nil {
		t.Fatal(err)
	}
	env.app.PlayitStatus = func(context.Context) playit.AgentStatus {
		return playit.AgentStatus{Phase: "running", Running: true, AgentID: "agent-id"}
	}
	var createCalls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/agents/rundata":
			pending := []any{}
			if createCalls.Load() > 0 {
				pending = []any{managedTunnelJSON("automatic-tunnel", "", 25565)}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{
				"agent_id": "agent-id", "tunnels": []any{}, "pending": pending,
				"permissions": map[string]any{"is_self_managed": true, "account_status": "guest"},
			}})
		case "/tunnels/create":
			createCalls.Add(1)
			var request map[string]any
			_ = json.NewDecoder(r.Body).Decode(&request)
			if request["tunnel_type"] != "minecraft-java" || request["port_type"] != "tcp" {
				t.Errorf("automatic create request = %+v", request)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]string{"id": "automatic-tunnel"}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()
	env.app.PlayitAPI = &playit.Client{BaseURL: provider.URL, HTTP: provider.Client()}

	updated, err := env.app.syncPlayitTunnelPort(context.Background())
	if err != nil || !updated || createCalls.Load() != 1 {
		t.Fatalf("automatic create updated=%v calls=%d err=%v", updated, createCalls.Load(), err)
	}
	config, err := env.app.Playit.Config()
	if err != nil || config.TunnelID != "automatic-tunnel" || config.LocalPort != 25565 {
		t.Fatalf("automatically created tunnel = %+v, %v", config, err)
	}
}

func TestPlayitLinkedAccountLogoutRestoresGuestTunnels(t *testing.T) {
	env := newTestEnv(t)
	alpha := env.newServerProject(t, "guest-alpha")
	bravo := env.newServerProject(t, "guest-bravo")
	env.app.PlayitDaemonAvailable = func() bool { return true }
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	owner := env.newClient()
	owner.mustLogin("owner", "correct horse battery", secret)
	store := env.app.Playit
	if _, err := store.CompleteClaim("guest-secret", 0); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		id              int64
		tunnel, address string
		port            int
	}{
		{alpha.ID, "guest-alpha", "alpha.example:25565", 25565},
		{bravo.ID, "guest-bravo", "bravo.example:25576", 25576},
	} {
		if err := store.ForServer(row.id).SaveTunnel(row.tunnel, row.address, row.port); err != nil {
			t.Fatal(err)
		}
	}

	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/claim/setup":
			_, _ = w.Write([]byte(`{"status":"success","data":"UserAccepted"}`))
		case "/claim/exchange":
			_, _ = w.Write([]byte(`{"status":"success","data":{"secret_key":"linked-secret"}}`))
		case "/v1/agents/rundata":
			if r.Header.Get("Authorization") != "Agent-Key linked-secret" {
				t.Error("new Playit agent was not verified with the claimed credential")
			}
			_, _ = w.Write([]byte(`{"status":"success","data":{"agent_id":"linked-agent","permissions":{"account_status":"verified"}}}`))
		default:
			t.Errorf("unexpected provider request: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()
	env.app.PlayitAPI = &playit.Client{BaseURL: provider.URL, HTTP: provider.Client(), AgentVersion: "2.1.0"}
	const host = "?scope=host"
	var pending playit.Config
	if status, body := owner.do(http.MethodPost, "/api/playit/claim"+host, map[string]string{"account_mode": "account"}, &pending); status != http.StatusOK {
		t.Fatalf("start claim: %d %s", status, body)
	}
	if pending.AccountMode != "guest" || pending.ClaimAccountMode != "account" || pending.ClaimServerID != 0 {
		t.Fatalf("pending login replaced the active guest: %+v", pending)
	}
	assertSecret := func(want string) {
		t.Helper()
		if actual, err := store.Secret(); err != nil || actual != want {
			t.Fatalf("unexpected active Playit credential: %v", err)
		}
	}
	assertSecret("guest-secret")
	if status, body := owner.do(http.MethodPost, "/api/playit/claim/poll"+host, map[string]any{}, nil); status != http.StatusOK {
		t.Fatalf("complete claim: %d %s", status, body)
	}
	assertSecret("linked-secret")

	var linked playitPayload
	if status, body := owner.do(http.MethodGet, "/api/playit"+host, nil, &linked); status != http.StatusOK ||
		linked.AccountMode != "account" || !linked.GuestSaved || len(linked.Connections) != 0 {
		t.Fatalf("linked account inherited guest tunnel assignments: %d %s", status, body)
	}
	if err := store.ForServer(alpha.ID).SaveTunnel("linked-tunnel", "linked.example:25565", 25565); err != nil {
		t.Fatal(err)
	}

	var restored playitPayload
	if status, body := owner.do(http.MethodPost, "/api/playit/account/logout"+host, nil, &restored); status != http.StatusOK ||
		restored.AccountMode != "guest" || restored.GuestSaved || len(restored.Connections) != 2 {
		t.Fatalf("logout did not restore Guest: %d %s", status, body)
	}
	assertSecret("guest-secret")
	addresses := map[int64]string{}
	for _, route := range restored.Connections {
		addresses[route.ServerID] = route.PublicAddress
	}
	if addresses[alpha.ID] != "alpha.example:25565" || addresses[bravo.ID] != "bravo.example:25576" {
		t.Fatalf("guest addresses were not preserved: %v", addresses)
	}
}

func TestPlayitTunnelsRemainScopedWhenActiveProjectChanges(t *testing.T) {
	env := newTestEnv(t)
	alpha := env.newServerProject(t, "alpha-playit")
	bravo := env.newServerProject(t, "bravo-playit")
	if err := os.WriteFile(filepath.Join(bravo.AbsoluteDir(env.home), "server.properties"), []byte("server-port=25576\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	owner := env.newClient()
	owner.mustLogin("owner", "correct horse battery", secret)
	if _, err := env.app.Playit.CompleteClaim("agent-secret", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := env.app.Playit.SetPreference(true, playit.AccountModeAccount, playit.ManagementBonghos, 0); err != nil {
		t.Fatal(err)
	}
	env.app.PlayitStatus = func(context.Context) playit.AgentStatus {
		return playit.AgentStatus{Phase: "running", Running: true, AgentID: "shared-agent", Version: "1.0.10"}
	}
	var deleted atomic.Bool
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/agents/rundata":
			tunnels := []any{managedTunnelJSON("bravo-tunnel", "bravo.example:25576", 25576)}
			// Keep returning the deleted tunnel to model stale provider data.
			tunnels = append(tunnels, managedTunnelJSON("alpha-tunnel", "alpha.example:25565", 25565))
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{
				"agent_id": "shared-agent", "permissions": map[string]bool{"is_self_managed": true}, "tunnels": tunnels, "pending": []any{},
			}})
		case "/tunnels/delete":
			var data map[string]string
			if err := json.NewDecoder(r.Body).Decode(&data); err != nil || data["tunnel_id"] != "alpha-tunnel" {
				t.Errorf("unexpected tunnel deletion: %v %v", data, err)
			}
			deleted.Store(true)
			_, _ = w.Write([]byte(`{"status":"success","data":null}`))
		default:
			t.Errorf("unexpected provider mutation: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()
	env.app.PlayitAPI = &playit.Client{BaseURL: provider.URL, HTTP: provider.Client()}
	alphaQuery := "?server_id=" + itoa(alpha.ID)
	bravoQuery := "?server_id=" + itoa(bravo.ID)
	expect := func(query, id, address string) {
		t.Helper()
		var payload playitPayload
		if code, body := owner.do(http.MethodGet, "/api/playit"+query, nil, &payload); code != http.StatusOK ||
			payload.TunnelID != id || payload.PublicAddress != address || len(payload.Servers) != 2 {
			t.Fatalf("Playit %s: %d %s", query, code, body)
		}
	}
	expect(alphaQuery, "alpha-tunnel", "alpha.example:25565")
	expect(bravoQuery, "bravo-tunnel", "bravo.example:25576")
	if err := env.app.Instances.SetActive(alpha.ID); err != nil {
		t.Fatal(err)
	}
	expect("", "alpha-tunnel", "alpha.example:25565")
	var host playitPayload
	if code, body := owner.do(http.MethodGet, "/api/playit?scope=host", nil, &host); code != http.StatusOK ||
		host.ServerID != 0 || len(host.Connections) != 2 {
		t.Fatalf("host tunnel list was scoped to the active server: %d %s", code, body)
	}
	if code, body := owner.do(http.MethodDelete, "/api/playit/tunnel"+alphaQuery, nil, nil); code != http.StatusOK {
		t.Fatalf("delete Alpha tunnel: %d %s", code, body)
	}
	if !deleted.Load() {
		t.Fatal("provider did not receive the requested deletion")
	}
	expect(alphaQuery, "", "")
	expect(bravoQuery, "bravo-tunnel", "bravo.example:25576")
	if code, body := owner.do(http.MethodGet, "/api/playit?server_id=99999", nil, nil); code != http.StatusNotFound {
		t.Fatalf("unknown server: %d %s", code, body)
	}
}

func TestExternalPlayitAddressLeavesManagedHostAndSiblingTunnelsIntact(t *testing.T) {
	env := newTestEnv(t)
	managed := env.newServerProject(t, "playit-managed")
	external := env.newServerProject(t, "playit-external")
	password := "correct horse battery"
	secret := env.createUser("owner", password, authorization.RoleOwner)
	owner := env.newClient()
	owner.mustLogin("owner", password, secret)
	store := env.app.Playit
	if _, err := store.CompleteClaim("guest-secret", 0); err != nil {
		t.Fatal(err)
	}
	if err := store.ForServer(managed.ID).SaveTunnel("managed-tunnel", "managed.example:25565", 25565); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetPreference(true, playit.AccountModeGuest, playit.ManagementBonghos, 0); err != nil {
		t.Fatal(err)
	}
	address := map[string]any{"public_address": "external.example:7777", "local_port": 7777}
	if code, body := owner.do(http.MethodPut, "/api/playit/external", address, nil); code != http.StatusBadRequest {
		t.Fatalf("external address accepted without server ID: %d %s", code, body)
	}
	if code, body := owner.do(http.MethodPut, "/api/playit/external?server_id="+itoa(managed.ID), address, nil); code != http.StatusBadRequest {
		t.Fatalf("external address replaced managed tunnel: %d %s", code, body)
	}
	path := "/api/playit/external?server_id=" + itoa(external.ID)
	if code, body := owner.do(http.MethodPut, path, address, nil); code != http.StatusNoContent {
		t.Fatalf("save external address: %d %s", code, body)
	}
	if ext, err := store.ForServer(external.ID).Config(); err != nil || !ext.External ||
		ext.PublicAddress != "external.example:7777" || ext.ManagementMode != playit.ManagementBonghos {
		t.Fatalf("external route changed shared configuration: %+v %v", ext, err)
	}
	if route, err := store.ForServer(managed.ID).Config(); err != nil || route.TunnelID != "managed-tunnel" ||
		route.PublicAddress != "managed.example:25565" || route.External {
		t.Fatalf("external route changed sibling: %+v %v", route, err)
	}
	if code, body := owner.do(http.MethodDelete, path, nil, nil); code != http.StatusNoContent {
		t.Fatalf("remove external address: %d %s", code, body)
	}
	if ext, err := store.ForServer(external.ID).Config(); err != nil || ext.External || ext.PublicAddress != "" {
		t.Fatalf("remove external address left an assignment: %+v %v", ext, err)
	}
}

func TestPlayitAssignsSelectedDiscoveredTunnel(t *testing.T) {
	env := newTestEnv(t)
	alpha := env.newServerProject(t, "playit-assignment-alpha")
	bravo := env.newServerProject(t, "playit-assignment-bravo")
	if err := os.WriteFile(filepath.Join(bravo.AbsoluteDir(env.home), "server.properties"), []byte("server-port=25576\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	password := "correct horse battery"
	ownerSecret := env.createUser("owner", password, authorization.RoleOwner)
	owner := env.newClient()
	owner.mustLogin("owner", password, ownerSecret)
	if _, err := env.app.Playit.CompleteClaim("agent-secret", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := env.app.Playit.SetPreference(false, playit.AccountModeAccount, playit.ManagementBonghos, 0); err != nil {
		t.Fatal(err)
	}
	env.app.PlayitStatus = func(context.Context) playit.AgentStatus {
		return playit.AgentStatus{Phase: "stopped"}
	}
	var remotePort atomic.Int32
	remotePort.Store(25580)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/agents/rundata":
			unsupported := managedTunnelJSON("other", "other.example:25565", 25565)
			unsupported["tunnel_type"] = "minecraft-bedrock"
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{
				"agent_id": "agent-id", "permissions": map[string]bool{"is_self_managed": true},
				"tunnels": []any{managedTunnelJSON("existing", "existing.example:25565", int(remotePort.Load())), unsupported},
			}})
		case "/v1/tunnels/config":
			var update struct {
				TunnelID string `json:"tunnel_id"`
				Config   struct {
					Fields []struct{ Name, Value string }
				} `json:"new_config"`
			}
			if err := json.NewDecoder(r.Body).Decode(&update); err != nil || update.TunnelID != "existing" {
				t.Errorf("unexpected tunnel update: %+v, %v", update, err)
			}
			for _, field := range update.Config.Fields {
				if field.Name == "local_port" && field.Value == "25565" {
					remotePort.Store(25565)
				}
			}
			_, _ = w.Write([]byte(`{"status":"success","data":null}`))
		default:
			t.Errorf("unexpected provider call: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()
	env.app.PlayitAPI = &playit.Client{BaseURL: provider.URL, HTTP: provider.Client()}

	host := func() playitPayload {
		t.Helper()
		var payload playitPayload
		if status, body := owner.do(http.MethodGet, "/api/playit?scope=host", nil, &payload); status != http.StatusOK {
			t.Fatalf("read host tunnels: %d %s", status, body)
		}
		return payload
	}
	assign := func(serverID int64, tunnelID string, want int) {
		t.Helper()
		path := "/api/playit/tunnel?server_id=" + itoa(serverID) + "&tunnel_id=" + tunnelID
		if status, body := owner.do(http.MethodPost, path, nil, nil); status != want {
			t.Fatalf("assign %s to %d: %d %s", tunnelID, serverID, status, body)
		}
	}
	before := host()
	if before.Enabled || before.AgentOnline || len(before.Connections) != 0 || len(before.Tunnels) != 2 || !before.Tunnels[0].Assignable || before.Tunnels[1].Assignable {
		t.Fatalf("unexpected discovery: %+v", before.Tunnels)
	}
	assign(alpha.ID, "other", http.StatusConflict)
	assign(alpha.ID, "existing", http.StatusOK)
	assign(bravo.ID, "existing", http.StatusConflict)
	after := host()
	if after.Enabled || after.AgentOnline || len(after.Tunnels) != 1 || len(after.Connections) != 1 || after.Connections[0].ServerID != alpha.ID ||
		after.Connections[0].TunnelID != "existing" || after.Connections[0].PublicAddress != "existing.example:25565" {
		t.Fatalf("unexpected final assignment: %+v, unassigned: %+v", after.Connections, after.Tunnels)
	}
}

func TestPlayitAssignsNamedTunnelWhileDisabled(t *testing.T) {
	env := newTestEnv(t)
	server := env.newServerProject(t, "playit-named-tunnel")
	password := "correct horse battery"
	ownerSecret := env.createUser("owner", password, authorization.RoleOwner)
	owner := env.newClient()
	owner.mustLogin("owner", password, ownerSecret)
	if _, err := env.app.Playit.BeginClaim(playit.AccountModeGuest, "0123456789", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := env.app.Playit.CompleteVerifiedClaim("agent-secret", "agent-id", 0); err != nil {
		t.Fatal(err)
	}
	env.app.PlayitStatus = func(context.Context) playit.AgentStatus {
		return playit.AgentStatus{Phase: "stopped"}
	}
	var creates, configured, activated atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/agents/rundata":
			var tunnels []any
			if activated.Load() > 0 {
				tunnel := managedTunnelJSON("remote-id", "203.0.113.42:32001", 25565)
				tunnel["name"] = "Tunnel 1"
				tunnels = append(tunnels, tunnel)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{
				"agent_id": "agent-id", "permissions": map[string]bool{"is_self_managed": true}, "tunnels": tunnels,
			}})
		case "/tunnels/create":
			var request struct {
				Name    string `json:"name"`
				Enabled bool   `json:"enabled"`
				Origin  struct {
					Data struct {
						LocalPort *int `json:"local_port"`
					} `json:"data"`
				} `json:"origin"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Name != "Tunnel 1" || request.Enabled || request.Origin.Data.LocalPort != nil {
				t.Errorf("unexpected provider request: %+v, %v", request, err)
			}
			creates.Add(1)
			_, _ = w.Write([]byte(`{"status":"success","data":{"id":"remote-id"}}`))
		case "/tunnels/list":
			_, _ = w.Write([]byte(`{"status":"success","data":{"tunnels":[{"id":"remote-id","name":"Tunnel 1","active":false,"alloc":{"status":"allocated","data":{"tunnel_ip":"203.0.113.42","port_start":32001}}}]}}`))
		case "/v1/tunnels/config":
			var request struct {
				TunnelID string `json:"tunnel_id"`
				Config   struct {
					Fields []struct{ Name, Value string }
				} `json:"new_config"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.TunnelID != "remote-id" ||
				len(request.Config.Fields) != 2 || request.Config.Fields[1].Value != "25565" {
				t.Errorf("unexpected tunnel config request: %+v, %v", request, err)
			}
			configured.Add(1)
			_, _ = w.Write([]byte(`{"status":"success","data":null}`))
		case "/tunnels/enable":
			var request struct {
				TunnelID string `json:"tunnel_id"`
				Enabled  bool   `json:"enabled"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.TunnelID != "remote-id" ||
				!request.Enabled || configured.Load() != 1 {
				t.Errorf("unexpected enable request: %+v, %v", request, err)
			}
			activated.Add(1)
			_, _ = w.Write([]byte(`{"status":"success","data":null}`))
		default:
			t.Errorf("unexpected provider call: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()
	env.app.PlayitAPI = &playit.Client{BaseURL: provider.URL, HTTP: provider.Client()}

	var draft playit.NamedTunnel
	if status, body := owner.do(http.MethodPost, "/api/playit/named-tunnels?scope=host", map[string]string{"name": " Tunnel 1 "}, &draft); status != http.StatusCreated ||
		draft.Name != "Tunnel 1" || !draft.Reserved || creates.Load() != 1 || activated.Load() != 0 {
		t.Fatalf("save unassigned tunnel: %d %s", status, body)
	}
	var before playitPayload
	if status, body := owner.do(http.MethodGet, "/api/playit?scope=host", nil, &before); status != http.StatusOK ||
		len(before.NamedTunnels) != 1 || before.NamedTunnels[0].ID != draft.ID ||
		before.NamedTunnels[0].PublicAddress != "203.0.113.42:32001" || len(before.Connections) != 0 ||
		len(before.Servers) != 1 || before.Servers[0].LocalAddress != "127.0.0.1:25565" {
		t.Fatalf("read unassigned tunnel: %d %s", status, body)
	}
	if _, err := env.app.Playit.SetPreference(false, playit.AccountModeGuest, playit.ManagementBonghos, 0); err != nil {
		t.Fatal(err)
	}
	path := "/api/playit/tunnel?server_id=" + itoa(server.ID) + "&named_tunnel_id=" + itoa(draft.ID)
	if status, body := owner.do(http.MethodPost, path, nil, nil); status != http.StatusOK {
		t.Fatalf("assign named tunnel: %d %s", status, body)
	}
	if status, body := owner.do(http.MethodPost, path, nil, nil); status != http.StatusConflict || creates.Load() != 1 || activated.Load() != 1 {
		t.Fatalf("repeat assignment: %d %s, creates=%d", status, body, creates.Load())
	}
	var after playitPayload
	if status, body := owner.do(http.MethodGet, "/api/playit?scope=host", nil, &after); status != http.StatusOK ||
		after.Enabled || after.AgentOnline || len(after.NamedTunnels) != 0 || len(after.Connections) != 1 || after.Connections[0].Name != "Tunnel 1" ||
		after.Connections[0].PublicAddress != "203.0.113.42:32001" {
		t.Fatalf("read assigned tunnel: %d %s", status, body)
	}
}

func TestPlayitChangesServerWithoutReplacingTunnel(t *testing.T) {
	env := newTestEnv(t)
	source := env.newServerProject(t, "reassign-source")
	target := env.newServerProject(t, "reassign-target")
	occupied := env.newServerProject(t, "reassign-occupied")
	if err := os.WriteFile(filepath.Join(target.AbsoluteDir(env.home), "server.properties"), []byte("server-port=25576\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	password := "correct horse battery"
	secret := env.createUser("owner", password, authorization.RoleOwner)
	owner := env.newClient()
	owner.mustLogin("owner", password, secret)
	if _, err := env.app.Playit.CompleteClaim("agent-secret", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := env.app.Playit.SetPreference(false, playit.AccountModeGuest, playit.ManagementBonghos, 0); err != nil {
		t.Fatal(err)
	}
	if err := env.app.Playit.ForServer(source.ID).SaveTunnel("keep-this-tunnel", "public.example:32001", 25565); err != nil {
		t.Fatal(err)
	}
	if err := env.app.Playit.ForServer(occupied.ID).SaveTunnel("other-tunnel", "other.example:32002", 25577); err != nil {
		t.Fatal(err)
	}
	env.app.PlayitStatus = func(context.Context) playit.AgentStatus {
		return playit.AgentStatus{Phase: "stopped"}
	}
	var currentPort, writes atomic.Int32
	var reject atomic.Bool
	currentPort.Store(25565)
	reject.Store(true)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/agents/rundata":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{
				"agent_id": "agent-id", "permissions": map[string]bool{"is_self_managed": true},
				"tunnels": []any{
					managedTunnelJSON("keep-this-tunnel", "public.example:32001", int(currentPort.Load())),
					managedTunnelJSON("other-tunnel", "other.example:32002", 25577),
				},
			}})
		case "/v1/tunnels/config":
			var update struct {
				TunnelID string `json:"tunnel_id"`
				Config   struct {
					Fields []struct{ Name, Value string }
				} `json:"new_config"`
			}
			if err := json.NewDecoder(r.Body).Decode(&update); err != nil || update.TunnelID != "keep-this-tunnel" ||
				len(update.Config.Fields) != 2 || update.Config.Fields[1].Value != "25576" {
				t.Errorf("unexpected provider update: %+v, %v", update, err)
			}
			writes.Add(1)
			if reject.Load() {
				_, _ = w.Write([]byte(`{"status":"fail","data":"TunnelNotFound"}`))
				return
			}
			currentPort.Store(25576)
			_, _ = w.Write([]byte(`{"status":"success","data":null}`))
		default:
			t.Errorf("unexpected provider operation: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()
	env.app.PlayitAPI = &playit.Client{BaseURL: provider.URL, HTTP: provider.Client()}
	move := func(to int64, status int, expectedWrites int32) {
		t.Helper()
		request := map[string]any{"source_server_id": source.ID, "tunnel_id": "keep-this-tunnel"}
		if code, body := owner.do(http.MethodPut, "/api/playit/tunnel/assignment?server_id="+itoa(to), request, nil); code != status || writes.Load() != expectedWrites {
			t.Fatalf("reassign to %d: %d %s, %d provider writes", to, code, body, writes.Load())
		}
	}
	move(occupied.ID, http.StatusConflict, 0)
	move(target.ID, http.StatusBadGateway, 1)
	if old, err := env.app.Playit.ForServer(source.ID).Config(); err != nil || old.TunnelID != "keep-this-tunnel" {
		t.Fatalf("provider failure changed assignment: %+v, %v", old, err)
	}
	if targetConfig, err := env.app.Playit.ForServer(target.ID).Config(); err != nil || targetConfig.TunnelID != "" {
		t.Fatalf("provider failure created a destination assignment: %+v, %v", targetConfig, err)
	}
	reject.Store(false)
	move(target.ID, http.StatusNoContent, 2)
	move(target.ID, http.StatusNoContent, 2)
	if moved, err := env.app.Playit.ForServer(target.ID).Config(); err != nil || moved.TunnelID != "keep-this-tunnel" ||
		moved.Enabled || moved.LocalPort != 25576 || moved.PublicAddress != "public.example:32001" {
		t.Fatalf("unexpected final assignment: %+v, %v", moved, err)
	}
	if old, err := env.app.Playit.ForServer(source.ID).Config(); err != nil || old.TunnelID != "" {
		t.Fatalf("old assignment remained after reassignment: %+v, %v", old, err)
	}
}
