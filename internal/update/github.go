// Package update drives Wails' verified in-place update and restart helper.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
	"golang.org/x/mod/semver"

	"github.com/AdamBrianBright/promocodes/internal/release"
)

const (
	latestURL   = "https://api.github.com/repos/" + release.Repository + "/releases/latest"
	ReleasesURL = "https://github.com/" + release.Repository + "/releases"
	maxMetadata = 2 << 20
	maxPackage  = 128 << 20
)

// GitHub requires an exact filename and the SHA-256 digest supplied by the
// GitHub API. Never take a URL, a filename or a digest from the webview.
type GitHub struct {
	client *http.Client
}

func NewGitHub() *GitHub {
	return &GitHub{client: &http.Client{Timeout: 3 * time.Minute, CheckRedirect: allowRedirect}}
}

func allowRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > 0 && len(via) <= 3 && via[0].URL.Host == "github.com" && req.URL.Scheme == "https" && req.URL.User == nil {
		switch req.URL.Host {
		case "release-assets.githubusercontent.com", "objects.githubusercontent.com":
			return nil
		}
	}
	return errors.New("unexpected update redirect")
}

func (g *GitHub) Name() string { return "github" }

type asset struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Digest string `json:"digest"`
	Size   int64  `json:"size"`
}

type githubRelease struct {
	Tag        string  `json:"tag_name"`
	Assets     []asset `json:"assets"`
	Draft      bool    `json:"draft"`
	Prerelease bool    `json:"prerelease"`
}

func (g *GitHub) Check(ctx context.Context, req updater.CheckRequest) (*updater.Release, error) {
	current := "v" + req.CurrentVersion
	if _, err := release.Version(current); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, latestURL, nil)
	if err != nil {
		return nil, err
	}
	r.Header.Set("Accept", "application/vnd.github+json")
	r.Header.Set("User-Agent", "Promocodes/"+req.CurrentVersion)
	resp, err := g.client.Do(r)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		// A public repository with no stable releases yet.
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub release check returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxMetadata+1))
	if err != nil {
		return nil, err
	}
	var item githubRelease
	if len(data) > maxMetadata || json.Unmarshal(data, &item) != nil {
		return nil, errors.New("invalid GitHub release information")
	}
	version, err := release.Version(item.Tag)
	if err != nil {
		return nil, err
	}
	if item.Draft || item.Prerelease || semver.Prerelease(item.Tag) != "" || semver.Compare(item.Tag, current) <= 0 {
		return nil, nil
	}
	name, err := release.Asset(req.Platform, req.Arch)
	if err != nil {
		return nil, err
	}
	var match *asset
	for _, a := range item.Assets {
		if a.Name == name {
			if match != nil {
				return nil, errors.New("duplicate release packages")
			}
			match = &a
		}
	}
	if match == nil || match.State != "uploaded" || match.Size < 1 || match.Size > maxPackage {
		return nil, fmt.Errorf("missing or invalid release package %s", name)
	}
	value, ok := strings.CutPrefix(match.Digest, "sha256:")
	digest, err := hex.DecodeString(value)
	if !ok || err != nil || len(digest) != sha256.Size {
		return nil, errors.New("release package has no valid SHA-256 digest")
	}
	return &updater.Release{
		Version:      version,
		Artifact:     updater.Artifact{Filename: name, Platform: req.Platform, Arch: req.Arch, Size: match.Size},
		Verification: &updater.Verification{DigestAlgo: "sha256", Digest: digest},
	}, nil
}

func (g *GitHub) Download(ctx context.Context, r *updater.Release, dst io.Writer, progress func(int64, int64)) error {
	if r == nil {
		return errors.New("missing update release")
	}
	a := r.Artifact
	name, err := release.Asset(a.Platform, a.Arch)
	if err != nil || a.Filename != name || a.Size < 1 || a.Size > maxPackage ||
		r.Verification == nil || r.Verification.DigestAlgo != "sha256" || len(r.Verification.Digest) != sha256.Size {
		return errors.New("invalid update package")
	}
	tag := "v" + r.Version
	if _, err = release.Version(tag); err != nil || semver.Prerelease(tag) != "" {
		return errors.New("invalid stable release tag")
	}
	url := ReleasesURL + "/download/" + tag + "/" + name
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := g.client.Do(req)
	if err != nil {
		// Redirect targets can contain temporary CDN credentials.
		return errors.New("could not download the update from GitHub")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("update download returned HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength >= 0 && resp.ContentLength != a.Size {
		return errors.New("incorrect update size")
	}
	// Wails hashes the bytes sent to dst and checks the mandatory digest
	// before extracting the app or handing anything to its restart helper.
	var written int64
	for written < a.Size {
		n, err := io.CopyN(dst, resp.Body, min(256<<10, a.Size-written))
		if err != nil {
			return fmt.Errorf("incomplete update download: %w", err)
		}
		written += n
		if progress != nil {
			progress(written, a.Size)
		}
	}
	if n, err := io.CopyN(io.Discard, resp.Body, 1); n != 0 || !errors.Is(err, io.EOF) {
		return errors.New("unexpected extra data in update")
	}
	return nil
}
