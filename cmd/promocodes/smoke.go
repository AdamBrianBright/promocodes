//go:build nativesmoke

package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing/fstest"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/AdamBrianBright/promocodes/internal/source"
	"github.com/AdamBrianBright/promocodes/internal/tracker"
	"github.com/AdamBrianBright/promocodes/internal/update"
)

// Run on the main thread in an interactive desktop session. Probe the actual
// production runtime, both webviews, event delivery and the saved Go state.
func main() {
	if len(os.Args) == 3 && os.Args[1] == "--second-instance" {
		// On success the Wails single-instance manager forwards the launch
		// to the running app and exits before creating another window.
		application.New(application.Options{Name: "Promocodes", SingleInstance: &application.SingleInstanceOptions{UniqueID: os.Args[2]}})
		log.Fatal("second launch did not find the existing instance")
	}
	windowsCI := slices.Contains(os.Args[1:], "--windows-ci")
	if windowsCI {
		// Exercise machine integration only on a fresh, disposable runner.
		if runtime.GOOS != "windows" || os.Getenv("GITHUB_ACTIONS") != "true" || os.Getenv("RUNNER_ENVIRONMENT") != "github-hosted" {
			log.Fatal("Windows integration checks require a GitHub-hosted Windows runner")
		}
		version = "ci"
	}
	dir, err := os.MkdirTemp("", "promocodes-smoke-")
	if err != nil {
		log.Fatal(err)
	}
	if err = errors.Join(runSmoke(dir, windowsCI), os.RemoveAll(dir)); err != nil {
		log.Fatal(err)
	}
}

func runSmoke(dir string, windowsCI bool) error {
	t, _, err := tracker.Open(filepath.Join(dir, "test.json"), fixtureScanner{})
	if err != nil {
		return err
	}
	p := t.Settings()
	p.Notifications, p.StartAtLogin = false, false
	if err = t.Configure(p); err != nil {
		return err
	}
	files := fstest.MapFS{}
	list, err := fs.ReadDir(web, "ui")
	if err != nil {
		return err
	}
	for _, f := range list {
		name := f.Name()
		data, err := web.ReadFile("ui/" + name)
		if err != nil {
			return err
		}
		if name == "library.js" {
			data = append(data, libraryProbe...)
		}
		if name == "settings.js" {
			data = append(data, settingsProbe...)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	instanceID := fmt.Sprintf("promocodes-smoke-%d", os.Getpid())
	d := newDesktop(files, t, windowsCI, instanceID, dir)
	// Drive the actual Go/webview update bridge without contacting GitHub
	// or restarting the native window test.
	d.updates = update.New(fixtureUpdater{}, filepath.Join(dir, "restart.json"),
		func() update.Policy { return update.Policy{} },
		func() { d.app.Event.Emit("update:changed") })
	d.app.Event.On("probe", func(e *application.CustomEvent) {
		log.Print("Webview: ", e.Data)
		if e.Data != "saved" {
			return
		}
		go func() {
			// Some window systems exit directly on close.
			if probeErr := errors.Join(exerciseDesktop(d, instanceID, windowsCI), os.RemoveAll(dir)); probeErr != nil {
				log.Fatal(probeErr)
			}
			d.main.Close()
		}()
	})
	timeout := time.AfterFunc(45*time.Second, func() {
		log.Fatal(errors.Join(errors.New("native smoke test timeout"), os.RemoveAll(dir)))
	})
	defer timeout.Stop()
	return d.app.Run()
}

func exerciseDesktop(d *Desktop, instanceID string, windowsCI bool) error {
	snap := d.tracker.Snapshot()
	if snap.Settings.Minutes != 45 || !snap.Settings.AutoUpdate || len(snap.Codes) != 1 || snap.Codes[0].UsedAt.IsZero() {
		return errors.New("webview edits did not persist")
	}
	if windowsCI {
		if err := verifyWindowsIntegration(d); err != nil {
			return err
		}
	}
	log.Print("Closing library to tray")
	waitUntil(func() bool { return windowVisible(d.main) })
	d.main.Close()
	waitUntil(func() bool { return !windowVisible(d.main) })
	log.Print("Reopening library through a second launch")
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(d.app.Context(), 10*time.Second)
	defer cancel()
	if out, launchErr := exec.CommandContext(ctx, exe, "--second-instance", instanceID).CombinedOutput(); launchErr != nil {
		return fmt.Errorf("second launch: %w: %s", launchErr, out)
	}
	waitUntil(func() bool { return windowVisible(d.main) })
	log.Print("PASS: native library, used status, settings, update controls, close to tray and single-instance reopen")
	p := d.tracker.Settings()
	p.CloseToTray = false
	return d.SaveSettings(p)
}

func verifyWindowsIntegration(d *Desktop) (result error) {
	defer func() {
		if result != nil {
			result = errors.Join(result, d.startup(false))
		}
	}()
	p := d.tracker.Settings()
	enabled, err := d.app.Autostart.IsEnabled()
	if err != nil {
		return fmt.Errorf("check first launch registration: %w", err)
	}
	if !enabled || !p.StartAtLogin {
		return fmt.Errorf("first launch registration failed (enabled=%v): %s", enabled, d.startupError)
	}
	p.StartAtLogin = false
	if err = d.SaveSettings(p); err != nil {
		return err
	}
	enabled, err = d.app.Autostart.IsEnabled()
	if err != nil {
		return fmt.Errorf("check startup opt-out: %w", err)
	}
	if enabled || d.tracker.Settings().StartAtLogin {
		return errors.New("startup opt-out failed")
	}
	log.Print("PASS: Windows startup registration and opt-out")
	if err := d.CopyCode("genshin:SMOKE01"); err != nil {
		return err
	}
	if text, ok := d.app.Clipboard.Text(); !ok || text != "SMOKE01" {
		return fmt.Errorf("clipboard did not contain the copied code")
	}
	log.Print("PASS: Windows clipboard")
	if err := d.TestNotification(); err != nil {
		return fmt.Errorf("dispatch Windows notification: %w", err)
	}
	log.Print("PASS: Windows notification dispatch")
	return nil
}

func waitUntil(test func() bool) {
	for !test() {
		time.Sleep(50 * time.Millisecond)
	}
}

type fixtureScanner struct{}

func (fixtureScanner) Scan(context.Context, []source.Site, map[string]source.Cache) []source.Result {
	return []source.Result{{Site: source.Sites[0], Items: []source.Listing{{Game: "genshin", Code: "SMOKE01"}}}}
}

type fixtureUpdater struct{}

func (fixtureUpdater) Check(context.Context) (*updater.Release, error) {
	return &updater.Release{Version: "1.2.3"}, nil
}

func (fixtureUpdater) DownloadAndInstall(context.Context) error {
	return errors.New("fixture verification failure")
}

func (fixtureUpdater) Restart(context.Context) error {
	panic("a failed verification must not restart the app")
}

const libraryProbe = `
import {Events} from '/wails/runtime.js';
Events.Emit('probe','library loaded');
const check=setInterval(()=>{
  if (document.querySelector('.token')?.textContent !== 'SMOKE01') return;
  clearInterval(check);
  Events.Emit('probe','library populated');
  document.querySelector('.use').click();
  const used=setInterval(()=>{
    if (document.querySelector('.token')) return;
    clearInterval(used);
    Events.Emit('probe','code used');
    document.querySelector('#settings').click();
  },50);
},50);
`
const settingsProbe = `
import {Events} from '/wails/runtime.js';
Events.Emit('probe','settings loaded');
let phase=0;
const check=setInterval(async ()=>{
  if (document.querySelector('#save').disabled) return;
  const action=document.querySelector('#update-action');
  if(phase===0){
    document.querySelector('[data-page=updates]').click();
    phase++;
    return;
  }
  if(phase===1 && !action.disabled && action.textContent==='Check now'){
    phase++;
    action.click();
    return;
  }
  if(phase===2 && !action.disabled && action.textContent==='Update & restart'){
    phase++;
    action.click();
    return;
  }
  if(phase!==3 || !document.querySelector('#update-status').textContent.includes('fixture verification failure'))return;
  clearInterval(check);
  Events.Emit('probe','update check, version confirmation and rejected download');
  document.querySelector('#auto-update input').click();
  document.querySelector('[data-page=general]').click();
  document.querySelector('#minutes').value='45';
  await save();
  Events.Emit('probe','saved');
},50);
`
