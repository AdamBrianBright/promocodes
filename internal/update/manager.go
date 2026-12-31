package update

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

// Engine wraps application.App.Updater. The manager serializes
// access to its single pending release, including a user's manual request
// racing the daily check.
type Engine interface {
	Check(context.Context) (*updater.Release, error)
	DownloadAndInstall(context.Context) error
	Restart(context.Context) error
}

const Restarting updater.State = "restarting"

type Status struct {
	State     updater.State `json:"state"`
	Version   string        `json:"version,omitempty"`
	CheckedAt time.Time     `json:"checkedAt,omitzero"`
	Error     string        `json:"error,omitempty"`
}

type Policy struct {
	Check   bool
	Install bool
	InTray  bool
}

func (p Policy) unattended() bool { return p.Check && p.Install && p.InTray }

type Manager struct {
	mu      sync.Mutex
	status  Status
	engine  Engine
	policy  func() Policy
	changed func()
	marker  string
}

func New(engine Engine, marker string, policy func() Policy, changed func()) *Manager {
	return &Manager{engine: engine, marker: marker, policy: policy, changed: changed, status: Status{State: updater.StateIdle}}
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

func (m *Manager) set(s Status) {
	m.mu.Lock()
	m.status = s
	m.mu.Unlock()
	m.changed()
}

func (m *Manager) Run(ctx context.Context) {
	tick := time.NewTicker(24 * time.Hour)
	defer tick.Stop()
	if m.Status().State == updater.StateIdle {
		m.Check(ctx, false)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			m.Check(ctx, false)
		}
	}
}

func (m *Manager) Check(ctx context.Context, manual bool) {
	if ctx.Err() != nil || (!manual && !m.policy().Check) {
		return
	}
	m.mu.Lock()
	switch m.status.State {
	case updater.StateChecking, updater.StateDownloading, updater.StateReady, Restarting:
		m.mu.Unlock()
		return
	}
	m.status = Status{State: updater.StateChecking}
	m.mu.Unlock()
	m.changed()

	r, err := m.engine.Check(ctx)
	s := Status{State: updater.StateUpToDate, CheckedAt: time.Now().UTC()}
	switch {
	case ctx.Err() != nil:
		m.set(Status{State: updater.StateIdle})
		return
	case err != nil:
		s.State, s.Error = updater.StateError, err.Error()
	case r != nil:
		s.State, s.Version = updater.StateAvailable, r.Version
	}
	m.set(s)
	if !manual && s.State == updater.StateAvailable {
		m.InTray(ctx)
	}
}

// InTray is also called on the transition into the tray. Check the policy
// again after staging in case a window reopened or the user opted out.
func (m *Manager) InTray(ctx context.Context) {
	if m.policy().unattended() {
		m.install(ctx, m.Status().Version, true)
	}
}

func (m *Manager) Install(ctx context.Context, version string) {
	m.install(ctx, version, false)
}

func (m *Manager) install(ctx context.Context, version string, automatic bool) {
	m.mu.Lock()
	s := m.status
	if ctx.Err() != nil || version == "" || s.Version != version ||
		(s.State != updater.StateAvailable && s.State != updater.StateReady) {
		m.mu.Unlock()
		return
	}
	staged := s.State == updater.StateReady
	s.State, s.Error = updater.StateDownloading, ""
	m.status = s
	m.mu.Unlock()
	m.changed()

	if !staged {
		if err := m.engine.DownloadAndInstall(ctx); err != nil {
			s.State, s.Error = updater.StateError, fmt.Sprintf("Update failed. %v", err)
			m.set(s)
			return
		}
	}
	if ctx.Err() != nil || (automatic && !m.policy().unattended()) {
		s.State = updater.StateReady
		m.set(s)
		return
	}
	s.State = Restarting
	m.set(s)
	if err := m.restart(ctx, version, automatic); err != nil {
		s.State, s.Error = updater.StateError, err.Error()
		m.set(s)
	}
}

// Remember a restart only after verification, so a failed helper swap
// cannot cause an endless automatic update and relaunch cycle.
func (m *Manager) restart(ctx context.Context, version string, automatic bool) error {
	if err := writeMarker(m.marker, version, automatic); err != nil {
		return fmt.Errorf("could not save update state: %w", err)
	}
	if err := m.engine.Restart(ctx); err != nil {
		return errors.Join(fmt.Errorf("could not restart Promocodes: %w", err), clearMarker(m.marker))
	}
	return nil
}
