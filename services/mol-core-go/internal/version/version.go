// Package version exposes the single release version embedded from the
// module-root VERSION file. The repository-root VERSION is a symlink to it.
package version

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var raw string

// String is the semantic version without a leading "v" or newline.
var String = strings.TrimSpace(raw)

// ServiceName is the unversioned public service identifier.
const ServiceName = "ra3-molstudio"
