package main

import (
	"errors"
	"path/filepath"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/AdamBrianBright/promocodes/internal/release"
	"github.com/AdamBrianBright/promocodes/internal/update"
)

func (d *Desktop) setupUpdates(profile string) bool {
	if _, err := release.Version("v" + version); err != nil {
		return false // Never replace a go run or native test executable.
	}
	if runtime.GOOS != "windows" {
		d.updateInitErr = errors.New("in-app updates are available for Windows builds only")
		return false
	}
	engine, err := update.Configure(d.app.Updater, version, update.NewGitHub())
	if err != nil {
		d.updateInitErr = err
		return false
	}
	d.updates = update.New(engine, filepath.Join(profile, "restart.json"), func() update.Policy {
		p := d.tracker.Settings()
		return update.Policy{
			Check: p.CheckUpdates, Install: p.AutoUpdate,
			InTray: p.CloseToTray && d.hidden.Load() && !d.settingsOpen.Load(),
		}
	}, func() { d.app.Event.Emit("update:changed") })
	return d.updates.Resume(version)
}

func (d *Desktop) UpdateStatus() update.Status {
	if d.updates == nil {
		s := update.Status{State: updater.StateUnconfigured}
		if d.updateInitErr != nil {
			s.Error = d.updateInitErr.Error()
		}
		return s
	}
	return d.updates.Status()
}

func (d *Desktop) CheckForUpdates() {
	if d.updates != nil {
		go d.updates.Check(d.app.Context(), true)
	}
}

func (d *Desktop) InstallUpdate(confirmedVersion string) {
	if d.updates != nil {
		go d.updates.Install(d.app.Context(), confirmedVersion)
	}
}

func (d *Desktop) OpenReleases() error { return d.app.Browser.OpenURL(update.ReleasesURL) }
