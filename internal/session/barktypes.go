package session

// Config and Constants mirror the barkfile's config and constants in the Pkl
// core. Keep them in step with the Pkl side.

type Config struct {
	CoreRoot         string   `pkl:"coreRoot"`
	OmittedFilenames []string `pkl:"omittedFilenames"`
}

type Constants struct {
	IndexFilename  string
	ManifestSuffix string
	VirtualDir     string
}
