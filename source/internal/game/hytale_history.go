package game

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/security"
)

type HytaleHistory struct {
	Name                string
	First, Joined, Left time.Time
	Seconds             int64
}

func hytaleLogTime(line string) time.Time {
	line = strings.TrimSpace(line)
	if len(line) < 20 || line[0] != '[' {
		return time.Time{}
	}
	t, _ := time.Parse("2006/01/02 15:04:05", line[1:20])
	return t
}

// Native player saves outlast log rotation. The nameplate can be changed by
// plugins, so use only the UUID for saves without an observed username.
func HytaleSavedPlayers(root string) []string {
	dir, err := security.EvalWithinRoot(root, filepath.Join(root, hytaleRuntimePath(root), "universe", "players"))
	if err != nil {
		return nil
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var ids []string
	for _, f := range files {
		id, ok := strings.CutSuffix(f.Name(), ".json")
		if ok && f.Type().IsRegular() && HytaleUUID(id) {
			ids = append(ids, strings.ToLower(id))
		}
	}
	return ids
}

// ReadHytaleHistory recovers observations from native logs, without treating
// old joins as online players or sending notifications. Each file is a run.
func ReadHytaleHistory(root string) map[string]HytaleHistory {
	out := map[string]HytaleHistory{}
	dir := filepath.Join(hytaleRuntimePath(root), "logs")
	logs, err := security.EvalWithinRoot(root, filepath.Join(root, dir))
	if err != nil {
		return out
	}
	files, err := os.ReadDir(logs)
	if err != nil {
		return out
	}
	// Bound the initial scan even for large, long-lived servers.
	remaining := int64(32 << 20)
	count := 0
	for i := len(files) - 1; i >= 0 && remaining > 0 && count < 64; i-- {
		f := files[i]
		if !f.Type().IsRegular() || !strings.HasSuffix(f.Name(), "_server.log") {
			continue
		}
		count++
		file, err := security.OpenRegular(root, filepath.Join(dir, f.Name()))
		if err != nil {
			continue
		}
		if info, err := file.Stat(); err == nil {
			n := min(remaining, info.Size())
			if _, err := file.Seek(info.Size()-n, io.SeekStart); err == nil {
				readHytaleRun(io.LimitReader(file, n), out)
				remaining -= n
			}
		}
		file.Close()
	}
	return out
}

func readHytaleRun(reader io.Reader, out map[string]HytaleHistory) {
	sessions := map[string]time.Time{}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		line := scanner.Text()
		name, id, joined := HytalePlayerEvent(line)
		if id == "" {
			continue
		}
		at := hytaleLogTime(line)
		if at.IsZero() {
			continue
		}
		h := out[id]
		if joined {
			if _, ok := sessions[id]; ok {
				continue
			} // world change
			sessions[id] = at
			if h.First.IsZero() || at.Before(h.First) {
				h.First = at
			}
			if at.After(h.Joined) {
				h.Joined = at
				h.Name = name
			}
		} else {
			start, ok := sessions[id]
			if !ok || at.Before(start) {
				continue
			}
			delete(sessions, id)
			h.Seconds += int64(at.Sub(start).Seconds())
			if at.After(h.Left) {
				h.Left = at
			}
		}
		out[id] = h
	}
}
