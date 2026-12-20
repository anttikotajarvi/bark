package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindWorkspace(t *testing.T) {
	root := t.TempDir()
	deep := filepath.Join(root, "products", "sub")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".bark"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".bark", "bark.pkl"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	for _, cwd := range []string{root, deep} {
		r, err := Find(cwd)
		if err != nil {
			t.Fatalf("%s: %v", cwd, err)
		}
		if r.Root != root || r.Cwd != cwd {
			t.Errorf("%s: got root %s cwd %s", cwd, r.Root, r.Cwd)
		}
	}

	if _, err := Find(t.TempDir()); err == nil {
		t.Error("outside a repo: want an error")
	}
}
