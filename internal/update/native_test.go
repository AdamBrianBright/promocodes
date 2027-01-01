package update

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInstallTarget(t *testing.T) {
	bundle := filepath.Join(t.TempDir(), "My Promocodes.app")
	target, err := installTarget(filepath.Join(bundle, "Contents", "MacOS", "Promocodes"), "darwin")
	require.NoError(t, err)
	assert.Equal(t, bundle, target)
	for _, exe := range []string{
		"promocodes", "/Applications/Other.app/Promocodes.app/Contents/MacOS/Promocodes",
		"/Applications/Promocodes.app/Contents/MacOS/helper", "/usr/local/Contents/MacOS/Promocodes",
	} {
		_, err = installTarget(exe, "darwin")
		require.Error(t, err)
	}
	target, err = installTarget("Promocodes-arm64.exe", "windows")
	require.NoError(t, err)
	assert.Equal(t, "Promocodes-arm64.exe", target)
	_, err = installTarget("Promocodes.dll", "windows")
	require.Error(t, err)
}

func TestRestartProtectsExistingBackup(t *testing.T) {
	e := nativeEngine{target: filepath.Join(t.TempDir(), "Promocodes.exe")}
	path := e.target + ".bak"
	require.NoError(t, os.WriteFile(path, []byte("original"), 0600))
	require.ErrorContains(t, e.Restart(t.Context()), "existing backup")
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "original", string(got))
}
