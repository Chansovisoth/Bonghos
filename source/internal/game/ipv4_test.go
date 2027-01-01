package game

import (
	"slices"
	"testing"
)

func TestApplyPreferIPv4(t *testing.T) {
	vanilla, _ := Lookup(VanillaJava)
	modded, _ := Lookup(ModdedJava)
	bedrock, _ := Lookup(Bedrock)
	hytale, _ := Lookup(Hytale)

	direct := Launch{Args: []string{"/usr/bin/java", "-Xmx2G", "-jar", "server.jar", "nogui"}}
	got, applied := ApplyPreferIPv4(direct, vanilla, "", true)
	if !applied || got.Args[1] != PreferIPv4Flag {
		t.Fatalf("direct launch not patched: applied=%v args=%v", applied, got.Args)
	}
	script := Launch{Args: []string{"/bin/bash", "--", "run.sh"}, Env: []string{"JAVA=/usr/bin/java"}}
	got, applied = ApplyPreferIPv4(script, modded, "  ", true)
	if !applied || !slices.Contains(got.Env, "JAVA_TOOL_OPTIONS="+PreferIPv4Flag) {
		t.Fatalf("script launch not patched: applied=%v env=%v", applied, got.Env)
	}
	for name, tc := range map[string]struct {
		launch   Launch
		profile  Profile
		serverIP string
		ipv4Only bool
	}{
		"dual stack":      {direct, vanilla, "", false},
		"explicit ipv4":   {direct, vanilla, "127.0.0.1", true},
		"explicit ipv6":   {direct, vanilla, "::1", true},
		"wildcard ipv4":   {direct, vanilla, "0.0.0.0", true},
		"bedrock":         {Launch{Args: []string{"bedrock_server"}}, bedrock, "", true},
		"hytale":          {Launch{Args: []string{"/usr/bin/java", "-jar", "HytaleServer.jar"}}, hytale, "", true},
		"flag already":    {Launch{Args: []string{"/usr/bin/java", "-Djava.net.preferIPv4Stack=false", "-jar", "server.jar"}}, vanilla, "", true},
		"env already set": {Launch{Args: []string{"/bin/bash", "--", "run.sh"}, Env: []string{"JAVA_TOOL_OPTIONS=-Xmx1G"}}, modded, "", true},
	} {
		if _, applied := ApplyPreferIPv4(tc.launch, tc.profile, tc.serverIP, tc.ipv4Only); applied {
			t.Errorf("%s: flag applied but should not be", name)
		}
	}
}
