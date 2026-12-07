// Go types for the results of @bark/api.pkl.
// Stand-in for pkl-gen-go output; keep in sync with the Pkl modules named below.

package main

// PreprocessResult mirrors core/sys/preprocess/PreprocessResult.pkl.
type PreprocessResult struct {
	ManifestIndex  map[string]ManifestIndexEntry `pkl:"manifestIndex"`
	DirectoryPaths [][]string                    `pkl:"directoryPaths"`
}

// ManifestIndexEntry mirrors ManifestIndexEntry in core/sys/lib/manifest.pkl.
type ManifestIndexEntry struct {
	ManifestPath string `pkl:"manifestPath" json:"manifestPath"`
	TargetPath   string `pkl:"targetPath" json:"targetPath"`
	Target       string `pkl:"target" json:"target"`
	IsDir        bool   `pkl:"isDir" json:"isDir"`
}

type ManifestIndex map[string]ManifestIndexEntry
