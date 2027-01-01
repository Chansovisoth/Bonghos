package game

import (
	"errors"
	"net"
	"slices"
	"strings"
	"syscall"
)

// PreferIPv4Flag forces the JVM onto the IPv4 stack. On hosts with IPv6
// disabled (a common hardening setting), a Minecraft Java server with an
// empty server-ip tries to bind the IPv6 wildcard and crashes with
// "Address family not supported by protocol" on first start.
const PreferIPv4Flag = "-Djava.net.preferIPv4Stack=true"

// IPv4OnlyHost reports whether IPv6 loopback is unavailable while IPv4
// loopback works. That is the host shape that crashes Forge/NeoForge:
// their launcher sets -Djava.net.preferIPv6Addresses=system and Netty's
// epoll bind of the wildcard then fails with "Address family not
// supported by protocol", even though a plain IPv6 wildcard bind can
// still succeed through a link-local interface address. A dual-stack or
// IPv6-only host binds ::1 fine and is left unchanged.
func IPv4OnlyHost() bool {
	v6, err := net.Listen("tcp6", "[::1]:0")
	if err == nil {
		_ = v6.Close()
		return false
	}
	if !ipv6Unavailable(err) {
		return false
	}
	v4, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return false
	}
	_ = v4.Close()
	return true
}

// ApplyPreferIPv4 adds PreferIPv4Flag to a Minecraft Java launch when the
// host is IPv4-only and server-ip is empty (wildcard). An explicit bind
// address, including an IPv6 one, is always left alone, as are non-Java
// profiles. Direct java launches get the flag as an argument; script
// launches get it through JAVA_TOOL_OPTIONS so pack files stay untouched
// (the JVM prints a "Picked up JAVA_TOOL_OPTIONS" line, which doubles as
// the console notice). Reports whether the flag was applied.
func ApplyPreferIPv4(launch Launch, profile Profile, serverIP string, ipv4Only bool) (Launch, bool) {
	if !profile.MinecraftJava || !ipv4Only || strings.TrimSpace(serverIP) != "" {
		return launch, false
	}
	for _, arg := range launch.Args {
		if hasPreferIPv4Stack(arg) {
			return launch, false
		}
	}
	for i, env := range launch.Env {
		if !strings.HasPrefix(env, "JAVA_TOOL_OPTIONS=") {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(env, "JAVA_TOOL_OPTIONS="))
		for _, token := range strings.Fields(value) {
			if hasPreferIPv4Stack(strings.Trim(token, `"'`)) {
				return launch, false
			}
		}
		if slices.Contains(launch.Args, "-jar") && len(launch.Args) > 0 {
			launch.Args = slices.Insert(launch.Args, 1, PreferIPv4Flag)
			return launch, true
		}
		if value != "" {
			value += " "
		}
		launch.Env[i] = "JAVA_TOOL_OPTIONS=" + value + PreferIPv4Flag
		return launch, true
	}
	if slices.Contains(launch.Args, "-jar") && len(launch.Args) > 0 {
		launch.Args = slices.Insert(launch.Args, 1, PreferIPv4Flag)
		return launch, true
	}
	launch.Env = append(launch.Env, "JAVA_TOOL_OPTIONS="+PreferIPv4Flag)
	return launch, true
}

func hasPreferIPv4Stack(token string) bool {
	return token == "-Djava.net.preferIPv4Stack" ||
		strings.HasPrefix(token, "-Djava.net.preferIPv4Stack=")
}

// ipv6Unavailable reports whether a listen error establishes that the
// IPv6 address family itself is unavailable, as opposed to a transient
// or policy failure that must not change launch behaviour.
func ipv6Unavailable(err error) bool {
	if errors.Is(err, syscall.EAFNOSUPPORT) || errors.Is(err, syscall.EPROTONOSUPPORT) ||
		errors.Is(err, syscall.EADDRNOTAVAIL) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "address family not supported") ||
		strings.Contains(msg, "protocol not supported") ||
		strings.Contains(msg, "cannot assign requested address")
}
