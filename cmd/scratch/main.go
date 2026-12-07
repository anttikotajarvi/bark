package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/apple/pkl-go/pkl"

	"github.com/anttikotajarvi/bark/cmd/scratch/gen"
	gm "github.com/anttikotajarvi/bark/cmd/scratch/graphmodel"
)

// Paths relative to the data repo root, slash-separated as fs.FS wants them.
const (
	barkDir = ".bark" // holds the barkfile, bark.pkl
	// virtualDir holds the CLI's in-memory modules and is never on disk.
	// Generated imports are relative to it, so they also work from a sibling
	// such as .bark/output.
	virtualDir = barkDir + "/__virtual"
)

// session is one bark run against one data repo.
type session struct {
	ev   pkl.Evaluator
	root *os.Root // the data repo root
}

// open starts pkl server with the data repo's PklProject, so `@bark/` resolves.
func open(ctx context.Context, barkfilePath string) (*session, error) {
	barkfilePath, err := filepath.Abs(barkfilePath)
	if err != nil {
		return nil, err
	}
	if filepath.Base(filepath.Dir(barkfilePath)) != barkDir {
		return nil, fmt.Errorf("%s: the barkfile must be in a %s directory", barkfilePath, barkDir)
	}
	root, err := os.OpenRoot(filepath.Dir(filepath.Dir(barkfilePath)))
	if err != nil {
		return nil, err
	}

	s := &session{root: root}
	// A real file there could answer an import meant for a virtual module.
	if _, err := fs.Stat(root.FS(), virtualDir); !errors.Is(err, fs.ErrNotExist) {
		root.Close()
		return nil, fmt.Errorf("%s must not exist: bark uses it for in-memory modules", virtualDir)
	}
	s.ev, err = pkl.NewProjectEvaluator(
		ctx,
		&url.URL{
			Scheme: "file",
			Path:   root.Name() + "/"},
		pkl.PreconfiguredOptions,
		//shows trace() output
		func(o *pkl.EvaluatorOptions) {
			o.Logger = pkl.StderrLogger
		})
	if err != nil {
		root.Close()
		return nil, err
	}
	return s, nil
}

func (s *session) FS() fs.FS {
	return s.root.FS()
}

func (s *session) Close() error {
	s.root.Close()
	return s.ev.Close()
}

// module is an in-memory module at virtualDir/name. Its URI is absolute, since
// Pkl resolves imports from it. Its Contents count only the first time the
// evaluator sees that URI.
func (s *session) module(name, contents string) *pkl.ModuleSource {
	return &pkl.ModuleSource{
		Uri:      &url.URL{Scheme: "file", Path: path.Join(s.root.Name(), virtualDir, name)},
		Contents: contents,
	}
}

// eval evaluates expr inside mod and decodes the result into out.
func (s *session) eval(ctx context.Context, mod *pkl.ModuleSource, expr string, out any) error {
	return s.ev.EvaluateExpression(ctx, mod, expr, out)
}

// renderJSON is expr rendered as JSON, as an expression to eval.
func renderJSON(expr string) string {
	return "new JsonRenderer { omitNullProperties = true }.renderValue(" + expr + ")"
}

// load puts a generated module into the evaluator's cache, so other modules can
// import virtualDir/name.
func (s *session) load(ctx context.Context, name, contents string) error {
	var discard any
	return s.eval(ctx, s.module(name, contents), "0", &discard)
}

func main() {
	barkfilePath := "example/.bark/bark.pkl"
	if len(os.Args) > 1 {
		barkfilePath = os.Args[1]
	}
	ctx := context.Background()
	s, err := open(ctx, barkfilePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	out, err := FullProject(ctx, s)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	js, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(string(js))
}

// FullProject preprocesses, generates the output module and evaluates it one
// stage at a time. Values are cached across requests, so the stages don't
// repeat work, and a Pkl error comes with the stage that hit it.
func FullProject(ctx context.Context, s *session) (Output, error) {
	// Get Barkfile
	bf, err := loadBarkfile(ctx, s)
	if err != nil {
		return Output{}, &stageError{"barkfile", err}
	}

	// ======================================================
	// Preprocess
	// ======================================================
	var (
		tree *gen.Dir
		meta = metadata{Errors: []BarkError{}} // a JSON list, not null
	)
	{
		var errs []BarkError // reused per step; append copies them into meta.Errors

		// Build manifest index
		meta.ManifestIndex, errs, err = manifestIndex(ctx, s)
		if err != nil {
			return Output{}, &stageError{"manifests", err}
		}
		meta.Errors = append(meta.Errors, errs...)

		// Check directory structure
		var dirs []string
		dirs, errs, err = checkDirectories(s.FS(), bf.Graph)
		if err != nil {
			return Output{}, err
		}
		meta.Errors = append(meta.Errors, errs...)

		// Build dir tree struct
		var clashes []string
		tree, clashes = gen.BuildTree(projectedFiles(bf), dirs, s.importPath)
		if len(clashes) > 0 {
			meta.Errors = append(meta.Errors, NameClash(NameClashCtx{Paths: clashes}))
		}
	}

	// ======================================================
	// Generate
	// ======================================================
	var outputMod *pkl.ModuleSource
	{
		metaJSON, err := json.Marshal(meta)
		if err != nil {
			return Output{}, err
		}
		outputMod = s.module("output.pkl", gen.RenderOutput(bf.Graph, tree, bf.CoreRoot, string(metaJSON), s.schemaImportPath))

		// Fails only if the generated Pkl is invalid or an import doesn't resolve.
		var discard any
		if err := s.eval(ctx, outputMod, "0", &discard); err != nil {
			return Output{}, &stageError{"load", err}
		}
	}

	out := Output{Metadata: meta, Result: map[string]checkResult{}}

	// ======================================================
	// Projection
	// ======================================================
	{
		var js string
		if err := s.eval(ctx, outputMod, renderJSON(gen.ProjectionProperty), &js); err != nil {
			return Output{}, &stageError{"projection", err}
		}
		out.Projection = json.RawMessage(js)
	}

	// ======================================================
	// Postprocess
	// ======================================================
	{
		var checks []string
		if err := s.eval(ctx, outputMod, gen.ResultProperty+".keys.toList()", &checks); err != nil {
			return Output{}, &stageError{"load", err}
		}
		// Each check on its own, so one that fails doesn't take the others with it.
		for _, name := range checks {
			var js string
			if err := s.eval(ctx, outputMod, renderJSON(fmt.Sprintf("%s[%q]", gen.ResultProperty, name)), &js); err != nil {
				out.Result[name] = checkResult{EvalError: err.Error()}
				continue
			}
			res, err := decodeCheckResult(json.RawMessage(js))
			if err != nil {
				return Output{}, fmt.Errorf("check %s: %w", name, err)
			}
			out.Result[name] = res
		}
	}

	return out, nil
}

// projectedFiles is every import except those under .bark and those named in
// config.omittedFilenames.
func projectedFiles(bf barkfile) []string {
	var files []string
	for _, p := range bf.Imports {
		segs := strings.Split(p, "/")
		if slices.Contains(segs, barkDir) || slices.Contains(bf.OmittedFilenames, segs[len(segs)-1]) {
			continue
		}
		files = append(files, p)
	}
	return files
}

// importPath is how a module in virtualDir imports p, a repo-relative path.
func (s *session) importPath(p string) string {
	rel, err := filepath.Rel(virtualDir, p)
	if err != nil {
		panic(err) // both are relative, so Rel can't fail
	}
	return filepath.ToSlash(rel)
}

// schemaImportPath is importPath for a schema URI. Schemas outside the repo,
// such as ones from a package, keep their URI.
func (s *session) schemaImportPath(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" || !strings.HasPrefix(u.Path, s.root.Name()+"/") {
		return uri
	}
	return s.importPath(strings.TrimPrefix(u.Path, s.root.Name()+"/"))
}

type Manifest struct {
	ID          string         `json:"id"`
	Target      string         `json:"target"`
	Description *string        `json:"description"`
	Tags        map[string]any `json:"tags"`
}

func manifestIndex(ctx context.Context, s *session) (ManifestIndex, []BarkError, error) {

	base := s.module("base.pkl", `
	import "../bark.pkl" as barkfile
	import "pkl:json"

	import "@bark/Manifest.pkl"

	manifests: Mapping<String, Manifest> = new Mapping {
		for (path in barkfile.imports.keys) {
			when (path.endsWith(".manifest.pkl")) {
				[path] = barkfile.imports[path]
			}
		}
	}

	manifestsJson = new JsonRenderer {}.renderValue(manifests)

	`)

	var manifests map[string]Manifest
	var js string
	if err := s.eval(ctx, base, "manifestsJson", &js); err != nil {
		return nil, nil, err
	}
	if err := json.Unmarshal([]byte(js), &manifests); err != nil {
		return nil, nil, err
	}

	// Build index. index doubles as the set of ids seen so far; an id seen
	// twice goes into dupes and is dropped from the index after the loop.
	index := map[string]ManifestIndexEntry{}
	dupes := map[string]struct{}{}
	var errs []BarkError
	checkManifest := func(path string, manifest Manifest) error {
		//filename := filepath.Base(path)
		expectedTargetPath := strings.TrimSuffix(path, ".manifest.pkl")
		expectedTarget := filepath.Base(expectedTargetPath)
		// The target's kind comes from disk; a missing target is reported
		// and indexed as not a directory.
		var isDir bool
		info, err := fs.Stat(s.FS(), expectedTargetPath)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			errs = append(errs, ManifestTargetMissing(ManifestTargetMissingCtx{
				ManifestPath: path,
				TargetPath:   expectedTargetPath,
			}))
		case err != nil:
			return err
		default:
			isDir = info.IsDir()
		}
		if manifest.Target != expectedTarget {
			errs = append(errs, ManifestSidecarMismatch(ManifestSidecarMismatchCtx{
				ManifestPath:   path,
				ExpectedTarget: expectedTarget,
				ActualTarget:   manifest.Target,
			}))
		}
		if _, seen := index[manifest.ID]; seen {
			dupes[manifest.ID] = struct{}{}
		}
		index[manifest.ID] = ManifestIndexEntry{
			ManifestPath: path,
			TargetPath:   expectedTargetPath,
			Target:       manifest.Target,
			IsDir:        isDir,
		}
		return nil
	}

	// Sorted so errors come out in a stable order.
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
		errs = append(errs, DuplicateManifestIds(DuplicateManifestIdsCtx{
			IDs: slices.Sorted(maps.Keys(dupes)),
		}))
	}

	return index, errs, nil

}

// barkfile is what the CLI reads from .bark/bark.pkl.
type barkfile struct {
	Graph            gm.Node
	CoreRoot         string
	Imports          []string // repo-relative keys of barkfile.imports
	OmittedFilenames []string
}

func loadBarkfile(ctx context.Context, s *session) (barkfile, error) {
	mod := s.module("barkfile.pkl", `
	import "../bark.pkl" as barkfile
	graph = barkfile.graph
	coreRoot = barkfile.config.coreRoot
	imports = barkfile.imports.keys.toList()
	omittedFilenames = barkfile.config.omittedFilenames
`)
	var bf barkfile
	for expr, out := range map[string]any{
		"graph":            &bf.Graph,
		"coreRoot":         &bf.CoreRoot,
		"imports":          &bf.Imports,
		"omittedFilenames": &bf.OmittedFilenames,
	} {
		if err := s.eval(ctx, mod, expr, out); err != nil {
			return barkfile{}, err
		}
	}
	return bf, nil
}

// checkDirectories walks graph against fsys, the data repo root. It returns the
// declared directories found, repo-relative, and reports every one that is not there. Each node is a directory; the
// root node is the repo root itself. Only the topmost missing directory of a
// branch is reported, since everything under it is missing too.
func checkDirectories(fsys fs.FS, graph gm.Node) ([]string, []BarkError, error) {
	var found []string
	var missing [][]string

	var walk func(node gm.Node, segs []string) error
	walk = func(node gm.Node, segs []string) error {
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

		walkChildren := func(children map[string]gm.Node) error {
			for _, name := range slices.Sorted(maps.Keys(children)) {
				if err := walk(children[name], append(segs, name)); err != nil {
					return err
				}
			}
			return nil
		}

		switch n := node.(type) {
		case gm.DirNode:
			return walkChildren(n.Children)
		case gm.IndexNode:
			return walkChildren(n.Children)
		case gm.TableNode:
			return nil
		case gm.CollectionNode:
			// Every subdirectory is an entry; files beside them (sidecars,
			// schema.pkl) are not. ReadDir sorts by name.
			entries, err := fs.ReadDir(fsys, dir)
			if err != nil {
				return err
			}
			for _, e := range entries {
				if !e.IsDir() || e.Name() == barkDir {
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
	return found, []BarkError{MissingRequiredDirectories(MissingRequiredDirectoriesCtx{
		Paths: missing,
	})}, nil
}
