package ops

import (
	"path/filepath"
	"strings"

	"github.com/anttikotajarvi/bark/internal/barkerr"
	"github.com/anttikotajarvi/bark/internal/coretypes"
)

func NewAdd(path coretypes.QueryPath, initializer string) (*AddOp, error) {
	o := &AddOp{head: head{Op: "add"}, Path: path, Initializer: initializer}
	return o, o.validate()
}

// AddOp creates Path by running one of its initializers.
type AddOp struct {
	head
	Path        coretypes.QueryPath `json:"path"`
	Initializer string              `json:"initializer"`
}

func (o *AddOp) validate() error {
	if !filepath.IsLocal(string(o.Path)) || strings.HasSuffix(string(o.Path), ".pkl") {
		return barkerr.InvalidOpPath(barkerr.InvalidOpPathCtx{Path: string(o.Path)})
	}
	if o.Initializer == "" {
		return barkerr.EmptyInitializer(barkerr.EmptyInitializerCtx{Path: string(o.Path)})
	}
	return nil
}
