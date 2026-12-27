package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
)

// The Activity page pages on the server now: the response carries the total
// matching the search/filter, so the numbered pagination can render every
// page without loading the whole audit log.
func TestActivityPaginationTotalSearchAndFilter(t *testing.T) {
	env := newTestEnv(t)
	secret := env.createUser("owner", "correct horse battery", authorization.RoleOwner)
	c := env.newClient()
	c.mustLogin("owner", "correct horse battery", secret)

	// Seed a known set on top of whatever login recorded: 12 server events
	// for alice, 3 security events for bob.
	for i := 0; i < 12; i++ {
		if _, err := env.app.DB.Exec(
			`INSERT INTO audit_log (occurred_at, username, action, target, detail, remote_addr)
			 VALUES (?, 'alice', 'backup_created', ?, '', '')`,
			time.Now().UTC().Format(time.RFC3339), fmt.Sprintf("world-%02d", i)); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 3; i++ {
		if _, err := env.app.DB.Exec(
			`INSERT INTO audit_log (occurred_at, username, action, target, detail, remote_addr)
			 VALUES (?, 'bob', 'login_failed', '', '', '')`,
			time.Now().UTC().Format(time.RFC3339)); err != nil {
			t.Fatal(err)
		}
	}

	type activityPage struct {
		Events []map[string]any `json:"events"`
		Total  int64            `json:"total"`
	}
	get := func(path string) activityPage {
		t.Helper()
		var page activityPage
		status, body := c.do("GET", path, nil, &page)
		if status != 200 {
			t.Fatalf("GET %s returned %d: %s", path, status, body)
		}
		return page
	}

	// Search narrows both the rows and the total.
	page := get("/api/activity?q=alice&limit=5&offset=0")
	if page.Total != 12 || len(page.Events) != 5 {
		t.Fatalf("search page 1: total %d, %d events; want total 12, 5 events", page.Total, len(page.Events))
	}
	page = get("/api/activity?q=alice&limit=5&offset=10")
	if page.Total != 12 || len(page.Events) != 2 {
		t.Fatalf("search page 3: total %d, %d events; want total 12, 2 events", page.Total, len(page.Events))
	}
	// Newest first: the last seeded target leads page 1.
	page = get("/api/activity?q=alice&limit=5&offset=0")
	if page.Events[0]["target"] != "world-11" {
		t.Fatalf("newest first: first target %v, want world-11", page.Events[0]["target"])
	}
	page = get("/api/activity?q=alice&filter=oldest&limit=5&offset=0")
	if page.Events[0]["target"] != "world-00" {
		t.Fatalf("oldest first: first target %v, want world-00", page.Events[0]["target"])
	}

	// Category filters count only their own events.
	page = get("/api/activity?q=bob&filter=security")
	if page.Total != 3 {
		t.Fatalf("security filter: total %d, want 3", page.Total)
	}
	page = get("/api/activity?q=bob&filter=server-management")
	if page.Total != 0 || len(page.Events) != 0 {
		t.Fatalf("server-management filter: total %d, %d events; want 0", page.Total, len(page.Events))
	}
	page = get("/api/activity?filter=mine&q=alice")
	if page.Total != 0 {
		t.Fatalf("mine filter as owner searching alice: total %d, want 0", page.Total)
	}

	// LIKE wildcards in the search text match literally, not as patterns.
	page = get("/api/activity?q=%25")
	if page.Total != 0 {
		t.Fatalf("literal %% search: total %d, want 0", page.Total)
	}
}
