package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/mod/semver"
	"golang.org/x/term"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/updatecheck"
)

type updateOptions struct {
	channel string // explicit "stable"/"prerelease", "" = stored channel
	check   bool
	yes     bool
	help    bool
	source  string
}

func updateUsage(w io.Writer, allowSource bool) {
	fmt.Fprint(w, `Usage: bonghos update [flags]

Update this installation from the signed release channel (Windows) or the
recorded source checkout (Linux).

Flags:
  --prerelease  Switch to the prerelease channel (includes release candidates)
  --stable      Switch back to the stable channel
  --check       Check for an update without installing it
  --yes         Skip the confirmation prompt (required when not interactive)
`)
	if allowSource {
		fmt.Fprint(w, "  --source DIR  Source checkout to update from (Linux)\n")
	}
	fmt.Fprint(w, `
The channel is sticky: once on prerelease, plain "bonghos update" keeps
offering prereleases. Switch back any time with "bonghos update --stable";
updates never downgrade, so a stable switch waits until stable catches up.
`)
}

func parseUpdateArgs(args []string, allowSource bool) (updateOptions, error) {
	return parseUpdateArgsTo(args, allowSource, os.Stdout)
}

func parseUpdateArgsTo(args []string, allowSource bool, out io.Writer) (updateOptions, error) {
	var opts updateOptions
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	pre := fs.Bool("prerelease", false, "")
	stable := fs.Bool("stable", false, "")
	fs.BoolVar(&opts.check, "check", false, "")
	fs.BoolVar(&opts.yes, "yes", false, "")
	if allowSource {
		fs.StringVar(&opts.source, "source", "", "")
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			updateUsage(out, allowSource)
			opts.help = true
			return opts, nil
		}
		return opts, fmt.Errorf("%v (try: bonghos update --help)", err)
	}
	if fs.NArg() != 0 {
		return opts, errors.New("usage: bonghos update [--prerelease|--stable] [--check] [--yes] (try: bonghos update --help)")
	}
	if *pre && *stable {
		return opts, errors.New("choose only one of --prerelease and --stable")
	}
	if *pre {
		opts.channel = "prerelease"
	}
	if *stable {
		opts.channel = "stable"
	}
	return opts, nil
}

// resolveUpdateChannel returns the effective channel: explicit flag wins,
// otherwise the stored sticky channel, defaulting to stable. A prerelease
// build with no stored channel stays on prerelease so rc installs keep
// receiving release candidates until switched back.
func resolveUpdateChannel(home string, opts updateOptions) (string, error) {
	if opts.channel != "" {
		return opts.channel, nil
	}
	cfg, err := config.Load(home)
	if err != nil {
		return "", err
	}
	if cfg.UpdateChannel != "" {
		if cfg.UpdateChannel != "stable" && cfg.UpdateChannel != "prerelease" {
			return "", fmt.Errorf("update_channel must be \"stable\" or \"prerelease\", not %q", cfg.UpdateChannel)
		}
		return cfg.UpdateChannel, nil
	}
	if semver.Prerelease("v"+strings.TrimPrefix(version, "v")) != "" {
		return "prerelease", nil
	}
	return "stable", nil
}

// checkoutVersion extracts BONGHOS_VERSION from a setup.sh body.
func checkoutVersion(setupScript []byte) (string, error) {
	for _, line := range strings.Split(string(setupScript), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), `BONGHOS_VERSION="`); ok {
			if version, _, found := strings.Cut(rest, `"`); found && semver.IsValid("v"+strings.TrimPrefix(version, "v")) {
				return "v" + strings.TrimPrefix(version, "v"), nil
			}
			break
		}
	}
	return "", errors.New("could not read BONGHOS_VERSION from setup.sh")
}

func persistUpdateChannel(home, channel string) error {
	if channel != "stable" && channel != "prerelease" {
		return fmt.Errorf("update_channel must be \"stable\" or \"prerelease\", not %q", channel)
	}
	cfg, err := config.Load(home)
	if err != nil {
		return err
	}
	if cfg.UpdateChannel == channel {
		return nil
	}
	cfg.UpdateChannel = channel
	if err := os.MkdirAll(filepath.Join(home, config.DirConfig), 0o700); err != nil {
		return err
	}
	return config.Save(home, cfg)
}

type githubRelease = updatecheck.Release

// fetchReleases reads the public releases Atom feed, not the GitHub API,
// so update checks never burn the 60/hour unauthenticated API quota.
func fetchReleases() ([]githubRelease, error) {
	return updatecheck.Fetch(context.Background(), version)
}

// selectUpdateWithAsset picks the newest channel upgrade that actually
// publishes the platform asset, verified via the expanded-assets page.
func selectUpdateWithAsset(list []githubRelease, current, channel string, assetName func(tag string) string) (githubRelease, bool, error) {
	for {
		release, found := selectUpdateRelease(list, current, channel, nil)
		if !found {
			return release, false, nil
		}
		ok, err := updatecheck.HasAsset(context.Background(), version, release.Tag, assetName(release.Tag))
		if err != nil {
			return release, false, err
		}
		if ok {
			return release, true, nil
		}
		next := make([]githubRelease, 0, len(list)-1)
		for _, r := range list {
			if r.Tag != release.Tag {
				next = append(next, r)
			}
		}
		list = next
	}
}

// fetchRelease downloads a release asset (signed ZIP, checksums).
func fetchRelease(url string, limit int64) ([]byte, error) {
	client := &http.Client{Timeout: 3 * time.Minute}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Bonghos/"+version)
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("release download failed: %s", res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("release download is too large")
	}
	return data, nil
}

// selectUpdateRelease picks the newest release on the channel that is a
// strict upgrade from current. Stable excludes prereleases; prerelease
// includes both, so rc installs move to the matching stable release.
// Anything at or below current is never selected (no downgrades).
func selectUpdateRelease(list []githubRelease, current, channel string, assetName func(tag string) string) (githubRelease, bool) {
	var best githubRelease
	found := false
	for _, release := range list {
		if !semver.IsValid(release.Tag) {
			continue
		}
		if channel != "prerelease" && (release.Prerelease || semver.Prerelease(release.Tag) != "") {
			continue
		}
		if semver.Compare(release.Tag, current) <= 0 {
			continue
		}
		if assetName != nil && !slices.Contains(release.Assets, assetName(release.Tag)) {
			continue
		}
		if !found || semver.Compare(release.Tag, best.Tag) > 0 {
			best, found = release, true
		}
	}
	return best, found
}

func updateSummary(current string, target githubRelease, channel string, switching bool) string {
	return updateSummaryMode(current, target, channel, switching, false)
}

func updateSummaryMode(current string, target githubRelease, channel string, switching, checkOnly bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Current: %s\nAvailable: %s", current, target.Tag)
	if target.Prerelease {
		b.WriteString(" (prerelease, signed)")
	} else {
		b.WriteString(" (signed)")
	}
	fmt.Fprintf(&b, "\nChannel: %s", channel)
	if target.Prerelease {
		b.WriteString("\nPrerelease builds may be less tested.")
	}
	if switching && checkOnly {
		fmt.Fprintf(&b, "\nCheck only: your channel is unchanged. Run bonghos update --%s to switch.", channel)
	} else if switching && channel == "prerelease" {
		b.WriteString("\nThis switches you to the prerelease channel.\nFuture updates will include prereleases until you run:\n  bonghos update --stable")
	} else if switching && channel == "stable" {
		b.WriteString("\nThis switches you back to the stable channel.")
	}
	return b.String()
}

// confirmUpdate prints the summary and asks before proceeding. Interactive
// terminals prompt [y/N]; non-interactive runs must pass --yes.
func confirmUpdate(out io.Writer, in io.Reader, interactive, yes bool, current string, target githubRelease, channel string, switching bool) (bool, error) {
	fmt.Fprintln(out, updateSummary(current, target, channel, switching))
	if yes {
		return true, nil
	}
	if !interactive {
		return false, errors.New("update needs confirmation; rerun with --yes in a non-interactive session")
	}
	fmt.Fprint(out, "Update? [y/N] ")
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && line == "" {
		return false, err
	}
	return strings.EqualFold(strings.TrimSpace(line), "y"), nil
}

func stdinInteractive() bool {
	return term.IsTerminal(int(os.Stdin.Fd()))
}
