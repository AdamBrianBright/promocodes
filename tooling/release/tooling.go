//go:build tooling

// Keep the release graph separate. GoReleaser's fileglob still uses the
// syntax packages removed in gobwas/glob v1, which golangci-lint depends on.
package release

import _ "github.com/goreleaser/goreleaser/v2"
