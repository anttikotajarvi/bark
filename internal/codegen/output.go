// package codegen generates Pkl source. Port of core/sys/render.
package codegen

import (
	"fmt"
	"strings"

	"github.com/anttikotajarvi/bark/internal/coretypes"
)

// The output module's properties, which are what it renders.
const (
	MetadataProperty   = "metadata"
	ProjectionProperty = "projection"
	ResultProperty     = "result"
)

// Core module paths are relative to the core root.
const (
	rootName = "Graph" // class of the projection

	genericModule     = "sys/generic.pkl"
	genericAlias      = "G"
	postprocessModule = "sys/postprocess.pkl"
	postprocessAlias  = "bark_postprocess"
	barkfileAlias     = "bark_barkfile"
)

type OutputParams struct {
	Graph          coretypes.Node
	Tree           *Dir
	CoreRoot       string // e.g. "@bark/"
	BarkfileImport string // the checks come from it
	MetadataJSON   string
}

// RenderOutput renders the output module: the projection's types, the
// projection, the metadata from preprocessing and the postprocess result.
// It works the same evaluated in memory or written out and run with pkl eval.
//
// importPath gives the import string for a repo-relative path (data files,
// already in tree) or for a schema URI.
func RenderOutput(p OutputParams, importPath func(string) string) string {
	classes, rootType := compileTypes(p.Graph, p.Tree)
	return fmt.Sprintf(`// bark imports
%s
%s
%s

// User defined schemas
%s

%s

%s: %s.Metadata = %s.metadataFromJson(%s)

%s: %s = %s

%s = %s.run(%s.checks, %s, %s)

output {
  renderer = new JsonRenderer { omitNullProperties = true }
}
`,
		ImportAs(p.CoreRoot+genericModule, genericAlias),
		ImportAs(p.CoreRoot+postprocessModule, postprocessAlias),
		ImportAs(p.BarkfileImport, barkfileAlias),
		RenderImports(p.Graph, importPath),
		classes,
		MetadataProperty, postprocessAlias, postprocessAlias, RawString(p.MetadataJSON),
		ProjectionProperty, rootType, projectionValue(p.Tree, p.Graph),
		ResultProperty, postprocessAlias, barkfileAlias, ProjectionProperty, MetadataProperty,
	)
}

func compileTypes(graph coretypes.Node, files *Dir) (classes, rootType string) {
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
