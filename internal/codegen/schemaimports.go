package codegen

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/anttikotajarvi/bark/internal/coretypes"
)

func ModuleNameFromSchema(schema coretypes.Schema) string {
	return strings.TrimSuffix(path.Base(schema.URI), path.Ext(schema.URI))
}

func RenderImports(node coretypes.Node, importPath func(string) string) string {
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

func collectSchemaListFromNodes(nodes map[string]coretypes.Node) []coretypes.Schema {
	var acc []coretypes.Schema
	for _, name := range slices.Sorted(maps.Keys(nodes)) {
		acc = append(acc, collectSchemaList(nodes[name])...)
	}
	return acc
}

func collectSchemaList(node coretypes.Node) []coretypes.Schema {
	switch n := node.(type) {
	case coretypes.TableNode:
		return []coretypes.Schema{n.Schema}

	case coretypes.CollectionNode:
		return collectSchemaList(n.Entry)

	case coretypes.IndexNode:
		return []coretypes.Schema{n.Schema}

	case coretypes.DirNode:
		return collectSchemaListFromNodes(n.Children)

	default:
		panic(fmt.Sprintf("Unrecognized node type: '%T'", node))
	}
}
