// Package retrievercli gives the architecture and layout tests of this module the source tree they read. go:embed
// reaches only the folder of its file and the folders below it, so this file sits at the module root, above cmd and
// internal. Only tests import the package: the architecture table gives no layer an import of it.
package retrievercli

import "embed"

// Source is the Go source tree of the module: the binary's main package and the internal packages, tests included.
//
//go:embed cmd internal
var Source embed.FS
