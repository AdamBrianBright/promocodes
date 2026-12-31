//go:build nativesmoke && cgo

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>
static bool windowIsOrdered(void *w) {
    return [(NSWindow *)w isVisible];
}
*/
import "C"

import "github.com/wailsapp/wails/v3/pkg/application"

// Wails IsVisible tests occlusion on macOS, so a covered window looks
// hidden even before the asynchronous close hook has run. Check whether
// the window is ordered on screen independently of other windows.
func windowVisible(w *application.WebviewWindow) bool {
	return application.InvokeSyncWithResult(func() bool {
		return bool(C.windowIsOrdered(w.NativeWindow()))
	})
}
