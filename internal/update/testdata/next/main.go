// This tiny replacement is only built by TestUpdateSwap in a temporary directory.
package main

import (
	"os"
	"path/filepath"
	"runtime"
)

func main() {
	exe, err := os.Executable()
	if err != nil {
		os.Exit(1)
	}
	dir := filepath.Dir(exe)
	if runtime.GOOS == "darwin" {
		dir = filepath.Clean(filepath.Join(dir, "../../.."))
	}
	if _, err := os.Stat(filepath.Join(dir, "swap-fixture")); err != nil {
		os.Exit(1)
	}
	if err := os.WriteFile(filepath.Join(dir, "launched"), []byte("OK"), 0600); err != nil {
		os.Exit(1)
	}
}
