package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	"github.com/apple/pkl-go/pkl"
)

// virtualDirName is the directory under .bark that holds the CLI's in-memory
// modules. Generated imports are written relative to it (assumedOutputDir).
const virtualDirName = "__virtual"

// session is one bark run against one data repo.
type session struct {
	ev         pkl.Evaluator
	root       string // data repo root (holds PklProject)
	barkDir    string // <root>/.bark (holds context.pkl)
	virtualDir string // <root>/.bark/__virtual, never on disk
}

// open starts pkl server with the data repo's PklProject, so `@bark/` resolves.
func open(ctx context.Context, contextPath string) (*session, error) {
	contextPath, err := filepath.Abs(contextPath)
	if err != nil {
		return nil, err
	}
	barkDir := filepath.Dir(contextPath)
	s := &session{
		root:       filepath.Dir(barkDir),
		barkDir:    barkDir,
		virtualDir: filepath.Join(barkDir, virtualDirName),
	}
	// A real file there could answer an import meant for a virtual module.
	if _, err := os.Stat(s.virtualDir); !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s must not exist: bark uses it for in-memory modules", s.virtualDir)
	}
	s.ev, err = pkl.NewProjectEvaluator(ctx, &url.URL{Scheme: "file", Path: s.root + "/"}, pkl.PreconfiguredOptions,
		func(o *pkl.EvaluatorOptions) { o.Logger = pkl.StderrLogger }) // shows trace() output
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (s *session) Close() error { return s.ev.Close() }

// module is an in-memory module at virtualDir/name. Its Contents count only the
// first time the evaluator sees that URI.
func (s *session) module(name, contents string) *pkl.ModuleSource {
	return &pkl.ModuleSource{
		Uri:      &url.URL{Scheme: "file", Path: filepath.Join(s.virtualDir, name)},
		Contents: contents,
	}
}

// eval evaluates expr inside mod and decodes the result into out.
func (s *session) eval(ctx context.Context, mod *pkl.ModuleSource, expr string, out any) error {
	return s.ev.EvaluateExpression(ctx, mod, expr, out)
}

// load puts a generated module into the evaluator's cache, so other modules can
// import virtualDir/name.
func (s *session) load(ctx context.Context, name, contents string) error {
	var discard any
	return s.eval(ctx, s.module(name, contents), "0", &discard)
}

func main() {
	contextPath := "example/.bark/context.pkl"
	if len(os.Args) > 1 {
		contextPath = os.Args[1]
	}
	if err := manifestIndex(context.Background(), contextPath); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type manifestJSON struct {
	ID          string         `json:"id"`
	Target      string         `json:"target"`
	IsDir       bool           `json:"isDir"`
	Description *string        `json:"description"`
	Tags        map[string]any `json:"tags"`
}

func manifestIndex(ctx context.Context, contextPath string) error {
	s, err := open(ctx, contextPath)
	if err != nil {
		return err
	}
	defer s.Close()

	base := s.module("base.pkl", `
	import "../context.pkl" as userCtx
	import "pkl:json"

	import "@bark/Manifest.pkl"

	manifests: Mapping<String, Manifest> = new Mapping {
		for (path in userCtx.imports.keys) {
			when (path.endsWith(".manifest.pkl")) {
				[path] = userCtx.imports[path]
			}
		}
	}

	manifestsJson = new JsonRenderer {}.renderValue(manifests)

	`)

	var manifests map[string]manifestJSON
	var js string
	if err := s.eval(ctx, base, "manifestsJson", &js); err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(js), &manifests); err != nil {
		return err
	}
	fmt.Println(js)
	return nil

}
func fullProject(ctx context.Context, contextPath string) error {
	s, err := open(ctx, contextPath)
	if err != nil {
		return err
	}
	defer s.Close()

	// Entry module: the user's context with generated imports pointed at
	// virtualDir. Everything shared is a property, so it is computed once.
	base := s.module("base.pkl", fmt.Sprintf(`import "@bark/api.pkl"
import "../context.pkl" as userCtx

ctx = (userCtx) { config { assumedOutputDir = %q } }

metadata = api.Preprocess(ctx)
schema = api.RenderSchema(ctx)
projection = api.Project(ctx, metadata)
`, filepath.Join(".bark", virtualDirName)))

	var metadata PreprocessResult
	if err := s.eval(ctx, base, "metadata", &metadata); err != nil {
		return err
	}
	fmt.Printf("preprocess: %d dirs, %d manifests, %d errors\n",
		len(metadata.DirectoryPaths), len(metadata.ManifestIndex), len(metadata.Errors))

	var schema, projection string
	if err := s.eval(ctx, base, "schema", &schema); err != nil {
		return err
	}
	if err := s.eval(ctx, base, "projection", &projection); err != nil {
		return err
	}

	// Load the generated sources: the schema first, since the projection extends it.
	if err := s.load(ctx, "ProjectionSchema.pkl", schema); err != nil {
		return fmt.Errorf("ProjectionSchema.pkl: %w", err)
	}
	if err := s.load(ctx, "projection.pkl", projection); err != nil {
		return fmt.Errorf("projection.pkl: %w", err)
	}

	// Postprocess and compile need a new entry module, since base.pkl cannot
	// gain imports now. Importing base.pkl reuses its cached metadata.
	post := s.module("post.pkl", `import "@bark/api.pkl"
import "base.pkl"
import "projection.pkl"

result = api.Postprocess(base.metadata, projection)
compiled = api.Compile(base.metadata, projection, result)
`)
	var result PostprocessResult
	if err := s.eval(ctx, post, "result", &result); err != nil {
		return err
	}
	fmt.Printf("postprocess: %d errors\n", len(result.Errors))
	if len(result.Errors) > 0 {
		for _, e := range result.Errors {
			fmt.Printf("  %s: %s\n", e.Code, e.Message)
		}
		return errors.New("postprocess failed; not compiling")
	}

	// Only now is the projection forced in full.
	var compiled string
	if err := s.eval(ctx, post, "compiled", &compiled); err != nil {
		return err
	}
	fmt.Println(compiled)
	return nil
}
