package app

import (
	"net/http"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/monitoring"
	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

type serverResourceSample struct {
	ID           int64    `json:"id"`
	DisplayName  string   `json:"display_name"`
	ServerType   string   `json:"server_type"`
	IconRevision int64    `json:"icon_revision"`
	State        string   `json:"state"`
	CPUPercent   *float64 `json:"cpu_percent"`
	RSSBytes     *int64   `json:"rss_bytes"`
}

type hostPerformanceSnapshot struct {
	Host    *monitoring.Sample     `json:"host"`
	Servers []serverResourceSample `json:"servers"`
	History []monitoring.Sample    `json:"history,omitempty"`
}

func processPID(ps *supervisor.PersistedState) int {
	if ps == nil {
		return 0
	}
	if ps.JavaPID > 0 {
		return ps.JavaPID
	}
	return ps.ScriptPID
}

func (a *App) collectHostSample(collector *monitoring.Collector) *monitoring.Sample {
	sample := &monitoring.Sample{CollectedAt: time.Now().UTC().Format(time.RFC3339)}
	sample.HostCPUPercent = collector.HostCPU()
	sample.CPUCores, sample.CPUTempCelsius = collector.CPUDetails()
	sample.HostMemTotal, sample.HostMemAvail = monitoring.HostMemory()
	sample.Load1 = monitoring.LoadAvg()
	sample.DiskTotal, sample.DiskFree = monitoring.DiskUsage(a.Home)
	return sample
}

func (a *App) hostPerformance() (*hostPerformanceSnapshot, error) {
	instances, err := a.Instances.List()
	if err != nil {
		return nil, err
	}
	collector := a.hostPerformanceCollector
	result := &hostPerformanceSnapshot{
		Host:    a.collectHostSample(collector),
		Servers: []serverResourceSample{},
	}
	for _, inst := range instances {
		state, ps := a.RunnerFor(inst.ID).State()
		if !runtimeOnline(state) {
			continue
		}
		row := serverResourceSample{
			ID: inst.ID, DisplayName: inst.DisplayName, ServerType: inst.ServerType,
			IconRevision: inst.IconRevision, State: state,
		}
		if pid := processPID(ps); pid > 0 {
			if rss := monitoring.ProcessRSS(pid); rss > 0 {
				row.RSSBytes = &rss
				cpu := collector.ProcessCPU(pid)
				row.CPUPercent = &cpu
			}
		}
		result.Servers = append(result.Servers, row)
	}
	return result, nil
}

func (a *App) handleHostPerformance(w http.ResponseWriter, r *http.Request) {
	snapshot, err := a.hostPerformance()
	if err == nil && r.URL.Query().Get("history") == "1" {
		snapshot.History, err = monitoring.HostHistory(a.DB, time.Now().Add(-time.Hour), 5000)
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}
