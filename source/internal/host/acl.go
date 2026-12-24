package host

import "strings"

// BroadPrincipals names well-known broad Windows principals granted access
// by an SDDL DACL. Deny ACEs do not count.
func BroadPrincipals(sddl string) []string {
	names := []struct{ sid, name string }{
		{"BU", "Users"}, {"S-1-5-32-545", "Users"},
		{"AU", "Authenticated Users"}, {"S-1-5-11", "Authenticated Users"},
		{"WD", "Everyone"}, {"S-1-1-0", "Everyone"},
	}
	seen := map[string]bool{}
	var out []string
	for _, ace := range strings.Split(sddl, "(") {
		ace = strings.TrimSuffix(ace, ")")
		fields := strings.Split(ace, ";")
		if len(fields) != 6 || fields[0] != "A" {
			continue
		}
		for _, n := range names {
			if fields[5] == n.sid && !seen[n.name] {
				seen[n.name] = true
				out = append(out, n.name)
			}
		}
	}
	// Stable order regardless of ACE order.
	order := []string{"Users", "Authenticated Users", "Everyone"}
	sorted := out[:0]
	for _, name := range order {
		if seen[name] {
			sorted = append(sorted, name)
		}
	}
	return sorted
}
