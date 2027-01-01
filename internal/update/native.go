package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/AdamBrianBright/promocodes/internal/release"
)

type nativeEngine struct {
	*updater.Updater
	target string
}

func Configure(u *updater.Updater, version string, provider updater.Provider) (Engine, error) {
	if _, err := release.Asset(runtime.GOOS, runtime.GOARCH); err != nil {
		return nil, err
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	target, err := installTarget(exe, runtime.GOOS)
	if err != nil {
		return nil, err
	}
	if err := u.Init(updater.Config{
		CurrentVersion: version,
		Providers:      []updater.Provider{provider},
		Window:         updater.WindowNone,
	}); err != nil {
		return nil, err
	}
	return &nativeEngine{Updater: u, target: target}, nil
}

func installTarget(exe, platform string) (string, error) {
	if platform == "windows" {
		if !strings.EqualFold(filepath.Ext(exe), ".exe") {
			return "", errors.New("launch Promocodes from its Windows executable to update")
		}
		return exe, nil
	}
	// Wails replaces the outermost .app in the path. Do not let a copy
	// nested inside another application replace the enclosing application.
	const suffix = "/Contents/MacOS/Promocodes"
	app, ok := strings.CutSuffix(filepath.ToSlash(exe), suffix)
	if platform != "darwin" || !ok || !strings.HasSuffix(app, ".app") || strings.Contains(app, ".app/") {
		return "", errors.New("launch Promocodes from a standalone macOS app bundle to update")
	}
	return filepath.FromSlash(app), nil
}

func (e *nativeEngine) Restart(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// The Wails helper reserves this exact sibling for rollback. Protect a
	// manually created or previously recovered backup before handing off.
	backup := e.target + ".bak"
	if _, err := os.Lstat(backup); err == nil {
		return fmt.Errorf("move the existing backup %s before updating", filepath.Base(backup))
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("could not check the update backup location: %w", err)
	}
	return e.Updater.Restart(ctx)
}
