package engine

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/anttikotajarvi/bark/internal/coretypes"
	"github.com/anttikotajarvi/bark/internal/ops"
	"github.com/anttikotajarvi/bark/internal/workspace"
)

// newRepo is a data repo with this barkfile body, on the repo's core. Needs pkl on PATH.
func newRepo(t *testing.T, barkfile string) *workspace.Workspace {
	t.Helper()
	if _, err := exec.LookPath("pkl"); err != nil {
		t.Skip("pkl not on PATH")
	}
	core, err := filepath.Abs("../../core/PklProject")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	// Pkl needs a local dependency's import to be relative.
	rel, err := filepath.Rel(root, core)
	if err != nil {
		t.Fatal(err)
	}
	for p, text := range map[string]string{
		"PklProject":     fmt.Sprintf("amends \"pkl:Project\"\ndependencies { [\"bark\"] = import(%q) }\n", filepath.ToSlash(rel)),
		".bark/bark.pkl": "amends \"@bark/Barkfile.pkl\"\nimport \"@bark/Meta.pkl\"\n" + barkfile,
	} {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("pkl", "project", "resolve", root).CombinedOutput(); err != nil {
		t.Fatalf("pkl project resolve: %v\n%s", err, out)
	}
	return &workspace.Workspace{Root: root, Cwd: root}
}

func TestAddKeepsEmptyDirectory(t *testing.T) {
	ws := newRepo(t, `
imports = new Mapping {}
config { coreRoot = "@bark/" }
graph = new Meta.Dir { children {
  ["empty"] = new Meta.Dir {}
  ["filled"] = new Meta.Dir {
    initializers { ["default"] { files { ["note.txt"] { text = "hi" } } } }
  }
} }
`)
	for _, target := range []string{"empty", "filled"} {
		op, err := ops.NewAdd(coretypes.QueryPath(target), "default")
		if err != nil {
			t.Fatal(err)
		}
		if err := RunOps(ws, []ops.Op{op}); err != nil {
			t.Fatal(err)
		}
	}
	for p, want := range map[string]bool{"empty/.gitkeep": true, "filled/note.txt": true, "filled/.gitkeep": false} {
		_, err := os.Stat(filepath.Join(ws.Root, p))
		if got := err == nil; got != want {
			t.Errorf("%s exists: %v, want %v", p, got, want)
		}
	}
}
