package coretypes

import "encoding/json"

// Problem is something wrong in the user's data repo, found by a run that
// finished. It is data, not a Go error: see barkerr for those.
// Mirrors Problem in core/sys/postprocess.pkl.
type Problem struct {
	Code string `json:"code"`
	Ctx  any    `json:"ctx"`
}

// Metadata is what preprocessing found. Checks receive it.
// Mirrors Metadata in core/sys/postprocess.pkl, which needs both fields non-nil:
// it can't read a JSON null.
type Metadata struct {
	// ManifestIndex is keyed by manifest id.
	ManifestIndex map[string]ManifestIndexEntry `json:"manifestIndex"`
	Problems      []Problem                     `json:"problems"`
}

// Result is what the checks made of the projection and metadata. Any errors fail the run.
// Mirrors Result in core/sys/postprocess.pkl.
type Result struct {
	Errors []Problem `json:"errors"`
	// Checks is each check's data, by check name.
	Checks map[string]json.RawMessage `json:"checks"`
}

// ManifestIndexEntry is one manifest and the target it describes.
// Mirrors ManifestIndexEntry in core/sys/postprocess.pkl.
type ManifestIndexEntry struct {
	ManifestPath string `json:"manifestPath"`
	TargetPath   string `json:"targetPath"`
	Target       string `json:"target"`
	IsDir        bool   `json:"isDir"`
}

type ManifestIndex map[string]ManifestIndexEntry
