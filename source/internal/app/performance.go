package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/host"
	"github.com/Chansovisoth/Bonghos/internal/monitoring"
)

type performanceState struct {
	storageMu  sync.Mutex
	storage    map[string]any
	storageAt  time.Time
	internetMu sync.Mutex
	internet   map[string]any
	internetAt time.Time
	results    []bool
	speedMu    sync.Mutex
}

// dirSizes counts files under the panel home once without following symlinks or crossing mounts.
func dirSizes(ctx context.Context, root string) (map[string]int64, error) {
	sizes := map[string]int64{}
	rootInfo, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	rootDevice, _, err := host.Identity(root, rootInfo)
	if err != nil {
		return nil, errors.New("filesystem identity unavailable")
	}
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			return walkErr
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if device, _, err := host.Identity(path, info); entry.IsDir() && (err != nil || device != rootDevice) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		top, _, _ := strings.Cut(rel, string(filepath.Separator))
		sizes["total"] += info.Size()
		switch top {
		case config.DirServers:
			sizes["servers"] += info.Size()
		case config.DirBackups:
			sizes["backups"] += info.Size()
		case config.DirSystem:
			sizes["system"] += info.Size()
		}
		return nil
	})
	return sizes, err
}
func (a *App) handlePerformanceStorage(w http.ResponseWriter, r *http.Request) {
	a.performance.storageMu.Lock()
	defer a.performance.storageMu.Unlock()
	if a.performance.storage != nil && time.Since(a.performance.storageAt) < time.Minute {
		writeJSON(w, 200, a.performance.storage)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	sizes, err := dirSizes(ctx, a.Home)
	if err != nil {
		writeErr(w, 500, fmt.Errorf("could not calculate Bonghos storage: %w", err))
		return
	}
	total, free := monitoring.DiskUsage(a.Home)
	data := map[string]any{"collected_at": time.Now().UTC().Format(time.RFC3339), "disk_total": total, "disk_free": free, "bonghos_dir_bytes": sizes["total"], "server_dir_bytes": sizes["servers"], "backup_dir_bytes": sizes["backups"], "system_dir_bytes": sizes["system"]}
	a.performance.storage, a.performance.storageAt = data, time.Now()
	writeJSON(w, 200, data)
}

type internetTarget struct {
	Name      string  `json:"name"`
	Reachable bool    `json:"reachable"`
	LatencyMS float64 `json:"latency_ms"`
	Error     string  `json:"error,omitempty"`
}

func (a *App) handlePerformanceInternet(w http.ResponseWriter, r *http.Request) {
	if !isReadMethod(r) && r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	a.performance.internetMu.Lock()
	defer a.performance.internetMu.Unlock()
	if a.performance.internet != nil && time.Since(a.performance.internetAt) < 15*time.Second && r.Method != http.MethodPost {
		writeJSON(w, 200, a.performance.internet)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	tcp := []internetTarget{}
	for _, target := range []struct{ name, addr string }{{"Cloudflare", "1.1.1.1:443"}, {"Google", "8.8.8.8:443"}} {
		start := time.Now()
		d := net.Dialer{Timeout: 2 * time.Second}
		conn, err := d.DialContext(ctx, "tcp", target.addr)
		t := internetTarget{Name: target.name, Reachable: err == nil}
		if err == nil {
			t.LatencyMS = float64(time.Since(start).Microseconds()) / 1000
			conn.Close()
		} else {
			t.Error = "unreachable"
		}
		tcp = append(tcp, t)
	}
	dnsStart := time.Now()
	_, dnsErr := net.DefaultResolver.LookupHost(ctx, "cloudflare.com")
	dnsMS := float64(time.Since(dnsStart).Microseconds()) / 1000
	httpsTargets := []internetTarget{}
	client := http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, target := range []struct{ name, url string }{{"Cloudflare", "https://www.cloudflare.com/cdn-cgi/trace"}, {"Google", "https://www.google.com/generate_204"}} {
		start := time.Now()
		req, _ := http.NewRequestWithContext(ctx, "GET", target.url, nil)
		res, err := client.Do(req)
		t := internetTarget{Name: target.name}
		if err == nil {
			io.Copy(io.Discard, io.LimitReader(res.Body, 8192))
			res.Body.Close()
			t.Reachable = res.StatusCode >= 200 && res.StatusCode < 400
			t.LatencyMS = float64(time.Since(start).Microseconds()) / 1000
		}
		if !t.Reachable {
			t.Error = "unreachable"
		}
		httpsTargets = append(httpsTargets, t)
	}
	aggregate := func(ts []internetTarget) (int, float64) {
		n := 0
		var sum float64
		for _, t := range ts {
			if t.Reachable {
				n++
				sum += t.LatencyMS
			}
		}
		if n > 0 {
			sum /= float64(n)
		}
		return n, sum
	}
	cn, cm := aggregate(tcp)
	hn, hm := aggregate(httpsTargets)
	online := cn > 0
	a.performance.results = append(a.performance.results, online)
	if len(a.performance.results) > 10 {
		a.performance.results = a.performance.results[len(a.performance.results)-10:]
	}
	success := 0
	failures := 0
	for _, ok := range a.performance.results {
		if ok {
			success++
		}
	}
	for i := len(a.performance.results) - 1; i >= 0 && !a.performance.results[i]; i-- {
		failures++
	}
	status := "online"
	if !online {
		status = "offline"
	}
	now := time.Now()
	data := map[string]any{"collected_at": now.UTC().Format(time.RFC3339Nano), "diagnostics_collected_at": now.UTC().Format(time.RFC3339Nano), "status": status, "connection_latency_ms": cm, "connection_successful_targets": cn, "connection_total_targets": len(tcp), "connection_targets": tcp, "dns_ok": dnsErr == nil, "dns_ms": dnsMS, "latency_ms": hm, "successful_targets": hn, "total_targets": len(httpsTargets), "targets": httpsTargets, "consecutive_failures": failures, "reliability_successful": success, "reliability_total": len(a.performance.results)}
	if r.Context().Err() != nil {
		return
	}
	a.performance.internet, a.performance.internetAt = data, now
	writeJSON(w, 200, data)
}
func (a *App) handlePerformanceSpeedTest(w http.ResponseWriter, r *http.Request) {
	if !a.performance.speedMu.TryLock() {
		writeErr(w, 409, errors.New("a speed test is already running"))
		return
	}
	defer a.performance.speedMu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	client := http.Client{Timeout: 40 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	start := time.Now()
	req, _ := http.NewRequestWithContext(ctx, "GET", "https://speed.cloudflare.com/__down?bytes=10000000", nil)
	res, err := client.Do(req)
	if err != nil {
		writeErr(w, 502, errors.New("download test failed"))
		return
	}
	latency := time.Since(start)
	if res.StatusCode != 200 {
		res.Body.Close()
		writeErr(w, 502, errors.New("download test unavailable"))
		return
	}
	down, err := io.Copy(io.Discard, io.LimitReader(res.Body, 10000001))
	res.Body.Close()
	downTime := time.Since(start)
	if err != nil || down != 10000000 {
		writeErr(w, 502, errors.New("download test incomplete"))
		return
	}
	payload := make([]byte, 4000000)
	req, _ = http.NewRequestWithContext(ctx, "POST", "https://speed.cloudflare.com/__up", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/octet-stream")
	upStart := time.Now()
	res, err = client.Do(req)
	if err != nil {
		writeErr(w, 502, errors.New("upload test failed"))
		return
	}
	io.Copy(io.Discard, io.LimitReader(res.Body, 8192))
	res.Body.Close()
	upTime := time.Since(upStart)
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		writeErr(w, 502, errors.New("upload test unavailable"))
		return
	}
	writeJSON(w, 200, map[string]any{"tested_at": time.Now().UTC().Format(time.RFC3339), "provider": "Cloudflare", "latency_ms": float64(latency.Microseconds()) / 1000, "download_mbps": float64(down) * 8 / downTime.Seconds() / 1e6, "upload_mbps": float64(len(payload)) * 8 / upTime.Seconds() / 1e6, "download_bytes": down, "upload_bytes": len(payload), "duration_ms": time.Since(start).Milliseconds()})
}
