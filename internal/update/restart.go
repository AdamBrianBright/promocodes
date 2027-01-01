package update

import (
	"encoding/json"
	"os"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

type restart struct {
	At      time.Time
	Version string
	Tray    bool
}

func writeMarker(path, version string, tray bool) error {
	data, err := json.Marshal(restart{Version: version, Tray: tray, At: time.Now().UTC()})
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

func clearMarker(path string) error { return os.Remove(path) }

// Resume is called once, after acquiring the single-instance lock and
// before showing a window. An automatic update should return to the tray.
func (m *Manager) Resume(current string) bool {
	data, err := os.ReadFile(m.marker)
	if err != nil {
		return false
	}
	_ = clearMarker(m.marker)
	var r restart
	if json.Unmarshal(data, &r) != nil || r.Version == "" || r.At.After(time.Now()) || time.Since(r.At) > 10*time.Minute {
		return false
	}
	if r.Version != current {
		m.mu.Lock()
		m.status = Status{State: updater.StateError, Error: "The previous update did not finish. Check for updates to try again."}
		m.mu.Unlock()
		return false
	}
	return r.Tray
}
