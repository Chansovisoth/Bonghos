package limits

import (
	"math"
	"testing"
	"time"
)

func TestValidateRejectsNonFiniteCPUHardCores(t *testing.T) {
	for _, mode := range []string{"hard", "priority", "unrestricted"} {
		for _, cores := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
			s := Default()
			s.CPUMode, s.CPUHardCores = mode, cores
			if err := s.Validate(Validation{HostCores: 8, IdleSupported: true}); err == nil {
				t.Errorf("%s cores=%v accepted", mode, cores)
			}
		}
	}
}

func TestIdleTrackerDueRecheck(t *testing.T) {
	start := time.Unix(1000, 0)
	tr := NewIdleTracker(10)
	if tr.Observe(true, 0, start) || tr.Due(start.Add(9*time.Minute)) {
		t.Fatal("due before full span")
	}
	if !tr.Observe(true, 0, start.Add(10*time.Minute)) || !tr.Due(start.Add(10*time.Minute)) {
		t.Fatal("not due after full known-zero span")
	}
	tr.Join()
	if tr.Due(start.Add(11 * time.Minute)) {
		t.Fatal("join did not cancel due state")
	}
}
