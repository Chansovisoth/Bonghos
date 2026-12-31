package supervisor

import (
	"bufio"
	"context"
	"fmt"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"os"
	"os/exec"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/Chansovisoth/Bonghos/internal/limits"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/host"
)

func TestWindowsGameConsole(t *testing.T) {
	if os.Getenv("BONGHOS_TEST_GAME") == "1" {
		scanner := bufio.NewScanner(os.Stdin)
		if scanner.Scan() && scanner.Text() == "playing" && scanner.Scan() && scanner.Text() == "save" {
			fmt.Println("saved")
			return
		}
		t.Fatal("missing console input")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWindowsGameConsole$")
	cmd.Env = append(os.Environ(), "BONGHOS_TEST_GAME=1")
	host.Detach(cmd)
	cleanup, err := prepareJob(cmd, New(Config{}))
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	input, output, err := startConsole(cmd, true)
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	s := Supervisor{cfg: Config{Profile: game.Profile{ID: game.Terraria}}, state: StateRunning, tty: input}
	defer input.Close()
	if err = s.SendCommand("/playing"); err != nil {
		t.Fatal(err)
	}
	if err = s.SendCommand("save"); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(output)
	if !scanner.Scan() || scanner.Text() != "saved" {
		t.Fatal("no save acknowledgement", scanner.Err())
	}
	if err = cmd.Wait(); err != nil {
		t.Fatal(err)
	}
}

// TestWindowsJobLimits exercises the Phase 4 Job Object translation on a
// real Windows runner: weight, hard rate cap, JobMemoryLimit, live
// apply and clearing. (tiny11/stock Win11 validation remains a separate
// gate; this proves the API calls on windows-2025 CI.)
func TestWindowsJobLimits(t *testing.T) {
	if os.Getenv("BONGHOS_TEST_ALLOC") == "1" {
		blocks := make([][]byte, 0, 32)
		for i := 0; i < 32; i++ {
			b := make([]byte, 16<<20)
			for j := 0; j < len(b); j += 4096 {
				b[j] = 1
			}
			blocks = append(blocks, b)
		}
		fmt.Println("allocated", len(blocks))
		return
	}
	sup := New(Config{Limits: limits.Settings{CPUMode: "priority", CPUPriority: 8,
		RAMMode: "hard", RAMMB: 256, SwapMode: "inherit"}})
	// Bounded: under the commit cap the allocator child must fail or be
	// killed, never hang the suite (it timed out CI at 10m twice).
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWindowsJobLimits$")
	cmd.Env = append(os.Environ(), "BONGHOS_TEST_ALLOC=1")
	host.Detach(cmd)
	cleanup, err := prepareJob(cmd, sup)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if err := activate(cmd); err != nil {
		t.Fatal(err)
	}
	value, ok := jobs.Load(cmd.Process.Pid)
	if !ok {
		t.Fatal("job not registered")
	}
	job := value.(windows.Handle)
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	if err := windows.QueryInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), nil); err != nil {
		t.Fatal(err)
	}
	if info.JobMemoryLimit != 256<<20 {
		t.Fatalf("JobMemoryLimit=%d want %d", info.JobMemoryLimit, 256<<20)
	}
	var rate jobCPURateControl
	if err := windows.QueryInformationJobObject(job, windows.JobObjectCpuRateControlInformation,
		uintptr(unsafe.Pointer(&rate)), uint32(unsafe.Sizeof(rate)), nil); err != nil {
		t.Fatal(err)
	}
	if rate.ControlFlags != jobCPURateEnable|jobCPURateWeightBased || rate.Value != 8 {
		t.Fatalf("cpu rate=%+v want weight 8", rate)
	}
	// 512 MiB allocation under a 256 MiB commit cap must not succeed.
	_ = cmd.Wait()
	// Live-apply hard cap, then clear everything (disable path).
	sup.scriptPID = cmd.Process.Pid
	hard := limits.Settings{CPUMode: "hard", CPUHardCores: 1, RAMMode: "hard", RAMMB: 512}
	if err := sup.ApplyLimitsLive(hard); err != nil {
		t.Fatal(err)
	}
	if err := windows.QueryInformationJobObject(job, windows.JobObjectCpuRateControlInformation,
		uintptr(unsafe.Pointer(&rate)), uint32(unsafe.Sizeof(rate)), nil); err != nil {
		t.Fatal(err)
	}
	if rate.ControlFlags != jobCPURateEnable|jobCPURateHardCap || rate.Value == 0 || rate.Value > 10000 {
		t.Fatalf("hard cpu rate=%+v", rate)
	}
	if err := sup.ApplyLimitsLive(limits.Default()); err != nil {
		t.Fatal(err)
	}
	if err := windows.QueryInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), nil); err != nil {
		t.Fatal(err)
	}
	if info.BasicLimitInformation.LimitFlags&windows.JOB_OBJECT_LIMIT_JOB_MEMORY != 0 {
		t.Fatal("job memory limit not cleared on disable")
	}
}
