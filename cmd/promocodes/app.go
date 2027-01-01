package main

import (
	"embed"
	"io/fs"
	"os"
	"runtime"
	"slices"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/AdamBrianBright/promocodes/internal/tracker"
)

//go:embed ui
var web embed.FS

//go:embed icon.png
var icon []byte

//go:embed tray.png
var trayIcon []byte

// Set only by the packaging command. Never register a temporary go run path.
var version = "dev"

func newDesktop(assets fs.FS, t *tracker.Tracker, first bool, instanceID, profileDir string) *Desktop {
	d := &Desktop{tracker: t, first: first}
	d.app = application.New(application.Options{
		Name:        "Promocodes",
		Description: "Game codes and expiry reminders",
		Icon:        icon,
		Assets:      application.AssetOptions{Handler: application.BundledAssetFileServer(assets)},
		Services:    []application.Service{application.NewService(d)},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               instanceID,
			OnSecondInstanceLaunch: func(_ application.SecondInstanceData) { d.showMain() },
		},
	})
	resumeInTray := d.setupUpdates(profileDir)
	d.hidden.Store((resumeInTray || slices.Contains(os.Args[1:], "--login")) && t.Settings().CloseToTray)
	d.main = d.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "library", Title: "Promocodes", Width: 1160, Height: 790, MinWidth: 860, MinHeight: 540,
		URL: "/", BackgroundColour: application.NewRGB(255, 255, 255),
		Hidden:                     d.hidden.Load(),
		DefaultContextMenuDisabled: true,
		KeyBindings: map[string]func(application.Window){
			"CmdOrCtrl+,": func(application.Window) { d.OpenSettings("general") },
			"CmdOrCtrl+R": func(application.Window) { d.Refresh() },
		},
	})
	d.main.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		if t.Settings().CloseToTray {
			d.main.Hide()
			d.hidden.Store(true)
			if d.updates != nil {
				go d.updates.InTray(d.app.Context())
			}
		} else {
			d.app.Quit()
		}
	})
	d.app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) { d.showMain() })
	d.app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go t.Run(d.app.Context(), d.changed, d.send)
		if d.updates != nil {
			go d.updates.Run(d.app.Context())
		}
	})
	d.setupTray()
	return d
}

func (d *Desktop) setupTray() {
	tray := d.app.SystemTray.New()
	menu := d.app.NewMenu()
	menu.Add("Show Promocodes").OnClick(func(*application.Context) { d.showMain() })
	menu.Add("Check now").OnClick(func(*application.Context) { d.Refresh() })
	menu.Add("Settings…").OnClick(func(*application.Context) { d.OpenSettings("general") })
	menu.Add("App updates…").OnClick(func(*application.Context) { d.OpenSettings("updates") })
	menu.AddSeparator()
	menu.Add("Quit Promocodes").OnClick(func(*application.Context) { d.app.Quit() })
	tray.SetMenu(menu)
	tray.SetTooltip("Promocodes")
	if runtime.GOOS == "darwin" {
		tray.SetTemplateIcon(trayIcon)
		tray.OnClick(tray.OpenMenu)
	} else {
		tray.SetIcon(icon)
		tray.OnClick(d.showMain)
	}
}

func (d *Desktop) showMain() {
	if d.main != nil {
		d.hidden.Store(false)
		show(d.main)
	}
}

func show(w application.Window) {
	w.Show()
	w.UnMinimise()
	w.Focus()
}

func (d *Desktop) OpenSettings(page string) {
	d.settingsOpen.Store(true)
	d.windowMu.Lock()
	defer d.windowMu.Unlock()
	d.page = page
	if d.settings == nil {
		d.settings = d.app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name: "settings", Title: "Promocodes Settings", Width: 680, Height: 660, MinWidth: 550, MinHeight: 475,
			URL: "/settings.html", DefaultContextMenuDisabled: true,
		})
		d.settings.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
			e.Cancel()
			d.HideSettings()
		})
	} else {
		show(d.settings)
		d.settings.EmitEvent("settings:open", page)
	}
}

func (d *Desktop) HideSettings() {
	d.windowMu.Lock()
	defer d.windowMu.Unlock()
	if d.settings != nil {
		d.settings.Hide()
	}
	d.settingsOpen.Store(false)
	if d.updates != nil && d.hidden.Load() {
		go d.updates.InTray(d.app.Context())
	}
}
