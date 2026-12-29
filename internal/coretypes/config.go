package coretypes

// Config is the barkfile's config. Mirrors core/Config.pkl.
type Config struct {
	CoreRoot         string   `pkl:"coreRoot"`
	OmittedFilenames []string `pkl:"omittedFilenames"`
}
