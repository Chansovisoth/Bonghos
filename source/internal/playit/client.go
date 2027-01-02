package playit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/download"
)

var defaultProviderClient = download.ProviderClient(12*time.Second, true)

const defaultAPIBase = "https://api.playit.gg"

const ManagedTunnelName = "Bonghos Minecraft"

type TunnelType string

const (
	Java TunnelType = "minecraft-java"
	// Bedrock is playit's Minecraft Bedrock preset: a UDP tunnel for
	// RakNet transport. It is not the experimental Minecraft Bedrock
	// (NetherNet) tunnel, which needs a WaterdogPE proxy in front of
	// Bedrock Dedicated Server and is not managed here.
	Bedrock  TunnelType = "minecraft-bedrock"
	Hytale   TunnelType = "hytale"
	Terraria TunnelType = "terraria"
)

func (k TunnelType) Valid() bool {
	return k == Java || k == Bedrock || k == Hytale || k == Terraria
}
func (k TunnelType) Protocol() string {
	switch k {
	case Java, Terraria:
		return "tcp"
	case Bedrock, Hytale:
		return "udp"
	}
	return ""
}
func (k TunnelType) DefaultName() string {
	if k == Terraria {
		return "Bonghos Terraria"
	}
	if k == Hytale {
		return "Bonghos Hytale"
	}
	if k == Bedrock {
		return "Bonghos Bedrock"
	}
	return ManagedTunnelName
}

type HTTPDoer interface {
	Do(*http.Request) (*http.Response, error)
}

type Client struct {
	BaseURL      string
	HTTP         HTTPDoer
	Version      string
	AgentVersion string
}

type apiEnvelope struct {
	Status string          `json:"status"`
	Data   json.RawMessage `json:"data"`
}

// ProviderError retains a machine-readable Playit error without exposing raw
// provider responses or credentials to the Web UI.
type ProviderError struct {
	Code   string
	Detail string
}

func (e *ProviderError) Error() string {
	switch e.Code {
	case "AgentVersionUnknown", "TunnelTypeNotSupported", "ConfigNotCompatibleWithAgent":
		return "Playit does not recognize this agent's tunnel support; relink the agent once in Bonghos, then try again"
	case "AgentVersionTooOld":
		return "Playit rejected this agent version; check the agent is online in Bonghos, update playitd if it is, then relink the agent"
	case "TunnelNotFound":
		return "The Playit tunnel no longer exists"
	case "InvalidName":
		return "Playit rejected that agent name"
	case "AgentNotFound", "InvalidAgentId":
		return "The linked Playit agent could not be found"
	case "RequiresVerifiedAccount", "EmailMustBeVerified":
		return "Verify the email address on the Playit account before creating a tunnel"
	case "AgentOverLimit":
		return "The Playit account has reached its agent limit"
	case "AccountBanned":
		return "The Playit account cannot create tunnels"
	case "InvalidTunnelConfig", "InvalidConfig":
		return "Playit rejected the tunnel configuration for this agent; update playitd, then relink the agent"
	case "RequiresPlayitPremium", "PublicPortRequiresPlayitPremium", "RegionRequiresPlayitPremium":
		return "This Playit tunnel allocation requires Playit Premium"
	case "AuthRequired", "InvalidHeader", "InvalidSignature", "InvalidTimestamp", "InvalidApiKey", "InvalidAgentKey", "SessionExpired", "InvalidAuthType", "NoLongerValid", "InvalidToken":
		return "The linked Playit credential is no longer valid; relink the agent"
	case "ScopeNotAllowed", "AgentNotSelfManaged", "SelfManagedAgentCanOnlyAffectSelf", "AccountNotAuthorized", "NotAllowedWithReadOnly":
		return "Playit denied this change. Manage it directly on Playit.gg."
	case "GuestAccountNotAllowed":
		return "This Playit operation is not available for guest accounts"
	case "PathNotFound":
		return "This Playit API operation is unavailable; update Bonghos and try again"
	case "Validation":
		if e.Detail != "" {
			return "Playit rejected the request: " + e.Detail
		}
		return "Playit rejected the request as invalid"
	case "Internal":
		return "Playit encountered an internal error; try again shortly"
	default:
		if e.Code != "" {
			return "Playit rejected the request (" + e.Code + ")"
		}
		return "Playit rejected the request"
	}
}

func IsProviderError(err error, code string) bool {
	var providerErr *ProviderError
	return errors.As(err, &providerErr) && providerErr.Code == code
}

func providerError(raw json.RawMessage) error {
	var code string
	var kind string
	var detail string
	if err := json.Unmarshal(raw, &code); err != nil || strings.TrimSpace(code) == "" {
		var tagged map[string]json.RawMessage
		if json.Unmarshal(raw, &tagged) == nil {
			code = jsonString(tagged["error"])
			kind = jsonString(tagged["type"])
			if kind == "validation" {
				detail = safeProviderDetail(jsonString(tagged["message"]))
			}
			if code == "" {
				code = jsonString(tagged["message"])
			}
			if code == "" {
				var nested map[string]json.RawMessage
				if json.Unmarshal(tagged["message"], &nested) == nil {
					code = jsonString(nested["error"])
				}
			}
		}
	}
	code = cleanProviderCode(code)
	if code == "" {
		switch kind {
		case "path-not-found":
			code = "PathNotFound"
		case "validation":
			code = "Validation"
		case "internal":
			code = "Internal"
		}
	}
	return &ProviderError{Code: code, Detail: detail}
}

func jsonString(raw json.RawMessage) string {
	var value string
	if len(raw) == 0 || json.Unmarshal(raw, &value) != nil {
		return ""
	}
	return strings.TrimSpace(value)
}

func cleanProviderCode(code string) string {
	code = strings.TrimSpace(code)
	for _, r := range code {
		if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9') && r != '_' && r != '-' {
			return ""
		}
	}
	return code
}

func safeProviderDetail(detail string) string {
	detail = strings.TrimSpace(detail)
	if detail == "" {
		return ""
	}
	lower := strings.ToLower(detail)
	for _, sensitive := range []string{"authorization", "credential", "secret_key", "agent-key"} {
		if strings.Contains(lower, sensitive) {
			return ""
		}
	}
	runes := []rune(detail)
	if len(runes) > 240 {
		runes = runes[:240]
		detail = strings.TrimSpace(string(runes)) + "…"
	}
	for _, r := range detail {
		if r < 0x20 && r != '\t' {
			return ""
		}
	}
	return detail
}

func (c *Client) post(ctx context.Context, path, secret string, request, response any) error {
	body, err := json.Marshal(request)
	if err != nil {
		return err
	}
	base := strings.TrimRight(c.BaseURL, "/")
	if base == "" {
		base = defaultAPIBase
	}
	requestCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodPost, base+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Bonghos/"+c.clientVersion())
	if secret != "" {
		req.Header.Set("Authorization", "Agent-Key "+strings.TrimSpace(secret))
	}
	doer := c.HTTP
	if doer == nil {
		doer = defaultProviderClient
	}
	res, err := doer.Do(req)
	if err != nil {
		return fmt.Errorf("Playit request failed: %w", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode == http.StatusTooManyRequests {
		return errors.New("Playit is rate limiting requests; try again shortly")
	}
	var envelope apiEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			return fmt.Errorf("Playit returned HTTP %d", res.StatusCode)
		}
		return errors.New("Playit returned an unreadable response")
	}
	if envelope.Status == "fail" || envelope.Status == "error" {
		return providerError(envelope.Data)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("Playit returned HTTP %d", res.StatusCode)
	}
	if envelope.Status != "success" {
		return errors.New("Playit returned an unknown response")
	}
	if response == nil || len(envelope.Data) == 0 || string(envelope.Data) == "null" {
		return nil
	}
	if err := json.Unmarshal(envelope.Data, response); err != nil {
		return errors.New("Playit returned an incompatible response")
	}
	return nil
}

func (c *Client) clientVersion() string {
	if version := strings.TrimSpace(c.Version); version != "" {
		return version
	}
	return "dev"
}

func (c *Client) ClaimSetup(ctx context.Context, code string) (string, error) {
	var state string
	agentVersion := strings.TrimSpace(c.AgentVersion)
	if agentVersion == "" {
		return "", errors.New("the official Playit agent version is unavailable")
	}
	err := c.post(ctx, "/claim/setup", "", map[string]any{
		"code": code, "agent_type": "self-managed", "version": "playit " + agentVersion,
	}, &state)
	return state, err
}

func (c *Client) ClaimExchange(ctx context.Context, code string) (string, error) {
	var result struct {
		Secret string `json:"secret_key"`
	}
	if err := c.post(ctx, "/claim/exchange", "", map[string]string{"code": code}, &result); err != nil {
		return "", err
	}
	if strings.TrimSpace(result.Secret) == "" {
		return "", errors.New("Playit claim completed without an agent secret")
	}
	return result.Secret, nil
}

// GuestLogin returns a short-lived Playit Web session for managing a guest
// account. It is only called after the agent credential has been encrypted.
func (c *Client) GuestLogin(ctx context.Context, secret string) (string, error) {
	var result struct {
		SessionKey string `json:"session_key"`
	}
	if err := c.post(ctx, "/login/guest", secret, struct{}{}, &result); err != nil {
		return "", err
	}
	if strings.TrimSpace(result.SessionKey) == "" {
		return "", errors.New("Playit returned an empty guest session")
	}
	return "https://playit.gg/login/guest-account/" + result.SessionKey, nil
}

type RunData struct {
	AgentID     string       `json:"agent_id"`
	Tunnels     []TunnelData `json:"tunnels"`
	Pending     []TunnelData `json:"pending"`
	Permissions struct {
		AccountStatus string `json:"account_status"`
		IsSelfManaged bool   `json:"is_self_managed"`
	} `json:"permissions"`
}

// CanManageTunnels checks the provider's grant and, for a saved assignment,
// that the credential still belongs to the expected agent.
func (d RunData) CanManageTunnels(agentID string) bool {
	return d.Permissions.IsSelfManaged && d.AgentID != "" && (agentID == "" || agentID == d.AgentID)
}

type TunnelData struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	TunnelType     TunnelType `json:"tunnel_type"`
	DisplayAddress string     `json:"display_address"`
	StatusMessage  string     `json:"status_msg"`
	DisabledReason string     `json:"disabled_reason"`
	AgentConfig    struct {
		Fields []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"fields"`
	} `json:"agent_config"`
}

func (c *Client) RunData(ctx context.Context, secret string) (RunData, error) {
	var result RunData
	err := c.post(ctx, "/v1/agents/rundata", secret, struct{}{}, &result)
	return result, err
}

func (c *Client) RenameAgent(ctx context.Context, secret, agentID, name string) error {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return errors.New("Playit agent is not linked")
	}
	name, err := NormalizeAgentName(name)
	if err != nil {
		return err
	}
	return c.post(ctx, "/agents/rename", secret, map[string]string{
		"agent_id": agentID,
		"name":     name,
	}, nil)
}

func (c *Client) CreateMinecraftTunnel(ctx context.Context, secret, agentID string, localPort int) (string, error) {
	return c.CreateNamedMinecraftTunnel(ctx, secret, agentID, ManagedTunnelName, localPort)
}

func (c *Client) CreateNamedMinecraftTunnel(ctx context.Context, secret, agentID, name string, localPort int) (string, error) {
	if localPort < 1 || localPort > 65535 {
		return "", errors.New("Minecraft port must be between 1 and 65535")
	}
	return c.CreateGameTunnel(ctx, secret, agentID, name, Java, localPort)
}

func (c *Client) ReserveMinecraftTunnel(ctx context.Context, secret, agentID, name string) (string, error) {
	return c.ReserveGameTunnel(ctx, secret, agentID, name, Java)
}

func (c *Client) CreateGameTunnel(ctx context.Context, secret, agentID, name string, kind TunnelType, port int) (string, error) {
	if port < 1 || port > 65535 {
		return "", errors.New("local port must be between 1 and 65535")
	}
	return c.createGameTunnel(ctx, secret, agentID, name, kind, &port)
}

func (c *Client) ReserveGameTunnel(ctx context.Context, secret, agentID, name string, kind TunnelType) (string, error) {
	return c.createGameTunnel(ctx, secret, agentID, name, kind, nil)
}

func (c *Client) createGameTunnel(ctx context.Context, secret, agentID, name string, kind TunnelType, localPort *int) (string, error) {
	if !kind.Valid() {
		return "", errors.New("unsupported Playit tunnel type")
	}
	var result struct {
		ID string `json:"id"`
	}
	// Use Playit's established tunnel API here. Unlike the schema-driven v1
	// endpoint, this request describes the local agent destination directly
	// and is compatible with both current 1.0 agents and older supported
	// agents. RunData remains the source of truth for activation and the
	// eventual public address.
	request := map[string]any{
		"name":        name,
		"tunnel_type": kind,
		"port_type":   kind.Protocol(),
		"port_count":  1,
		"origin": map[string]any{
			"type": "agent",
			"data": map[string]any{
				"agent_id":   agentID,
				"local_ip":   "127.0.0.1",
				"local_port": localPort,
			},
		},
		"enabled": localPort != nil,
	}
	if err := c.post(ctx, "/tunnels/create", secret, request, &result); err != nil {
		return "", err
	}
	if result.ID == "" {
		return "", errors.New("Playit created a tunnel without an identifier")
	}
	return result.ID, nil
}

type TunnelAllocation struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Active *bool  `json:"active"`
	Origin struct {
		Kind string `json:"type"`
		Data struct {
			AgentID   string `json:"agent_id"`
			AgentName string `json:"agent_name"`
		} `json:"data"`
	} `json:"origin"`
	Allocation struct {
		Status string `json:"status"`
		Data   struct {
			Hostname string `json:"ip_hostname"`
			Address  string `json:"tunnel_ip"`
			Port     int    `json:"port_start"`
		} `json:"data"`
	} `json:"alloc"`
}

func (t TunnelAllocation) PublicAddress() string {
	allocation := t.Allocation.Data
	host := allocation.Address
	if host == "" {
		host = allocation.Hostname
	}
	if t.Allocation.Status != "allocated" || host == "" || allocation.Port < 1 || allocation.Port > 65535 {
		return ""
	}
	return net.JoinHostPort(host, fmt.Sprint(allocation.Port))
}

func (c *Client) TunnelAllocations(ctx context.Context, secret, agentID string) ([]TunnelAllocation, error) {
	var result struct {
		Tunnels []TunnelAllocation `json:"tunnels"`
	}
	err := c.post(ctx, "/tunnels/list", secret, map[string]any{"agent_id": agentID, "tunnel_id": nil}, &result)
	return result.Tunnels, err
}

func (c *Client) SetTunnelEnabled(ctx context.Context, secret, tunnelID string, enabled bool) error {
	return c.post(ctx, "/tunnels/enable", secret, map[string]any{"tunnel_id": tunnelID, "enabled": enabled}, nil)
}

func (c *Client) UpdateTunnelPort(ctx context.Context, secret, tunnelID string, localPort int) error {
	return c.post(ctx, "/v1/tunnels/config", secret, map[string]any{
		"tunnel_id":    tunnelID,
		"new_agent_id": nil,
		"new_config": map[string]any{"fields": []map[string]string{
			{"name": "local_ip", "value": "127.0.0.1"},
			{"name": "local_port", "value": fmt.Sprint(localPort)},
		}},
	}, nil)
}

func (c *Client) DeleteTunnel(ctx context.Context, secret, tunnelID string) error {
	tunnelID = strings.TrimSpace(tunnelID)
	if tunnelID == "" {
		return errors.New("Playit tunnel is not configured")
	}
	return c.post(ctx, "/tunnels/delete", secret, map[string]string{"tunnel_id": tunnelID}, nil)
}
