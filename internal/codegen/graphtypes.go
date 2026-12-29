package codegen

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/anttikotajarvi/bark/internal/coretypes"
)

type ClassRender struct {
	Name     string
	Contents string
	IsOpen   bool
}

type TypeRender struct {
	Expr       string        // type at the parent's property
	ClassDecls []ClassRender // classes Expr refers to
}

// files is the node's directory in the file tree, or nil if it has none. Files
// and directories the graph doesn't declare get Any? properties, so they can
// be projected anywhere.
func NodeType(node coretypes.Node, path []string, files *Dir) TypeRender {
	switch n := node.(type) {
	case coretypes.TableNode:
		return tableNodeType(n)
	case coretypes.CollectionNode:
		return collectionNodeType(n, path, files)
	case coretypes.IndexNode:
		return indexNodeType(n)
	case coretypes.DirNode:
		return dirNodeType(n, path, files)
	default:
		panic(fmt.Sprintf("Unrecognized node type: '%T'", node))
	}
}

var nonIdentChars = regexp.MustCompile(`[^A-Za-z0-9_]`)

func className(path []string) string {
	return nonIdentChars.ReplaceAllString(strings.Join(path, "_"), "_")
}

func tableNodeType(node coretypes.TableNode) TypeRender {
	return TypeRender{
		Expr: Mapping(genericAlias+".PosixFileName", ModuleNameFromSchema(node.Schema)),
	}
}

func indexNodeType(node coretypes.IndexNode) TypeRender {
	return TypeRender{
		// Children aren't projected, only index.pkl is.
		Expr: ModuleNameFromSchema(node.Schema),
	}
}

// Entries share one type, so it covers the files of every entry.
func collectionNodeType(node coretypes.CollectionNode, path []string, files *Dir) TypeRender {
	var entries []*Dir
	if files != nil {
		entries = slices.Collect(maps.Values(files.Dirs))
	}
	entry := NodeType(node.Entry, path, mergeDirs(entries))
	return TypeRender{
		Expr:       Mapping(genericAlias+".PosixDirName", entry.Expr),
		ClassDecls: entry.ClassDecls,
	}
}

func dirNodeType(dir coretypes.DirNode, path []string, files *Dir) TypeRender {
	body := renderDirBody(dir, path, files)
	cName := className(path)
	return TypeRender{
		Expr: cName,
		ClassDecls: append(body.ClassDecls, ClassRender{
			Name:     cName,
			Contents: body.Expr,
			IsOpen:   true,
		}),
	}
}

// Sorted because pkl-go decodes Mappings into Go maps, so declaration order is gone.
func renderDirBody(dir coretypes.DirNode, path []string, files *Dir) TypeRender {
	var acc TypeRender
	add := func(field string) {
		if acc.Expr == "" {
			acc.Expr = field
		} else {
			acc.Expr = acc.Expr + "\n" + field
		}
	}
	for _, name := range slices.Sorted(maps.Keys(dir.Children)) {
		var childFiles *Dir
		if files != nil {
			childFiles = files.Dirs[name]
		}
		child := NodeType(dir.Children[name], append(slices.Clip(path), name), childFiles)
		add(strings.TrimSpace(Field(name, child.Expr)))
		acc.ClassDecls = append(acc.ClassDecls, child.ClassDecls...)
	}
	// Any? defaults to null, so an entry of a collection without the name is fine.
	for _, name := range undeclared(dir, files) {
		add(Field(name, "Any?"))
	}
	return acc
}

// undeclared lists the names in files that dir doesn't declare.
func undeclared(dir coretypes.DirNode, files *Dir) []string {
	if files == nil {
		return nil
	}
	names := map[string]bool{}
	for name := range files.Files {
		names[name] = true
	}
	for name := range files.Dirs {
		names[name] = true
	}
	for name := range dir.Children {
		delete(names, name)
	}
	return slices.Sorted(maps.Keys(names))
}

// mergeDirs is the union of dirs, merged all the way down.
func mergeDirs(dirs []*Dir) *Dir {
	if len(dirs) == 0 {
		return nil
	}
	merged := newDir()
	sub := map[string][]*Dir{}
	for _, d := range dirs {
		maps.Copy(merged.Files, d.Files)
		for name, child := range d.Dirs {
			sub[name] = append(sub[name], child)
		}
	}
	for name, children := range sub {
		merged.Dirs[name] = mergeDirs(children)
	}
	return merged
}
