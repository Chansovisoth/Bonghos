package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Chansovisoth/Bonghos/internal/app"
)

func defaultHome() string                                           { return "" }
func platformCommand(home, cmd string, args []string) (bool, error) { return false, nil }
func cmdUpdate(home string, args []string) error {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	source := fs.String("source", "", "Source checkout")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("usage: bonghos update [--source DIR]")
	}
	checkout := *source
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
	checkout, err := filepath.Abs(checkout)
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
	cmd := exec.Command("bash", script, "--update", "--pull", "--home", home)
	cmd.Dir = checkout
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func localControls(a *app.App) (func(), error) { return func() {}, nil }
