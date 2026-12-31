//go:build nativesmoke

package main

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"testing/fstest"
	"time"

	"github.com/AdamBrianBright/promocodes/internal/source"
	"github.com/AdamBrianBright/promocodes/internal/tracker"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// Run on the main thread in an interactive desktop session. Probe the actual
// production runtime, both webviews, event delivery and the saved Go state.
func main() {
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
	d := newDesktop(files, t, false, fmt.Sprintf("promocodes-smoke-%d", os.Getpid()))
	d.app.Event.On("probe", func(e *application.CustomEvent) {
		log.Print("Webview: ", e.Data)
		if e.Data != "saved" {
			return
		}
		go func() {
			if t.Settings().Minutes != 45 || len(t.Snapshot().Codes) != 1 || t.Snapshot().Codes[0].UsedAt.IsZero() {
				log.Fatal("webview edits did not persist")
			}
			d.main.Close()
			waitUntil(func() bool { return !d.main.IsVisible() })
			d.showMain()
			waitUntil(d.main.IsVisible)
			log.Print("PASS: native library, used status, settings, close to tray and reopen")
			os.RemoveAll(dir)
			d.app.Quit()
		}()
	})
	time.AfterFunc(45*time.Second, func() { log.Fatal("native smoke test timeout") })
	if err := d.app.Run(); err != nil {
		log.Fatal(err)
	}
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
