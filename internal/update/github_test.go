package update

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/AdamBrianBright/promocodes/internal/release"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func response(status int, content []byte) *http.Response {
	return &http.Response{
		StatusCode: status, Body: io.NopCloser(bytes.NewReader(content)),
		Header: make(http.Header), ContentLength: int64(len(content)),
	}
}

func uploaded(name string, payload []byte) asset {
	return asset{
		Name: name, State: "uploaded", Size: int64(len(payload)),
		Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(payload)),
	}
}

// Keep the real HTTP client, redirect policy and updater. Only the network is
// replaced. An unexpected URL (including an incorrect arch) fails the test.
func fixtureProvider(a asset, payload []byte) *GitHub {
	g := NewGitHub()
	g.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.String() {
		case latestURL:
			b, err := json.Marshal(githubRelease{Tag: "v1.10.0", Assets: []asset{a}})
			return response(http.StatusOK, b), err
		case ReleasesURL + "/download/v1.10.0/" + a.Name:
			res := response(http.StatusFound, nil)
			res.Header.Set("Location", "https://release-assets.githubusercontent.com/download")
			return res, nil
		case "https://release-assets.githubusercontent.com/download":
			return response(http.StatusOK, payload), nil
		default:
			return nil, fmt.Errorf("unexpected request to %s", r.URL)
		}
	})
	return g
}

func TestCheckRelease(t *testing.T) {
	valid := uploaded(release.WindowsAMD64, []byte("example"))
	other := uploaded(release.WindowsARM64, []byte("arm64"))
	req := updater.CheckRequest{CurrentVersion: "1.9.9", Platform: "windows", Arch: "amd64"}
	for _, tc := range []struct {
		name                 string
		modify               func(*githubRelease)
		wantErr, wantVersion string
	}{
		{"newer minor", func(r *githubRelease) {}, "", "1.10.0"},
		{"equal", func(r *githubRelease) { r.Tag = "v1.9.9" }, "", ""},
		{"older", func(r *githubRelease) { r.Tag = "v1.9.8" }, "", ""},
		{"draft", func(r *githubRelease) { r.Draft = true }, "", ""},
		{"prerelease", func(r *githubRelease) { r.Prerelease = true }, "", ""},
		{"prerelease tag", func(r *githubRelease) { r.Tag = "v1.10.0-rc.2" }, "", ""},
		{"unexpected tag", func(r *githubRelease) { r.Tag = "../main" }, "tag", ""},
		{"wrong arch", func(r *githubRelease) { r.Assets = []asset{other} }, "package", ""},
		{"duplicate", func(r *githubRelease) { r.Assets = []asset{valid, valid} }, "duplicate", ""},
		{"incomplete", func(r *githubRelease) { r.Assets[1].State = "starter" }, "package", ""},
		{"empty", func(r *githubRelease) { r.Assets[1].Size = 0 }, "package", ""},
		{"too large", func(r *githubRelease) { r.Assets[1].Size = maxPackage + 1 }, "package", ""},
		{"missing digest", func(r *githubRelease) { r.Assets[1].Digest = "" }, "SHA-256", ""},
		{"wrong algorithm", func(r *githubRelease) { r.Assets[1].Digest = "md5:" + valid.Digest[7:] }, "SHA-256", ""},
		{"too short", func(r *githubRelease) { r.Assets[1].Digest = "sha256:0123" }, "SHA-256", ""},
		{"bad hex", func(r *githubRelease) { r.Assets[1].Digest = "sha256:" + strings.Repeat("x", 64) }, "SHA-256", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := githubRelease{Tag: "v1.10.0", Assets: []asset{other, valid}}
			tc.modify(&item)
			data, err := json.Marshal(item)
			require.NoError(t, err)
			g := NewGitHub()
			g.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
				assert.Equal(t, "https://api.github.com/repos/AdamBrianBright/promocodes/releases/latest", r.URL.String())
				assert.Equal(t, http.MethodGet, r.Method)
				assert.Equal(t, "Promocodes/1.9.9", r.UserAgent())
				assert.Empty(t, r.Header.Get("Authorization"))
				return response(http.StatusOK, data), nil
			})
			got, err := g.Check(t.Context(), req)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			if tc.wantVersion == "" {
				assert.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			assert.Equal(t, tc.wantVersion, got.Version)
			assert.Equal(t, valid.Name, got.Artifact.Filename)
			assert.Equal(t, valid.Size, got.Artifact.Size)
			require.NotNil(t, got.Verification)
			assert.Equal(t, "sha256", got.Verification.DigestAlgo)
			assert.Equal(t, valid.Digest, fmt.Sprintf("sha256:%x", got.Verification.Digest))
		})
	}
}

func TestGitHubResponseErrors(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		want   string
	}{
		{404, "", ""},
		{403, "", "HTTP 403"},
		{200, "not JSON", "invalid"},
		{200, "{}" + strings.Repeat(" ", maxMetadata), "invalid"},
	} {
		g := NewGitHub()
		g.client.Transport = transport(func(*http.Request) (*http.Response, error) {
			return response(tc.status, []byte(tc.body)), nil
		})
		r, err := g.Check(t.Context(), updater.CheckRequest{CurrentVersion: "0.1.0"})
		assert.Nil(t, r)
		if tc.want == "" {
			require.NoError(t, err)
		} else {
			require.ErrorContains(t, err, tc.want)
		}
	}
}

func TestDownloadConstraints(t *testing.T) {
	payload := []byte("example")
	g := fixtureProvider(uploaded(release.WindowsARM64, payload), payload)
	r, err := g.Check(t.Context(), updater.CheckRequest{CurrentVersion: "1.10.0-rc.2", Platform: "windows", Arch: "arm64"})
	require.NoError(t, err)
	require.NotNil(t, r)
	var dst bytes.Buffer
	var written int64
	err = g.Download(t.Context(), r, &dst, func(n, total int64) {
		assert.Equal(t, r.Artifact.Size, total)
		written = n
	})
	require.NoError(t, err)
	assert.Equal(t, r.Artifact.Size, written)
	assert.Equal(t, payload, dst.Bytes())

	for _, tc := range []struct {
		name   string
		change func(*http.Response)
		want   string
	}{
		{"wrong length", func(r *http.Response) { r.ContentLength = 1 }, "size"},
		{"truncated stream", func(r *http.Response) { r.ContentLength = -1; r.Body = io.NopCloser(strings.NewReader("exam")) }, "incomplete"},
		{"oversized stream", func(r *http.Response) { r.ContentLength = -1; r.Body = io.NopCloser(strings.NewReader("examples")) }, "extra"},
		{"not found", func(r *http.Response) { r.StatusCode = 404 }, "HTTP 404"},
		{"wrong host", func(r *http.Response) {
			r.StatusCode = 302
			r.Header.Set("Location", "https://example.com/file?secret=hidden")
		}, "could not download"},
		{"insecure", func(r *http.Response) {
			r.StatusCode = 302
			r.Header.Set("Location", "http://release-assets.githubusercontent.com/file")
		}, "could not download"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
				assert.Equal(t, "github.com", req.URL.Host)
				resp := response(200, payload)
				tc.change(resp)
				return resp, nil
			})
			err := g.Download(t.Context(), r, io.Discard, nil)
			require.ErrorContains(t, err, tc.want)
			assert.NotContains(t, err.Error(), "secret")
		})
	}
	g.client.Transport = transport(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid packages must be rejected before downloading")
		return nil, nil
	})
	for _, edit := range []func(*updater.Release){
		func(r *updater.Release) { r.Artifact.Filename = "../other.exe" },
		func(r *updater.Release) { r.Version = "1.0.0-beta" },
		func(r *updater.Release) { r.Verification = nil },
		func(r *updater.Release) { r.Artifact.Size = maxPackage + 1 },
	} {
		bad := *r
		edit(&bad)
		require.Error(t, g.Download(t.Context(), &bad, io.Discard, nil))
	}
}

// Only Emit and Quit are needed when the updater has no built-in windows.
type silentHost struct{ updater.Host }

func (silentHost) Emit(string, ...any) bool { return false }
func (silentHost) Quit()                    {}

func TestWailsVerifiesBeforeStaging(t *testing.T) {
	exe := []byte("verified payload")
	var bundle bytes.Buffer
	z := zip.NewWriter(&bundle)
	const macExe = "Contents/MacOS/Promocodes"
	f, err := z.Create("Promocodes.app/" + macExe)
	require.NoError(t, err)
	_, err = f.Write(exe)
	require.NoError(t, err)
	require.NoError(t, z.Close())

	for _, osName := range []string{"windows", "darwin"} {
		name, err := release.Asset(osName, "amd64")
		require.NoError(t, err)
		data := exe
		if osName == "darwin" {
			data = bundle.Bytes()
		}
		for _, tamper := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/tamper=%v", osName, tamper), func(t *testing.T) {
				payload := bytes.Clone(data)
				if tamper {
					payload[0] ^= 1
				}
				u := updater.New(silentHost{})
				g := fixtureProvider(uploaded(name, data), payload)
				require.NoError(t, u.Init(updater.Config{CurrentVersion: "1.9.9", Platform: osName, Arch: "amd64", Window: updater.WindowNone, Providers: []updater.Provider{g}}))
				r, err := u.Check(t.Context())
				require.NoError(t, err)
				require.NotNil(t, r)
				err = u.DownloadAndInstall(t.Context())
				if tamper {
					require.ErrorContains(t, err, "digest mismatch")
					assert.Equal(t, updater.StateError, u.State())
					assert.Empty(t, u.DownloadedPath())
					return
				}
				require.NoError(t, err)
				require.Equal(t, updater.StateReady, u.State())
				path := u.DownloadedPath()
				staging := filepath.Dir(path)
				require.True(t, strings.HasPrefix(filepath.Base(staging), "wails-update-"))
				t.Cleanup(func() { assert.NoError(t, os.RemoveAll(staging)) })
				if osName == "darwin" {
					path = filepath.Join(path, macExe)
				}
				got, err := os.ReadFile(path)
				require.NoError(t, err)
				assert.Equal(t, exe, got)
			})
		}
	}
}
