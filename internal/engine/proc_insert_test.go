package engine

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/anttikotajarvi/bark/internal/barkerr"
	"github.com/anttikotajarvi/bark/internal/coretypes"
	"github.com/anttikotajarvi/bark/internal/workspace"
)

// newInsertRepo is a repo with an empty graph, a file and two directory initializers, and a script.
func newInsertRepo(t *testing.T) *workspace.Workspace {
	t.Helper()
	ws := newRepo(t, `
imports = new Mapping {}
config { coreRoot = "@bark/" }
constants { indexFilename = "main.pkl" }
graph = new Meta.Dir { children {} }
scripts { ["two"] = import("two.pkl") }
`)
	for p, text := range map[string]string{
		"file.pkl":   "amends \"@bark/FileInitializer.pkl\"\ntext = \"name = \\\"\\(module.name)\\\"\\n\"\n",
		"dir.pkl":    "amends \"@bark/DirInitializer.pkl\"\nfiles { [constants.indexFilename] { text = module.relRoot } }\n",
		"empty.pkl":  "amends \"@bark/DirInitializer.pkl\"\n",
		"escape.pkl": "amends \"@bark/DirInitializer.pkl\"\nfiles { [\"../x.pkl\"] { text = \"\" } }\n",
		"schema.pkl": "amends \"@bark/FileInitializer.pkl\"\ntext = module.schemaImport\n",
		"two.pkl": `amends "@bark/Script.pkl"
import "@bark/Ops.pkl"
import "file.pkl" as file
import "dir.pkl" as dir
ops {
  Ops.insert(module.args[0], (file) { text = "custom" })
  Ops.insert(module.args[1], dir)
}
`,
	} {
		if err := os.WriteFile(filepath.Join(ws.Root, ".bark", p), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return ws
}

func wantFile(t *testing.T, ws *workspace.Workspace, p, want string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(ws.Root, p))
	if err != nil {
		t.Error(err)
	} else if string(got) != want {
		t.Errorf("%s = %q, want %q", p, got, want)
	}
}

func TestInsert(t *testing.T) {
	ws := newInsertRepo(t)
	for _, c := range []struct{ target, init, file, want string }{
		{"unsorted/P1", "file.pkl", "unsorted/P1.pkl", "name = \"P1\"\n"},
		{"unsorted/L1", "dir.pkl", "unsorted/L1/main.pkl", "../../"}, // the barkfile's indexFilename
		{"unsorted/E1", "empty.pkl", "unsorted/E1/.gitkeep", ""},
	} {
		if err := RunInsert(ws, coretypes.QueryPath(c.target), ".bark/"+c.init); err != nil {
			t.Fatal(err)
		}
		wantFile(t, ws, c.file, c.want)
	}
}

func TestInsertRefuses(t *testing.T) {
	ws := newInsertRepo(t)
	if err := os.Mkdir(filepath.Join(ws.Root, "taken"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws.Root, "P1.pkl"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ target, init, code string }{
		{"P1", "file.pkl", "TARGET_EXISTS"},
		{"taken", "dir.pkl", "TARGET_EXISTS"},
		{"new", "escape.pkl", "OUTPUT_OUTSIDE_TARGET"},
		{"P2.pkl", "file.pkl", "INVALID_OP_PATH"},
	} {
		err := RunInsert(ws, coretypes.QueryPath(c.target), ".bark/"+c.init)
		var be barkerr.BarkError
		if !errors.As(err, &be) || be.Code() != c.code {
			t.Errorf("%s with %s: got %v, want %s", c.target, c.init, err, c.code)
		}
	}
	wantFile(t, ws, "P1.pkl", "mine")

	// Only the graph gives a schema.
	if err := RunInsert(ws, "P3", ".bark/schema.pkl"); err == nil {
		t.Error("an initializer that reads the node's schema should fail")
	}
}

func TestInsertFromScript(t *testing.T) {
	ws := newInsertRepo(t)
	if err := RunScript(ws, "two", []string{"unsorted/P1", "unsorted/L1"}); err != nil {
		t.Fatal(err)
	}
	wantFile(t, ws, "unsorted/P1.pkl", "custom")
	wantFile(t, ws, "unsorted/L1/main.pkl", "../../")

	// The second op fails, so the first must not be written.
	if err := RunScript(ws, "two", []string{"unsorted/P2", "unsorted/L1"}); err == nil {
		t.Fatal("want an error")
	}
	if _, err := os.Stat(filepath.Join(ws.Root, "unsorted/P2.pkl")); err == nil {
		t.Error("unsorted/P2.pkl was written by a failed script")
	}
}
