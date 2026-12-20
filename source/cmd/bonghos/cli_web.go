package main

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"strconv"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/runtime/systemd"
)

func cmdWeb(home string, args []string) error {
	ok, err := checkVerb(args, webUsage, "start", "stop", "restart", "status", "logs", "enable", "disable")
	if !ok {
		return err
	}
	verb := args[0]
	var follow bool
	lines := 50
	if verb == "logs" {
		flags := flag.NewFlagSet("web logs", flag.ContinueOnError)
		flags.BoolVar(&follow, "follow", false, "follow new log entries")
		flags.IntVar(&lines, "lines", lines, "number of recent entries to show")
		if ok, err := parseFlags(flags, args[1:], 0); !ok {
			return err
		}
		if lines < 0 {
			return errors.New("--lines must be non-negative")
		}
	} else if ok, err := noArgs(args[1:], "bonghos web "+verb); !ok {
		return err
	}
	if !systemd.Available() {
		return errors.New("background panel control requires a systemd user session; run 'bonghos serve' for foreground mode")
	}
	unit := systemd.ServiceControlPlane
	if err := systemd.CheckHome(unit, home); err != nil {
		return err
	}

	switch verb {
	case "start", "restart", "enable":
		cfg, err := config.Load(home)
		if err != nil {
			return err
		}
		if verb == "enable" {
			if err := systemd.Enable(unit); err != nil {
				return err
			}
		}
		if verb == "restart" {
			err = systemd.Restart(unit)
		} else {
			err = systemd.Start(unit)
		}
		if err != nil {
			return err
		}
		fmt.Printf("Web panel start requested. Open http://%s\n", net.JoinHostPort(cfg.BindAddress, strconv.Itoa(cfg.Port)))
		if verb == "enable" {
			fmt.Println("Automatic startup enabled for the systemd user manager.")
			if hint, err := systemd.LingerHint(); err == nil {
				fmt.Println("To start before login if lingering is off:", hint)
			}
		}
	case "stop":
		if err := systemd.Stop(unit); err != nil {
			return err
		}
		fmt.Println("Web panel stopped.")
	case "status":
		fmt.Print(systemd.Status(unit))
	case "logs":
		return systemd.Logs(unit, lines, follow)
	case "disable":
		if err := systemd.Disable(unit); err != nil {
			return err
		}
		fmt.Println("Automatic Web panel startup disabled.")
	}
	return nil
}
