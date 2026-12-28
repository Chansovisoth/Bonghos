package auth

import (
	"testing"
	"time"
)

func TestLastSeenRefreshDue(t *testing.T) {
	at := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	stamp := func(d time.Duration) string { return at.Add(-d).Format(time.RFC3339) }
	cases := []struct {
		lastSeen string
		idle     time.Duration
		want     bool
	}{
		{stamp(10 * time.Second), 12 * time.Hour, false},
		{stamp(59 * time.Second), 12 * time.Hour, false},
		{stamp(time.Minute), 12 * time.Hour, true},
		{stamp(10 * time.Second), 0, false},
		// Short idle window: refresh at a quarter of it, never later.
		{stamp(10 * time.Second), time.Minute, false},
		{stamp(15 * time.Second), time.Minute, true},
		{"not-a-time", time.Hour, true},
	}
	for _, c := range cases {
		if got := lastSeenRefreshDue(c.lastSeen, c.idle, at); got != c.want {
			t.Errorf("lastSeenRefreshDue(%q, %v) = %v, want %v", c.lastSeen, c.idle, got, c.want)
		}
	}
}
