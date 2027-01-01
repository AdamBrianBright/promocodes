//go:build updatesmoke && (windows || darwin)

package update

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/AdamBrianBright/promocodes/internal/release"
)

// The parent test never replaces itself. Only a copy in its temporary
// directory may act as the old application and spawn the real Wails helper.
func TestMain(m *testing.M) {
	self, err := os.Executable()
	if err != nil {
		panic(err)
	}
	root := filepath.Dir(self)
	if runtime.GOOS == "darwin" {
		root = filepath.Clean(filepath.Join(root, "../../.."))
	}
	if _, err := os.Stat(filepath.Join(root, "swap-fixture")); err == nil && self == fixtureExecutable(root) {
		updater.HandleHelperMode()
		if len(os.Args) != 2 || os.Args[1] != "--swap-fixture" {
			// A rollback relaunched the old application.
			os.Exit(1)
		}
		if err := installFixture(root); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func installFixture(root string) error {
	name, err := release.Asset(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return err
	}
	payload, err := os.ReadFile(filepath.Join(root, "new", name))
	if err != nil {
		return err
	}
	provider := fixtureProvider(uploaded(name, payload), payload)
	engine, err := Configure(updater.New(silentHost{}), "1.0.0", provider)
	if err != nil {
		return err
	}
	m := New(engine, filepath.Join(root, "restart.json"), func() Policy { return Policy{Check: true, Install: true, InTray: true} }, func() {})
	m.Check(context.Background(), false)
	if s := m.Status(); s.State != Restarting {
		return fmt.Errorf("unexpected update status: %+v", s)
	}
	return nil
}

func fixtureExecutable(dir string) string {
	if runtime.GOOS == "darwin" {
		return filepath.Join(dir, "Promocodes.app", "Contents", "MacOS", "Promocodes")
	}
	name, _ := release.Asset(runtime.GOOS, runtime.GOARCH)
	return filepath.Join(dir, name)
}

func TestUpdateSwap(t *testing.T) {
	root := t.TempDir()
	newDir := filepath.Join(root, "new")
	oldExe, newExe := fixtureExecutable(root), fixtureExecutable(newDir)
	for _, path := range []string{oldExe, newExe} {
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0700))
	}
	self, err := os.Executable()
	require.NoError(t, err)
	old, err := os.ReadFile(self)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(oldExe, old, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "swap-fixture"), nil, 0600))
	run := func(name string, args ...string) {
		t.Helper()
		out, runErr := exec.CommandContext(t.Context(), name, args...).CombinedOutput()
		require.NoError(t, runErr, "%s: %s", name, out)
	}
	run("go", "build", "-o", newExe, "./testdata/next")
	if runtime.GOOS == "darwin" {
		plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
  <key>CFBundleExecutable</key><string>Promocodes</string>
  <key>CFBundleIdentifier</key><string>com.adambrianbright.promocodes.smoke%d</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleVersion</key><string>1</string>
  <key>LSUIElement</key><true/>
</dict></plist>`, os.Getpid())
		for _, dir := range []string{root, newDir} {
			app := filepath.Join(dir, "Promocodes.app")
			require.NoError(t, os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist), 0644))
			run("codesign", "--force", "--sign", "-", app)
		}
		run("ditto", "-c", "-k", "--norsrc", "--keepParent", filepath.Join(newDir, "Promocodes.app"), filepath.Join(newDir, release.MacOS))
	}

	cmd := exec.CommandContext(t.Context(), oldExe, "--swap-fixture")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "fixture: %s", out)
	logPath := filepath.Join(os.TempDir(), fmt.Sprintf("wails-update-%d.log", cmd.Process.Pid))
	t.Cleanup(func() {
		if t.Failed() {
			b, _ := os.ReadFile(logPath)
			t.Logf("helper: %s", b)
		}
		_ = os.Remove(logPath)
	})
	require.Eventually(t, func() bool {
		b, _ := os.ReadFile(filepath.Join(root, "launched"))
		return string(b) == "OK"
	}, 45*time.Second, 100*time.Millisecond, "replacement app did not start")
	want, err := os.ReadFile(newExe)
	require.NoError(t, err)
	got, err := os.ReadFile(oldExe)
	require.NoError(t, err)
	require.Equal(t, sha256.Sum256(want), sha256.Sum256(got))
	next := New(nil, filepath.Join(root, "restart.json"), nil, nil)
	require.True(t, next.Resume("1.10.0"))
	require.NoFileExists(t, filepath.Join(root, "restart.json"))
}
