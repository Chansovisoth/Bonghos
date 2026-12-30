package minecraft

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectModpackVersionsFromStartupScript(t *testing.T) {
	root := t.TempDir()
	start := "startserver.sh"
	if err := os.WriteFile(filepath.Join(root, start), []byte("NEOFORGE_VERSION=21.1.247\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	game, loader := DetectModpackVersions(root, start, "neoforge")
	if game != "1.21.1" || loader != "21.1.247" {
		t.Fatalf("versions = %q, %q", game, loader)
	}
}

func TestDetectModpackLaunchMetadata(t *testing.T) {
	const neo = "libraries/net/neoforged/neoforge/21.1.224/unix_args.txt"
	const forge = "libraries/net/minecraftforge/forge/1.20.1-47.4.0/unix_args.txt"
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  ModpackMetadata
	}{
		{"selected NeoForge launcher", map[string]string{
			"run.sh":        "# java @" + forge + "\njava @user_jvm_args.txt @" + neo + " \"$@\"\n",
			"variables.txt": "MODLOADER=Forge\nMINECRAFT_VERSION=1.20.1\n",
			neo:             "--launchTarget forgeserver\n--fml.neoForgeVersion 21.1.224\n--fml.mcVersion 1.21.1\n",
			forge:           "--fml.mcVersion 1.20.1\n",
		}, ModpackMetadata{"1.21.1", "neoforge", "21.1.224", ConfidenceConfirmed}},
		{"explicit launch flags take precedence", map[string]string{
			"run.sh": "java \"@./" + forge + "\" nogui\r\n",
			forge:    "--fml.forgeVersion=47.4.4 --fml.mcVersion 1.20.2\r\n",
		}, ModpackMetadata{"1.20.2", "forge", "47.4.4", ConfidenceConfirmed}},
		{"Forge server pack before first launch", map[string]string{
			"run.sh": "java @" + forge + " nogui",
		}, ModpackMetadata{"1.20.1", "forge", "47.4.0", ConfidenceConfirmed}},
		{"NeoForge base release", map[string]string{
			"run.sh": "java @libraries/net/neoforged/neoforge/21.0.12-beta/unix_args.txt",
		}, ModpackMetadata{"1.21", "neoforge", "21.0.12-beta", ConfidenceInferred}},
		{"explicit loader in generated pack", map[string]string{
			"run.sh":        "# Supports NeoForge, Forge and Fabric\nsource variables.txt\n",
			"variables.txt": "MINECRAFT_VERSION=1.20.1\r\nMODLOADER=\"Fabric\"\r\nMODLOADER_VERSION=0.16.14\r\n",
		}, ModpackMetadata{"1.20.1", "fabric", "0.16.14", ConfidenceConfirmed}},
		{"unreferenced libraries", map[string]string{
			"run.sh": "java @user_jvm_args.txt # @" + neo + "\n",
			neo:      "--fml.mcVersion 1.21.1\n",
		}, ModpackMetadata{Modloader: "neoforge", Confidence: ConfidenceUnknown}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := DetectModpackMetadata(writeServer(t, tc.files), "run.sh", "neoforge")
			if got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestDetectModpackLaunchArgsCannotEscapeRoot(t *testing.T) {
	const args = "libraries/net/neoforged/neoforge/21.1.224/unix_args.txt"
	outside := writeServer(t, map[string]string{args: "--fml.mcVersion 9.9.9\n"})
	root := writeServer(t, map[string]string{"run.sh": "java @" + args + "\n"})
	if err := os.Symlink(filepath.Join(outside, "libraries"), filepath.Join(root, "libraries")); err != nil {
		t.Fatal(err)
	}
	if mc, loader := DetectModpackVersions(root, "run.sh", "neoforge"); mc != "1.21.1" || loader != "21.1.224" {
		t.Fatalf("expected the launch path fallback, got %q, %q", mc, loader)
	}
}

func TestDetectModpackVersionsKeepsReadsWithinServerDirectory(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "other-script")
	if err := os.WriteFile(outside, []byte("NEOFORGE_VERSION=21.1.247\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "startserver.sh")); err != nil {
		t.Fatal(err)
	}
	game, loader := DetectModpackVersions(root, "startserver.sh", "neoforge")
	if game != "" || loader != "" {
		t.Fatalf("read versions from outside the server directory: %q, %q", game, loader)
	}
}
