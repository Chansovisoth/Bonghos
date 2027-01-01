// Package monitoring collects host and game process metrics. Resident memory
// is reported separately from Java heap limits.
package monitoring

import (
	"database/sql"
	"sync"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/host"
)

// Sample is one metrics snapshot.
type Sample struct {
	CollectedAt    string    `json:"collected_at"`
	CPUPercent     float64   `json:"cpu_percent"`
	HostCPUPercent float64   `json:"host_cpu_percent"`
	RSSBytes       int64     `json:"rss_bytes"` // resident memory (NOT Java heap)
	HostMemTotal   int64     `json:"host_mem_total"`
	HostMemAvail   int64     `json:"host_mem_avail"`
	Load1          float64   `json:"load1"`
	DiskTotal      int64     `json:"disk_total"`
	DiskFree       int64     `json:"disk_free"`
	ServerDirBytes int64     `json:"server_dir_bytes"`
	BackupDirBytes int64     `json:"backup_dir_bytes"`
	OnlinePlayers  int       `json:"online_players"`
	UptimeSeconds  int64     `json:"uptime_seconds"`
	JavaPID        int       `json:"java_pid"`
	ProcessPID     int       `json:"process_pid,omitempty"`
	CPUTempCelsius *float64  `json:"cpu_temp_celsius,omitempty"`
	CPUCores       []CPUCore `json:"cpu_cores,omitempty"`
	JVMXmsBytes    int64     `json:"jvm_xms_bytes,omitempty"`
	JVMXmxBytes    int64     `json:"jvm_xmx_bytes,omitempty"`
}

// Collector tracks CPU tick deltas per PID between samples.
type Collector struct {
	mu           sync.Mutex
	hostSampleAt time.Time
	hostIdle     uint64
	hostTotal    uint64
	hostCPU      float64
	lastProc     map[int]processTicks
	nCPU         float64
	coreTicks    map[int]cpuTicks
	coreSampleAt time.Time
	cores        []CPUCore
}

func NewCollector() *Collector {
	return &Collector{lastProc: make(map[int]processTicks), nCPU: float64(numCPU())}
}

type processTicks struct {
	process uint64
	total   uint64
}

// ProcessCPU returns CPU percent of pid since the previous call.
//
// Both counters are unsigned and monotonic only while the same process keeps
// running. A restarted server reuses the collector with a fresh, smaller tick
// count, and an unguarded subtraction wraps to about 1.8e19 — a single poisoned
// sample that then skews every average and chart drawn from the metrics table.
// Anything that is not a sane forward delta returns zero instead.
func (c *Collector) ProcessCPU(pid int) float64 {
	if pid <= 0 {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sampleProcessCPU(pid, readProcTicks(pid), readTotalTicks())
}

func (c *Collector) sampleProcessCPU(pid int, procTicks, totTicks uint64) float64 {
	prev := c.lastProc[pid]
	c.lastProc[pid] = processTicks{process: procTicks, total: totTicks}
	if procTicks == 0 || totTicks == 0 || prev.process == 0 || prev.total == 0 {
		return 0
	}

	// Reset the baseline if a process or host counter goes backwards.
	if procTicks < prev.process || totTicks <= prev.total {
		return 0
	}

	dp := float64(procTicks - prev.process)
	dt := float64(totTicks - prev.total)
	pct := dp / dt * 100 * c.nCPU

	// A process cannot use more than every core. Small overshoots happen from
	// rounding across a sampling boundary, so clamp rather than discard, but
	// treat anything wildly out of range as a bad reading.
	max := 100 * c.nCPU
	switch {
	case pct < 0 || pct != pct: // negative, or NaN from a zero delta
		return 0
	case pct > max*2:
		return 0 // implausible: something reset underneath us
	case pct > max:
		return max
	}
	return pct
}

// ForgetProcess drops the cached tick baseline for a PID. The supervisor calls
// this when a server stops so the next start is measured from its own zero
// rather than against a dead process's counters.
func (c *Collector) ForgetProcess(pid int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if pid > 0 {
		delete(c.lastProc, pid)
	}
}

func readTotalTicks() uint64 {
	total, _ := readHostTicks()
	return total
}

// HostCPU reports utilization across all cores. Reuse recent measurements so
// sampling several servers at once does not reset the host baseline each time.
func (c *Collector) HostCPU() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if now.Sub(c.hostSampleAt) < time.Second {
		return c.hostCPU
	}
	total, idle := readHostTicks()
	if total == 0 {
		return c.hostCPU
	}
	if c.hostTotal > 0 && total > c.hostTotal && idle >= c.hostIdle {
		delta, idleDelta := total-c.hostTotal, idle-c.hostIdle
		if idleDelta <= delta {
			c.hostCPU = 100 * float64(delta-idleDelta) / float64(delta)
		}
	}
	c.hostTotal, c.hostIdle, c.hostSampleAt = total, idle, now
	return c.hostCPU
}

// ProcessRSS returns the resident set size of pid in bytes.

// HostMemory returns (totalBytes, availableBytes).

// LoadAvg returns the 1-minute load average.

// DiskUsage returns (total, free) bytes for the filesystem containing path.
func DiskUsage(path string) (int64, int64) {
	total, free, _ := host.Disk(path)
	return total, free
}

// StoreSample inserts a sample into the metrics table.
func StoreSample(db *sql.DB, instanceID int64, s *Sample) {
	db.Exec(`INSERT INTO metrics (collected_at, instance_id, cpu_percent, rss_bytes,
		host_mem_total, host_mem_avail, load1, disk_total, disk_free,
		server_dir_bytes, backup_dir_bytes, online_players, host_cpu_percent, cpu_temp_celsius, jvm_xms_bytes, jvm_xmx_bytes)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		s.CollectedAt, instanceID, s.CPUPercent, s.RSSBytes,
		s.HostMemTotal, s.HostMemAvail, s.Load1, s.DiskTotal, s.DiskFree,
		s.ServerDirBytes, s.BackupDirBytes, s.OnlinePlayers, s.HostCPUPercent, s.CPUTempCelsius, s.JVMXmsBytes, s.JVMXmxBytes)
}

// Prune removes samples older than retention.
func Prune(db *sql.DB, retention time.Duration) {
	cutoff := time.Now().UTC().Add(-retention).Format(time.RFC3339)
	db.Exec(`DELETE FROM metrics WHERE collected_at < ?`, cutoff)
}

// History returns recent samples (ascending time), capped.
func History(db *sql.DB, instanceID int64, since time.Time, limit int) ([]Sample, error) {
	rows, err := db.Query(`SELECT collected_at, cpu_percent, rss_bytes, host_mem_total,
		host_mem_avail, load1, disk_total, disk_free, server_dir_bytes,
		backup_dir_bytes, online_players, host_cpu_percent, cpu_temp_celsius, jvm_xms_bytes, jvm_xmx_bytes
		FROM metrics WHERE instance_id=? AND collected_at >= ? ORDER BY collected_at ASC LIMIT ?`,
		instanceID, since.UTC().Format(time.RFC3339), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Sample{}
	for rows.Next() {
		var s Sample
		if err := rows.Scan(&s.CollectedAt, &s.CPUPercent, &s.RSSBytes, &s.HostMemTotal,
			&s.HostMemAvail, &s.Load1, &s.DiskTotal, &s.DiskFree,
			&s.ServerDirBytes, &s.BackupDirBytes, &s.OnlinePlayers, &s.HostCPUPercent, &s.CPUTempCelsius, &s.JVMXmsBytes, &s.JVMXmxBytes); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// HostHistory uses independent host samples and fills the earlier part of the
// window with one whole-host observation per timestamp from the old series.
func HostHistory(db *sql.DB, since time.Time, limit int) ([]Sample, error) {
	rows, err := db.Query(`WITH first_host AS (
		SELECT MIN(collected_at) AS at FROM metrics WHERE instance_id=0
	), samples AS (
		SELECT MIN(id) AS id FROM metrics CROSS JOIN first_host
		WHERE collected_at>=? AND (instance_id=0 OR first_host.at IS NULL OR collected_at<first_host.at)
		GROUP BY collected_at ORDER BY collected_at LIMIT ?
	)
	SELECT m.collected_at,m.host_cpu_percent,m.cpu_temp_celsius,m.host_mem_total,
		m.host_mem_avail,m.load1,m.disk_total,m.disk_free
	FROM samples JOIN metrics m ON m.id=samples.id ORDER BY m.collected_at`,
		since.UTC().Format(time.RFC3339), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	history := []Sample{}
	for rows.Next() {
		var sample Sample
		if err = rows.Scan(&sample.CollectedAt, &sample.HostCPUPercent, &sample.CPUTempCelsius,
			&sample.HostMemTotal, &sample.HostMemAvail, &sample.Load1, &sample.DiskTotal, &sample.DiskFree); err != nil {
			return nil, err
		}
		history = append(history, sample)
	}
	return history, rows.Err()
}
