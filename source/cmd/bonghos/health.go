package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/config"
)

// panelURL is the configured local listener address for health probes.
func panelURL(home string) string {
	cfg, err := config.Load(home)
	if err != nil {
		return ""
	}
	addr := cfg.BindAddress
	if addr == "0.0.0.0" || addr == "::" {
		addr = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(addr, fmt.Sprint(cfg.Port))
}

// cmdPanelHealth is the bounded listener check setup.sh runs after
// starting the updated panel: exit 0 only when /api/health answers.
func cmdPanelHealth(home string) error {
	if panelExited(home) {
		return errors.New("no panel is serving this home")
	}
	if panelHealthy(panelURL(home)) {
		fmt.Println("panel healthy")
		return nil
	}
	return errors.New("panel did not answer the health check")
}

// Update probes stay on the configured listener. The running version comes
// from the local control channel, never from the public HTTP response.
func panelHealthy(base string) bool {
	client := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Get(base + "/api/health")
	if err != nil {
		return false
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 257))
	var result struct{ OK bool }
	return err == nil && len(body) <= 256 && json.Unmarshal(body, &result) == nil && result.OK
}
