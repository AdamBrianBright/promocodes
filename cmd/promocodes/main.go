//go:build !nativesmoke

package main

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/AdamBrianBright/promocodes/internal/scan"
	"github.com/AdamBrianBright/promocodes/internal/tracker"
)

func main() {
	// Helper processes must never open the user's profile or consume the
	// restart marker before the replacement app launches.
	updater.HandleHelperMode()
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	assets, err := fs.Sub(web, "ui")
	if err != nil {
		return err
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	profile := "Promocodes"
	if version == "dev" {
		profile += " Dev"
	}
	path := filepath.Join(dir, profile, "library.json")
	t, first, err := tracker.Open(path, scan.New())
	if err != nil {
		return showFailure("Your saved library could not be opened. Keep a backup before repairing or moving the file.\n\n" + path + "\n\n" + err.Error())
	}
	id := "com.adambrianbright.promocodes"
	if version == "dev" {
		id += ".dev"
	}
	d := newDesktop(assets, t, first, id, filepath.Dir(path))
	return d.app.Run()
}

func showFailure(message string) error {
	app := application.New(application.Options{Name: "Promocodes", Icon: icon})
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		app.Dialog.Error().SetTitle("Promocodes").SetMessage(message).Show()
		app.Quit()
	})
	return errors.Join(errors.New(message), app.Run())
}
