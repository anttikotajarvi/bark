package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/apple/pkl-go/pkl"

	"github.com/anttikotajarvi/bark/internal/codegen"
	"github.com/anttikotajarvi/bark/internal/constants"
	"github.com/anttikotajarvi/bark/internal/coretypes"
	"github.com/anttikotajarvi/bark/internal/projection"
	"github.com/anttikotajarvi/bark/internal/session"
	"github.com/anttikotajarvi/bark/internal/workspace"
)

// FullProject projects the whole data repo and runs the checks on it. An error
// means the run didn't finish; what the checks raised is in Result.Errors.
func FullProject(ws *workspace.Workspace) (projection.Output, error) {

	/* Setup */
	ctx := context.Background()
	s, err := session.Open(ctx, *ws)
	if err != nil {
		return projection.Output{}, err
	}
	defer s.Close()

	barkImportPath := s.ImportPath(constants.BarkfilePath)

	// `module.` is needed: without it, Pkl doesn't find what the barkfile leaves at its default.
	var (
		graph     = &session.Expr[coretypes.Node]{Src: "module.graph"}
		files     = &session.Expr[[]string]{Src: "module.files.keys.toList()"} // repo-relative
		config    = &session.Expr[coretypes.Config]{Src: "module.config"}
		constants = &session.Expr[coretypes.Constants]{Src: "module.constants"}
	)

	if err := s.EvalAll(ctx, s.BarkfileSrc(), graph, files, config, constants); err != nil {
		return projection.Output{}, err
	}

	// ======================================================
	// Preprocess
	// ======================================================
	var (
		tree *codegen.Dir
		meta = coretypes.Metadata{Problems: []coretypes.Problem{}} // a JSON list, not null
	)
	{
		var problems []coretypes.Problem // reused per step; append copies them into meta.Problems

		// Build manifest index
		meta.ManifestIndex, problems, err = manifestIndex(ctx, s, config.Val.CoreRoot, constants.Val.ManifestSuffix)
		if err != nil {
			return projection.Output{}, err
		}
		meta.Problems = append(meta.Problems, problems...)

		// Check directory structure
		var dirs []string
		dirs, problems, err = checkDirectories(s.Disk(), graph.Val)
		if err != nil {
			return projection.Output{}, err
		}
		meta.Problems = append(meta.Problems, problems...)

		// Build dir tree struct
		var clashes []string
		tree, clashes = codegen.BuildTree(files.Val, dirs, constants.Val.IndexFilename, s.ImportPath)
		if len(clashes) > 0 {
			meta.Problems = append(meta.Problems, coretypes.Problem{Code: "NAME_CLASH", Ctx: nameClashCtx{Paths: clashes}})
		}
	}

	// ======================================================
	// Generate
	// ======================================================
	var outputMod *pkl.ModuleSource
	{
		metaJSON, err := json.Marshal(meta)
		if err != nil {
			return projection.Output{}, err
		}
		outputMod = s.Module("output.pkl", codegen.RenderOutput(codegen.OutputParams{
			Graph:          graph.Val,
			Tree:           tree,
			CoreRoot:       config.Val.CoreRoot,
			BarkfileImport: barkImportPath,
			MetadataJSON:   string(metaJSON),
		}, s.SchemaImportPath))
	}

	out := projection.Output{Metadata: meta}

	// ======================================================
	// Projection
	// ======================================================
	// Before the checks: its errors would otherwise surface inside one.
	{
		var js string
		if err := s.Eval(ctx, outputMod, renderJSON(codegen.ProjectionProperty), &js); err != nil {
			return projection.Output{}, err
		}
		out.Projection = json.RawMessage(js)
	}

	// ======================================================
	// Postprocess
	// ======================================================
	{
		var js string
		if err := s.Eval(ctx, outputMod, renderJSON(codegen.ResultProperty), &js); err != nil {
			return projection.Output{}, err
		}
		if err := json.Unmarshal([]byte(js), &out.Result); err != nil {
			return projection.Output{}, err
		}
	}

	return out, nil
}

// renderJSON is expr rendered as JSON, as an expression to eval.
func renderJSON(expr string) string {
	return "new JsonRenderer { omitNullProperties = true }.renderValue(" + expr + ")"
}

// Contexts of the problems preprocessing finds.
type (
	manifestTargetMissingCtx struct {
		ManifestPath string `json:"manifestPath"`
		TargetPath   string `json:"targetPath"`
	}
	manifestSidecarMismatchCtx struct {
		ManifestPath   string `json:"manifestPath"`
		ExpectedTarget string `json:"expectedTarget"`
		ActualTarget   string `json:"actualTarget"`
	}
	duplicateManifestIDsCtx struct {
		IDs []string `json:"ids"`
	}
	missingRequiredDirectoriesCtx struct {
		Paths [][]string `json:"paths"`
	}
	// nameClashCtx lists files left out of the projection because a directory
	// beside them has the same name (foo.pkl and foo/).
	nameClashCtx struct {
		Paths []string `json:"paths"`
	}
)

// manifest is what the index needs from a manifest.
type manifest struct {
	ID     string `json:"id"`
	Target string `json:"target"`
}

// manifestIndex evaluates every manifest and indexes them by id. A manifest that
// doesn't amend Manifest.pkl fails the evaluation.
func manifestIndex(ctx context.Context, s *session.Session, coreRoot, suffix string) (coretypes.ManifestIndex, []coretypes.Problem, error) {
	base := s.Module("manifest.pkl", fmt.Sprintf(`
	import %s as barkfile

	import %s

	manifests: Mapping<String, Manifest> = new Mapping {
		for (path in barkfile.files.keys) {
			when (path.endsWith(barkfile.constants.manifestSuffix)) {
				[path] = barkfile.files[path]
			}
		}
	}

	manifestsJson = new JsonRenderer {}.renderValue(manifests)

	`, session.PklString(s.ImportPath(constants.BarkfilePath)), session.PklString(coreRoot+"Manifest.pkl")))

	var manifests map[string]manifest
	var js string
	if err := s.Eval(ctx, base, "manifestsJson", &js); err != nil {
		return nil, nil, err
	}
	if err := json.Unmarshal([]byte(js), &manifests); err != nil {
		return nil, nil, err
	}

	// Build index. index doubles as the set of ids seen so far; an id seen
	// twice goes into dupes and is dropped from the index after the loop.
	index := coretypes.ManifestIndex{}
	dupes := map[string]struct{}{}
	var problems []coretypes.Problem
	checkManifest := func(path string, manifest manifest) error {
		expectedTargetPath := strings.TrimSuffix(path, suffix)
		expectedTarget := filepath.Base(expectedTargetPath)
		// The target's kind comes from disk; a missing target is reported
		// and indexed as not a directory.
		var isDir bool
		info, err := fs.Stat(s.Disk(), expectedTargetPath)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			problems = append(problems, coretypes.Problem{Code: "MANIFEST_TARGET_MISSING", Ctx: manifestTargetMissingCtx{
				ManifestPath: path,
				TargetPath:   expectedTargetPath,
			}})
		case err != nil:
			return err
		default:
			isDir = info.IsDir()
		}
		if manifest.Target != expectedTarget {
			problems = append(problems, coretypes.Problem{Code: "MANIFEST_SIDECAR_MISMATCH", Ctx: manifestSidecarMismatchCtx{
				ManifestPath:   path,
				ExpectedTarget: expectedTarget,
				ActualTarget:   manifest.Target,
			}})
		}
		if _, seen := index[manifest.ID]; seen {
			dupes[manifest.ID] = struct{}{}
		}
		index[manifest.ID] = coretypes.ManifestIndexEntry{
			ManifestPath: path,
			TargetPath:   expectedTargetPath,
			Target:       manifest.Target,
			IsDir:        isDir,
		}
		return nil
	}

	// Sorted so problems come out in a stable order.
	for _, path := range slices.Sorted(maps.Keys(manifests)) {
		if err := checkManifest(path, manifests[path]); err != nil {
			return nil, nil, err
		}
	}

	// A duplicate id has no unambiguous index entry: drop every manifest with it.
	if len(dupes) > 0 {
		for id := range dupes {
			delete(index, id)
		}
		problems = append(problems, coretypes.Problem{Code: "DUPLICATE_MANIFEST_IDS", Ctx: duplicateManifestIDsCtx{
			IDs: slices.Sorted(maps.Keys(dupes)),
		}})
	}

	return index, problems, nil
}

// checkDirectories walks graph against fsys, the data repo root. It returns the
// declared directories found, repo-relative, and reports every one that is not there. Each node is a directory; the
// root node is the repo root itself. Only the topmost missing directory of a
// branch is reported, since everything under it is missing too.
func checkDirectories(fsys fs.FS, graph coretypes.Node) ([]string, []coretypes.Problem, error) {
	var found []string
	var missing [][]string

	var walk func(node coretypes.Node, segs []string) error
	walk = func(node coretypes.Node, segs []string) error {
		dir := "."
		if len(segs) > 0 {
			dir = path.Join(segs...)
		}
		info, err := fs.Stat(fsys, dir)
		switch {
		// A file where a directory is declared counts as missing.
		case errors.Is(err, fs.ErrNotExist), err == nil && !info.IsDir():
			missing = append(missing, slices.Clone(segs))
			return nil
		case err != nil:
			return err
		}
		if len(segs) > 0 {
			found = append(found, dir)
		}

		walkChildren := func(children map[string]coretypes.Node) error {
			for _, name := range slices.Sorted(maps.Keys(children)) {
				if err := walk(children[name], append(segs, name)); err != nil {
					return err
				}
			}
			return nil
		}

		switch n := node.(type) {
		case coretypes.DirNode:
			return walkChildren(n.Children)
		case coretypes.IndexNode:
			return walkChildren(n.Children)
		case coretypes.TableNode:
			return nil
		case coretypes.CollectionNode:
			// Every subdirectory is an entry; files beside them (sidecars,
			// schema.pkl) are not. ReadDir sorts by name.
			entries, err := fs.ReadDir(fsys, dir)
			if err != nil {
				return err
			}
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				if err := walk(n.Entry, append(segs, e.Name())); err != nil {
					return err
				}
			}
			return nil
		default:
			return fmt.Errorf("%s: unknown graph node %T", dir, node)
		}
	}

	if err := walk(graph, nil); err != nil {
		return nil, nil, err
	}
	if len(missing) == 0 {
		return found, nil, nil
	}
	return found, []coretypes.Problem{{Code: "MISSING_REQUIRED_DIRECTORIES", Ctx: missingRequiredDirectoriesCtx{Paths: missing}}}, nil
}
