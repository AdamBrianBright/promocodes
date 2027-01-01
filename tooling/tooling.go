//go:build tooling

// Package tooling pins CLI dependencies for go mod vendor. Build each
// command from its own main package, without enabling this tag.
package tooling

import (
	_ "github.com/dkorunic/betteralign/cmd/betteralign"
	_ "github.com/go-task/task/v3/cmd/task"
	_ "github.com/golangci/golangci-lint/v2/cmd/golangci-lint"
	_ "github.com/vektra/mockery/v3"
)
