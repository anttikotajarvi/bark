package engine

import (
	"context"
	"fmt"

	gm "github.com/anttikotajarvi/bark/internal/graphmodel"
	"github.com/anttikotajarvi/bark/internal/ops"
	"github.com/anttikotajarvi/bark/internal/session"
)

var (
	graph    = &session.Expr[gm.Node]{Src: "graph"}
	coreRoot = &session.Expr[string]{Src: "config.coreRoot"}

	CacheExprs = []session.AnyExpr{graph, coreRoot}
)

func Add(ctx context.Context, s *session.Session, op *ops.AddOp, c *session.EvalCache) error {
	root, err := session.Get(c, coreRoot)
	if err != nil {
		return err
	}

	var info *pathInfo
	{
		mod := s.module("resolve.pkl", fmt.Sprintf(`
	import %s as barkfile
	import "%scli/pathResolver.pkl"
	`, pklString(s.importPath(barkfilePath)), root))
		expr := fmt.Sprintf("pathResolver.resolvePath(barkfile.graph, %s)", pklString(string(target)))
		if err := s.eval(ctx, mod, expr, &info); err != nil {
			return nil, err
		}
	}

	// i.e. target not in graph
	if info == nil {
		return nil, fmt.Errorf("TODO: target (%s) not in graph ", target)
	}

}
