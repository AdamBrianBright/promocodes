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
	"strings"

	"github.com/AdamBrianBright/promocodes/internal/release"
	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

const icon = "cmd/promocodes/icon.png"

type builder struct {
	version string
	dir     string
}

func main() {
	if err := build(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func build(args []string) error {
	b := builder{version: "0.1.0", dir: "dist"}
	tag := os.Getenv("PROMOCODES_TAG")
	if len(args) == 2 && args[0] == "release" {
		tag, b.dir = args[1], "dist/packages"
	} else if len(args) != 1 || args[0] == "release" {
		return fmt.Errorf("usage: go run ./build windows | windows-arm64 | macos | release <tag>")
	}
	if tag != "" || args[0] == "release" {
		v, err := release.Version(tag)
		if err != nil {
			return err
		}
		b.version = v
	}
	if err := os.MkdirAll(b.dir, 0755); err != nil {
		return err
	}
	switch args[0] {
	case "release":
		if runtime.GOOS != "darwin" {
			return fmt.Errorf("release packaging requires macOS")
		}
		if err := b.windows("amd64", winres.ArchAMD64, release.WindowsAMD64); err != nil {
			return err
		}
		if err := b.windows("arm64", winres.ArchARM64, release.WindowsARM64); err != nil {
			return err
		}
		return b.macOS()
	case "windows":
		return b.windows("amd64", winres.ArchAMD64, release.WindowsAMD64)
	case "windows-arm64":
		return b.windows("arm64", winres.ArchARM64, release.WindowsARM64)
	case "windows-smoke":
		// Run the native integration test with the release icon and manifest.
		return b.windows("amd64", winres.ArchAMD64, "")
	case "macos":
		return b.macOS()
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

func (b builder) compile(target, arch, dest string) error {
	flags := "-s -w -X main.version=" + b.version
	env := []string{"GOOS=" + target, "GOARCH=" + arch}
	if target == "windows" {
		flags += " -H windowsgui"
		env = append(env, "CGO_ENABLED=0")
	} else {
		env = append(env, "CGO_ENABLED=1", "MACOSX_DEPLOYMENT_TARGET=13.0", "CGO_LDFLAGS=-mmacosx-version-min=13.0")
	}
	return run(env, "go", "build", "-trimpath", "-tags", "production", "-ldflags", flags, "-o", dest, "./cmd/promocodes")
}

func (b builder) windows(arch string, object winres.Arch, dest string) error {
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
		"ProductName": "Promocodes", "FileDescription": "Promocodes", "OriginalFilename": dest,
	} {
		if err := info.Set(0x409, field, value); err != nil {
			return err
		}
	}
	info.SetFileVersion(b.version)
	info.SetProductVersion(b.version)
	info.Flags.Prerelease = strings.Contains(b.version, "-")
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
	dest = filepath.Join(b.dir, dest)
	if err := b.compile("windows", arch, dest); err != nil {
		return err
	}
	return verifyWindows(arch, dest, b.version)
}

func verifyWindows(arch, path, expectedVersion string) error {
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
	if !bytes.Contains(bytes.ToLower(manifest), []byte("permonitorv2")) {
		return fmt.Errorf("missing DPI manifest in %s", path)
	}
	vi, err := version.FromBytes(rs.Get(winres.RT_VERSION, winres.ID(1), version.LangDefault))
	if err != nil {
		return fmt.Errorf("reading version resource in %s: %w", path, err)
	}
	fields := vi.Table().GetMainTranslation()
	if fields[version.FileVersion] != expectedVersion || fields[version.ProductVersion] != expectedVersion ||
		fields[version.OriginalFilename] != filepath.Base(path) || vi.Flags.Prerelease != strings.Contains(expectedVersion, "-") {
		return fmt.Errorf("unexpected version resource in %s, expected %s", path, expectedVersion)
	}
	fmt.Println("Verified", path, expectedVersion)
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

func (b builder) macOS() error {
	if runtime.GOOS != "darwin" {
		return fmt.Errorf("the macOS build requires Xcode Command Line Tools on macOS")
	}
	tmp, err := os.MkdirTemp("", "promocodes-build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	app := filepath.Join(b.dir, "Promocodes.app")
	contents := app + "/Contents"
	iconset := filepath.Join(tmp, "Promocodes.iconset")
	for _, dir := range []string{contents + "/MacOS", contents + "/Resources", iconset} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}
	var slices []string
	for _, arch := range []string{"arm64", "amd64"} {
		file := filepath.Join(tmp, arch)
		if err := b.compile("darwin", arch, file); err != nil {
			return err
		}
		slices = append(slices, file)
	}
	if err := run(nil, "lipo", "-create", slices[0], slices[1], "-output", contents+"/MacOS/Promocodes"); err != nil {
		return err
	}
	for _, arch := range []string{"arm64", "x86_64"} {
		if err := run(nil, "lipo", contents+"/MacOS/Promocodes", "-verify_arch", arch); err != nil {
			return err
		}
	}
	numeric, _, _ := strings.Cut(b.version, "-")
	if err := os.WriteFile(contents+"/Info.plist", []byte(fmt.Sprintf(plist, numeric)), 0644); err != nil {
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
	archive := filepath.Join(b.dir, release.MacOS)
	if err := run(nil, "ditto", "-c", "-k", "--norsrc", "--keepParent", app, archive); err != nil {
		return err
	}
	if err := run(nil, "unzip", "-tq", archive); err != nil {
		return err
	}
	fmt.Println("Verified", archive, b.version)
	return nil
}
