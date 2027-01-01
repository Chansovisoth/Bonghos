package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/config"
)

func TestSelectUpdateReleaseChannels(t *testing.T) {
	releases := []githubRelease{
		{Tag: "v0.3.1-rc.1", Prerelease: true, Assets: []string{"Bonghos-v0.3.1-rc.1-windows-amd64.zip"}},
		{Tag: "v0.3.0", Assets: []string{"Bonghos-v0.3.0-windows-amd64.zip"}},
	}
	asset := func(tag string) string { return "Bonghos-" + tag + "-windows-amd64.zip" }
	if got, ok := selectUpdateRelease(releases, "v0.3.0", "stable", asset); ok {
		t.Fatalf("stable selected %s", got.Tag)
	}
	got, ok := selectUpdateRelease(releases, "v0.3.0", "prerelease", asset)
	if !ok || got.Tag != "v0.3.1-rc.1" {
		t.Fatalf("prerelease = %+v %v", got, ok)
	}
	// rc -> stable of same version is an upgrade, never a downgrade.
	releases = append(releases, githubRelease{Tag: "v0.3.1", Assets: []string{"Bonghos-v0.3.1-windows-amd64.zip"}})
	got, ok = selectUpdateRelease(releases, "v0.3.1-rc.1", "stable", asset)
	if !ok || got.Tag != "v0.3.1" {
		t.Fatalf("rc to stable = %+v %v", got, ok)
	}
	if got, ok := selectUpdateRelease(releases, "v0.3.1", "stable", asset); ok {
		t.Fatalf("downgrade selected %s", got.Tag)
	}
}

func TestParseUpdateArgs(t *testing.T) {
	opts, err := parseUpdateArgs([]string{"--prerelease", "--yes"}, false)
	if err != nil || opts.channel != "prerelease" || !opts.yes {
		t.Fatalf("%+v %v", opts, err)
	}
	if _, err := parseUpdateArgs([]string{"--prerelease", "--stable"}, false); err == nil {
		t.Fatal("conflicting channels accepted")
	}
	if _, err := parseUpdateArgs([]string{"--source", "x"}, false); err == nil {
		t.Fatal("source accepted on release updater")
	}
	var out bytes.Buffer
	opts, err = parseUpdateArgsTo([]string{"--help"}, false, &out)
	if err != nil || !opts.help || !strings.Contains(out.String(), "--stable") || !strings.Contains(out.String(), "Switch back") {
		t.Fatalf("help %+v %v %q", opts, err, out.String())
	}
}

func TestConfirmUpdate(t *testing.T) {
	var out bytes.Buffer
	ok, err := confirmUpdate(&out, strings.NewReader("y\n"), true, false, "v0.3.0", githubRelease{Tag: "v0.3.1-rc.1", Prerelease: true}, "prerelease", true)
	if err != nil || !ok {
		t.Fatalf("%v %v", ok, err)
	}
	for _, want := range []string{"Current: v0.3.0", "Available: v0.3.1-rc.1", "prerelease channel", "less tested", "bonghos update --stable"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in %q", want, out.String())
		}
	}
	if _, err := confirmUpdate(&bytes.Buffer{}, strings.NewReader("y\n"), false, false, "v0.3.0", githubRelease{Tag: "v0.3.1"}, "stable", false); err == nil {
		t.Fatal("noninteractive without --yes accepted")
	}
	ok, err = confirmUpdate(&bytes.Buffer{}, strings.NewReader(""), false, true, "v0.3.0", githubRelease{Tag: "v0.3.1"}, "stable", false)
	if err != nil || !ok {
		t.Fatalf("--yes %v %v", ok, err)
	}
}

func TestUpdateChannelPersists(t *testing.T) {
	home := t.TempDir()
	if err := persistUpdateChannel(home, "prerelease"); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(home)
	if err != nil || cfg.UpdateChannel != "prerelease" {
		t.Fatalf("%+v %v", cfg, err)
	}
	if err := persistUpdateChannel(home, "nightly"); err == nil {
		t.Fatal("invalid channel accepted")
	}
}

func TestUpdateCheckWordingAndStableSemver(t *testing.T) {
	out := updateSummaryMode("v0.3.0", githubRelease{Tag: "v0.3.1-rc.1", Prerelease: true}, "prerelease", true, true)
	if !strings.Contains(out, "Check only: your channel is unchanged") || strings.Contains(out, "This switches you") {
		t.Fatalf("check wording: %q", out)
	}
	releases := []githubRelease{{Tag: "v0.3.2-rc.1", Assets: []string{"x"}}}
	if got, ok := selectUpdateRelease(releases, "v0.3.0", "stable", func(string) string { return "x" }); ok {
		t.Fatalf("stable selected semver prerelease %s", got.Tag)
	}
}

func TestCheckoutVersion(t *testing.T) {
	got, err := checkoutVersion([]byte("#!/usr/bin/env bash\nBONGHOS_VERSION=\"0.3.1-rc.3\"\n"))
	if err != nil || got != "v0.3.1-rc.3" {
		t.Fatalf("checkoutVersion = %q, %v", got, err)
	}
	if _, err := checkoutVersion([]byte("BONGHOS_VERSION=\"latest\"\n")); err == nil {
		t.Fatal("invalid checkout version accepted")
	}
	if _, err := checkoutVersion([]byte("echo hi\n")); err == nil {
		t.Fatal("missing checkout version accepted")
	}
}

func TestUsageSourceFlagMatchesPlatform(t *testing.T) {
	if strings.Contains(usageText(false), "--source") {
		t.Fatal("usage advertises --source where update rejects it")
	}
	if !strings.Contains(usageText(true), "[--source DIR]") {
		t.Fatal("usage hides --source where update accepts it")
	}
}
