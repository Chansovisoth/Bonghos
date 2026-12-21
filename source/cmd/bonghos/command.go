package main

import (
	"errors"
	"flag"
	"fmt"
	"slices"
)

const (
	webUsage     = "bonghos web <start|stop|restart|status|logs|enable|disable>"
	serverUsage  = "bonghos server <list|status|select|import|start|stop|restart|force-stop>"
	userUsage    = "bonghos user <list|invite|disable|enable|revoke-sessions|reset-password|reset-credentials>"
	backupUsage  = "bonghos backup <create|list|verify|restore> ..."
	serviceUsage = "bonghos service <install|repair|uninstall|status>"
	consoleUsage = "bonghos console [--server ID|SLUG] [--direct]"
)

func commandAndArgs(args []string) (string, []string) {
	if len(args) == 0 {
		return "web", []string{"start"}
	}
	return args[0], args[1:]
}

func helpRequested(args []string) bool {
	return len(args) == 1 && (args[0] == "help" || args[0] == "-h" || args[0] == "--help")
}

// checkVerb validates command names before commands open the runtime database.
func checkVerb(args []string, usage string, allowed ...string) (bool, error) {
	if helpRequested(args) {
		fmt.Println("Usage:", usage)
		return false, nil
	}
	if len(args) == 0 {
		return false, fmt.Errorf("usage: %s", usage)
	}
	if !slices.Contains(allowed, args[0]) {
		return false, fmt.Errorf("unknown action %q; usage: %s", args[0], usage)
	}
	return true, nil
}

func noArgs(args []string, usage string) (bool, error) {
	if helpRequested(args) {
		fmt.Println("Usage:", usage)
		return false, nil
	}
	if len(args) != 0 {
		return false, fmt.Errorf("usage: %s", usage)
	}
	return true, nil
}

// parseFlags returns false when the flag package handled help successfully.
func parseFlags(fs *flag.FlagSet, args []string, operands int) (bool, error) {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return false, nil
		}
		return false, err
	}
	if fs.NArg() != operands {
		return false, fmt.Errorf("unexpected arguments; run bonghos %s --help", fs.Name())
	}
	return true, nil
}
