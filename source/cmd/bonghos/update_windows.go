package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"github.com/Chansovisoth/Bonghos/internal/app"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/database"
	"github.com/Chansovisoth/Bonghos/internal/host"
	"github.com/Chansovisoth/Bonghos/internal/operations"
)

const releasesURL = "https://github.com/Chansovisoth/Bonghos/releases"

func cmdUpdate(home string, args []string) error {
	opts, err := parseUpdateArgs(args, false)
	if err != nil || opts.help {
		return err
	}
	return checkUpdate(home, false, opts)
}

type updatePlan struct {
	Binary  string
	Games   []app.RunningGame
	Desktop bool
	Tag     string
}

func checkUpdate(home string, desktop bool, opts updateOptions) error {
	channel, err := resolveUpdateChannel(home, opts)
	if err != nil {
		return err
	}
	list, err := fetchReleases()
	if err != nil {
		return err
	}
	current := "v" + strings.TrimPrefix(version, "v")
	release, found, err := selectUpdateWithAsset(list, current, channel, func(tag string) string {
		return "Bonghos-" + tag + "-windows-amd64.zip"
	})
	if err != nil {
		return err
	}
	switching := opts.channel != ""
	if !found {
		message := fmt.Sprintf("No newer Windows package is available for Bonghos %s on the %s channel.", current, channel)
		if switching && !opts.check {
			if err := persistUpdateChannel(home, channel); err != nil {
				return err
			}
			message += fmt.Sprintf(" Switched to the %s channel; updates never downgrade.", channel)
		}
		if desktop {
			notify(message)
		} else {
			fmt.Println(message)
		}
		return nil
	}
	tag, notes := release.Tag, release.Body
	manual := releasesURL + "/tag/" + tag
	summary := updateSummaryMode(current, release, channel, switching, opts.check)
	message := fmt.Sprintf("%s\n\n%s\n\nManual download: %s", summary, notes, manual)
	if opts.check {
		fmt.Println(message)
		return nil
	}
	if releaseKey == "" {
		if desktop {
			if confirm(message + "\n\nThis preview requires a manual update. Open the release page?") {
				if err := openDesktop(manual); err != nil {
					return err
				}
				if switching {
					return persistUpdateChannel(home, channel)
				}
			}
		} else {
			ok, err := confirmUpdate(os.Stdout, input, stdinInteractive(), opts.yes, current, release, channel, switching)
			if err != nil || !ok {
				return err
			}
			fmt.Println("This preview requires a manual update:", manual)
			if switching {
				return persistUpdateChannel(home, channel)
			}
		}
		return nil
	}
	if desktop {
		if !confirm(message + "\n\nInstall update now?") {
			if confirm("Open the release page for a manual download?") {
				return openDesktop(manual)
			}
			return nil
		}
	} else {
		ok, err := confirmUpdate(os.Stdout, input, stdinInteractive(), opts.yes, current, release, channel, switching)
		if err != nil || !ok {
			return err
		}
		fmt.Println(notes)
	}
	// The channel is recorded only after the verified update helper
	// has launched below; a failed download or verification must not
	// switch the stored channel.
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	stage, err := os.MkdirTemp(filepath.Dir(exe), ".bonghos-upgrade-")
	if err != nil {
		return err
	}
	launched := false
	defer func() {
		if !launched {
			os.RemoveAll(stage)
		}
	}()
	name := "Bonghos-" + tag + "-windows-amd64.zip"
	base := releasesURL + "/download/" + tag + "/"
	for _, item := range []string{"SHA256SUMS.txt", "SHA256SUMS.txt.sig", name} {
		payload, e := fetchRelease(base+item, 192<<20)
		if e != nil {
			return e
		}
		if e = os.WriteFile(filepath.Join(stage, item), payload, 0600); e != nil {
			return e
		}
	}
	if _, err = readCandidate(stage, name); err != nil {
		return err
	}
	games, err := control(home, "list", nil)
	if err != nil {
		return errors.New("start the panel before updating or use the manual download")
	}
	if len(games) > 0 {
		if desktop {
			if !confirmGames("Update", games) {
				return nil
			}
		} else if !opts.yes {
			for _, g := range games {
				fmt.Println("Stopping", g.Name)
			}
			fmt.Print("Continue? [y/N] ")
			if !strings.EqualFold(readLine(), "y") {
				return nil
			}
		}
	}
	helper := filepath.Join(stage, "update.exe")
	original, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	if err = os.WriteFile(helper, original, 0700); err != nil {
		return err
	}
	plan, err := json.Marshal(updatePlan{exe, games, desktop, tag})
	if err != nil {
		return err
	}
	cmd := exec.Command(helper, "--home", home, "apply-update", string(plan))
	if desktop {
		host.Detach(cmd)
	} else {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	launched = true
	if switching {
		if err := persistUpdateChannel(home, channel); err != nil {
			return fmt.Errorf("update launched but the %s channel was not saved: %w", channel, err)
		}
	}
	if !desktop {
		fmt.Println("Verified. The update helper will restart Bonghos and the selected games.")
	}
	return cmd.Process.Release()
}
func readCandidate(stage, name string) ([]byte, error) {
	var files [][]byte
	for _, file := range []string{name, "SHA256SUMS.txt", "SHA256SUMS.txt.sig"} {
		b, err := os.ReadFile(filepath.Join(stage, file))
		if err != nil {
			return nil, err
		}
		files = append(files, b)
	}
	return verifiedExecutable(name, files[0], files[1], files[2])
}
func applyUpdate(home string, args []string) (failure error) {
	var plan updatePlan
	if len(args) != 1 || json.Unmarshal([]byte(args[0]), &plan) != nil || !semver.IsValid(plan.Tag) || filepath.Dir(executableDir()) != filepath.Dir(plan.Binary) || !strings.HasPrefix(filepath.Base(executableDir()), ".bonghos-upgrade-") {
		return errors.New("invalid update plan")
	}
	defer func() {
		if failure != nil && plan.Desktop {
			notify(failure.Error())
		}
	}()
	if _, err := os.Stat(updateJournalPath(home)); err == nil {
		return errors.New("an interrupted update journal exists; run bonghos recover-update before updating again")
	}
	candidate, err := readCandidate(executableDir(), "Bonghos-"+plan.Tag+"-windows-amd64.zip")
	if err != nil {
		return err
	}
	temp := filepath.Join(executableDir(), "candidate.exe")
	if err = os.WriteFile(temp, candidate, 0700); err != nil {
		return err
	}
	if output, e := exec.Command(temp, "version").Output(); e != nil || "v"+strings.TrimPrefix(strings.TrimSpace(string(output)), "bonghos ") != plan.Tag || semver.Compare(plan.Tag, "v"+strings.TrimPrefix(version, "v")) <= 0 {
		return errors.New("candidate version mismatch or downgrade")
	}
	// A stale helper must not downgrade a newer installed binary.
	// This pre-check avoids stopping games for nothing; the check
	// under the lifecycle lock below is the authoritative one.
	if installed, verr := execBinaryVersion(plan.Binary); verr == nil && semver.Compare(installed, plan.Tag) >= 0 {
		return fmt.Errorf("installed Bonghos %s is not older than %s; refusing to downgrade", installed, plan.Tag)
	}
	// Journal before stopping anything, so a hard kill in the gap
	// still leaves a recovery record with the restart state.
	safety, err := os.MkdirTemp(filepath.Join(home, config.DirTemp), "upgrade-")
	if err != nil {
		return err
	}
	previous := filepath.Join(executableDir(), "previous.exe")
	candidateSum := sha256.Sum256(candidate)
	journal := &updateJournal{
		Platform: "windows", Phase: updatePhasePrepared, Tag: plan.Tag,
		Binary: plan.Binary, Previous: previous, Candidate: temp,
		CandidateSHA256: hex.EncodeToString(candidateSum[:]),
		SafetyDir:       safety, PanelWasActive: true, Desktop: plan.Desktop,
		Games: plan.Games, HelperPID: os.Getpid(),
	}
	if err = createUpdateJournal(home, journal); err != nil {
		return fmt.Errorf("could not write the update journal, refusing to update: %w", err)
	}
	published := false
	defer func() {
		if failure != nil && !published {
			_ = removeUpdateJournal(home)
		}
	}()
	setPhase := func(phase string) error {
		journal.Phase = phase
		// A failed phase update leaves the journal lagging reality;
		// recovery decides from the filesystem and binary hash.
		return writeUpdateJournal(home, journal)
	}
	if _, err = control(home, "shutdown", plan.Games); err != nil {
		return err
	}
	healthy, canResume := false, true
	restart := func() error {
		if !canResume {
			return errors.New("automatic rollback incomplete, check the backup before starting Bonghos")
		}
		if !healthy {
			if err := exec.Command(plan.Binary, "--home", home, "web", "start").Run(); err != nil {
				return err
			}
		}
		var problems error
		for _, game := range plan.Games {
			cmd := exec.Command(plan.Binary, "--home", home, "server", "start", "--server", fmt.Sprint(game.ID))
			if err := cmd.Run(); err != nil {
				problems = errors.Join(problems, fmt.Errorf("could not restart %s: %w", game.Name, err))
			}
		}
		if plan.Desktop {
			problems = errors.Join(problems, exec.Command(plan.Binary, "--home", home).Start())
		}
		return problems
	}
	defer func() {
		restartErr := restart()
		if (healthy || journal.Phase == updatePhaseRecovered) && restartErr == nil {
			_ = removeUpdateJournal(home)
		}
		failure = errors.Join(failure, restartErr)
	}()
	var release func()
	for attempt := 0; attempt < 100; attempt++ {
		release, err = operations.RuntimeLock(home, 0, ".lifecycle.lock")
		if err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		return err
	}
	defer release()
	installed, verr := execBinaryVersion(plan.Binary)
	if verr != nil {
		return fmt.Errorf("could not read the installed version, refusing to update: %w", verr)
	}
	if semver.Compare(installed, plan.Tag) >= 0 {
		return fmt.Errorf("installed Bonghos %s is not older than %s; refusing to downgrade", installed, plan.Tag)
	}
	db := filepath.Join(home, config.FileDatabase)
	snapshot := filepath.Join(safety, "bonghos.db")
	if err = database.Snapshot(db, snapshot); err != nil {
		return err
	}
	for _, item := range []string{config.FileSecretKey, config.FileConfig} {
		data, e := os.ReadFile(filepath.Join(home, item))
		if item == config.FileConfig && os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return e
		}
		if e = os.WriteFile(filepath.Join(safety, filepath.Base(item)), data, 0600); e != nil {
			return e
		}
	}
	for attempt := 0; attempt < 150; attempt++ {
		err = host.Rename(plan.Binary, previous)
		if err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		_ = removeUpdateJournal(home)
		return err
	}
	_ = setPhase(updatePhasePreviousMoved)
	if err = host.Rename(temp, plan.Binary); err != nil {
		if restoreErr := host.Rename(previous, plan.Binary); restoreErr == nil {
			_ = removeUpdateJournal(home)
			return err
		} else {
			published = true // journal must survive for recover-update
			canResume = false
			return errors.Join(err, restoreErr)
		}
	}
	published = true
	_ = setPhase(updatePhaseCandidatePublished)
	// The candidate may migrate the database from here on.
	_ = setPhase(updatePhaseCandidateStarted)
	if err = exec.Command(plan.Binary, "--home", home, "user", "list").Run(); err == nil {
		err = exec.Command(plan.Binary, "--home", home, "web", "start").Run()
	}
	if err == nil {
		reply, e := panelRequest(home, localMessage{Action: "version"})
		if e != nil || "v"+reply.Version != plan.Tag || !panelHealthy(panelURL(home)) {
			err = errors.New("updated panel failed the local version or health check")
			// This helper holds .lifecycle.lock, so the candidate
			// must stop through the updater-owned path that does
			// not retake it; then confirm exit before rollback.
			if _, e = control(home, "stop-web-for-update", nil); e == nil {
				for i := 0; i < 300; i++ {
					if _, e = control(home, "list", nil); e != nil && panelExited(home) {
						break
					}
					time.Sleep(100 * time.Millisecond)
				}
			}
		}
	}
	if err == nil {
		healthy = true
		// Journal cleared by the restart defer once games are back.
		_ = setPhase(updatePhaseHealthy)
		return nil
	}
	canResume = false
	if _, e := control(home, "list", nil); e == nil || !panelExited(home) {
		return fmt.Errorf("new panel still active, preserved recovery copy at %s; stop it and run bonghos recover-update: %w", safety, err)
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if e := os.Rename(db+suffix, filepath.Join(safety, "failed.db"+suffix)); e != nil && !os.IsNotExist(e) {
			return errors.Join(err, e)
		}
	}
	rollback := errors.Join(copyFileAtomic(snapshot, db, 0o600), host.Rename(plan.Binary, temp), copyFileAtomic(previous, plan.Binary, 0o755))
	canResume = rollback == nil
	if canResume && setPhase(updatePhaseRecovered) != nil {
		canResume = false
	}
	return errors.Join(fmt.Errorf("update failed, recovery files in %s: %w", safety, err), rollback)
}
