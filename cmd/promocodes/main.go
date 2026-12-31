//go:build !nativesmoke

package main

import (
	"log"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

func main() {
	// Helper processes must never open the user's profile or consume the
	// restart marker before the replacement app launches.
	updater.HandleHelperMode()
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
