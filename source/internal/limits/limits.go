// Package limits models lax per-server CPU/RAM limits and idle auto-stop.
//
// Semantics (Phase 4, user-approved): CPU is Unrestricted, Priority
// (relative weight, bursts when idle capacity exists) or Hard (a core
// cap). RAM is Unrestricted, Target (squeeze/alert, never a kill by
// itself) or Hard (kill/fail at the cap). A visible host safety ceiling
// is shown next to the RAM control; going above it needs explicit
// confirmation, it is never a hidden clamp. Idle auto-stop is opt-in,
// off by default, and an unknown player count is never treated as zero.
package limits

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Settings struct {
	CPUMode      string  `json:"cpu_mode"` // unrestricted | priority | hard
	CPUPriority  int     `json:"cpu_priority"`
	CPUHardCores float64 `json:"cpu_hard_cores"`
	RAMMode      string  `json:"ram_mode"` // unrestricted | target | hard
	RAMMB        int64   `json:"ram_mb"`
	SwapMode     string  `json:"swap_mode"` // inherit | none | cap
	SwapMB       int64   `json:"swap_mb"`
	IdleEnabled  bool    `json:"idle_enabled"`
	IdleMinutes  int     `json:"idle_minutes"`
}

func Default() Settings {
	return Settings{CPUMode: "unrestricted", CPUPriority: 5, CPUHardCores: 2,
		RAMMode: "unrestricted", RAMMB: 4096, SwapMode: "inherit", IdleMinutes: 30}
}

// Normalize fills defaults for empty fields (older rows, partial JSON).
func (s Settings) Normalize() Settings {
	d := Default()
	if s.CPUMode == "" {
		s.CPUMode = d.CPUMode
	}
	if s.CPUPriority == 0 {
		s.CPUPriority = d.CPUPriority
	}
	if s.CPUHardCores == 0 {
		s.CPUHardCores = d.CPUHardCores
	}
	if s.RAMMode == "" {
		s.RAMMode = d.RAMMode
	}
	if s.RAMMB == 0 {
		s.RAMMB = d.RAMMB
	}
	if s.SwapMode == "" {
		s.SwapMode = d.SwapMode
	}
	if s.IdleMinutes == 0 {
		s.IdleMinutes = d.IdleMinutes
	}
	return s
}

// Active reports whether any CPU/RAM/swap enforcement is requested.
func (s Settings) Active() bool {
	s = s.Normalize()
	return s.CPUMode != "unrestricted" || s.RAMMode != "unrestricted" || s.SwapMode != "inherit"
}

type Validation struct {
	HostRAMBytes        int64
	HostCores           int
	XmxBytes            int64 // 0 when not a Java server / unknown
	SafetyCeilingBytes  int64
	ConfirmAboveCeiling bool
	IdleSupported       bool
}

// HeapOverheadBytes is the non-heap allowance a RAM limit must leave
// above -Xmx (metaspace, direct buffers, thread stacks, native code).
func HeapOverheadBytes(xmx int64) int64 {
	over := xmx / 4
	if over < 512<<20 {
		over = 512 << 20
	}
	return over
}

func (s Settings) Validate(v Validation) error {
	s = s.Normalize()
	// The stored/encoded value must be finite in every mode: NaN
	// comparisons are all false, so a range check alone accepts it.
	if math.IsNaN(s.CPUHardCores) || math.IsInf(s.CPUHardCores, 0) {
		return errors.New("hard CPU cap must be a finite number of cores")
	}
	switch s.CPUMode {
	case "unrestricted":
	case "priority":
		if s.CPUPriority < 1 || s.CPUPriority > 9 {
			return errors.New("CPU priority must be between 1 (lowest) and 9 (highest)")
		}
	case "hard":
		if s.CPUHardCores < 0.1 || s.CPUHardCores > 1024 {
			return errors.New("hard CPU cap must be at least 0.1 cores")
		}
		if v.HostCores > 0 && s.CPUHardCores > float64(v.HostCores) {
			return fmt.Errorf("hard CPU cap %.2g cores exceeds this host's %d cores", s.CPUHardCores, v.HostCores)
		}
	default:
		return fmt.Errorf("unknown CPU mode %q", s.CPUMode)
	}
	switch s.RAMMode {
	case "unrestricted":
	case "target", "hard":
		if s.RAMMB < 256 || s.RAMMB > 1<<20 {
			return errors.New("RAM limit must be between 256 MiB and 1 TiB")
		}
		if v.XmxBytes > 0 {
			need := v.XmxBytes + HeapOverheadBytes(v.XmxBytes)
			if s.RAMMB<<20 <= need {
				return fmt.Errorf("RAM %s limit %d MiB must exceed Java -Xmx (%d MiB) plus non-heap overhead; raise the limit to at least %d MiB or lower -Xmx",
					s.RAMMode, s.RAMMB, v.XmxBytes>>20, need>>20+1)
			}
		}
		if v.SafetyCeilingBytes > 0 && s.RAMMB<<20 > v.SafetyCeilingBytes && !v.ConfirmAboveCeiling {
			return fmt.Errorf("RAM limit %d MiB is above the visible safety ceiling of %d MiB; confirm to allow it", s.RAMMB, v.SafetyCeilingBytes>>20)
		}
	default:
		return fmt.Errorf("unknown RAM mode %q", s.RAMMode)
	}
	switch s.SwapMode {
	case "inherit", "none":
	case "cap":
		if s.SwapMB < 0 || s.SwapMB > 1<<20 {
			return errors.New("swap cap must be between 0 and 1 TiB")
		}
	default:
		return fmt.Errorf("unknown swap mode %q", s.SwapMode)
	}
	if s.IdleEnabled {
		if !v.IdleSupported {
			return errors.New("idle auto-stop is unsupported for this server type (player detection exists for Minecraft Java and Bedrock); the setting was not saved")
		}
		if s.IdleMinutes < 1 || s.IdleMinutes > 10080 {
			return errors.New("idle auto-stop delay must be between 1 minute and 7 days")
		}
	}
	return nil
}

// LinuxCPUWeight maps priority 1-9 to a systemd CPUWeight (default 100).
func LinuxCPUWeight(priority int) int {
	weights := []int{0, 10, 25, 50, 75, 100, 150, 250, 400, 700}
	if priority < 1 || priority > 9 {
		return 100
	}
	return weights[priority]
}

func (s Settings) swapBytes(hostDefaultMB int64) (int64, bool) {
	s = s.Normalize()
	switch s.SwapMode {
	case "none":
		return 0, true
	case "cap":
		return s.SwapMB << 20, true
	}
	// inherit: the configurable host default applies when RAM is limited.
	if s.RAMMode != "unrestricted" && hostDefaultMB >= 0 {
		return hostDefaultMB << 20, true
	}
	return 0, false
}

// LinuxProperties renders systemd properties for a fresh game scope.
// Only requested limits are set, so an unrestricted server is untouched.
func (s Settings) LinuxProperties(hostSwapDefaultMB int64) []string {
	s = s.Normalize()
	var props []string
	switch s.CPUMode {
	case "priority":
		props = append(props, fmt.Sprintf("CPUWeight=%d", LinuxCPUWeight(s.CPUPriority)))
	case "hard":
		props = append(props, fmt.Sprintf("CPUQuota=%d%%", int(math.Round(s.CPUHardCores*100))))
	}
	switch s.RAMMode {
	case "target":
		props = append(props, fmt.Sprintf("MemoryHigh=%d", s.RAMMB<<20))
	case "hard":
		props = append(props, fmt.Sprintf("MemoryMax=%d", s.RAMMB<<20))
	}
	if swap, ok := s.swapBytes(hostSwapDefaultMB); ok {
		props = append(props, fmt.Sprintf("MemorySwapMax=%d", swap))
	}
	return props
}

// LinuxLiveProperties renders properties for systemctl set-property on a
// running scope, including explicit resets so disabling a limit clears
// the effective value instead of leaving the old one in place.
func (s Settings) LinuxLiveProperties(hostSwapDefaultMB int64) []string {
	s = s.Normalize()
	props := []string{"CPUWeight=100", "CPUQuota=", "MemoryHigh=infinity", "MemoryMax=infinity", "MemorySwapMax=infinity"}
	return append(props, s.LinuxProperties(hostSwapDefaultMB)...)
}

// WindowsPlan is the Job Object translation. Weight is 1-9
// (JOB_OBJECT_CPU_RATE_CONTROL_WEIGHT_BASED); HardCapRate is the
// hard cap in hundredths of a percent of total CPU
// (JOB_OBJECT_CPU_RATE_CONTROL_HARD_CAP); JobMemoryLimit is the
// commit cap for RAM hard mode. RAM target has no Windows squeeze
// equivalent: it is a notification/alert only, labelled as such.
type WindowsPlan struct {
	Weight         int
	HardCapRate    uint32
	JobMemoryLimit uint64
	TargetAlertMB  int64
}

func (s Settings) WindowsPlan(hostCores int) WindowsPlan {
	s = s.Normalize()
	var p WindowsPlan
	switch s.CPUMode {
	case "priority":
		p.Weight = s.CPUPriority
	case "hard":
		if hostCores < 1 {
			hostCores = 1
		}
		rate := int(math.Round(s.CPUHardCores / float64(hostCores) * 10000))
		if rate < 1 {
			rate = 1
		}
		if rate > 10000 {
			rate = 10000
		}
		p.HardCapRate = uint32(rate)
	}
	switch s.RAMMode {
	case "hard":
		p.JobMemoryLimit = uint64(s.RAMMB) << 20
	case "target":
		p.TargetAlertMB = s.RAMMB
	}
	return p
}

// ----- storage -----------------------------------------------------------

func Get(db *sql.DB, instanceID int64) Settings {
	s := Default()
	var idle int
	err := db.QueryRow(`SELECT cpu_mode,cpu_priority,cpu_hard_cores,ram_mode,ram_mb,swap_mode,swap_mb,idle_enabled,idle_minutes
		FROM server_limits WHERE instance_id=?`, instanceID).Scan(
		&s.CPUMode, &s.CPUPriority, &s.CPUHardCores, &s.RAMMode, &s.RAMMB, &s.SwapMode, &s.SwapMB, &idle, &s.IdleMinutes)
	if err != nil {
		return s
	}
	s.IdleEnabled = idle != 0
	return s.Normalize()
}

func Save(db *sql.DB, instanceID int64, s Settings) error {
	s = s.Normalize()
	idle := 0
	if s.IdleEnabled {
		idle = 1
	}
	_, err := db.Exec(`INSERT INTO server_limits
		(instance_id,cpu_mode,cpu_priority,cpu_hard_cores,ram_mode,ram_mb,swap_mode,swap_mb,idle_enabled,idle_minutes,updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(instance_id) DO UPDATE SET cpu_mode=excluded.cpu_mode,cpu_priority=excluded.cpu_priority,
		cpu_hard_cores=excluded.cpu_hard_cores,ram_mode=excluded.ram_mode,ram_mb=excluded.ram_mb,
		swap_mode=excluded.swap_mode,swap_mb=excluded.swap_mb,idle_enabled=excluded.idle_enabled,
		idle_minutes=excluded.idle_minutes,updated_at=excluded.updated_at`,
		instanceID, s.CPUMode, s.CPUPriority, s.CPUHardCores, s.RAMMode, s.RAMMB, s.SwapMode, s.SwapMB, idle, s.IdleMinutes,
		time.Now().UTC().Format(time.RFC3339))
	return err
}

// ----- idle auto-stop ----------------------------------------------------

// IdleTracker decides when a server has been known-empty long enough.
// Unknown observations reset the known-zero span; they never count as
// zero, so a broken player query can never stop a populated server.
type IdleTracker struct {
	minutes   int
	zeroSince time.Time
	state     string // unknown | counting | players
	lastCount int
	known     bool
}

func NewIdleTracker(minutes int) *IdleTracker {
	if minutes < 1 {
		minutes = 1
	}
	return &IdleTracker{minutes: minutes, state: "unknown", lastCount: -1}
}

func (t *IdleTracker) SetMinutes(minutes int) {
	if minutes >= 1 {
		t.minutes = minutes
	}
}

// Observe records one player-state observation and reports whether the
// server should now stop.
func (t *IdleTracker) Observe(known bool, count int, now time.Time) bool {
	if !known {
		t.state = "unknown"
		t.known = false
		t.zeroSince = time.Time{}
		return false
	}
	t.known = true
	t.lastCount = count
	if count > 0 {
		t.state = "players"
		t.zeroSince = time.Time{}
		return false
	}
	t.state = "counting"
	if t.zeroSince.IsZero() {
		t.zeroSince = now
		return false
	}
	return now.Sub(t.zeroSince) >= time.Duration(t.minutes)*time.Minute
}

// Due rechecks, without mutating, whether the tracker is still in a
// known-zero span at least minutes long. The idle stop final guard
// uses it so a join or unknown observation after Observe returned
// true cancels the stop instead of being ignored.
func (t *IdleTracker) Due(now time.Time) bool {
	return t.known && t.lastCount == 0 && t.state == "counting" &&
		!t.zeroSince.IsZero() &&
		now.Sub(t.zeroSince) >= time.Duration(t.minutes)*time.Minute
}

// Join cancels any countdown immediately (log-observed join).
func (t *IdleTracker) Join() {
	t.state = "players"
	t.known = true
	if t.lastCount < 1 {
		t.lastCount = 1
	}
	t.zeroSince = time.Time{}
}

type IdleStatus struct {
	Enabled   bool   `json:"enabled"`
	Minutes   int    `json:"minutes,omitempty"`
	State     string `json:"state"`   // off | unknown | counting | players
	Players   int    `json:"players"` // -1 when unknown
	StopsAt   string `json:"stops_at,omitempty"`
	Supported bool   `json:"supported"`
}

func (t *IdleTracker) Status(now time.Time) IdleStatus {
	st := IdleStatus{Enabled: true, Minutes: t.minutes, State: t.state, Players: -1, Supported: true}
	if t.known {
		st.Players = t.lastCount
	}
	if t.state == "counting" && !t.zeroSince.IsZero() {
		st.StopsAt = t.zeroSince.Add(time.Duration(t.minutes) * time.Minute).UTC().Format(time.RFC3339)
	}
	return st
}

// ----- observability -----------------------------------------------------

// Status is the effective-limits observability snapshot persisted by the
// supervisor and shown in Configuration. Zero values mean "not measured"
// unless State says otherwise.
type Status struct {
	State                   string  `json:"state"` // pending | applied | failed | ignored-unsupported | restart-required | off
	Platform                string  `json:"platform,omitempty"`
	Note                    string  `json:"note,omitempty"`
	Unit                    string  `json:"unit,omitempty"`
	MemoryCurrentBytes      int64   `json:"memory_current_bytes,omitempty"`
	MemoryPeakBytes         int64   `json:"memory_peak_bytes,omitempty"`
	SwapCurrentBytes        int64   `json:"swap_current_bytes,omitempty"`
	CPUUsageUsec            int64   `json:"cpu_usage_usec,omitempty"`
	CPUThrottledCount       int64   `json:"cpu_throttled_count,omitempty"`
	CPUThrottledUsec        int64   `json:"cpu_throttled_usec,omitempty"`
	MemoryHighEvents        int64   `json:"memory_high_events,omitempty"`
	MemoryMaxEvents         int64   `json:"memory_max_events,omitempty"`
	MemoryOOMKills          int64   `json:"memory_oom_kills,omitempty"`
	CPUPressureSomeAvg10    float64 `json:"cpu_pressure_some_avg10,omitempty"`
	MemoryPressureSomeAvg10 float64 `json:"memory_pressure_some_avg10,omitempty"`
	MemoryPressureFullAvg10 float64 `json:"memory_pressure_full_avg10,omitempty"`
	TargetExceeded          bool    `json:"target_exceeded,omitempty"`
	UpdatedAt               string  `json:"updated_at,omitempty"`
}

func readIntFile(dir, name string) int64 {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return 0
	}
	n, _ := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
	return n
}

func parseKeyValues(data string) map[string]int64 {
	out := map[string]int64{}
	for _, line := range strings.Split(data, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok {
			continue
		}
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err == nil {
			out[k] = n
		}
	}
	return out
}

func pressureAvg10(data, kind string) float64 {
	for _, line := range strings.Split(data, "\n") {
		if !strings.HasPrefix(line, kind+" ") {
			continue
		}
		for _, field := range strings.Fields(line) {
			if strings.HasPrefix(field, "avg10=") {
				f, _ := strconv.ParseFloat(strings.TrimPrefix(field, "avg10="), 64)
				return f
			}
		}
	}
	return 0
}

// ParseCgroup reads cgroup v2 observability files from a game scope.
func ParseCgroup(dir string) (Status, error) {
	if _, err := os.Stat(filepath.Join(dir, "memory.current")); err != nil {
		return Status{}, err
	}
	st := Status{State: "applied", Platform: "linux-systemd-scope",
		MemoryCurrentBytes: readIntFile(dir, "memory.current"),
		MemoryPeakBytes:    readIntFile(dir, "memory.peak"),
		SwapCurrentBytes:   readIntFile(dir, "memory.swap.current")}
	if data, err := os.ReadFile(filepath.Join(dir, "cpu.stat")); err == nil {
		kv := parseKeyValues(string(data))
		st.CPUUsageUsec = kv["usage_usec"]
		st.CPUThrottledCount = kv["nr_throttled"]
		st.CPUThrottledUsec = kv["throttled_usec"]
	}
	if data, err := os.ReadFile(filepath.Join(dir, "memory.events")); err == nil {
		kv := parseKeyValues(string(data))
		st.MemoryHighEvents = kv["high"]
		st.MemoryMaxEvents = kv["max"]
		st.MemoryOOMKills = kv["oom_kill"]
	}
	if data, err := os.ReadFile(filepath.Join(dir, "cpu.pressure")); err == nil {
		st.CPUPressureSomeAvg10 = pressureAvg10(string(data), "some")
	}
	if data, err := os.ReadFile(filepath.Join(dir, "memory.pressure")); err == nil {
		st.MemoryPressureSomeAvg10 = pressureAvg10(string(data), "some")
		st.MemoryPressureFullAvg10 = pressureAvg10(string(data), "full")
	}
	return st, nil
}
