package minecraft

import "strings"

// Diagnostic describes a known log signature. These are suggestions based on
// recorded output, not host probes or automatic configuration changes.
type Diagnostic struct {
	Code        string   `json:"code"`
	Title       string   `json:"title"`
	Explanation string   `json:"explanation"`
	Suggestions []string `json:"suggestions"`
}

// DiagnoseLogLine deliberately requires specific signatures. In particular,
// Minecraft's generic bind warning does not prove that a port is occupied.
func DiagnoseLogLine(line string) *Diagnostic {
	l := strings.ToLower(line)
	// Player chat and echoed commands can quote errors without a server fault.
	if strings.Contains(l, "/info]: <") || strings.Contains(l, "/info] [minecraft/minecraftserver]: <") ||
		strings.Contains(l, "[not secure] <") || strings.HasPrefix(strings.TrimSpace(l), "<") {
		return nil
	}
	var d Diagnostic
	switch {
	case strings.Contains(l, "address family not supported by protocol"):
		d = Diagnostic{"network_family", "Network address family is unsupported",
			"The network socket could not use the requested address family. An IPv4/IPv6 mismatch is a likely cause; this message does not establish a port conflict.",
			[]string{"Try adding -Djava.net.preferIPv4Stack=true to the pack's JVM arguments, preserve the existing memory settings, then restart.",
				"For packs that regenerate user_jvm_args.txt, edit JAVA_ARGS in variables.txt instead of the generated file.",
				"If it persists, check IPv4/IPv6 availability and service network restrictions. As a separate test, set use-native-transport=false in server.properties and restart."}}
	case strings.Contains(l, "address already in use") && (strings.Contains(l, "bind") || strings.Contains(l, "bindexception")):
		d = Diagnostic{"port_in_use", "Server address or port is already in use",
			"The bind error reports another listener using the requested address or port. This can also be a mod's auxiliary port.",
			[]string{"Check the address and port in the nearby log lines and server.properties. On the host, use ss -ltnp to identify its listener.",
				"Stop the conflicting server normally, or choose an unused port and update client connections and forwarding rules. Do not terminate unrelated Java processes."}}
	case strings.Contains(l, "cannot assign requested address") && (strings.Contains(l, "bind") || strings.Contains(l, "bindexception")):
		d = Diagnostic{"bind_address", "Configured listen address is unavailable",
			"The server tried to bind to an address that is unavailable in its network environment.",
			[]string{"Check server-ip in server.properties. Usually leave it empty to listen on available interfaces, or use an address assigned to this host.",
				"Do not put a public router address or tunnel address in server-ip unless it is assigned locally. Restart after correcting it."}}
	case strings.Contains(l, "failed to bind to port"):
		d = Diagnostic{"bind_failed", "Server could not bind its network port",
			"The bind warning alone does not identify the cause. The next exception may describe a port conflict, an unavailable address, or an IPv4/IPv6 problem.",
			[]string{"Read the exception immediately after this warning. Bonghos will show a more specific explanation when it recognizes that error.",
				"Check server-port and server-ip in server.properties before changing ports."}}
	case strings.Contains(l, "agree to the eula"):
		d = Diagnostic{"eula_required", "Minecraft EULA has not been accepted",
			"Minecraft will not start until the server owner accepts its EULA.",
			[]string{"Review the Minecraft EULA. If you agree, accept it in Configuration or set eula=true in eula.txt, then start the server."}}
	case strings.Contains(l, "unsupportedclassversionerror"),
		strings.Contains(l, "could not find or load main class @user_jvm_args.txt"):
		d = Diagnostic{"wrong_java", "Java version is incompatible with this pack",
			"The selected Java runtime cannot load the server or its startup arguments.",
			[]string{"Check the pack's required Java version and the full exception. Select a compatible installed runtime in Configuration.",
				"Check whether the startup script overrides that selection with its own JAVA setting, then restart."}}
	case strings.Contains(l, "could not reserve enough space"),
		strings.Contains(l, "initial heap size set to a larger value than the maximum heap size"):
		d = Diagnostic{"insufficient_memory", "Java could not allocate its configured heap",
			"The requested heap exceeds available resources, or the initial heap is larger than the maximum heap.",
			[]string{"Check available host memory and any service memory limits. Lower Xms/Xmx if needed, keep Xms at or below Xmx, and leave memory for Linux and native allocations.",
				"Save in the pack's authoritative JVM configuration file and restart."}}
	case strings.Contains(l, "outofmemoryerror: java heap space"), strings.Contains(l, "outofmemoryerror: gc overhead limit exceeded"):
		d = Diagnostic{"heap_exhausted", "Java heap was exhausted",
			"The server could not allocate more objects in its Java heap. A low heap limit, heavy workload, or a mod memory leak can cause this.",
			[]string{"Compare Xmx with the pack's requirements and available host memory. Increase it only if the host has room; leave memory for Linux and native allocations.",
				"If it repeats, reduce workload and inspect the crash report or a heap dump for problematic mods. Back up the world before changing the pack."}}
	case strings.Contains(l, "outofmemoryerror:"):
		d = Diagnostic{"jvm_memory", "Java reported a memory allocation failure",
			"The error may concern native memory, threads, or class metadata rather than the Java heap. Increasing Xmx may make native memory pressure worse.",
			[]string{"Read the OutOfMemoryError detail and check host memory, service memory limits, and thread limits.",
				"Review the crash report and pack requirements before changing JVM limits."}}
	case strings.Contains(l, "no space left on device"):
		d = Diagnostic{"disk_full", "Storage is full",
			"The server could not write to its storage. Disk capacity, inode exhaustion, or a quota may be responsible.",
			[]string{"Check free space and inodes on the server volume using df -h and df -i, and check storage quotas.",
				"Free space by moving verified old backups or logs. Preserve the world and current backups, then retry."}}
	case strings.Contains(l, "already locked") && strings.Contains(l, "session.lock"),
		strings.Contains(l, "failed to create a session lock"):
		d = Diagnostic{"world_locked", "World session could not be locked",
			"Another process may be using this world, or its session lock cannot be created.",
			[]string{"Check for another server running from the same world directory and stop it normally.",
				"If no process uses the world, check directory permissions and storage. Do not delete session.lock while a server is using it."}}
	case strings.Contains(l, "missing or unsupported mandatory dependencies"),
		strings.Contains(l, "incompatible mods found!"), strings.Contains(l, "missing mandatory dependencies"):
		d = Diagnostic{"mod_dependencies", "Mod dependencies are missing or incompatible",
			"The mod loader rejected the installed combination of mods or dependency versions.",
			[]string{"Read the dependency list near this error and compare Minecraft, loader, and mod versions with the pack's server release.",
				"Restore the matching server-pack files or install the exact required dependencies. Back up the world before changing mods."}}
	default:
		return nil
	}
	return &d
}
