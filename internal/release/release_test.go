package release

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVersion(t *testing.T) {
	for _, v := range []string{"0.0.0", "1.20.300", "65535.65535.65535", "1.2.3-rc.1", "0.0.0-snapshot"} {
		got, err := Version("v" + v)
		require.NoError(t, err)
		assert.Equal(t, v, got)
	}
	for _, tag := range []string{"", "dev", "1.2.3", "v2", "v1.2", "v1.02.3", "v1.2.3+build", "v1.2.3-rc.01",
		"v1.2.3/extra", "v1.2.3\n", "v65536.0.0", "v0.65536.0", "v0.0.65536-beta"} {
		_, err := Version(tag)
		assert.Error(t, err, tag)
	}
}

func TestAssetNames(t *testing.T) {
	for _, tc := range []struct{ os, arch, want string }{
		{"windows", "amd64", "Promocodes.exe"},
		{"windows", "arm64", "Promocodes-arm64.exe"},
		{"darwin", "amd64", "Promocodes-macOS.zip"},
		{"darwin", "arm64", "Promocodes-macOS.zip"},
	} {
		got, err := Asset(tc.os, tc.arch)
		require.NoError(t, err)
		assert.Equal(t, tc.want, got)
	}
	_, err := Asset("windows", "386")
	require.Error(t, err)
	_, err = Asset("linux", "amd64")
	require.Error(t, err)
}
