// Package constants holds bark's fixed values. Anything configurable lives in
// the Pkl core's Constants instead.
package constants

const (
	// BarkfilePath is repo-relative, slash-separated; it marks a data repo root.
	BarkfilePath = ".bark/bark.pkl"

	// VirtualDir holds generated in-memory modules, repo-relative.
	VirtualDir = ".bark/__virtual"

	// BarkfileMarker is the value of a barkfile's __bark property.
	BarkfileMarker = "barkfile"

	// APIVersion is the core API version this CLI supports.
	APIVersion = 1

	// CoreVersion is the core release `bark init` depends on. Bump it with core/PklProject.
	CoreVersion = "0.2.0"

	// CorePackageURI is that release's package.
	CorePackageURI = "package://github.com/anttikotajarvi/bark/releases/download/v" + CoreVersion + "/bark-core@" + CoreVersion
)
