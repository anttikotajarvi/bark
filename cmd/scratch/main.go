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
	"time"

	"github.com/apple/pkl-go/pkl"

	"github.com/anttikotajarvi/bark/cmd/scratch/gen"
	gm "github.com/anttikotajarvi/bark/cmd/scratch/graphmodel"
)

// session is one bark run against one data repo.
type session struct {
	ev       pkl.Evaluator
	root     *os.Root // the data repo root
	barkfile *pkl.ModuleSource
	hooks    *barkHook
	// virtualDir holds generated modules, repo-relative. Set from the barkfile.
	virtualDir string
	coreRoot   string // set from the barkfile

	// side builds hook commands, started lazily; ev is blocked during a read.
	sideOpts    []func(*pkl.EvaluatorOptions)
	sideManager pkl.EvaluatorManager
	side        pkl.Evaluator
}

func initBarkStd() barkStd {
	return barkStd{
		now: time.Now().Unix(),
	}
}

// open starts pkl server with the data repo's PklProject, so `@bark/` resolves.
func open(ctx context.Context, barkfile string) (*session, error) {
	barkfile, err := filepath.Abs(barkfile)
	if err != nil {
		return nil, err
	}
	if !strings.HasSuffix(filepath.ToSlash(barkfile), "/"+barkfilePath) {
		return nil, fmt.Errorf("%s: the barkfile must be <data repo>/%s", barkfile, barkfilePath)
	}
	root, err := os.OpenRoot(filepath.Dir(filepath.Dir(barkfile)))
	if err != nil {
		return nil, err
	}

	proj, err := pkl.LoadProject(ctx, filepath.Join(root.Name(), "PklProject"))
	if err != nil {
		root.Close()
		return nil, err
	}

	s := &session{root: root, barkfile: pkl.FileSource(barkfile)}
	s.hooks = &barkHook{dir: root.Name(), build: s.hookCommand}
	s.sideOpts = []func(*pkl.EvaluatorOptions){
		pkl.PreconfiguredOptions,
		pkl.WithProject(proj),
		pkl.WithResourceReader(initBarkStd()),
		func(o *pkl.EvaluatorOptions) {
			// WithProject skips modulePath; entries are relative to the project.
			for _, p := range proj.EvaluatorSettings.ModulePath {
				if !filepath.IsAbs(p) {
					p = filepath.Join(root.Name(), p)
				}
				o.ModulePaths = append(o.ModulePaths, p)
			}
			o.Logger = pkl.StderrLogger // shows trace() output
		},
	}
	s.ev, err = pkl.NewEvaluator(ctx, append(s.sideOpts, pkl.WithResourceReader(s.hooks))...)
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
	if s.sideManager != nil {
		s.sideManager.Close()
	}
	return s.ev.Close()
}

// hookCommand builds the command for a bark-hook: read in the side evaluator.
func (s *session) hookCommand(name, args string) (hookCommand, error) {
	ctx := context.Background()
	if s.side == nil {
		m := pkl.NewEvaluatorManager()
		ev, err := m.NewEvaluator(ctx, s.sideOpts...)
		if err != nil {
			m.Close()
			return hookCommand{}, err
		}
		s.sideManager, s.side = m, ev
	}
	mod := s.module("hook.pkl", fmt.Sprintf(`
	import %s as barkfile
	import "%scli/hookCommand.pkl"
	`, pklString(s.importPath(barkfilePath)), s.coreRoot))
	expr := fmt.Sprintf("hookCommand.hookCommand(barkfile, %s, %s)", pklString(name), pklString(args))
	var cmd hookCommand
	err := s.side.EvaluateExpression(ctx, mod, expr, &cmd)
	return cmd, err
}

// setVirtualDir sets where generated modules go. A real file there could
// answer an import meant for a generated module.
func (s *session) setVirtualDir(dir string) error {
	if ok, err := exists(s.FS(), dir); err != nil {
		return err
	} else if ok {
		return fmt.Errorf("%s must not exist: bark uses it for in-memory modules", dir)
	}
	s.virtualDir = dir
	return nil
}

// module is an in-memory module at virtualDir/name. Its URI is absolute, since
// Pkl resolves imports from it. Its Contents count only the first time the
// evaluator sees that URI.
func (s *session) module(name, contents string) *pkl.ModuleSource {
	return &pkl.ModuleSource{
		Uri:      &url.URL{Scheme: "file", Path: path.Join(s.root.Name(), s.virtualDir, name)},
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

// QueryPath is a path in the graph, as the user names it: "products/P1", "lots/L1".
// Not a path on disk: a Table entry's file is the QueryPath plus ".pkl".
type QueryPath string

func logicalParent(path QueryPath) QueryPath {
	return QueryPath(filepath.Dir(filepath.Clean(string(path))))
}

type fileOut string
type plan struct {
	files map[string]fileOut
}
type runInit func(target QueryPath, name string) (map[string]fileOut, error)

func initGather(fs fs.FS, init runInit, iName string, target QueryPath, p *plan) error {
	// Terminate self
	if target == "." {
		return nil
	}
	exists, err := exists(fs, string(target)) // ancestors are nodes: their QueryPath is their path on disk
	if err != nil {
		return err
	}
	if exists {
		return nil
	}

	// Gather up
	// - only the top most initializer can be specified by name, so fallback to default
	if err := initGather(fs, init, "default", logicalParent(target), p); err != nil {
		return err
	}

	// Initilize self
	files, err := init(target, iName)
	if err != nil {
		return err
	}
	// This overwrites duplicate entries.
	// Due to the order of recursion, the lower initializers output overwrites the
	// parents output. This seems reasonable.
	maps.Copy(p.files, files)
	return nil
}

type pathInfo struct {
	FilePath         string   `pkl:"filePath"`
	IsFile           bool     `pkl:"isFile"`
	InitializerNames []string `pkl:"initializerNames"`
}

// Add runs initializer name for target, a repo-relative path, and writes its files.
// Nothing is written unless every file can be.
func Add(ctx context.Context, s *session, name string, target QueryPath) ([]string, error) {
	// TODO: Wrong place for this.
	if !filepath.IsLocal(string(target)) || strings.HasSuffix(string(target), ".pkl") {
		return nil, fmt.Errorf("%s: want a repo-relative path without .pkl", target)
	}

	bf, err := loadBarkfile(ctx, s)
	if err != nil {
		return nil, err
	}

	var info *pathInfo
	{
		mod := s.module("resolve.pkl", fmt.Sprintf(`
	import %s as barkfile
	import "%scli/pathResolver.pkl"
	`, pklString(s.importPath(barkfilePath)), bf.Config.CoreRoot))
		expr := fmt.Sprintf("pathResolver.resolvePath(barkfile.graph, %s)", pklString(string(target)))
		if err := s.eval(ctx, mod, expr, &info); err != nil {
			return nil, err
		}
	}

	// i.e. target not in graph
	if info == nil {
		return nil, fmt.Errorf("TODO: target (%s) not in graph ", target)
	}

	// check if target already exists
	targetExists, err := exists(s.FS(), info.FilePath)
	if err != nil {
		return nil, err
	}
	if targetExists {
		return nil, fmt.Errorf("TODO: target exists")
	}

	var run runInit = func(target QueryPath, name string) (map[string]fileOut, error) {
		// repo-relative path -> text; none means an empty directory.
		// pkl-go can't decode into a named string type, so decode plain strings.
		var raw map[string]string

		mod := s.module("add.pkl", fmt.Sprintf(`
		import %s as barkfile
		import "%scli/initialize.pkl"
		`, pklString(s.importPath(barkfilePath)), bf.Config.CoreRoot))
		expr := fmt.Sprintf("initialize.initialize(barkfile, %s, %s)", pklString(filepath.ToSlash(string(target))), pklString(name))

		if err := s.eval(ctx, mod, expr, &raw); err != nil {
			return nil, err
		}

		files := make(map[string]fileOut, len(raw))
		for p, text := range raw {
			files[p] = fileOut(text)
		}
		return files, nil
	}

	writePlan := plan{files: map[string]fileOut{}}
	{
		err := initGather(s.FS(), run, name, target, &writePlan)
		if err != nil {
			return nil, err
		}
	}

	paths := slices.Sorted(maps.Keys(writePlan.files))

	// Catch bad output files
	for _, p := range paths {
		if !filepath.IsLocal(p) {
			return nil, fmt.Errorf("initializer %s: %s is outside the repo", name, p)
		}
		if ok, err := exists(s.FS(), p); err != nil {
			return nil, err
		} else if ok {
			return nil, fmt.Errorf("initializer %s: %s already exists", name, p)
		}
	}

	for _, p := range paths {
		fmt.Printf("p: %s \n", p)
		if err := writeNew(s.root, p, string(writePlan.files[p])); err != nil {
			return nil, err
		}
	}

	// A node is its directory, even when no file went in it.
	if !info.IsFile {
		if err := s.root.MkdirAll(info.FilePath, 0o755); err != nil {
			return nil, err
		}
		if len(paths) == 0 {
			return []string{info.FilePath + "/"}, nil
		}
	}
	return paths, nil
}

func main() {

	barkfile := "example/" + barkfilePath

	ctx := context.Background()
	s, err := open(ctx, barkfile)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	var command string
	if len(os.Args) >= 2 {
		command = os.Args[1]
	}
	switch command {
	case "add":
		if len(os.Args) != 4 {
			fmt.Fprintln(os.Stderr, "usage: add <initializer> <path>")
			os.Exit(2)
		}
		created, err := Add(ctx, s, os.Args[2], QueryPath(os.Args[3]))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		for _, p := range created {
			fmt.Println("created", p)
		}

	default:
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
		meta.ManifestIndex, errs, err = manifestIndex(ctx, s, bf.Constants.ManifestSuffix)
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
		tree, clashes = gen.BuildTree(bf.Files, dirs, bf.Constants.IndexFilename, s.importPath)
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
		outputMod = s.module("output.pkl", gen.RenderOutput(gen.OutputParams{
			Graph:          bf.Graph,
			Tree:           tree,
			CoreRoot:       bf.Config.CoreRoot,
			BarkfileImport: s.importPath(barkfilePath),
			MetadataJSON:   string(metaJSON),
		}, s.schemaImportPath))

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

// importPath is how a module in virtualDir imports p, a repo-relative path.
func (s *session) importPath(p string) string {
	rel, err := filepath.Rel(s.virtualDir, p)
	if err != nil {
		panic(err) // both are relative, so Rel can't fail
	}
	return filepath.ToSlash(rel)
}

// schemaImportPath is importPath for a schema URI. Schemas outside the repo,
// such as ones from a package, keep their URI.
func (s *session) schemaImportPath(uri string) string {
	p := s.repoPath(uri)
	if p == uri {
		return uri
	}
	return s.importPath(p)
}

// repoPath is uri repo-relative, or uri itself if it is outside the repo.
func (s *session) repoPath(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" || !strings.HasPrefix(u.Path, s.root.Name()+"/") {
		return uri
	}
	return strings.TrimPrefix(u.Path, s.root.Name()+"/")
}

type Manifest struct {
	ID          string         `json:"id"`
	Target      string         `json:"target"`
	Description *string        `json:"description"`
	Tags        map[string]any `json:"tags"`
}

func manifestIndex(ctx context.Context, s *session, suffix string) (ManifestIndex, []BarkError, error) {

	base := s.module("manifest.pkl", fmt.Sprintf(`
	import %q as barkfile

	import "@bark/Manifest.pkl"

	manifests: Mapping<String, Manifest> = new Mapping {
		for (path in barkfile.files.keys) {
			when (path.endsWith(barkfile.constants.manifestSuffix)) {
				[path] = barkfile.files[path]
			}
		}
	}

	manifestsJson = new JsonRenderer {}.renderValue(manifests)

	`, s.importPath(barkfilePath)))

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
		expectedTargetPath := strings.TrimSuffix(path, suffix)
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
	Graph     gm.Node
	Files     []string // repo-relative
	Config    config
	Constants constants
	Hooks     map[string]hookDecl
}

type config struct {
	CoreRoot string
}

type constants struct {
	IndexFilename  string
	ManifestSuffix string
	VirtualDir     string
}

// loadBarkfile reads the barkfile with expressions evaluated in it.
func loadBarkfile(ctx context.Context, s *session) (barkfile, error) {
	if err := checkBarkfile(ctx, s); err != nil {
		return barkfile{}, err
	}
	var bf barkfile
	for expr, out := range map[string]any{
		"graph":                    &bf.Graph,
		"files.keys.toList()":      &bf.Files,
		"config.coreRoot":          &bf.Config.CoreRoot,
		"constants.indexFilename":  &bf.Constants.IndexFilename,
		"constants.manifestSuffix": &bf.Constants.ManifestSuffix,
		"constants.virtualDir":     &bf.Constants.VirtualDir,
		"hooks":                    &bf.Hooks,
	} {
		if err := s.eval(ctx, s.barkfile, expr, out); err != nil {
			return barkfile{}, err
		}
	}
	s.hooks.decls = bf.Hooks
	s.coreRoot = bf.Config.CoreRoot
	return bf, s.setVirtualDir(bf.Constants.VirtualDir)
}

// checkBarkfile checks the marker and API version before anything else is read.
func checkBarkfile(ctx context.Context, s *session) error {
	var marker, version any
	if err := s.eval(ctx, s.barkfile, `module.getPropertyOrNull("__bark")`, &marker); err != nil {
		return err
	}
	if marker != barkfileMarker {
		return fmt.Errorf("%s is not a barkfile: it must amend @bark/Barkfile.pkl", barkfilePath)
	}
	if err := s.eval(ctx, s.barkfile, `module.getPropertyOrNull("__apiVersion")`, &version); err != nil {
		return err
	}
	if v, ok := version.(int); !ok || v != apiVersion {
		return fmt.Errorf("%s uses bark core API version %v, but this CLI supports version %d", barkfilePath, version, apiVersion)
	}
	return nil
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
	return found, []BarkError{MissingRequiredDirectories(MissingRequiredDirectoriesCtx{
		Paths: missing,
	})}, nil
}
