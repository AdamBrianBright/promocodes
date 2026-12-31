// Command build creates distributable desktop binaries from the repository root.
package main

import (
	"bytes"
	"debug/pe"
	"fmt"
	"image/png"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

const release = "0.1.0"
const icon = "cmd/promocodes/icon.png"

func main() {
	if err := build(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func build(args []string) error {
	if err := os.MkdirAll("dist", 0755); err != nil {
		return err
	}
	switch {
	case len(args) == 1 && args[0] == "windows":
		return windows("amd64", winres.ArchAMD64, "dist/Promocodes.exe")
	case len(args) == 1 && args[0] == "windows-arm64":
		return windows("arm64", winres.ArchARM64, "dist/Promocodes-arm64.exe")
	case len(args) == 1 && args[0] == "windows-smoke":
		// Run the native integration test with the release icon and manifest.
		return windows("amd64", winres.ArchAMD64, "")
	case len(args) == 1 && args[0] == "macos":
		return macOS()
	default:
		return fmt.Errorf("usage: go run ./build windows | windows-arm64 | macos")
	}
}

func run(env []string, name string, args ...string) error {
	c := exec.Command(name, args...)
	c.Env = append(os.Environ(), env...)
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	if err := c.Run(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func compile(target, arch, dest string) error {
	flags := "-s -w -X main.version=" + release
	env := []string{"GOOS=" + target, "GOARCH=" + arch}
	if target == "windows" {
		flags += " -H windowsgui"
		env = append(env, "CGO_ENABLED=0")
	} else {
		env = append(env, "CGO_ENABLED=1", "MACOSX_DEPLOYMENT_TARGET=13.0", "CGO_LDFLAGS=-mmacosx-version-min=13.0")
	}
	return run(env, "go", "build", "-trimpath", "-tags", "production", "-ldflags", flags, "-o", dest, "./cmd/promocodes")
}

func windows(arch string, object winres.Arch, dest string) error {
	f, err := os.Open(icon)
	if err != nil {
		return err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return err
	}
	ico, err := winres.NewIconFromResizedImage(img, []int{16, 20, 24, 32, 40, 48, 64, 96, 128, 256})
	if err != nil {
		return err
	}
	var rs winres.ResourceSet
	// Wails loads resource 3 for the Windows notification icon.
	if err := rs.SetIcon(winres.RT_ICON, ico); err != nil {
		return err
	}
	rs.SetManifest(winres.AppManifest{
		Description: "Promocodes", Compatibility: winres.Win10AndAbove, ExecutionLevel: winres.AsInvoker,
		DPIAwareness: winres.DPIPerMonitorV2, LongPathAware: true, UseCommonControlsV6: true,
	})
	var info version.Info
	for field, value := range map[string]string{
		"ProductName": "Promocodes", "FileDescription": "Promocodes", "OriginalFilename": "Promocodes.exe",
	} {
		if err := info.Set(0x409, field, value); err != nil {
			return err
		}
	}
	info.SetFileVersion(release)
	info.SetProductVersion(release)
	rs.SetVersionInfo(info)
	path := "cmd/promocodes/promocodes_windows_" + arch + ".syso"
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer os.Remove(path)
	err = rs.WriteObject(out, object)
	closeErr := out.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if dest == "" {
		return run(nil, "go", "run", "-tags", "production,nativesmoke", "./cmd/promocodes", "--windows-ci")
	}
	if err := compile("windows", arch, dest); err != nil {
		return err
	}
	return verifyWindows(arch, dest)
}

func verifyWindows(arch, path string) error {
	exe, err := pe.Open(path)
	if err != nil {
		return err
	}
	defer exe.Close()
	h, ok := exe.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || h.Subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_GUI || (arch == "amd64" && exe.Machine != pe.IMAGE_FILE_MACHINE_AMD64) || (arch == "arm64" && exe.Machine != pe.IMAGE_FILE_MACHINE_ARM64) {
		return fmt.Errorf("%s is not a %s GUI executable", path, arch)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	rs, err := winres.LoadFromEXE(f)
	if err != nil {
		return err
	}
	if _, err := rs.GetIcon(winres.RT_ICON); err != nil {
		return err
	}
	manifest := rs.Get(winres.RT_MANIFEST, winres.ID(1), winres.LCIDDefault)
	if !bytes.Contains(bytes.ToLower(manifest), []byte("permonitorv2")) || len(rs.Get(winres.RT_VERSION, winres.ID(1), 0x409)) == 0 {
		return fmt.Errorf("missing DPI or version resource in %s", path)
	}
	fmt.Println("Verified", path)
	return nil
}

const plist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleName</key><string>Promocodes</string>
  <key>CFBundleDisplayName</key><string>Promocodes</string>
  <key>CFBundleIdentifier</key><string>com.adambrianbright.promocodes</string>
  <key>CFBundleExecutable</key><string>Promocodes</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleIconFile</key><string>Promocodes.icns</string>
  <key>CFBundleShortVersionString</key><string>%[1]s</string>
  <key>CFBundleVersion</key><string>%[1]s</string>
  <key>LSMinimumSystemVersion</key><string>13.0</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSPrincipalClass</key><string>NSApplication</string>
</dict></plist>
`

func macOS() error {
	if runtime.GOOS != "darwin" {
		return fmt.Errorf("the macOS build requires Xcode Command Line Tools on macOS")
	}
	tmp, err := os.MkdirTemp("", "promocodes-build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	const app = "dist/Promocodes.app"
	const contents = app + "/Contents"
	iconset := filepath.Join(tmp, "Promocodes.iconset")
	for _, dir := range []string{contents + "/MacOS", contents + "/Resources", iconset} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}
	var slices []string
	for _, arch := range []string{"arm64", "amd64"} {
		file := filepath.Join(tmp, arch)
		if err := compile("darwin", arch, file); err != nil {
			return err
		}
		slices = append(slices, file)
	}
	if err := run(nil, "lipo", "-create", slices[0], slices[1], "-output", contents+"/MacOS/Promocodes"); err != nil {
		return err
	}
	if err := os.WriteFile(contents+"/Info.plist", []byte(fmt.Sprintf(plist, release)), 0644); err != nil {
		return err
	}
	for _, size := range []int{16, 32, 128, 256, 512} {
		for scale := 1; scale <= 2; scale++ {
			suffix := ""
			if scale == 2 {
				suffix = "@2x"
			}
			out := fmt.Sprintf("%s/icon_%dx%d%s.png", iconset, size, size, suffix)
			if err := run(nil, "sips", "-Z", fmt.Sprint(size*scale), icon, "--out", out); err != nil {
				return err
			}
		}
	}
	if err := run(nil, "iconutil", "-c", "icns", iconset, "-o", contents+"/Resources/Promocodes.icns"); err != nil {
		return err
	}
	if err := run(nil, "codesign", "--force", "--sign", "-", app); err != nil {
		return err
	}
	if err := run(nil, "codesign", "--verify", "--strict", app); err != nil {
		return err
	}
	return run(nil, "ditto", "-c", "-k", "--keepParent", app, "dist/Promocodes-macOS.zip")
}
