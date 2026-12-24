package game

import (
	"os"
	"path/filepath"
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
