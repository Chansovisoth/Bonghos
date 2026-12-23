//go:build windows

package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWindowsReleaseUpdate(t *testing.T) {
	if os.Getenv("BONGHOS_WINDOWS_SMOKE_EXE") == "" {
		t.Fatal("run the Windows release smoke workflow")
	}
	dir := t.TempDir()
	home := filepath.Join(dir, "Game data")
	initWindowsSmokeHome(t, home)
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	ldflags := "-s -w -extldflags=-static -X main.releaseKey=" + base64.StdEncoding.EncodeToString(der)
	build := func(path, version string) {
		t.Helper()
		if output, err := runWindowsSmokeCommand("go", "build", "-ldflags", ldflags+" -X main.version="+version, "-o", path, "."); err != nil {
			t.Fatalf("build %s: %v: %s", version, err, output)
		}
	}
	installed := filepath.Join(dir, "bonghos.exe")
	candidate := filepath.Join(dir, "release.exe")
	build(installed, "0.3.0-test")
	build(candidate, "0.3.0")
	if output, err := runWindowsSmokeCommand(installed, "--home", home, "web", "start"); err != nil {
		t.Fatalf("start previous release: %v: %s", err, output)
	}
	t.Cleanup(func() { _, _ = runWindowsSmokeCommand(installed, "--home", home, "web", "stop") })
	assertRunning := func() {
		t.Helper()
		if output, err := runWindowsSmokeCommand(installed, "version"); err != nil || output != "bonghos 0.3.0" {
			t.Fatalf("expected v0.3.0: %v: %s", err, output)
		}
		if output, err := runWindowsSmokeCommand(installed, "--home", home, "web", "status"); err != nil || !panelHealthy(output) {
			t.Fatalf("expected a healthy panel: %v: %s", err, output)
		}
	}
	if output, err := applyWindowsSmokeUpdate(t, key, home, installed, candidate, "v0.3.0"); err != nil {
		t.Fatalf("apply signed package: %v: %s", err, output)
	}
	assertRunning()
	t.Log("Signed upgrade replaced and restarted the running portable panel")

	brokenSource := filepath.Join(dir, "broken.go")
	if err := os.WriteFile(brokenSource, []byte(`package main
import ("fmt"; "os")
func main() {
	if len(os.Args) == 2 && os.Args[1] == "version" { fmt.Println("bonghos 0.3.1"); return }
	os.Exit(1)
}
`), 0600); err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(dir, "broken.exe")
	if output, err := runWindowsSmokeCommand("go", "build", "-o", broken, brokenSource); err != nil {
		t.Fatalf("build rollback fixture: %v: %s", err, output)
	}
	if output, err := applyWindowsSmokeUpdate(t, key, home, installed, broken, "v0.3.1"); err == nil || !strings.Contains(output, "update failed, recovery files in") {
		t.Fatalf("expected updated process to fail and roll back: %v: %s", err, output)
	}
	assertRunning()
	got, err := os.ReadFile(installed)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(candidate)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("rollback did not restore the prior binary: %v", err)
	}
	t.Log("An update that fails to start restores v0.3.0 and restarts the previous panel")
}

func applyWindowsSmokeUpdate(t *testing.T, key ed25519.PrivateKey, home, installed, candidate, tag string) (string, error) {
	t.Helper()
	stage, err := os.MkdirTemp(filepath.Dir(installed), ".bonghos-upgrade-")
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.ReadFile(candidate)
	if err != nil {
		t.Fatal(err)
	}
	var zipBytes bytes.Buffer
	z := zip.NewWriter(&zipBytes)
	entry, err := z.Create("bonghos.exe")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write(exe); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	archiveName := "Bonghos-" + tag + "-windows-amd64.zip"
	manifest := []byte(fmt.Sprintf("%x  %s\n", sha256.Sum256(zipBytes.Bytes()), archiveName))
	for name, data := range map[string][]byte{
		archiveName:          zipBytes.Bytes(),
		"SHA256SUMS.txt":     manifest,
		"SHA256SUMS.txt.sig": ed25519.Sign(key, manifest),
	} {
		if err := os.WriteFile(filepath.Join(stage, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	helper := filepath.Join(stage, "update.exe")
	if err := copySmokeCandidate(installed, helper); err != nil {
		t.Fatal(err)
	}
	plan, err := json.Marshal(updatePlan{Binary: installed, Tag: tag})
	if err != nil {
		t.Fatal(err)
	}
	return runWindowsSmokeCommand(helper, "--home", home, "apply-update", string(plan))
}

func runWindowsSmokeCommand(file string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, file, args...).CombinedOutput()
	return strings.TrimSpace(string(output)), err
}
