package codegen

import (
	"slices"
	"testing"
)

func TestBuildTreeIndexCut(t *testing.T) {
	files := []string{
		"big/index.pkl",
		"big/a.pkl",
		"big/sub/b.pkl",
		"products/p1.pkl",
		"products.pkl", // clashes with products/
	}
	dirs := []string{"big", "big/sub", "products", "empty"}

	var called []string
	tree, clashes := BuildTree(files, dirs, "index.pkl", func(p string) string {
		called = append(called, p)
		return p
	})

	if want := []string{"big/index.pkl", "products/p1.pkl", "products.pkl"}; !slices.Equal(called, want) {
		t.Errorf("importURI called for %v, want %v", called, want)
	}
	big := tree.Dirs["big"]
	if big.Index != "big/index.pkl" || len(big.Files) != 0 || len(big.Dirs) != 0 {
		t.Errorf("big = %+v, want only its index", big)
	}
	if _, ok := tree.Dirs["empty"]; !ok {
		t.Error("seeded dir empty is missing")
	}
	if want := []string{"products.pkl"}; !slices.Equal(clashes, want) {
		t.Errorf("clashes = %v, want %v", clashes, want)
	}
}

func TestBuildTreeRootIndex(t *testing.T) {
	var called []string
	tree, _ := BuildTree([]string{"a/b.pkl", "index.pkl", "c.pkl"}, []string{"a"}, "index.pkl", func(p string) string {
		called = append(called, p)
		return p
	})
	if tree.Index != "index.pkl" || len(tree.Dirs) != 0 || len(tree.Files) != 0 {
		t.Errorf("root = %+v, want only its index", tree)
	}
	if want := []string{"index.pkl"}; !slices.Equal(called, want) {
		t.Errorf("importURI called for %v, want %v", called, want)
	}
}
