// Package gen generates Pkl source. Port of core/sys/render.
package gen

import (
	"fmt"
	"strings"

	gm "github.com/anttikotajarvi/bark/cmd/scratch/graphmodel"
)

// The output module's properties, which are what it renders.
const (
	MetadataProperty   = "metadata"
	ProjectionProperty = "projection"
	ResultProperty     = "result"
)

const rootName = "Graph"

// RenderOutput renders the output module: the projection's types, the
// projection, the metadata from preprocessing and the postprocess result.
// It works the same evaluated in memory or written out and run with pkl eval.
//
// importPath gives the import string for a repo-relative path (data files,
// already in tree) or for a schema URI.
func RenderOutput(graph gm.Node, tree *Dir, coreRoot, metadataJSON string, importPath func(string) string) string {
	classes, rootType := compileTypes(graph, tree)
	return fmt.Sprintf(`// bark imports
%s
%s

// User defined schemas
%s

%s

%s: bark_postprocess.Metadata = bark_postprocess.metadataFromJson(%s)

%s: %s = %s

%s = bark_postprocess.run(bark_postprocess.builtinChecks, %s, %s)

output {
  renderer = new JsonRenderer { omitNullProperties = true }
}
`,
		ImportAs(coreRoot+"sys/generic.pkl", "G"),
		ImportAs(coreRoot+"sys/postprocess.pkl", "bark_postprocess"),
		RenderImports(graph, importPath),
		classes,
		MetadataProperty, RawString(metadataJSON),
		ProjectionProperty, rootType, projectionValue(tree, graph),
		ResultProperty, ProjectionProperty, MetadataProperty,
	)
}

func compileTypes(graph gm.Node, files *Dir) (classes, rootType string) {
	root := NodeType(graph, []string{rootName}, files)
	var decls []string
	for _, c := range root.ClassDecls {
		if c.IsOpen {
			decls = append(decls, OpenClassDecl(c.Name, c.Contents))
		} else {
			decls = append(decls, ClassDecl(c.Name, c.Contents))
		}
	}
	return strings.Join(decls, "\n"), root.Expr
}
