// Command bark drives the bark-core Pkl package through `pkl server`.
package main

import (
	"os"
	"runtime/debug"
)

// version is the release tag, set by release.yml through -ldflags.
var version string

// bark_VERSION is version, or what Go recorded for a build outside a release.
func bark_VERSION() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "unknown"
}

func main() {
	var f flags
	if err := new_BARK_cmd(&f).Execute(); err != nil {
		os.Exit(report(os.Stderr, err, f))
	}
}
