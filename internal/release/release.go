// Package release defines the contract shared by packaging and the updater.
package release

import (
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/mod/semver"
)

const (
	Repository   = "AdamBrianBright/promocodes"
	WindowsAMD64 = "Promocodes.exe"
	WindowsARM64 = "Promocodes-arm64.exe"
	MacOS        = "Promocodes-macOS.zip"
)

// Version accepts canonical vMAJOR.MINOR.PATCH tags, including prereleases.
// The numeric components must fit Windows version resources. Build metadata
// cannot distinguish upgrades, so it is intentionally excluded.
func Version(tag string) (string, error) {
	if !semver.IsValid(tag) || semver.Canonical(tag) != tag {
		return "", fmt.Errorf("expected a vMAJOR.MINOR.PATCH tag, optionally with a prerelease suffix, got %q", tag)
	}
	v := strings.TrimPrefix(tag, "v")
	numbers, _, _ := strings.Cut(v, "-")
	for n := range strings.SplitSeq(numbers, ".") {
		if _, err := strconv.ParseUint(n, 10, 16); err != nil {
			return "", fmt.Errorf("version component %q exceeds the Windows limit", n)
		}
	}
	return v, nil
}

func Asset(platform, arch string) (string, error) {
	switch platform + "/" + arch {
	case "windows/amd64":
		return WindowsAMD64, nil
	case "windows/arm64":
		return WindowsARM64, nil
	case "darwin/amd64", "darwin/arm64":
		return MacOS, nil
	}
	return "", fmt.Errorf("no Promocodes package for %s/%s", platform, arch)
}
