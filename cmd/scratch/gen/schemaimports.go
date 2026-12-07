package gen

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	gm "github.com/anttikotajarvi/bark/cmd/scratch/graphmodel"
)

func ModuleNameFromSchema(schema gm.Schema) string {
	return strings.TrimSuffix(path.Base(schema.URI), path.Ext(schema.URI))
}

func RenderImports(node gm.Node, importPath func(string) string) string {
	seen := map[string]bool{}
	var lines []string
	for _, schema := range collectSchemaList(node) {
		if seen[schema.URI] {
			continue
		}
		seen[schema.URI] = true
		lines = append(lines, ImportAs(importPath(schema.URI), ModuleNameFromSchema(schema)))
	}
	return strings.Join(lines, "\n")
}

func collectSchemaListFromNodes(nodes map[string]gm.Node) []gm.Schema {
	var acc []gm.Schema
	for _, name := range slices.Sorted(maps.Keys(nodes)) {
		acc = append(acc, collectSchemaList(nodes[name])...)
	}
	return acc
}

func collectSchemaList(node gm.Node) []gm.Schema {
	switch n := node.(type) {
	case gm.TableNode:
		return []gm.Schema{n.Schema}

	case gm.CollectionNode:
		return collectSchemaList(n.Entry)

	case gm.IndexNode:
		return []gm.Schema{n.Schema}

	case gm.DirNode:
		return collectSchemaListFromNodes(n.Children)

	default:
		panic(fmt.Sprintf("Unrecognized node type: '%T'", node))
	}
}
