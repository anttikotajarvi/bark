package codegen

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/anttikotajarvi/bark/internal/coretypes"
)

// projectionValue is the value of the projection property. It goes down the
// file tree and the graph together; graph nodes are nil outside what the graph
// declares.
func projectionValue(tree *Dir, graph coretypes.Node) string {
	if tree.Index == "" {
		if _, ok := graph.(coretypes.IndexNode); !ok {
			// The property's type is declared, so new takes it from there.
			return amend("new", renderMembers(tree, graph))
		}
	}
	return renderValue(member{dir: tree}, graph)
}

// member is a file (its import path) or a directory.
type member struct {
	file string
	dir  *Dir
}

// Tables and collections are Mappings: their members are entries, not properties.
func usesElements(node coretypes.Node) bool {
	switch node.(type) {
	case coretypes.TableNode, coretypes.CollectionNode:
		return true
	}
	return false
}

func childNode(node coretypes.Node, name string) coretypes.Node {
	switch n := node.(type) {
	case coretypes.DirNode:
		return n.Children[name]
	case coretypes.IndexNode:
		return n.Children[name]
	case coretypes.CollectionNode:
		return n.Entry
	}
	return nil
}

func renderMember(name string, m member, parent, node coretypes.Node) string {
	key := PropertyName(name)
	if usesElements(parent) {
		key = fmt.Sprintf("[%q]", name)
	}
	_, isIndex := node.(coretypes.IndexNode)
	// Declared properties and typed Mapping elements already have a default of
	// the right class, so amend it instead of building a new object.
	if m.dir != nil && m.dir.Index == "" && node != nil && !isIndex {
		return amend(key, renderMembers(m.dir, node))
	}
	return fmt.Sprintf("%s = %s", key, renderValue(m, node))
}

func renderValue(m member, node coretypes.Node) string {
	if m.dir == nil {
		return importEntry(m.file)
	}
	if m.dir.Index != "" {
		return importEntry(m.dir.Index)
	}
	// An Index without index.pkl. Valid syntax, wrong type, so the schema
	// check reports it.
	if _, ok := node.(coretypes.IndexNode); ok {
		return "new Dynamic {}"
	}
	constructor := "Dynamic"
	if usesElements(node) {
		constructor = "Mapping"
	}
	return amend("new "+constructor, renderMembers(m.dir, node))
}

func renderMembers(dir *Dir, node coretypes.Node) string {
	members := map[string]member{}
	for name, uri := range dir.Files {
		members[name] = member{file: uri}
	}
	for name, d := range dir.Dirs {
		members[name] = member{dir: d}
	}
	var lines []string
	for _, name := range slices.Sorted(maps.Keys(members)) {
		lines = append(lines, renderMember(name, members[name], node, childNode(node, name)))
	}
	return strings.Join(lines, "\n")
}

func importEntry(uri string) string {
	return fmt.Sprintf("import(%q)", uri)
}

func amend(head, body string) string {
	if body == "" {
		return head + " {}"
	}
	return fmt.Sprintf("%s {\n%s\n}", head, indentBlock(body, 2))
}

// Unlike Indent, keeps the indentation nested renders already have.
func indentBlock(text string, spaces int) string {
	prefix := strings.Repeat(" ", spaces)
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) != "" {
			lines[i] = prefix + line
		}
	}
	return strings.Join(lines, "\n")
}
