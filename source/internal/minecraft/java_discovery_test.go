package minecraft

import (
	"os"
	"path/filepath"
	"testing"
)

// A fresh Windows install commonly has a JDK outside PATH and JAVA_HOME:
// a per-user installer, an IDE-managed JDK, the Minecraft launcher runtime,
// a JDK dropped into Bonghos' own java folder, or one only the registry
// knows about. Hytale needs Java 25 specifically, so discovery must find
// these and report their version without executing them.
func TestJavaDiscoveryWindowsCommonLocations(t *testing.T) {
	root := t.TempDir()
	env := map[string]string{
		"PATH":              "",
		"JAVA_HOME":         "",
		"ProgramFiles":      filepath.Join(root, "Program Files"),
		"ProgramFiles(x86)": filepath.Join(root, "Program Files (x86)"),
		"LOCALAPPDATA":      filepath.Join(root, "LocalAppData"),
		"APPDATA":           filepath.Join(root, "AppData"),
		"USERPROFILE":       filepath.Join(root, "User"),
		"ProgramData":       filepath.Join(root, "ProgramData"),
		"BONGHOS_HOME":      filepath.Join(root, "BonghosTest"),
	}
	writeJDK := func(home string, release bool) string {
		t.Helper()
		java := filepath.Join(home, "bin", "java.exe")
		if err := os.MkdirAll(filepath.Dir(java), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(java, []byte("unexecuted Java fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
		if release {
			if err := os.WriteFile(filepath.Join(home, "release"), []byte("JAVA_VERSION=\"25.0.1\"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		resolved, err := filepath.EvalSymlinks(java)
		if err != nil {
			t.Fatal(err)
		}
		return resolved
	}
	want := map[string]bool{}
	for _, home := range []string{
		filepath.Join(env["ProgramFiles"], "Eclipse Adoptium", "jdk-25.0.1.8-hotspot"),
		filepath.Join(env["ProgramFiles(x86)"], "Java", "jdk-25"),
		filepath.Join(env["LOCALAPPDATA"], "Programs", "Microsoft", "jdk-25.0.1.8-hotspot"),
		filepath.Join(env["LOCALAPPDATA"], "Programs", "Eclipse Adoptium", "jdk-25.0.1.8-hotspot"),
		filepath.Join(env["USERPROFILE"], ".jdks", "temurin-25.0.1"),
		filepath.Join(env["USERPROFILE"], "scoop", "apps", "temurin25-jdk", "current"),
		filepath.Join(env["APPDATA"], ".minecraft", "runtime", "java-runtime-delta", "windows-x64", "java-runtime-delta"),
	} {
		want[writeJDK(home, true)] = true
	}
	// The managed folder: a JDK extracted under BONGHOS_HOME/java, with no
	// release file, so the version comes from the folder name.
	want[writeJDK(filepath.Join(env["BONGHOS_HOME"], "java", "jdk-25.0.5.1+2-jre"), false)] = true
	want[writeJDK(filepath.Join(env["BONGHOS_HOME"], "system", "java", "jdk-25"), false)] = true
	// A JDK only the registry points at.
	registryHome := filepath.Join(root, "RegistryJDK", "jdk-25")
	want[writeJDK(registryHome, true)] = true
	// A JDK inside a server folder must never become a host runtime:
	// project files do not authorize executables.
	evil := writeJDK(filepath.Join(env["BONGHOS_HOME"], "servers", "evil", "jdk-25"), true)

	got := discoverJava("windows", func(key string) string { return env[key] }, []string{registryHome})
	found := map[string]string{}
	for _, java := range got {
		found[java.Path] = java.Version
	}
	for path := range want {
		if found[path] != "25" {
			t.Errorf("discovery missed %s (version %q); found %v", path, found[path], got)
		}
	}
	if _, ok := found[evil]; ok {
		t.Errorf("discovery authorized a JDK inside a server folder: %s", evil)
	}
}

// Retest layout: the JDK zip was extracted into the managed java folder
// with the OS "extract all", which adds a wrapper folder named after the
// archive (java/<archive>/jdk-25/bin/java.exe), and another copy sat next
// to the executable while the home lived elsewhere. /api/java returned
// null for both. Discovery must find these, and an empty result must be
// an empty list, never null.
func TestJavaDiscoveryManagedWrapperAndExeFolder(t *testing.T) {
	root := t.TempDir()
	env := map[string]string{
		"PATH": "", "JAVA_HOME": "",
		"BONGHOS_HOME":    filepath.Join(root, "BonghosTest", "data"),
		"BONGHOS_EXE_DIR": filepath.Join(root, "BonghosTest"),
	}
	writeJDK := func(home string) string {
		t.Helper()
		java := filepath.Join(home, "bin", "java.exe")
		if err := os.MkdirAll(filepath.Dir(java), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(java, []byte("unexecuted Java fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, "release"), []byte("JAVA_VERSION=\"25.0.1\"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		resolved, err := filepath.EvalSymlinks(java)
		if err != nil {
			t.Fatal(err)
		}
		return resolved
	}
	want := map[string]bool{
		writeJDK(filepath.Join(env["BONGHOS_HOME"], "java",
			"OpenJDK25U-jdk_x64_windows_hotspot_25.0.1_8", "jdk-25.0.1+8")): true,
		writeJDK(filepath.Join(env["BONGHOS_EXE_DIR"], "java", "jdk-25")): true,
	}
	got := discoverJava("windows", func(key string) string { return env[key] }, nil)
	found := map[string]string{}
	for _, java := range got {
		found[java.Path] = java.Version
	}
	for path := range want {
		if found[path] != "25" {
			t.Errorf("discovery missed %s (version %q); found %v", path, found[path], got)
		}
	}
	empty := discoverJava("windows", func(string) string { return "" }, nil)
	if empty == nil || len(empty) != 0 {
		t.Errorf("empty discovery = %#v, want a non-nil empty list (JSON [] not null)", empty)
	}
}

func TestJavaVersionFromFolderName(t *testing.T) {
	for _, tc := range []struct{ bin, want string }{
		{filepath.Join("C:", "BonghosTest", "java", "jdk-25.0.5.1+2-jre", "bin", "java.exe"), "25"},
		{filepath.Join("opt", "zulu-21.44.17", "bin", "java"), "21"},
		{filepath.Join("opt", "jdk1.8.0_401", "bin", "java"), "8"},
		{filepath.Join("opt", "java-17-openjdk", "bin", "java"), "17"},
		{filepath.Join("opt", "temurin-25-jdk", "bin", "java"), "25"},
		{filepath.Join("opt", "current", "bin", "java"), "unknown"},
		{filepath.Join("opt", "jdk", "bin", "java"), "unknown"},
	} {
		if got := javaVersionOf(tc.bin); got != tc.want {
			t.Errorf("javaVersionOf(%q) = %q, want %q", tc.bin, got, tc.want)
		}
	}
}

func TestResolveJavaAtLeast(t *testing.T) {
	installs := []JavaInstall{
		{Path: "/jdk21/bin/java", Version: "21"},
		{Path: "/jdk27/bin/java", Version: "27"},
		{Path: "/jdk25/bin/java", Version: "25"},
	}
	if path, err := resolveJavaAtLeast(installs, 25); err != nil || path != "/jdk25/bin/java" {
		t.Fatalf("Java 25 floor picked %q, %v", path, err)
	}
	if path, err := resolveJavaAtLeast(installs, 27); err != nil || path != "/jdk27/bin/java" {
		t.Fatalf("Java 27 floor picked %q, %v", path, err)
	}
	if _, err := resolveJavaAtLeast(installs[:1], 25); err == nil {
		t.Fatal("Java 21 accepted for a Java 25 floor")
	}
}
