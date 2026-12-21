package main

import (
	"encoding/json"
	"io"
	"net/http"
	"time"
)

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
