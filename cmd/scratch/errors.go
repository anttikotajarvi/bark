// Bark errors: problems found in the user's repo, reported to them. They are
// data, not Go errors: Go failures stay as error returns.

package main

import "encoding/json"

// BarkError is any bark error. A run collects them in one []BarkError.
type BarkError interface {
	Code() string
}

// barkError is one kind of error: a code bound to a context type T.
type barkError[T any] struct {
	code string
	Ctx  T
}

func (e barkError[T]) Code() string { return e.code }

// Errors cross to Pkl and back as {"code": ..., "ctx": ...}.
func (e barkError[T]) MarshalJSON() ([]byte, error) {
	return json.Marshal(wireError[T]{e.code, e.Ctx})
}

type wireError[T any] struct {
	Code string `json:"code"`
	Ctx  T      `json:"ctx"`
}

// decoders turn a context back into the kind of error its code names.
var decoders = map[string]func(json.RawMessage) (BarkError, error){}

// define binds code to the context type T and returns the constructor for that
// kind of error.
func define[T any](code string) func(T) BarkError {
	decoders[code] = func(raw json.RawMessage) (BarkError, error) {
		var ctx T
		err := json.Unmarshal(raw, &ctx)
		return barkError[T]{code: code, Ctx: ctx}, err
	}
	return func(ctx T) BarkError { return barkError[T]{code: code, Ctx: ctx} }
}

// otherError is an error with a code the CLI doesn't define, e.g. from a user's check.
type otherError struct {
	code string
	Ctx  any
}

func (e otherError) Code() string { return e.code }

func decodeBarkError(raw json.RawMessage) (BarkError, error) {
	var w wireError[json.RawMessage]
	if err := json.Unmarshal(raw, &w); err != nil {
		return nil, err
	}
	if decode, ok := decoders[w.Code]; ok {
		return decode(w.Ctx)
	}
	var ctx any
	err := json.Unmarshal(w.Ctx, &ctx)
	return otherError{code: w.Code, Ctx: ctx}, err
}

var (
	MissingRequiredDirectories  = define[MissingRequiredDirectoriesCtx]("MISSING_REQUIRED_DIRECTORIES")
	ManifestSidecarMismatch     = define[ManifestSidecarMismatchCtx]("MANIFEST_SIDECAR_MISMATCH")
	ManifestTargetMissing       = define[ManifestTargetMissingCtx]("MANIFEST_TARGET_MISSING")
	DuplicateManifestIds        = define[DuplicateManifestIdsCtx]("DUPLICATE_MANIFEST_IDS")
	PreprocessFailed            = define[PreprocessFailedCtx]("PREPROCESS_FAILED")
	NameClash                   = define[NameClashCtx]("NAME_CLASH")
	ProjectedManifestIdsMissing = define[ProjectedManifestIdsMissingCtx]("PROJECTED_MANIFEST_IDS_MISSING")
)

type MissingRequiredDirectoriesCtx struct {
	Paths     [][]string `json:"paths"`
	ExtraInfo *string    `json:"extraInfo"`
}

type ManifestSidecarMismatchCtx struct {
	ManifestPath   string `json:"manifestPath"`
	ExpectedTarget string `json:"expectedTarget"`
	ActualTarget   string `json:"actualTarget"`
}

type ManifestTargetMissingCtx struct {
	ManifestPath string `json:"manifestPath"`
	TargetPath   string `json:"targetPath"`
}

type DuplicateManifestIdsCtx struct {
	IDs []string `json:"ids"`
}

// PreprocessFailedCtx is the single failure for a run whose preprocessing
// reported errors.
type PreprocessFailedCtx struct {
	Errors []BarkError `json:"errors"`
}

func (c *PreprocessFailedCtx) UnmarshalJSON(b []byte) error {
	var raw struct{ Errors []json.RawMessage }
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	for _, r := range raw.Errors {
		e, err := decodeBarkError(r)
		if err != nil {
			return err
		}
		c.Errors = append(c.Errors, e)
	}
	return nil
}

// NameClashCtx lists files left out of the projection because a directory
// beside them has the same name (foo.pkl and foo/).
type NameClashCtx struct {
	Paths []string `json:"paths"`
}

type ProjectedManifestIdsMissingCtx struct {
	Refs []ManifestRef `json:"refs"`
}

// ManifestRef is a manifest value found in the projection: its id and where it sits.
type ManifestRef struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}
