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

func TestQueryPath(t *testing.T) {
	root := t.TempDir()
	lots := &Workspace{Root: root, Cwd: filepath.Join(root, "lots")}

	for arg, want := range map[string]string{
		"L1":                               "lots/L1",
		"./L1/":                            "lots/L1",
		"../products/P1":                   "products/P1",
		".":                                "lots",
		"..":                               ".",
		filepath.Join(root, "products/P1"): "products/P1",
	} {
		got, err := lots.QueryPath(arg)
		if err != nil || string(got) != want {
			t.Errorf("%s: got %q, %v; want %q", arg, got, err, want)
		}
	}

	for _, arg := range []string{"../../x", filepath.Dir(root)} {
		if got, err := lots.QueryPath(arg); err == nil {
			t.Errorf("%s: got %q, want an error", arg, got)
		}
	}
}
