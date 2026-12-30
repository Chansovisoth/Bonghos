package minecraft

import (
	"fmt"
	"strconv"
	"strings"
)

// RequiredJavaForMinecraft maps a known Minecraft Java release to the
// Java major version that release (and its modloaders, e.g. Forge
// 1.20.1 on Java 17) requires. Snapshots, custom builds and versions
// outside the known table return ok=false: unknown is never guessed,
// the user selects a Java installation manually instead.
func RequiredJavaForMinecraft(version string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(version), ".")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	nums := make([]int, len(parts))
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return 0, false
		}
		nums[i] = n
	}
	atLeast := func(major, minor, patch int) bool {
		want := []int{major, minor, patch}
		for i := range want {
			got := 0
			if i < len(nums) {
				got = nums[i]
			}
			if got != want[i] {
				return got > want[i]
			}
		}
		return true
	}
	switch {
	case nums[0] == 26:
		// The 26.x scheme requires Java 25.
		return 25, true
	case nums[0] != 1:
		return 0, false
	case atLeast(1, 20, 5):
		if nums[1] > 21 {
			return 0, false
		}
		return 21, true
	case atLeast(1, 18, 0):
		return 17, true
	case atLeast(1, 17, 0):
		return 16, true
	case atLeast(1, 0, 0):
		return 8, true
	}
	return 0, false
}

// ResolveJavaForMinecraft picks the exact Java major a known Minecraft
// version requires from the discovered installations. A newer Java is
// not substituted: modded packs (Forge 1.20.1 on Java 25) crash on it.
// Unknown versions and a missing exact runtime both error with the
// manual-selection guidance instead of guessing the newest install.
func ResolveJavaForMinecraft(version string) (string, error) {
	return resolveJavaForMinecraft(DiscoverJava(), version)
}

func resolveJavaForMinecraft(installs []JavaInstall, version string) (string, error) {
	required, ok := RequiredJavaForMinecraft(version)
	if !ok {
		return "", fmt.Errorf("Minecraft version %q is unknown, so Bonghos will not guess a Java version; select a Java installation manually in Configuration", version)
	}
	for _, install := range installs {
		if major, err := strconv.Atoi(install.Version); err == nil && major == required {
			return install.Path, nil
		}
	}
	return "", fmt.Errorf("Minecraft %s requires Java %d, which was not found on this host; install Java %d or select a Java installation manually in Configuration", version, required, required)
}
