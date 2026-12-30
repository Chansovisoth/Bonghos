package limits

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestValidateModesAndHeap(t *testing.T) {
	v := Validation{HostRAMBytes: 16 << 30, HostCores: 8, XmxBytes: 4 << 30, SafetyCeilingBytes: 14 << 30, IdleSupported: true}
	if err := Default().Validate(v); err != nil {
		t.Fatal(err)
	}
	bad := Default()
	bad.CPUMode = "priority"
	bad.CPUPriority = 10
	if err := bad.Validate(v); err == nil {
		t.Fatal("priority 10 accepted")
	}
	bad = Default()
	bad.CPUMode = "hard"
	bad.CPUHardCores = 9
	if err := bad.Validate(v); err == nil {
		t.Fatal("hard cores > host accepted")
	}
	bad = Default()
	bad.RAMMode = "hard"
	bad.RAMMB = 4096
	if err := bad.Validate(v); err == nil || !strings.Contains(err.Error(), "Xmx") {
		t.Fatalf("heap cross-check: %v", err)
	}
	ok := Default()
	ok.RAMMode = "target"
	ok.RAMMB = 6144
	if err := ok.Validate(v); err != nil {
		t.Fatal(err)
	}
	over := Default()
	over.RAMMode = "hard"
	over.RAMMB = 15360
	if err := over.Validate(v); err == nil || !strings.Contains(err.Error(), "safety ceiling") {
		t.Fatalf("ceiling: %v", err)
	}
	v.ConfirmAboveCeiling = true
	if err := over.Validate(v); err != nil {
		t.Fatal(err)
	}
	idle := Default()
	idle.IdleEnabled = true
	idle.IdleMinutes = 15
	v.IdleSupported = false
	if err := idle.Validate(v); err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("idle unsupported: %v", err)
	}
}

func TestLinuxPropertiesAndClearing(t *testing.T) {
	s := Default()
	s.CPUMode = "priority"
	s.CPUPriority = 2
	s.RAMMode = "target"
	s.RAMMB = 6144
	props := strings.Join(s.LinuxProperties(-1), " ")
	if !strings.Contains(props, "CPUWeight=25") || !strings.Contains(props, "MemoryHigh=6442450944") || strings.Contains(props, "MemoryMax=") {
		t.Fatal(props)
	}
	s.CPUMode = "hard"
	s.CPUHardCores = 1.5
	s.RAMMode = "hard"
	s.SwapMode = "none"
	props = strings.Join(s.LinuxProperties(-1), " ")
	for _, want := range []string{"CPUQuota=150%", "MemoryMax=6442450944", "MemorySwapMax=0"} {
		if !strings.Contains(props, want) {
			t.Fatalf("%s missing in %s", want, props)
		}
	}
	clear := strings.Join(Default().LinuxLiveProperties(-1), " ")
	for _, want := range []string{"CPUWeight=100", "CPUQuota=", "MemoryHigh=infinity", "MemoryMax=infinity", "MemorySwapMax=infinity"} {
		if !strings.Contains(clear, want) {
			t.Fatalf("clear %s missing in %s", want, clear)
		}
	}
	// Host swap default applies only when RAM limited and swap inherits.
	s.SwapMode = "inherit"
	if p := strings.Join(s.LinuxProperties(1024), " "); !strings.Contains(p, "MemorySwapMax=1073741824") {
		t.Fatal(p)
	}
}

func TestWindowsPlan(t *testing.T) {
	s := Default()
	s.CPUMode = "priority"
	s.CPUPriority = 8
	s.RAMMode = "target"
	s.RAMMB = 6144
	p := s.WindowsPlan(8)
	if p.Weight != 8 || p.JobMemoryLimit != 0 || p.TargetAlertMB != 6144 {
		t.Fatalf("%+v", p)
	}
	s.CPUMode = "hard"
	s.CPUHardCores = 2
	s.RAMMode = "hard"
	p = s.WindowsPlan(8)
	if p.HardCapRate != 2500 || p.JobMemoryLimit != 6144<<20 {
		t.Fatalf("%+v", p)
	}
}

func TestIdleUnknownNeverStopsAndJoinCancels(t *testing.T) {
	now := time.Unix(1000, 0)
	tr := NewIdleTracker(10)
	if tr.Observe(false, 0, now) {
		t.Fatal("unknown stopped")
	}
	if tr.Observe(true, 0, now) {
		t.Fatal("immediate stop")
	}
	if tr.Observe(false, 0, now.Add(9*time.Minute)) {
		t.Fatal("unknown stopped")
	}
	// Unknown resets the known-zero span: 10 more known-zero minutes needed.
	if tr.Observe(true, 0, now.Add(10*time.Minute)) {
		t.Fatal("unknown counted as zero")
	}
	if !tr.Observe(true, 0, now.Add(20*time.Minute)) {
		t.Fatal("known zero span did not stop")
	}
	tr2 := NewIdleTracker(10)
	tr2.Observe(true, 0, now)
	tr2.Observe(true, 1, now.Add(9*time.Minute)) // join cancels
	if tr2.Observe(true, 0, now.Add(10*time.Minute)) {
		t.Fatal("join did not cancel")
	}
	if !tr2.Observe(true, 0, now.Add(20*time.Minute)) {
		t.Fatal("second span did not stop")
	}
	if st := tr2.Status(now); st.State != "counting" && st.State != "players" {
		t.Fatalf("%+v", st)
	}
}

func TestParseCgroupObservability(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"memory.current": "12345\n", "memory.peak": "23456\n", "memory.swap.current": "111\n",
		"cpu.stat":        "usage_usec 5000\nnr_throttled 3\nthrottled_usec 700\n",
		"memory.events":   "low 0\nhigh 2\nmax 1\noom 1\noom_kill 1\n",
		"cpu.pressure":    "some avg10=1.50 avg60=0.50 avg300=0.10 total=9\nfull avg10=0.00 avg60=0 avg300=0 total=0\n",
		"memory.pressure": "some avg10=2.25 avg60=0 avg300=0 total=9\nfull avg10=0.25 avg60=0 avg300=0 total=1\n",
	}
	for n, c := range files {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(c), 0644); err != nil {
			t.Fatal(err)
		}
	}
	st, err := ParseCgroup(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st.MemoryCurrentBytes != 12345 || st.CPUThrottledCount != 3 || st.MemoryOOMKills != 1 || st.CPUPressureSomeAvg10 != 1.5 || st.MemoryPressureFullAvg10 != 0.25 {
		t.Fatalf("%+v", st)
	}
}
