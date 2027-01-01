package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/app"
)

func defaultHome() string                                           { return "" }
func platformCommand(home, cmd string, args []string) (bool, error) { return false, nil }
func cmdUpdate(home string, args []string) error {
	opts, err := parseUpdateArgs(args, true)
	if err != nil || opts.help {
		return err
	}
	channel, err := resolveUpdateChannel(home, opts)
	if err != nil {
		return err
	}
	current := "v" + strings.TrimPrefix(version, "v")
	if opts.check {
		list, err := fetchReleases()
		if err != nil {
			return err
		}
		release, found, err := selectUpdateWithAsset(list, current, channel, func(string) string {
			return "bonghos-linux-" + runtime.GOARCH
		})
		if err != nil {
			return err
		}
		if !found {
			fmt.Printf("No newer release is available for Bonghos %s on the %s channel.\n", current, channel)
			return nil
		}
		fmt.Println(updateSummaryMode(current, release, channel, opts.channel != "", true))
		fmt.Println("On Linux the channel only affects this check; run bonghos update to update from your source checkout.")
		return nil
	}
	checkout := opts.source
	if checkout == "" {
		data, err := os.ReadFile(filepath.Join(home, "system", "config", "installer.path"))
		if err != nil {
			return errors.New("use bonghos update --source DIR to select your Git checkout")
		}
		checkout = strings.TrimSuffix(string(data), "\n")
		if !filepath.IsAbs(checkout) {
			if !filepath.IsLocal(checkout) {
				return errors.New("invalid recorded source path")
			}
			checkout = filepath.Join(home, checkout)
		}
	}
	checkout, err = filepath.Abs(checkout)
	if err != nil {
		return err
	}
	script := filepath.Join(checkout, "setup.sh")
	if st, err := os.Lstat(script); err != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("cannot find %s; use bonghos update --source DIR", script)
	}
	root, err := exec.Command("git", "-C", checkout, "rev-parse", "--show-prefix").Output()
	if err != nil || strings.TrimSpace(string(root)) != "" {
		return errors.New("use the root of a Bonghos Git checkout with --source DIR")
	}
	status := exec.Command("git", "-C", checkout, "status", "--porcelain")
	output, err := status.Output()
	if err != nil || len(output) > 0 {
		return errors.New("update requires a clean Git checkout")
	}
	scriptBody, err := os.ReadFile(script)
	if err != nil {
		return err
	}
	candidate, err := checkoutVersion(scriptBody)
	if err != nil {
		return err
	}
	// No downgrade gate here: setup.sh pulls first, so the checkout
	// version can legitimately lag the installed one until then. The
	// pulled installer refuses a candidate older than the installed
	// version before building or stopping anything.
	fmt.Printf("Current: %s\nCheckout: %s (before pull)\nChannel: %s\nSource: %s (Linux updates follow this checkout, not release assets)\n", current, candidate, channel, checkout)
	if opts.channel == "prerelease" {
		fmt.Println("This records the prerelease channel for update checks; Linux still updates from this checkout. Switch back with: bonghos update --stable")
	}
	if !opts.yes {
		if !stdinInteractive() {
			return errors.New("update needs confirmation; rerun with --yes in a non-interactive session")
		}
		fmt.Print("Update? [y/N] ")
		if !strings.EqualFold(readLine(), "y") {
			fmt.Println("Update cancelled; nothing was changed.")
			return nil
		}
	}
	cmd := exec.Command("bash", script, "--update", "--pull", "--yes", "--home", home)
	cmd.Dir = checkout
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		// A failed update must not switch the stored channel.
		return err
	}
	if opts.channel != "" {
		if err := persistUpdateChannel(home, channel); err != nil {
			return fmt.Errorf("update succeeded but the %s channel was not saved: %w", channel, err)
		}
	}
	return nil
}

func localControls(a *app.App) (func(), error) { return func() {}, nil }

// platformRecoveryHooks stops the candidate panel service when it is
// this home's unit, and restarts the units the journal recorded.
func platformRecoveryHooks() recoveryHooks {
	return recoveryHooks{
		stopPanel: func(home string, journal *updateJournal) error {
			ours := false
			if out, err := exec.Command("systemctl", "--user", "show", "--property=WorkingDirectory", "--value", "bonghos.service").Output(); err == nil &&
				strings.TrimSpace(string(out)) == home {
				ours = true
			}
			active := exec.Command("systemctl", "--user", "is-active", "--quiet", "bonghos.service").Run() == nil
			if ours && active {
				if err := exec.Command("systemctl", "--user", "stop", "bonghos.service").Run(); err != nil {
					return err
				}
			}
			for _, unit := range journal.GameUnits {
				if exec.Command("systemctl", "--user", "is-active", "--quiet", unit).Run() == nil {
					if err := exec.Command("systemctl", "--user", "stop", unit).Run(); err != nil {
						return err
					}
				}
			}
			for i := 0; i < 300; i++ {
				if panelExited(home) {
					return nil
				}
				time.Sleep(100 * time.Millisecond)
			}
			return errors.New("the panel is still running; stop it first, then rerun recover-update")
		},
		restart: func(home string, journal *updateJournal) error {
			var problems error
			if journal.PanelWasActive {
				if err := exec.Command("systemctl", "--user", "start", "bonghos.service").Run(); err != nil {
					problems = errors.Join(problems, err)
				}
			}
			for _, unit := range journal.GameUnits {
				if err := exec.Command("systemctl", "--user", "start", unit).Run(); err != nil {
					problems = errors.Join(problems, fmt.Errorf("could not restart %s: %w", unit, err))
				}
			}
			return problems
		},
	}
}
