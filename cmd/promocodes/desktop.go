package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/AdamBrianBright/promocodes/internal/source"
	"github.com/AdamBrianBright/promocodes/internal/tracker"
	"github.com/AdamBrianBright/promocodes/internal/update"
)

// Desktop is the only service exposed to the embedded UI. All URLs and
// clipboard values are resolved from the catalog or the stored library.
type Desktop struct {
	updateInitErr error
	notifyInitErr error
	app           *application.App
	tracker       *tracker.Tracker
	main          *application.WebviewWindow
	updates       *update.Manager
	settings      *application.WebviewWindow
	notifier      *notifications.NotificationService
	page          string
	startupError  string
	windowMu      sync.Mutex
	configMu      sync.Mutex
	notifyMu      sync.Mutex
	hidden        atomic.Bool
	settingsOpen  atomic.Bool
	first         bool
}

func (d *Desktop) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	// Temporary go run paths cannot be valid macOS notification bundles or
	// durable Windows toast activation targets.
	if version == "dev" {
		d.notifyInitErr = errors.New("use a packaged build for system notifications")
	} else {
		d.notifier = notifications.New()
		d.notifyInitErr = d.notifier.ServiceStartup(ctx, options)
		if d.notifyInitErr == nil {
			d.notifier.OnNotificationResponse(func(notifications.NotificationResult) { d.showMain() })
		}
	}
	p := d.tracker.Settings()
	wasEnabled := p.StartAtLogin
	var err error
	switch {
	case version == "dev":
		p.StartAtLogin = false
		if d.first {
			p.Notifications = false
		}
	case d.first:
		err = d.startup(true)
		p.StartAtLogin = err == nil
	default:
		var enabled bool
		enabled, err = d.app.Autostart.IsEnabled()
		if err == nil {
			p.StartAtLogin = enabled
		}
	}
	if err != nil {
		d.startupError = err.Error()
	}
	if !d.first && p.StartAtLogin == wasEnabled {
		return nil
	}
	err = d.tracker.Configure(p)
	if err != nil && d.first && p.StartAtLogin {
		return errors.Join(err, d.startup(false))
	}
	return err
}

func (d *Desktop) ServiceShutdown() error {
	if d.notifyInitErr == nil {
		return d.notifier.ServiceShutdown()
	}
	return nil
}

func (d *Desktop) startup(enable bool) error {
	if version == "dev" {
		return errors.New("use a packaged build to enable startup at login")
	}
	if enable {
		return d.app.Autostart.EnableWithOptions(application.AutostartOptions{Arguments: []string{"--login"}})
	}
	return d.app.Autostart.Disable()
}

func (d *Desktop) changed() { d.app.Event.Emit("library:changed") }

type View struct {
	Version      string `json:"version"`
	Page         string `json:"page"`
	StartupError string `json:"startupError,omitempty"`
	tracker.Snapshot
}

func (d *Desktop) Snapshot() View {
	d.windowMu.Lock()
	page := d.page
	d.windowMu.Unlock()
	d.configMu.Lock()
	defer d.configMu.Unlock()
	return View{Snapshot: d.tracker.Snapshot(), Version: version, Page: page, StartupError: d.startupError}
}

func (d *Desktop) SaveSettings(p tracker.Settings) error {
	d.configMu.Lock()
	defer d.configMu.Unlock()
	if err := p.Validate(); err != nil {
		return err
	}
	old := d.tracker.Settings()
	toggle := old.StartAtLogin != p.StartAtLogin
	if toggle {
		if err := d.startup(p.StartAtLogin); err != nil {
			return fmt.Errorf("start at login: %w", err)
		}
	}
	if err := d.tracker.Configure(p); err != nil {
		if toggle {
			return errors.Join(err, d.startup(old.StartAtLogin))
		}
		return err
	}
	if toggle {
		d.startupError = ""
	}
	if d.updates != nil && p.CheckUpdates && !old.CheckUpdates {
		go d.updates.Check(d.app.Context(), false)
	}
	d.changed()
	return nil
}

func (d *Desktop) Refresh() { d.tracker.Refresh() }

func (d *Desktop) SetUsed(id string, used bool) error {
	if err := d.tracker.SetUsed(id, used); err != nil {
		return err
	}
	d.changed()
	return nil
}

func (d *Desktop) CopyCode(id string) error {
	code, err := d.tracker.Code(id)
	if err != nil {
		return err
	}
	if !d.app.Clipboard.SetText(code) {
		return errors.New("could not write to the clipboard")
	}
	return nil
}

func (d *Desktop) OpenSource(id string) error {
	for _, s := range source.Sites {
		if s.ID == id {
			return d.app.Browser.OpenURL(s.URL)
		}
	}
	return errors.New("unknown source")
}

func (d *Desktop) send(a tracker.Alert) error {
	d.notifyMu.Lock()
	defer d.notifyMu.Unlock()
	if d.notifyInitErr != nil {
		return d.notifyInitErr
	}
	ok, err := d.notifier.RequestNotificationAuthorization()
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("allow Promocodes notifications in system settings")
	}
	return d.notifier.SendNotification(notifications.NotificationOptions{
		ID: fmt.Sprintf("codes-%d", time.Now().UnixNano()), Title: a.Title, Body: a.Body,
	})
}

func (d *Desktop) TestNotification() error {
	err := d.send(tracker.Alert{Title: "Promocodes", Body: "Notifications are working. New game codes will appear here."})
	if d.tracker.ReportNotification(err) {
		d.changed()
	}
	return err
}
