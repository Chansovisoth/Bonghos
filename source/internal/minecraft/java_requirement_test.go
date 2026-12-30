package minecraft

import "testing"

func TestRequiredJavaForMinecraft(t *testing.T) {
	cases := map[string]int{
		"1.12.2": 8, "1.16.5": 8, "1.17.1": 16, "1.18.2": 17,
		"1.20.1": 17, "1.20.4": 17, "1.20.5": 21, "1.21.8": 21,
		"1.21.11": 21, "26.1": 25, "26.4.1": 25,
	}
	for version, want := range cases {
		if got, ok := RequiredJavaForMinecraft(version); !ok || got != want {
			t.Errorf("%s: got %d,%v want %d,true", version, got, ok, want)
		}
	}
	for _, unknown := range []string{"", "snapshot", "1.21.9-pre1", "custom", "2.0", "1.22"} {
		if got, ok := RequiredJavaForMinecraft(unknown); ok {
			t.Errorf("%q: got %d, want unknown", unknown, got)
		}
	}
}

func TestResolveJavaForMinecraftForge1201(t *testing.T) {
	installs := []JavaInstall{
		{Path: "/usr/lib/jvm/java-25/bin/java", Version: "25"},
		{Path: "/usr/lib/jvm/java-17/bin/java", Version: "17"},
	}
	path, err := resolveJavaForMinecraft(installs, "1.20.1")
	if err != nil || path != "/usr/lib/jvm/java-17/bin/java" {
		t.Fatalf("Forge 1.20.1 with 17+25: %q %v", path, err)
	}
	// Only a newer Java present: refuse to guess, name the requirement.
	if _, err := resolveJavaForMinecraft(installs[:1], "1.20.1"); err == nil {
		t.Error("Java 25 silently used for 1.20.1")
	}
	// Unknown Minecraft version: manual prompt, never newest.
	if _, err := resolveJavaForMinecraft(installs, ""); err == nil {
		t.Error("unknown version guessed")
	}
}
