package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/energye/systray"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/Chansovisoth/Bonghos/internal/app"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/host"
	"github.com/Chansovisoth/Bonghos/internal/operations"
)

func defaultHome() string {
	dir := executableDir()
	data, err := os.ReadFile(filepath.Join(dir, "bonghos.home"))
	if err == nil && filepath.IsAbs(string(data)) {
		return string(data)
	}
	return dir
}
func pointer(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
func notify(message string) {
	windows.MessageBox(0, pointer(message), pointer("Bonghos"), windows.MB_OK)
}
func confirm(message string) bool {
	result, _ := windows.MessageBox(0, pointer(message), pointer("Bonghos"), windows.MB_YESNO|windows.MB_DEFBUTTON2)
	return result == 6
}
func openDesktop(path string) error {
	return windows.ShellExecute(0, pointer("open"), pointer(path), nil, nil, windows.SW_SHOWNORMAL)
}
func platformCommand(home, cmd string, args []string) (bool, error) {
	if flag.NArg() == 0 {
		if hwnd, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleWindow").Call(); hwnd != 0 {
			var ids [2]uint32
			if count, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&ids[0])), 2); count == 1 {
				windows.NewLazySystemDLL("user32.dll").NewProc("ShowWindow").Call(hwnd, 0)
			}
		}
		err := desktop(home)
		if err != nil {
			notify(err.Error())
		}
		return true, err
	}
	switch cmd {
	case "windows-service":
		return true, svc.Run("Bonghos", panelService{home})
	case "service":
		if helpRequested(args) {
			fmt.Println("Usage:", serviceUsage)
			return true, nil
		}
		if len(args) != 1 {
			return true, errors.New(serviceUsage)
		}
		return true, serviceCommand(home, args[0])
	case "web":
		if helpRequested(args) {
			fmt.Println("Usage:", webUsage)
			return true, nil
		}
		if len(args) != 1 {
			return true, errors.New(webUsage)
		}
		switch args[0] {
		case "start":
			return true, startPanel(home)
		case "status":
			_, err := control(home, "list", nil)
			if err == nil {
				fmt.Println(panelURL(home))
			}
			return true, err
		case "restart":
			_, err := control(home, "restart-web", nil)
			return true, err
		case "stop":
			_, err := control(home, "stop-web", nil)
			return true, err
		case "enable":
			return true, serviceCommand(home, "install")
		case "disable":
			return true, serviceCommand(home, "uninstall")
		case "logs":
			data, err := os.ReadFile(filepath.Join(home, config.DirLogs, "bonghos.log"))
			fmt.Print(string(data))
			return true, err
		}
		return true, errors.New(webUsage)
	case "apply-update":
		return true, applyUpdate(home, args)
	}
	return false, nil
}
func desktop(home string) error {
	if _, err := control(home, "list", nil); err != nil {
		var count int
		if _, err := os.Stat(filepath.Join(home, config.FileDatabase)); err == nil {
			a, err := app.New(home, nil)
			if err != nil {
				return err
			}
			err = a.DB.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
			a.Close()
			if err != nil {
				return err
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		if count == 0 {
			home, err = setupBrowser(home, openDesktop, notify)
			if err != nil {
				return err
			}
			if home != executableDir() {
				if err = config.AtomicWrite(filepath.Join(executableDir(), "bonghos.home"), []byte(home), 0600); err != nil {
					return err
				}
			}
		}
		if err = startPanel(home); err != nil {
			return err
		}
	}
	release, err := operations.RuntimeLock(home, 0, ".tray.lock")
	if errors.Is(err, operations.ErrLockBusy) {
		// Another tray instance owns the icon; just open the panel.
		openBrowser(openDesktop, "Panel", panelURL(home), notify)
		return nil
	}
	if err != nil {
		return err
	}
	defer release()
	systray.Run(func() {
		// Open the panel only once the tray is registered, and never
		// let a missing browser abort the tray: openBrowser shows the
		// panel address instead. In a goroutine because notify blocks.
		go openBrowser(openDesktop, "Panel", panelURL(home), notify)
		systray.SetIcon(trayIcon)
		systray.SetTooltip("Bonghos")
		add := func(label string, action func() error) {
			systray.AddMenuItem(label, label).Click(func() {
				go func() {
					if err := action(); err != nil {
						notify(err.Error())
					}
				}()
			})
		}
		add("Open Panel", func() error {
			openBrowser(openDesktop, "Panel", panelURL(home), notify)
			return nil
		})
		add("Check for Updates…", func() error { return checkUpdate(home, true, updateOptions{}) })
		add("Open Data Folder", func() error { return openDesktop(home) })
		systray.AddSeparator()
		for _, item := range []struct{ label, action string }{{"Restart Web UI", "restart-web"}, {"Restart", "restart"}, {"Shutdown", "shutdown"}} {
			add(item.label, func() error {
				games, err := control(home, "list", nil)
				if err != nil {
					return err
				}
				if item.action != "restart-web" && !confirmGames(item.label, games) {
					return nil
				}
				_, err = control(home, item.action, games)
				if err == nil && item.action == "shutdown" {
					systray.Quit()
				}
				return err
			})
		}
		go func() {
			for {
				time.Sleep(3 * time.Second)
				if _, err := control(home, "list", nil); err != nil {
					time.Sleep(5 * time.Second)
					if _, err = control(home, "list", nil); err != nil {
						systray.Quit()
						return
					}
				}
			}
		}()
	}, func() {})
	return nil
}
func confirmGames(label string, games []app.RunningGame) bool {
	text := label + " Bonghos?"
	if len(games) > 0 {
		text += "\nThese games will stop:"
		for _, g := range games {
			text += "\n" + g.Name
		}
	}
	return confirm(text)
}

//go:embed bonghos-tray.ico
var trayIcon []byte

type panelService struct{ home string }

func (s panelService) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- runPanel(ctx, s.home) }()
	state := svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	status <- state
	for {
		select {
		case req := <-requests:
			switch req.Cmd {
			case svc.Interrogate:
				status <- state
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending}
				cancel()
			}
		case err := <-done:
			if err != nil {
				return true, 1
			}
			return false, 0
		}
	}
}
func serviceCommand(home, action string) error {
	manager, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer manager.Disconnect()
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	service, err := manager.OpenService("Bonghos")
	if action == "install" || action == "repair" {
		if err == nil {
			defer service.Close()
			cfg, e := service.Config()
			if e != nil {
				return e
			}
			if action == "install" && host.ServiceAccess(home) == "" {
				return errors.New("service already registered elsewhere. Use service repair after moving Bonghos")
			}
			if !strings.EqualFold(cfg.ServiceStartName, "NT SERVICE\\Bonghos") {
				return errors.New("another service owns this name")
			}
			cfg.BinaryPathName = windows.ComposeCommandLine([]string{exe, "--home", home, "windows-service"})
			if e = service.UpdateConfig(cfg); e != nil {
				return e
			}
		} else {
			service, err = manager.CreateService("Bonghos", exe, mgr.Config{DisplayName: "Bonghos", StartType: mgr.StartAutomatic, ServiceStartName: "NT SERVICE\\Bonghos", SidType: windows.SERVICE_SID_TYPE_UNRESTRICTED}, "--home", home, "windows-service")
			if err != nil {
				return err
			}
			defer service.Close()
		}
		if host.ServiceAccess(home) == "" {
			return errors.New("could not verify the registered service account and home")
		}
		if err = config.InitHome(home); err != nil {
			return err
		}
		fmt.Println("Bonghos service registered. Start the service after closing the desktop panel.")
		return nil
	}
	if err != nil {
		return err
	}
	defer service.Close()
	if action == "uninstall" {
		if host.ServiceAccess(home) == "" {
			return errors.New("service registration does not match this Bonghos home")
		}
		return service.Delete()
	}
	if action == "status" {
		state, e := service.Query()
		fmt.Println(state.State)
		return e
	}
	return errors.New(serviceUsage)
}
func startPanel(home string) error {
	if _, err := control(home, "list", nil); err == nil {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	manager, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(manager)
	h, e := windows.OpenService(manager, pointer("Bonghos"), windows.SERVICE_QUERY_CONFIG|windows.SERVICE_START)
	if e == nil {
		service := &mgr.Service{Name: "Bonghos", Handle: h}
		defer service.Close()
		cfg, e := service.Config()
		if e != nil {
			return e
		}
		if cfg.BinaryPathName != windows.ComposeCommandLine([]string{exe, "--home", home, "windows-service"}) {
			return errors.New("check service path with bonghos.exe service repair")
		}
		if e = service.Start(); e != nil && !errors.Is(e, windows.ERROR_SERVICE_ALREADY_RUNNING) {
			return e
		}
	} else if !errors.Is(e, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return fmt.Errorf("start the Bonghos service from an elevated terminal: %w", e)
	} else {
		cmd := exec.Command(exe, "--home", home, "serve")
		host.Detach(cmd)
		if err = cmd.Start(); err != nil {
			return err
		}
		go cmd.Wait()
	}
	for i := 0; i < 100; i++ {
		time.Sleep(100 * time.Millisecond)
		if _, err = control(home, "list", nil); err == nil {
			return nil
		}
	}
	return fmt.Errorf("panel startup failed: %w", err)
}

type localMessage struct {
	Version string
	Action  string
	Games   []app.RunningGame
	Error   string
}

func control(home, action string, games []app.RunningGame) ([]app.RunningGame, error) {
	reply, err := panelRequest(home, localMessage{Action: action, Games: games})
	return reply.Games, err
}
func panelRequest(home string, request localMessage) (localMessage, error) {
	var reply localMessage
	conn, err := host.Dial(filepath.Join(home, config.DirRuntime, "panel.pipe"), time.Second)
	if err != nil {
		return reply, err
	}
	defer conn.Close()
	timeout := 10 * time.Minute
	if request.Action == "version" {
		timeout = 5 * time.Second
	}
	conn.SetDeadline(time.Now().Add(timeout))
	if err = json.NewEncoder(conn).Encode(request); err != nil {
		return reply, err
	}
	if err = json.NewDecoder(io.LimitReader(conn, 1<<20)).Decode(&reply); err != nil {
		return reply, err
	}
	if reply.Error != "" {
		return reply, errors.New(reply.Error)
	}
	return reply, nil
}
func localControls(a *app.App) (func(), error) {
	listener, err := host.Listen(filepath.Join(a.Home, config.DirRuntime, "panel.pipe"))
	if err != nil {
		return nil, err
	}
	// Let a shutdown acknowledgement reach the updater before leaving the process.
	var workers sync.WaitGroup
	workers.Add(1)
	go func() {
		defer workers.Done()
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			workers.Add(1)
			go func() {
				defer workers.Done()
				defer conn.Close()
				conn.SetReadDeadline(time.Now().Add(5 * time.Second))
				var req, reply localMessage
				if err := json.NewDecoder(io.LimitReader(conn, 65536)).Decode(&req); err != nil {
					return
				}
				var err error
				if req.Action == "version" {
					reply.Version = app.Version
				} else if req.Action == "list" {
					reply.Games, err = a.RunningGames()
				} else if req.Action == "stop-web-for-update" {
					// The updater holds .lifecycle.lock; this path
					// must not try to take it again.
					err = a.RequestUpdateStop()
				} else {
					err = a.RequestLifecycle(req.Action, req.Games, 0, "Windows", "local")
				}
				if err != nil {
					reply.Error = err.Error()
				}
				conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
				json.NewEncoder(conn).Encode(reply)
			}()
		}
	}()
	return func() { listener.Close(); workers.Wait() }, nil
}

// platformRecoveryHooks stops a candidate panel through the
// updater-owned stop path (the recovery process may itself hold the
// lifecycle lock next) and restarts what the journal recorded.
func platformRecoveryHooks() recoveryHooks {
	return recoveryHooks{
		stopPanel: func(home string, journal *updateJournal) error {
			if _, err := control(home, "list", nil); err != nil && panelExited(home) {
				return stopJournalGames(home, journal)
			}
			if _, err := control(home, "stop-web-for-update", nil); err != nil {
				// An older candidate may not know the action; the
				// ordinary stop still works when no updater holds
				// the lifecycle lock.
				if _, err := control(home, "stop-web", nil); err != nil {
					return err
				}
			}
			exited := false
			for i := 0; i < 300; i++ {
				if _, err := control(home, "list", nil); err != nil && panelExited(home) {
					exited = true
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
			if !exited {
				return errors.New("panel did not exit within 30 seconds")
			}
			return stopJournalGames(home, journal)
		},
		restart: func(home string, journal *updateJournal) error {
			var problems error
			if err := exec.Command(journal.Binary, "--home", home, "web", "start").Run(); err != nil {
				problems = errors.Join(problems, err)
			}
			for _, game := range journal.Games {
				cmd := exec.Command(journal.Binary, "--home", home, "server", "start", "--server", fmt.Sprint(game.ID))
				output, err := cmd.CombinedOutput()
				if err != nil && !strings.Contains(string(output), "already running") {
					problems = errors.Join(problems, fmt.Errorf("could not restart %s: %w", game.Name, err))
				}
			}
			if journal.Desktop {
				problems = errors.Join(problems, exec.Command(journal.Binary, "--home", home).Start())
			}
			return problems
		},
	}
}
