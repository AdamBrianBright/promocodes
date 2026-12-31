//go:build nativesmoke

package main

import (
	"context"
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

	"github.com/AdamBrianBright/promocodes/internal/source"
	"github.com/AdamBrianBright/promocodes/internal/tracker"
	"github.com/wailsapp/wails/v3/pkg/application"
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
	defer os.RemoveAll(dir)
	t, _, err := tracker.Open(filepath.Join(dir, "test.json"), fixtureScanner{})
	if err != nil {
		log.Fatal(err)
	}
	p := t.Settings()
	p.Notifications, p.StartAtLogin = false, false
	if err := t.Configure(p); err != nil {
		log.Fatal(err)
	}
	files := fstest.MapFS{}
	list, err := fs.ReadDir(web, "ui")
	if err != nil {
		log.Fatal(err)
	}
	for _, f := range list {
		name := f.Name()
		data, err := web.ReadFile("ui/" + name)
		if err != nil {
			log.Fatal(err)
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
	d := newDesktop(files, t, windowsCI, instanceID)
	d.app.Event.On("probe", func(e *application.CustomEvent) {
		log.Print("Webview: ", e.Data)
		if e.Data != "saved" {
			return
		}
		go func() {
			if t.Settings().Minutes != 45 || len(t.Snapshot().Codes) != 1 || t.Snapshot().Codes[0].UsedAt.IsZero() {
				log.Fatal("webview edits did not persist")
			}
			if windowsCI {
				if err := verifyWindowsIntegration(d); err != nil {
					log.Fatal(err)
				}
			}
			log.Print("Closing library to tray")
			waitUntil(func() bool { return windowVisible(d.main) })
			d.main.Close()
			waitUntil(func() bool { return !windowVisible(d.main) })
			log.Print("Reopening library through a second launch")
			exe, err := os.Executable()
			if err != nil {
				log.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(d.app.Context(), 10*time.Second)
			defer cancel()
			if out, err := exec.CommandContext(ctx, exe, "--second-instance", instanceID).CombinedOutput(); err != nil {
				log.Fatalf("second launch: %v: %s", err, out)
			}
			waitUntil(func() bool { return windowVisible(d.main) })
			log.Print("PASS: native library, used status, settings, close to tray and single-instance reopen")
			p := t.Settings()
			p.CloseToTray = false
			if err := d.SaveSettings(p); err != nil {
				log.Fatal(err)
			}
			os.RemoveAll(dir)
			d.main.Close()
		}()
	})
	time.AfterFunc(45*time.Second, func() { log.Fatal("native smoke test timeout") })
	if err := d.app.Run(); err != nil {
		log.Fatal(err)
	}
}

func verifyWindowsIntegration(d *Desktop) error {
	defer d.startup(false)
	p := d.tracker.Settings()
	if enabled, err := d.app.Autostart.IsEnabled(); err != nil || !enabled || !p.StartAtLogin {
		return fmt.Errorf("first launch registration failed (enabled=%v, error=%v): %s", enabled, err, d.startupError)
	}
	p.StartAtLogin = false
	if err := d.SaveSettings(p); err != nil {
		return err
	}
	if enabled, err := d.app.Autostart.IsEnabled(); err != nil || enabled || d.tracker.Settings().StartAtLogin {
		return fmt.Errorf("startup opt-out failed (enabled=%v, error=%v)", enabled, err)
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
		return fmt.Errorf("Windows notification dispatch: %w", err)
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
const check=setInterval(async ()=>{
  if (document.querySelector('#save').disabled) return;
  clearInterval(check);
  document.querySelector('#minutes').value='45';
  await save();
  Events.Emit('probe','saved');
},50);
`
