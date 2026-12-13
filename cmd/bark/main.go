// Command bark runs the bark pipeline by driving the bark-core Pkl package
// through `pkl server`. See docs/005-cli-revision.md.
package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	"github.com/apple/pkl-go/pkl"
)

const usage = `usage: bark <command> [arguments]

commands:
  project    run the projection pipeline on a data repo (not implemented)
  pkltest    spawn pkl server and evaluate a small module
  apitest    <bark.pkl>: call @bark/api.pkl against a data repo
`

func project() {
}

// barkFs answers read("bark-fs:<path>") with the file at <path>.
type barkFs struct{}

func (barkFs) Scheme() string                                  { return "bark-fs" }
func (barkFs) IsGlobbable() bool                               { return false }
func (barkFs) HasHierarchicalUris() bool                       { return false }
func (barkFs) ListElements(url.URL) ([]pkl.PathElement, error) { return nil, nil }
func (barkFs) Read(u url.URL) ([]byte, error)                  { return os.ReadFile(u.Opaque) }

// pklTest spawns `pkl server` through pkl-go, evaluates a module that calls
// back into Go via bark-fs:, and prints the result.
func pklTest() int {
	ctx := context.Background()
	ev, err := pkl.NewEvaluator(ctx, pkl.PreconfiguredOptions, pkl.WithResourceReader(barkFs{}))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer ev.Close()

	src := pkl.TextSource(`
name = "bark"
goMod = read("bark-fs:go.mod").text.split("\n").first
answer = 6 * 7
`)
	var out map[string]any
	if err := ev.EvaluateExpression(ctx, src, "module.toMap()", &out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println(out)
	return 0
}

// api evaluates calls into @bark/api.pkl against one data repo.
type api struct {
	ev  pkl.Evaluator
	src *pkl.ModuleSource
}

// openAPI starts pkl server with the data repo's PklProject (the parent of the
// .bark directory holding barkfilePath), so `@bark/...` resolves.
func openAPI(ctx context.Context, barkfilePath string) (*api, error) {
	barkfilePath, err := filepath.Abs(barkfilePath)
	if err != nil {
		return nil, err
	}
	barkDir := filepath.Dir(barkfilePath)
	repoRoot := filepath.Dir(barkDir)
	ev, err := pkl.NewProjectEvaluator(ctx, &url.URL{Scheme: "file", Path: repoRoot + "/"}, pkl.PreconfiguredOptions,
		// pkl-go applies PklProject's evaluatorSettings except modulePath, so set it here.
		// Data repos use `modulePath { "." }`, i.e. the repo root.
		func(o *pkl.EvaluatorOptions) { o.ModulePaths = []string{repoRoot} })
	if err != nil {
		return nil, err
	}
	// A virtual module next to bark.pkl that imports both. It needs a file: URI
	// inside the project for `@bark/` to resolve (repl:text cannot import dependencies).
	// It is evaluated once and cached, so every call goes through `expr`.
	src := &pkl.ModuleSource{
		Uri: &url.URL{Scheme: "file", Path: filepath.Join(barkDir, "__bark_api.pkl")},
		Contents: "import \"@bark/api.pkl\"\n" +
			"import \"" + filepath.Base(barkfilePath) + "\" as barkfile\n",
	}
	return &api{ev: ev, src: src}, nil
}

// call evaluates expr (e.g. "api.RenderSchema(barkfile)") and decodes the result into out.
func (a *api) call(ctx context.Context, expr string, out any) error {
	return a.ev.EvaluateExpression(ctx, a.src, expr, out)
}

func (a *api) Close() error { return a.ev.Close() }

func apiTest(barkfilePath string) int {
	ctx := context.Background()
	a, err := openAPI(ctx, barkfilePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer a.Close()

	var version int
	if err := a.call(ctx, "api.apiVersion", &version); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	var schema string
	if err := a.call(ctx, "api.RenderSchema(barkfile)", &schema); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	var pre PreprocessResult
	if err := a.call(ctx, "api.Preprocess(barkfile)", &pre); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Printf("apiVersion = %d\n\n%s\n\npreprocess: %d dirs, %d manifests, %d errors\n", version, schema, len(pre.DirectoryPaths), len(pre.ManifestIndex), len(pre.Errors))
	return 0
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Print(usage)
		return 0
	case "pkltest":
		return pklTest()
	case "apitest":
		if len(args) != 2 {
			fmt.Fprintln(os.Stderr, "usage: bark apitest <path/to/.bark/bark.pkl>")
			return 2
		}
		return apiTest(args[1])
	case "project":
		fmt.Fprintln(os.Stderr, "bark project: not implemented yet")
		return 1
	default:
		fmt.Fprintf(os.Stderr, "bark: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}
