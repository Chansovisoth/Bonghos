package game

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCheckPlatformFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	// Linux Terraria layout presented on Windows.
	write("Linux/TerrariaServer.bin.x86_64", []byte{0x7f, 'E', 'L', 'F'})
	write("TerrariaServer.exe", []byte{'M', 'Z'}) // mono launcher in Linux package
	err := checkPlatformFiles(Terraria, dir, "windows")
	if err == nil || !strings.Contains(err.Error(), "Linux") {
		t.Fatalf("err = %v", err)
	}
	write("Windows/TerrariaServer.exe", []byte{'M', 'Z', 0x90, 0})
	if err := checkPlatformFiles(Terraria, dir, "windows"); err != nil {
		t.Fatal(err)
	}
	// Bedrock ELF named .exe.
	write("bedrock_server.exe", []byte{0x7f, 'E', 'L', 'F'})
	if err := checkPlatformFiles(Bedrock, dir, "windows"); err == nil {
		t.Fatal("accepted ELF bedrock_server.exe")
	}
	write("bedrock_server", []byte{'M', 'Z'})
	if err := checkPlatformFiles(Bedrock, dir, "linux"); err == nil {
		t.Fatal("accepted PE bedrock_server on Linux")
	}
}

// The layouts users actually present are rarely the bare package root the
// first check assumed: a Linux install copied flat (binaries at the top,
// no Linux/ folder), an extracted download still wrapped in its version
// folder (1462/Linux/...), or an "extract all" wrapper around that. All
// used to fall through to the generic missing-files message.
func TestCheckPlatformFilesFlatAndWrapped(t *testing.T) {
	write := func(dir, name string, data []byte) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	elf := []byte{0x7f, 'E', 'L', 'F'}
	pe := []byte{'M', 'Z', 0x90, 0}
	for _, tc := range []struct {
		name, profile, goos, want string
		files                     map[string][]byte
	}{
		{"flat linux terraria on windows", Terraria, "windows", "Linux",
			map[string][]byte{"TerrariaServer.bin.x86_64": elf, "TerrariaServer.exe": pe}},
		{"flat linux terraria bin only on windows", Terraria, "windows", "Linux",
			map[string][]byte{"TerrariaServer.bin.x86_64": elf}},
		{"wrapped linux terraria on windows", Terraria, "windows", "Linux",
			map[string][]byte{"1462/Linux/TerrariaServer.bin.x86_64": elf}},
		{"double wrapped linux terraria on windows", Terraria, "windows", "Linux",
			map[string][]byte{"terraria-server-1462/1462/Linux/TerrariaServer.bin.x86_64": elf}},
		{"flat windows terraria on linux", Terraria, "linux", "Windows",
			map[string][]byte{"TerrariaServer.exe": pe}},
		{"wrapped windows terraria on linux", Terraria, "linux", "Windows",
			map[string][]byte{"1462/Windows/TerrariaServer.exe": pe}},
		{"flat linux bedrock on windows", Bedrock, "windows", "Linux",
			map[string][]byte{"bedrock_server": elf}},
		{"wrapped linux bedrock on windows", Bedrock, "windows", "Linux",
			map[string][]byte{"bedrock-server/bedrock_server": elf}},
		{"flat windows bedrock on linux", Bedrock, "linux", "Windows",
			map[string][]byte{"bedrock_server.exe": pe}},
		{"wrapped windows bedrock on linux", Bedrock, "linux", "Windows",
			map[string][]byte{"bedrock-server/bedrock_server.exe": pe}},
	} {
		dir := t.TempDir()
		for name, data := range tc.files {
			write(dir, name, data)
		}
		err := checkPlatformFiles(tc.profile, dir, tc.goos)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want it to name the %s package", tc.name, err, tc.want)
		}
	}
	// The official Terraria download ships every platform in one folder;
	// the presence of the other platform's folder must not reject it on
	// either OS, wrapped or not.
	for _, prefix := range []string{"", "1462/"} {
		dir := t.TempDir()
		write(dir, prefix+"Windows/TerrariaServer.exe", pe)
		write(dir, prefix+"Linux/TerrariaServer.bin.x86_64", elf)
		write(dir, prefix+"Linux/TerrariaServer.exe", pe)
		for _, goos := range []string{"windows", "linux"} {
			if err := checkPlatformFiles(Terraria, dir, goos); err != nil {
				t.Errorf("official all-platform package (%q) on %s: %v", prefix, goos, err)
			}
		}
	}
	// A correct flat install is not a wrong-platform package.
	dir := t.TempDir()
	write(dir, "TerrariaServer.exe", pe)
	if err := checkPlatformFiles(Terraria, dir, "windows"); err != nil {
		t.Errorf("flat windows terraria on windows: %v", err)
	}
	write(dir, "bedrock_server.exe", pe)
	if err := checkPlatformFiles(Bedrock, dir, "windows"); err != nil {
		t.Errorf("flat windows bedrock on windows: %v", err)
	}
}

// Prepare is what a copy/move/archive import runs after staging, so its
// error is the one the user sees. It must name the wrong platform instead
// of reporting the server files as missing.
func TestWrongPlatformPrepareNamesThePackage(t *testing.T) {
	write := func(dir, name string, data []byte) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	terrariaDir, bedrockDir := t.TempDir(), t.TempDir()
	var want string
	if runtime.GOOS == "windows" {
		write(terrariaDir, "Linux/TerrariaServer.bin.x86_64", []byte{0x7f, 'E', 'L', 'F'})
		write(bedrockDir, "bedrock_server.exe", []byte{0x7f, 'E', 'L', 'F'})
		want = "Linux"
	} else {
		write(terrariaDir, "Windows/TerrariaServer.exe", []byte{'M', 'Z'})
		write(bedrockDir, "bedrock_server", []byte{'M', 'Z'})
		want = "Windows"
	}
	for _, id := range []string{Terraria, Bedrock} {
		profile, err := Lookup(id)
		if err != nil {
			t.Fatal(err)
		}
		dir := terrariaDir
		if id == Bedrock {
			dir = bedrockDir
		}
		err = profile.Prepare(dir)
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "missing") {
			t.Errorf("%s Prepare error = %v, want it to name the %s package", id, err, want)
		}
	}
}
