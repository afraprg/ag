// Command ag runs named groups of shell commands defined in a YAML file.
package main

import (
	"os"
	"runtime/debug"

	"github.com/afraprg/ag/internal/cli"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = ""

func main() {
	os.Exit(cli.Main(os.Args[1:], cli.OSEnv(resolveVersion())))
}

func resolveVersion() string {
	if version != "" {
		return version
	}
	// Builds via `go install github.com/afraprg/ag@vX.Y.Z` carry the version.
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
