package playit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

var errUnsupportedIPC = errors.New("unsupported Playit IPC protocol")

// AgentStatus is the daemon's own lifecycle state. A running process is not
// considered online until playitd reports the Running lifecycle over IPC.
type AgentStatus struct {
	Phase   string `json:"agent_phase"`
	Running bool   `json:"agent_online"`
	AgentID string `json:"agent_id,omitempty"`
	Version string `json:"agent_version,omitempty"`
	Error   string `json:"agent_error,omitempty"`
}

func AgentSocketPath(home string) string {
	return agentSocketPath(home, runtime.GOOS)
}

func agentSocketPath(home, goos string) string {
	if goos == "windows" {
		// playitd on Windows only accepts a named-pipe IPC path; a
		// filesystem .sock path makes it exit immediately. Derive the
		// pipe name from the home directory so multiple Bonghos homes
		// on one machine do not collide.
		abs, err := filepath.Abs(home)
		if err != nil {
			abs = home
		}
		sum := sha256.Sum256([]byte(strings.ToLower(abs)))
		return `\\.\pipe\bonghos-playit-` + hex.EncodeToString(sum[:8])
	}
	return filepath.Join(home, "system", "runtime", "playit", "playitd.sock")
}

// ManagedAgentStatus reads the private socket created for Bonghos's playitd.
// Failure to connect means stopped/starting; it never falls back to process
// detection because that cannot prove agent registration or compatibility.
func ManagedAgentStatus(ctx context.Context, home string) AgentStatus {
	queryCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	conn, err := dialAgent(queryCtx, AgentSocketPath(home))
	if err != nil {
		return AgentStatus{Phase: "stopped"}
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	// Named pipes do not support deadlines; closing on context expiry
	// bounds the query there too.
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-queryCtx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()
	status, err := queryAgentStatus(conn)
	if err != nil {
		if errors.Is(err, errUnsupportedIPC) {
			return AgentStatus{Phase: "incompatible", Error: "Bonghos cannot read this Playit agent’s status. Check that both are up to date."}
		}
		return AgentStatus{Phase: "starting"}
	}
	return status
}

func queryAgentStatus(conn io.ReadWriter) (AgentStatus, error) {
	decoder := json.NewDecoder(io.LimitReader(conn, 1<<20))
	encoder := json.NewEncoder(conn)
	var hello struct {
		Kind string `json:"message_kind"`
		Data struct {
			Protocol struct {
				Version int `json:"ipc_version"`
			} `json:"protocol"`
		} `json:"data"`
	}
	if err := decoder.Decode(&hello); err != nil {
		return AgentStatus{}, err
	}
	// Both protocols use the same lifecycle query. Echo the daemon's
	// advertised version and require it on the matching response.
	version := hello.Data.Protocol.Version
	if hello.Kind != "hello" || (version != 2 && version != 3) {
		return AgentStatus{}, errUnsupportedIPC
	}
	if err := encoder.Encode(map[string]any{
		"ipc_version": version,
		"request_id":  1,
		"request":     map[string]string{"type": "get_state"},
	}); err != nil {
		return AgentStatus{}, err
	}
	for {
		var envelope struct {
			Kind string `json:"message_kind"`
			Data struct {
				Version   int             `json:"ipc_version"`
				RequestID int             `json:"request_id"`
				Response  json.RawMessage `json:"response"`
			} `json:"data"`
		}
		if err := decoder.Decode(&envelope); err != nil {
			return AgentStatus{}, err
		}
		if envelope.Kind != "response" || envelope.Data.RequestID != 1 {
			continue
		}
		if envelope.Data.Version != version {
			return AgentStatus{}, errUnsupportedIPC
		}
		var response struct {
			Type string `json:"type"`
			Data struct {
				State string `json:"state"`
				Data  struct {
					Version string `json:"version"`
					AgentID string `json:"agent_id"`
				} `json:"data"`
			} `json:"data"`
		}
		if err := json.Unmarshal(envelope.Data.Response, &response); err != nil || response.Type != "state" {
			return AgentStatus{}, errUnsupportedIPC
		}
		phase := strings.TrimSpace(response.Data.State)
		status := AgentStatus{Phase: phase, AgentID: response.Data.Data.AgentID, Version: response.Data.Data.Version}
		status.Running = phase == "running"
		switch phase {
		case "has_invalid_secret":
			status.Error = "The Playit agent rejected its credential; relink the agent"
		case "disabled_over_limit":
			status.Error = "The Playit account has reached its agent limit"
		case "error":
			status.Error = "The Playit agent could not start; check its service logs"
		}
		return status, nil
	}
}
