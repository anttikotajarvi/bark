package ops

import (
	"path/filepath"
	"strings"

	"github.com/anttikotajarvi/bark/internal/barkerr"
	"github.com/anttikotajarvi/bark/internal/coretypes"
)

// InsertOp creates Path from files an initializer already produced. Path need not be in the graph.
type InsertOp struct {
	head
	Path  coretypes.QueryPath `json:"path"`
	Files map[string]string   `json:"files"` // repo-relative path -> text; none means an empty directory
}

func (o *InsertOp) validate() error {
	if !filepath.IsLocal(string(o.Path)) || strings.HasSuffix(string(o.Path), ".pkl") {
		return barkerr.InvalidOpPath(barkerr.InvalidOpPathCtx{Path: string(o.Path)})
	}
	return nil
}
