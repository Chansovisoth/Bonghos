package game

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsProfiles(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Test games សាកល្បង")
	create := func(path, contents string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	jdk := filepath.Join(root, "test JDK")
	java := filepath.Join(jdk, "bin", "java.exe")
	create(java, "")
	create(filepath.Join(jdk, "release"), "JAVA_VERSION=\"25.0.1\"\n")
	t.Setenv("JAVA_HOME", jdk)
	for _, fixture := range []struct {
		id    string
		files []string
		want  string
	}{
		{VanillaJava, []string{"server.jar"}, "java.exe"},
		{ModdedJava, []string{"run.bat"}, "cmd.exe"},
		{Hytale, []string{"Server/HytaleServer.jar", "Assets.zip"}, "java.exe"},
		{Bedrock, []string{"bedrock_server.exe"}, "bedrock_server.exe"},
		{Terraria, []string{"Windows/TerrariaServer.exe"}, "TerrariaServer.exe"},
	} {
		t.Run(fixture.id, func(t *testing.T) {
			dir := filepath.Join(root, fixture.id)
			for _, name := range fixture.files {
				create(filepath.Join(dir, name), "")
			}
			profile, err := Lookup(fixture.id)
			if err != nil {
				t.Fatal(err)
			}
			launch, err := profile.Launch(dir, "run.bat", java, "", "")
			if err != nil {
				t.Fatal(err)
			}
			if filepath.Base(launch.Args[0]) != fixture.want {
				t.Fatal(launch.Args)
			}
		})
	}
	create(filepath.Join(root, "run.sh"), "")
	if _, err := StartupScript(root, "run.sh"); err == nil {
		t.Fatal("accepted Linux launcher")
	}
}
