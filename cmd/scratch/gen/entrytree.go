package gen

import (
	"maps"
	"path"
	"slices"
	"strings"
)

const (
	pklExt    = ".pkl"
	indexFile = "index" + pklExt
)

// Dir is a directory of the files being projected. A directory with an
// index.pkl is projected as that file alone, so it has Index and nothing else.
type Dir struct {
	Index string // import path of index.pkl
	Dirs  map[string]*Dir
	Files map[string]string // name without .pkl -> import path
}

func newDir() *Dir {
	return &Dir{Dirs: map[string]*Dir{}, Files: map[string]string{}}
}

// BuildTree makes a tree of files, repo-relative .pkl paths, with dirs seeded
// so declared but empty directories still show up. It returns the paths of
// files dropped because a directory has the same name.
//
// Indexed directories are found first, so nothing is allocated for the files
// under them: an index can block a large directory cheaply*.
func BuildTree(files, dirs []string, importPath func(path string) string) (*Dir, []string) {
	indexed := map[string]bool{}
	for _, f := range files {
		if dir, name := splitPath(f); name == indexFile {
			indexed[dir] = true
		}
	}

	root := newDir()
	for _, d := range dirs {
		root.dir(d, indexed)
	}
	for _, f := range files {
		dir, name := splitPath(f)
		node := root.dir(dir, indexed)
		switch {
		case node == nil:
		case name == indexFile:
			node.Index = importPath(f)
		case indexed[dir]:
		default:
			node.Files[strings.TrimSuffix(name, pklExt)] = importPath(f)
		}
	}
	return root, root.dropClashes(nil)
}

// splitPath splits a repo-relative path into its directory ("" at the root)
// and file name.
func splitPath(p string) (dir, name string) {
	i := strings.LastIndexByte(p, '/')
	if i < 0 {
		return "", p
	}
	return p[:i], p[i+1:]
}

// dir returns the node for a repo-relative directory, creating it as needed,
// or nil if it is under an indexed directory.
// The path walked so far is a substring of p, so checking it doesn't allocate.
func (d *Dir) dir(p string, indexed map[string]bool) *Dir {
	walked := "" // path of d
	for rest := p; rest != ""; {
		if indexed[walked] {
			return nil
		}
		seg, after, _ := strings.Cut(rest, "/")
		child, ok := d.Dirs[seg]
		if !ok {
			child = newDir()
			d.Dirs[seg] = child
		}
		d = child
		walked = p[:len(p)-len(rest)+len(seg)]
		rest = after
	}
	return d
}

// dropClashes removes files named like a sibling directory (foo.pkl and foo/)
// and returns their paths.
func (d *Dir) dropClashes(segs []string) []string {
	var clashes []string
	for _, name := range slices.Sorted(maps.Keys(d.Dirs)) {
		if _, ok := d.Files[name]; ok {
			delete(d.Files, name)
			clashes = append(clashes, path.Join(append(slices.Clip(segs), name+pklExt)...))
		}
		clashes = append(clashes, d.Dirs[name].dropClashes(append(slices.Clip(segs), name))...)
	}
	return clashes
}
