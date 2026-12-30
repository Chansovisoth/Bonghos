// Package config handles BONGHOS_HOME resolution, directory layout and the
// bonghos.toml configuration file.
package config

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/Chansovisoth/Bonghos/internal/host"
)

// Well-known relative paths inside BONGHOS_HOME. All internal storage uses
// these relative paths so the runtime directory remains portable.
const (
	DirServers = "servers"
	DirBackups = "backups"
	DirSystem  = "system"
	DirBin     = "system/bin"
	DirWeb     = "system/web"
	DirConfig  = "system/config"
	DirData    = "system/data"
	DirLogs    = "system/logs"
	DirOpLogs  = "system/logs/operations"
	DirRuntime = "system/runtime"
	DirTemp    = "system/temp"
	DirUploads = "system/temp/uploads"
	DirStaging = "system/temp/staging"

	ServerUpdateJournal = ".update.json"
	FileConfig          = "system/config/bonghos.toml"
	FileSecretKey       = "system/config/secret.key"
	FileDatabase        = "system/data/bonghos.db"
	FileLog             = "system/logs/bonghos.log"
	FileAuditLog        = "system/logs/audit.log"
	FileActive          = "system/runtime/active-instance.json"
	FileSupState        = "system/runtime/supervisor-state.json"
	FileOpLock          = "system/runtime/operation.lock"
	FileSupSocket       = "system/runtime/supervisor.sock"

	ServersJavaModded      = "servers/minecraft-java/modded"
	ServersJavaVanilla     = "servers/minecraft-java/vanilla"
	ServersTerrariaVanilla = "servers/terraria/vanilla"
	BackupsJavaModded      = "backups/minecraft-java/modded"
)

// ServerRuntimePath returns the private path for a runtime artifact.
func ServerRuntimePath(home string, id int64, suffix string) string {
	return filepath.Join(home, DirRuntime, strconv.FormatInt(id, 10)+suffix)
}

// SupervisorSocket retains the legacy socket path for upgrade compatibility.
func SupervisorSocket(home string, id int64) string {
	if id == 0 {
		return filepath.Join(home, FileSupSocket)
	}
	return ServerRuntimePath(home, id, ".sock")
}

// SupervisorState retains the legacy state path for upgrade compatibility.
func SupervisorState(home string, id int64) string {
	if id == 0 {
		return filepath.Join(home, FileSupState)
	}
	return ServerRuntimePath(home, id, ".json")
}

// ResolveHome resolves the Bonghos runtime root in priority order:
// 1. explicit --home flag value, 2. BONGHOS_HOME env, 3. ~/bonghos.
func ResolveHome(flagValue string) (string, error) {
	if flagValue != "" {
		return absClean(flagValue)
	}
	if env := os.Getenv("BONGHOS_HOME"); env != "" {
		return absClean(env)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot determine user home directory: %w", err)
	}
	return filepath.Join(home, "bonghos"), nil
}

func absClean(p string) (string, error) {
	if strings.HasPrefix(p, "~") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		p = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(p, "~"), "/"))
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

// Layout returns all directories that must exist inside the runtime root.
func Layout() []string {
	return []string{
		DirServers, ServersJavaModded, ServersJavaVanilla, ServersTerrariaVanilla,
		"servers/minecraft-bedrock/vanilla",
		DirBackups, BackupsJavaModded, "backups/minecraft-java/vanilla",
		"backups/minecraft-bedrock/vanilla",
		DirSystem, DirBin, DirWeb, DirConfig, DirData, DirLogs, DirOpLogs,
		DirRuntime, DirTemp, DirUploads, DirStaging,
	}
}

// InitHome creates the portable runtime directory structure.
func InitHome(home string) error {
	for _, d := range Layout() {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			return fmt.Errorf("creating %s: %w", d, err)
		}
	}
	serviceSID := host.ServiceAccess(home)
	private := []string{DirConfig, DirData, DirRuntime}
	if runtime.GOOS == "windows" {
		private = []string{DirSystem, DirServers, DirConfig, DirData, DirRuntime, DirTemp}
		// Tighten the home root too, unless the user pointed Bonghos at
		// their profile or a drive root, where rewriting the ACL would
		// affect far more than Bonghos.
		if userHome, err := os.UserHomeDir(); err != nil ||
			(!strings.EqualFold(filepath.Clean(home), filepath.Clean(userHome)) &&
				filepath.Clean(home) != filepath.VolumeName(home)+`\`) {
			if err := host.PrivateDir(home, serviceSID); err != nil {
				return err
			}
		}
	}
	for _, d := range private {
		if err := host.PrivateDir(filepath.Join(home, d), serviceSID); err != nil {
			return err
		}
	}
	// Restrict the managed parent so legacy archives retain their metadata
	// and locations while being protected from other local accounts.
	backups := filepath.Join(home, DirBackups)
	info, err := os.Lstat(backups)
	if err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		return host.PrivateDir(backups, serviceSID)
	}
	if info.IsDir() && info.Mode().Perm() != 0o700 {
		return os.Chmod(backups, 0o700)
	}
	return nil
}

// Config models system/config/bonghos.toml. A deliberately small hand-rolled
// TOML subset (key = value, [section]) keeps runtime dependencies at zero.
type Config struct {
	LANBindAddress       string
	LANTrustedSubnet     netip.Prefix
	BindAddress          string
	Port                 int
	WebMonitorOnly       bool
	PublicOrigin         string
	TrustedProxies       string
	ClientIPHeader       string
	AllowInsecureHTTPURL bool
	TrustedDownloadHosts []string
	MaxUploadBytes       int64
	MaxArchiveBytes      int64
	MaxArchiveFiles      int64
	GracefulStopSeconds  int
	MetricsIntervalSec   int
	MetricsRetentionDays int
	SessionHours         int
	SessionIdleMinutes   int
	FreeSpaceReserveMB   int64
	LogLevel             string
	UpdateChannel        string
	// Admission (Phase 1): starting a server warns when the summed
	// estimate of running + starting servers passes WarnPercent of host
	// RAM and requires explicit confirmation past ConfirmPercent.
	// Native presets (MiB) estimate non-Java servers, which have no Xmx.
	AdmissionWarnPercent    int
	AdmissionConfirmPercent int
	AdmissionBedrockMB      int64
	AdmissionTerrariaMB     int64
	AdmissionHytaleMB       int64
	AdmissionModdedMB       int64
	// Limits (Phase 4): the visible RAM safety ceiling as a percent of
	// host RAM (above it needs explicit confirmation, never a hidden
	// clamp) and the host-default swap allowance (MiB, -1 = host
	// default/unlimited) applied to RAM-limited servers that inherit.
	LimitsSafetyCeilingPercent int
	LimitsSwapDefaultMB        int64
}

func Default() *Config {
	return &Config{
		BindAddress:                "127.0.0.1",
		Port:                       8080,
		AllowInsecureHTTPURL:       false,
		MaxUploadBytes:             32 << 30,
		MaxArchiveBytes:            64 << 30,
		MaxArchiveFiles:            1000000,
		GracefulStopSeconds:        120,
		MetricsIntervalSec:         10,
		MetricsRetentionDays:       14,
		SessionHours:               72,
		FreeSpaceReserveMB:         1024,
		LogLevel:                   "info",
		AdmissionWarnPercent:       85,
		AdmissionConfirmPercent:    100,
		AdmissionBedrockMB:         1536,
		AdmissionTerrariaMB:        1024,
		AdmissionHytaleMB:          4096,
		AdmissionModdedMB:          4096,
		LimitsSafetyCeilingPercent: 90,
		LimitsSwapDefaultMB:        -1,
	}
}

// Load reads bonghos.toml under home, applying defaults for missing keys.
func Load(home string) (*Config, error) {
	c := Default()
	path := filepath.Join(home, FileConfig)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	monitorConfigured := false
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "[") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"`)
		switch k {
		case "backup_directory":
			if v != "" {
				return nil, errors.New("legacy backup_directory is configured; use the previous version to move backups to BONGHOS_HOME/backups before upgrading")
			}
		case "bind_address":
			c.BindAddress = v
		case "lan_bind_address":
			c.LANBindAddress = v
		case "lan_trusted_subnet":
			c.LANTrustedSubnet = netip.Prefix{}
			if v != "" {
				prefix, err := netip.ParsePrefix(v)
				if err != nil || !prefix.Addr().Is4() || prefix != prefix.Masked() {
					return nil, errors.New("lan_trusted_subnet must be an IPv4 network in CIDR notation")
				}
				c.LANTrustedSubnet = prefix
			}
		case "port":
			c.Port = atoi(v, c.Port)
		case "public_origin":
			c.PublicOrigin = v
		case "trusted_proxies":
			c.TrustedProxies = v
		case "client_ip_header":
			c.ClientIPHeader = v
		case "web_monitor_only":
			if monitorConfigured || (v != "true" && v != "false") {
				return nil, errors.New("web_monitor_only must be specified once as true or false")
			}
			monitorConfigured = true
			c.WebMonitorOnly = v == "true"
		case "allow_insecure_http_url":
			c.AllowInsecureHTTPURL = v == "true"
		case "trusted_download_hosts":
			v = strings.Trim(v, "[]")
			for _, h := range strings.Split(v, ",") {
				h = strings.Trim(strings.TrimSpace(h), `"`)
				if h != "" {
					c.TrustedDownloadHosts = append(c.TrustedDownloadHosts, h)
				}
			}
		case "max_upload_bytes":
			c.MaxUploadBytes = atoi64(v, c.MaxUploadBytes)
		case "max_archive_bytes":
			c.MaxArchiveBytes = atoi64(v, c.MaxArchiveBytes)
		case "max_archive_files":
			c.MaxArchiveFiles = atoi64(v, c.MaxArchiveFiles)
		case "graceful_stop_seconds":
			c.GracefulStopSeconds = atoi(v, c.GracefulStopSeconds)
		case "metrics_interval_seconds":
			c.MetricsIntervalSec = atoi(v, c.MetricsIntervalSec)
		case "metrics_retention_days":
			c.MetricsRetentionDays = atoi(v, c.MetricsRetentionDays)
		case "session_idle_minutes":
			c.SessionIdleMinutes = atoi(v, -1)
			if c.SessionIdleMinutes < 0 || c.SessionIdleMinutes > 525600 {
				return nil, errors.New("session_idle_minutes must be between 0 and 525600")
			}
		case "session_hours":
			c.SessionHours = atoi(v, c.SessionHours)
		case "free_space_reserve_mb":
			c.FreeSpaceReserveMB = atoi64(v, -1)
			if c.FreeSpaceReserveMB < 0 || c.FreeSpaceReserveMB > (1<<63-1)>>20 {
				return nil, errors.New("free_space_reserve_mb is out of range")
			}
		case "log_level":
			c.LogLevel = v
		case "admission_warn_percent":
			c.AdmissionWarnPercent = atoi(v, -1)
		case "admission_confirm_percent":
			c.AdmissionConfirmPercent = atoi(v, -1)
		case "admission_bedrock_mb":
			c.AdmissionBedrockMB = atoi64(v, -1)
		case "admission_terraria_mb":
			c.AdmissionTerrariaMB = atoi64(v, -1)
		case "admission_hytale_mb":
			c.AdmissionHytaleMB = atoi64(v, -1)
		case "admission_modded_mb":
			c.AdmissionModdedMB = atoi64(v, -1)
		case "limits_safety_ceiling_percent":
			c.LimitsSafetyCeilingPercent = atoi(v, -1)
		case "limits_swap_default_mb":
			c.LimitsSwapDefaultMB = atoi64(v, -2)
		case "update_channel":
			if v != "stable" && v != "prerelease" {
				return nil, errors.New("update_channel must be \"stable\" or \"prerelease\"")
			}
			c.UpdateChannel = v
		}
	}
	if err := c.ValidateAdmission(); err != nil {
		return nil, err
	}
	if err := c.ValidateLimits(); err != nil {
		return nil, err
	}
	lanIP, _ := netip.ParseAddr(c.LANBindAddress)
	if c.LANBindAddress != "" {
		if !lanIP.Is4() || !lanIP.IsPrivate() {
			return nil, errors.New("lan_bind_address must be a private IPv4 address")
		}
	}
	if subnet := c.LANTrustedSubnet; subnet.IsValid() {
		private := false
		for _, block := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"} {
			network := netip.MustParsePrefix(block)
			if network.Bits() <= subnet.Bits() && network.Contains(subnet.Addr()) {
				private = true
				break
			}
		}
		if !private || !subnet.Contains(lanIP) {
			return nil, errors.New("lan_trusted_subnet must be private and contain lan_bind_address")
		}
	}
	return c, c.ValidateProxy()
}

// ValidateAdmission checks the admission thresholds and native presets.
func (c *Config) ValidateAdmission() error {
	if c.AdmissionWarnPercent < 1 || c.AdmissionWarnPercent > 1000 ||
		c.AdmissionConfirmPercent < c.AdmissionWarnPercent || c.AdmissionConfirmPercent > 1000 {
		return errors.New("admission_warn_percent must be 1-1000 and admission_confirm_percent at least the warn percent")
	}
	for _, mb := range []int64{c.AdmissionBedrockMB, c.AdmissionTerrariaMB, c.AdmissionHytaleMB, c.AdmissionModdedMB} {
		if mb < 64 || mb > 1<<20 {
			return errors.New("admission native presets must be 64-1048576 MiB")
		}
	}
	return nil
}

// ValidateLimits checks the Phase 4 host limit settings.
func (c *Config) ValidateLimits() error {
	if c.LimitsSafetyCeilingPercent < 10 || c.LimitsSafetyCeilingPercent > 200 {
		return errors.New("limits_safety_ceiling_percent must be between 10 and 200")
	}
	if c.LimitsSwapDefaultMB < -1 || c.LimitsSwapDefaultMB > 1<<20 {
		return errors.New("limits_swap_default_mb must be -1 (host default) or 0-1048576 MiB")
	}
	return nil
}

// SafetyCeilingBytes is the visible RAM ceiling for a host of hostBytes.
func (c *Config) SafetyCeilingBytes(hostBytes int64) int64 {
	if hostBytes <= 0 {
		return 0
	}
	return hostBytes * int64(c.LimitsSafetyCeilingPercent) / 100
}

// Save writes bonghos.toml atomically.
func Save(home string, c *Config) error {
	if err := c.ValidateProxy(); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("# Bonghos configuration\n\n[web]\n")
	fmt.Fprintf(&b, "bind_address = %q\n", c.BindAddress)
	if c.LANBindAddress != "" {
		fmt.Fprintf(&b, "lan_bind_address = %q\n", c.LANBindAddress)
	}
	if c.LANTrustedSubnet.IsValid() {
		fmt.Fprintf(&b, "lan_trusted_subnet = %q\n", c.LANTrustedSubnet)
	}
	fmt.Fprintf(&b, "port = %d\n", c.Port)
	fmt.Fprintf(&b, "public_origin = %q\ntrusted_proxies = %q\nclient_ip_header = %q\n", c.PublicOrigin, c.TrustedProxies, c.ClientIPHeader)
	fmt.Fprintf(&b, "web_monitor_only = %t\n", c.WebMonitorOnly)
	fmt.Fprintf(&b, "session_idle_minutes = %d\n", c.SessionIdleMinutes)
	fmt.Fprintf(&b, "session_hours = %d\n\n", c.SessionHours)
	b.WriteString("[downloads]\n")
	fmt.Fprintf(&b, "allow_insecure_http_url = %t\n", c.AllowInsecureHTTPURL)
	hosts := make([]string, len(c.TrustedDownloadHosts))
	for i, h := range c.TrustedDownloadHosts {
		hosts[i] = strconv.Quote(h)
	}
	fmt.Fprintf(&b, "trusted_download_hosts = [%s]\n", strings.Join(hosts, ", "))
	fmt.Fprintf(&b, "max_upload_bytes = %d\n", c.MaxUploadBytes)
	fmt.Fprintf(&b, "max_archive_bytes = %d\n", c.MaxArchiveBytes)
	fmt.Fprintf(&b, "max_archive_files = %d\n\n", c.MaxArchiveFiles)
	b.WriteString("[runtime]\n")
	fmt.Fprintf(&b, "graceful_stop_seconds = %d\n", c.GracefulStopSeconds)
	fmt.Fprintf(&b, "free_space_reserve_mb = %d\n\n", c.FreeSpaceReserveMB)
	b.WriteString("[monitoring]\n")
	fmt.Fprintf(&b, "metrics_interval_seconds = %d\n", c.MetricsIntervalSec)
	fmt.Fprintf(&b, "metrics_retention_days = %d\n\n", c.MetricsRetentionDays)
	if c.UpdateChannel != "" {
		fmt.Fprintf(&b, "[updates]\nupdate_channel = %q\n\n", c.UpdateChannel)
	}
	b.WriteString("[admission]\n")
	fmt.Fprintf(&b, "admission_warn_percent = %d\n", c.AdmissionWarnPercent)
	fmt.Fprintf(&b, "admission_confirm_percent = %d\n", c.AdmissionConfirmPercent)
	fmt.Fprintf(&b, "admission_bedrock_mb = %d\n", c.AdmissionBedrockMB)
	fmt.Fprintf(&b, "admission_terraria_mb = %d\n", c.AdmissionTerrariaMB)
	fmt.Fprintf(&b, "admission_hytale_mb = %d\n", c.AdmissionHytaleMB)
	fmt.Fprintf(&b, "admission_modded_mb = %d\n\n", c.AdmissionModdedMB)
	b.WriteString("[limits]\n")
	fmt.Fprintf(&b, "limits_safety_ceiling_percent = %d\n", c.LimitsSafetyCeilingPercent)
	fmt.Fprintf(&b, "limits_swap_default_mb = %d\n\n", c.LimitsSwapDefaultMB)
	b.WriteString("[logging]\n")
	fmt.Fprintf(&b, "log_level = %q\n", c.LogLevel)
	return AtomicWrite(filepath.Join(home, FileConfig), []byte(b.String()), 0o600)
}

// AtomicWrite writes data to path via a same-directory temp file and rename.
func AtomicWrite(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".bonghos-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func atoi(s string, def int) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return def
}

func atoi64(s string, def int64) int64 {
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return n
	}
	return def
}
