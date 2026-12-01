// Go types for the results of @bark/api.pkl.
// Stand-in for pkl-gen-go output; keep in sync with the Pkl modules named below.

package main

// PreprocessResult mirrors core/sys/preprocess/PreprocessResult.pkl.
type PreprocessResult struct {
	ManifestIndex  map[string]ManifestIndexEntry `pkl:"manifestIndex"`
	DirectoryPaths [][]string                    `pkl:"directoryPaths"`
	Errors         []Error                       `pkl:"errors"`
}

// PostprocessResult mirrors core/sys/postprocess/PostprocessResult.pkl.
type PostprocessResult struct {
	Errors []Error `pkl:"errors"`
}

// ManifestIndexEntry mirrors ManifestIndexEntry in core/sys/lib/manifest.pkl.
type ManifestIndexEntry struct {
	ManifestPath string `pkl:"manifestPath"`
	TargetPath   string `pkl:"targetPath"`
	Target       string `pkl:"target"`
	IsDir        bool   `pkl:"isDir"`
}

// Error mirrors core/sys/Error.pkl.
type Error struct {
	Code    string `pkl:"code"`
	Message string `pkl:"message"`
}
