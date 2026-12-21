package monitoring

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

func numCPU() int      { return runtime.NumCPU() }
func LoadAvg() float64 { return 0 }

var kernel = windows.NewLazySystemDLL("kernel32.dll")

func readHostTicks() (uint64, uint64) {
	var idle, system, user uint64
	ok, _, _ := kernel.NewProc("GetSystemTimes").Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&system)), uintptr(unsafe.Pointer(&user)))
	if ok == 0 {
		return 0, 0
	}
	return system + user, idle
}
func readProcTicks(pid int) uint64 {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(h)
	var start, end, system, user windows.Filetime
	if windows.GetProcessTimes(h, &start, &end, &system, &user) != nil {
		return 0
	}
	return (uint64(system.HighDateTime+user.HighDateTime) << 32) + uint64(system.LowDateTime) + uint64(user.LowDateTime)
}
func HostMemory() (int64, int64) {
	var m struct {
		Size, Load       uint32
		Total, Available uint64
		Other            [5]uint64
	}
	m.Size = uint32(unsafe.Sizeof(m))
	kernel.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m)))
	return int64(m.Total), int64(m.Available)
}
func ProcessRSS(pid int) int64 {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ, false, uint32(pid))
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(h)
	var stats struct {
		Size, Faults  uint32
		Peak, Working uintptr
		Other         [6]uintptr
	}
	stats.Size = uint32(unsafe.Sizeof(stats))
	kernel.NewProc("K32GetProcessMemoryInfo").Call(uintptr(h), uintptr(unsafe.Pointer(&stats)), uintptr(stats.Size))
	return int64(stats.Working)
}

func readCoreTicks() map[int]cpuTicks {
	// SYSTEM_PROCESSOR_PERFORMANCE_INFORMATION. Kernel includes idle time.
	type times struct {
		Idle, Kernel, User, DPC, Interrupt uint64
		InterruptCount, Padding            uint32
	}
	count := windows.GetActiveProcessorCount(0xffff)
	if count == 0 {
		return nil
	}
	stats := make([]times, count)
	size := uint32(unsafe.Sizeof(times{}))
	var n uint32
	if err := windows.NtQuerySystemInformation(windows.SystemProcessorPerformanceInformation, unsafe.Pointer(&stats[0]), size*uint32(len(stats)), &n); err != nil || n/size > uint32(len(stats)) {
		return nil
	}
	result := make(map[int]cpuTicks, len(stats))
	for i, v := range stats[:n/size] {
		result[i] = cpuTicks{v.Kernel + v.User, v.Idle}
	}
	return result
}
