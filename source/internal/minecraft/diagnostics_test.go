package minecraft

import "testing"

func TestDiagnoseLogLine(t *testing.T) {
	cases := []struct{ line, code string }{
		{"[Server thread/WARN] [minecraft/DedicatedServer]: **** FAILED TO BIND TO PORT!", "bind_failed"},
		{"The exception was: io.netty.channel.unix.Errors$NativeIoException: bind(..) failed: Address family not supported by protocol", "network_family"},
		{"java.net.BindException: Address already in use", "port_in_use"},
		{"bind(..) failed: Address already in use", "port_in_use"},
		{"java.net.BindException: Cannot assign requested address", "bind_address"},
		{"You need to agree to the EULA in order to run the server", "eula_required"},
		{"java.lang.UnsupportedClassVersionError: net/minecraft/Main", "wrong_java"},
		{"Error: Could not find or load main class @user_jvm_args.txt", "wrong_java"},
		{"Could not reserve enough space for 6291456KB object heap", "insufficient_memory"},
		{"Initial heap size set to a larger value than the maximum heap size", "insufficient_memory"},
		{"java.lang.OutOfMemoryError: Java heap space", "heap_exhausted"},
		{"java.lang.OutOfMemoryError: GC overhead limit exceeded", "heap_exhausted"},
		{"java.lang.OutOfMemoryError: unable to create native thread", "jvm_memory"},
		{"java.lang.OutOfMemoryError: Metaspace", "jvm_memory"},
		{"java.io.IOException: No space left on device", "disk_full"},
		{"world/session.lock: already locked (possibly by other Minecraft instance?)", "world_locked"},
		{"Missing or unsupported mandatory dependencies:", "mod_dependencies"},
		{"Incompatible mods found!", "mod_dependencies"},
	}
	for _, tc := range cases {
		t.Run(tc.code+"/"+tc.line, func(t *testing.T) {
			d := DiagnoseLogLine(tc.line)
			if d == nil || d.Code != tc.code {
				t.Fatalf("DiagnoseLogLine(%q) = %+v, want %s", tc.line, d, tc.code)
			}
			if d.Title == "" || d.Explanation == "" || len(d.Suggestions) == 0 {
				t.Fatalf("incomplete user guidance: %+v", d)
			}
		})
	}
}

func TestDiagnosticsDoNotGuessFromGenericWarningsOrChat(t *testing.T) {
	for _, line := range []string{
		"Perhaps a server is already running on that port?",
		"java.lang.IllegalStateException: Failed to initialize server",
		"java.lang.NullPointerException: Exception stopping the server",
		"Loaded 890 reliable remover rules.",
		"[Server thread/INFO]: <Steve> java.net.BindException: Address already in use",
		"[Server thread/INFO] [minecraft/MinecraftServer]: <Steve> No space left on device",
		"[Server thread/INFO]: [Not Secure] <Steve> Incompatible mods found!",
		"<Steve> java.lang.OutOfMemoryError: Java heap space",
	} {
		if d := DiagnoseLogLine(line); d != nil {
			t.Errorf("ordinary output %q produced diagnosis %s", line, d.Code)
		}
	}
}
