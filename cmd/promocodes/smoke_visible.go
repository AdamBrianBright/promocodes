//go:build nativesmoke && (!darwin || !cgo)

package main

import "github.com/wailsapp/wails/v3/pkg/application"

func windowVisible(w *application.WebviewWindow) bool { return w.IsVisible() }
