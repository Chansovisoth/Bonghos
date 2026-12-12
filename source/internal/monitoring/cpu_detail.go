package monitoring

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type CPUCore struct {
	Index        int      `json:"index"`
	UsagePercent float64  `json:"usage_percent"`
	TempCelsius  *float64 `json:"temp_celsius,omitempty"`
}
type cpuTicks struct{ total, idle uint64 }

// CPUDetails reads logical CPU deltas and maps physical core sensors using Linux topology.
func (c *Collector) CPUDetails() ([]CPUCore, *float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Since(c.coreSampleAt) < 900*time.Millisecond {
		return c.cores, c.cpuTemperature()
	}
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return nil, c.cpuTemperature()
	}
	previous := c.coreTicks
	next := make(map[int]cpuTicks)
	var cores []CPUCore
	temps, _ := cpuSensors()
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || !strings.HasPrefix(fields[0], "cpu") || fields[0] == "cpu" {
			continue
		}
		index, err := strconv.Atoi(strings.TrimPrefix(fields[0], "cpu"))
		if err != nil {
			continue
		}
		var ticks cpuTicks
		for i, field := range fields[1:] {
			if i >= 8 {
				break
			}
			n, err := strconv.ParseUint(field, 10, 64)
			if err != nil {
				ticks = cpuTicks{}
				break
			}
			ticks.total += n
			if i == 3 || i == 4 {
				ticks.idle += n
			}
		}
		if ticks.total == 0 {
			continue
		}
		next[index] = ticks
		core := CPUCore{Index: index}
		old, ok := previous[index]
		if ok && ticks.total > old.total && ticks.idle >= old.idle && ticks.idle-old.idle <= ticks.total-old.total {
			core.UsagePercent = 100 * float64((ticks.total-old.total)-(ticks.idle-old.idle)) / float64(ticks.total-old.total)
		}
		pkg := readInt(fmt.Sprintf("/sys/devices/system/cpu/cpu%d/topology/physical_package_id", index))
		physical := readInt(fmt.Sprintf("/sys/devices/system/cpu/cpu%d/topology/core_id", index))
		if v, ok := temps[[2]int{pkg, physical}]; ok {
			value := v
			core.TempCelsius = &value
		}
		cores = append(cores, core)
	}
	sort.Slice(cores, func(i, j int) bool { return cores[i].Index < cores[j].Index })
	c.coreTicks, c.cores, c.coreSampleAt = next, cores, time.Now()
	return cores, c.cpuTemperature()
}
func readInt(path string) int {
	b, err := os.ReadFile(path)
	if err != nil {
		return -1
	}
	v, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		return -1
	}
	return v
}
func (c *Collector) cpuTemperature() *float64 { _, avg := cpuSensors(); return avg }
func cpuSensors() (map[[2]int]float64, *float64) {
	values := map[[2]int]float64{}
	var sum float64
	count := 0
	dirs, _ := filepath.Glob("/sys/class/hwmon/hwmon*")
	for _, dir := range dirs {
		name, _ := os.ReadFile(filepath.Join(dir, "name"))
		n := strings.TrimSpace(string(name))
		if n != "coretemp" && n != "k10temp" && n != "zenpower" {
			continue
		}
		labels, _ := filepath.Glob(filepath.Join(dir, "temp*_label"))
		pkg := 0
		for _, path := range labels {
			b, _ := os.ReadFile(path)
			var id int
			if _, err := fmt.Sscanf(strings.TrimSpace(string(b)), "Package id %d", &id); err == nil {
				pkg = id
				break
			}
		}
		for _, path := range labels {
			b, _ := os.ReadFile(path)
			label := strings.TrimSpace(string(b))
			raw, err := os.ReadFile(strings.TrimSuffix(path, "label") + "input")
			if err != nil {
				continue
			}
			milli, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
			if err != nil || milli < -20000 || milli > 150000 {
				continue
			}
			value := milli / 1000
			var core int
			if _, err := fmt.Sscanf(label, "Core %d", &core); err == nil {
				values[[2]int{pkg, core}] = value
				sum += value
				count++
			}
			if (label == "Tctl" || label == "Tdie") && count == 0 {
				sum = value
				count = 1
			}
		}
	}
	if count == 0 {
		return values, nil
	}
	avg := sum / float64(count)
	return values, &avg
}

// JVMHeapLimits reads explicit VM arguments without running a command in the server.
func JVMHeapLimits(pid int) (int64, int64) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	if err != nil {
		return 0, 0
	}
	var xms, xmx int64
	for _, arg := range strings.Split(string(data), "\x00") {
		if strings.HasPrefix(arg, "-Xms") {
			xms = heapBytes(arg[4:])
		}
		if strings.HasPrefix(arg, "-Xmx") {
			xmx = heapBytes(arg[4:])
		}
	}
	return xms, xmx
}
func heapBytes(value string) int64 {
	if value == "" {
		return 0
	}
	mul := int64(1)
	switch value[len(value)-1] {
	case 'k', 'K':
		mul = 1 << 10
		value = value[:len(value)-1]
	case 'm', 'M':
		mul = 1 << 20
		value = value[:len(value)-1]
	case 'g', 'G':
		mul = 1 << 30
		value = value[:len(value)-1]
	case 't', 'T':
		mul = 1 << 40
		value = value[:len(value)-1]
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n <= 0 || n > (1<<63-1)/mul {
		return 0
	}
	return n * mul
}
