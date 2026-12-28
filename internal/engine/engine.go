package engine

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/anttikotajarvi/bark/internal/barkerr"
	"github.com/anttikotajarvi/bark/internal/ops"
	"github.com/anttikotajarvi/bark/internal/session"
	"github.com/anttikotajarvi/bark/internal/workspace"
)

// procManifest is what a procedure declares up front.
type procManifest struct {
	barkfileExpressions []session.AnyExpr
}

// process evaluates every op's expressions in one batch, then runs the ops in order.
// Ops only stage their writes: if one fails, nothing is written.
// One optimization we have is batch evaluating expressions against the barkfile since it is a frequently accessed source file
func process(ws *workspace.Workspace, list []ops.Op) error {
	ctx := context.Background()
	s, err := session.Open(ctx, *ws)
	if err != nil {
		return err
	}
	defer s.Close()

	var bfCache *session.EvalCache
	{
		bfNeeds := map[session.AnyExpr]bool{} // a set: ops share expressions
		for _, op := range list {
			var m procManifest
			switch op.(type) {
			case *ops.AddOp:
				m = addManifest
			default:
				return barkerr.UnknownOp(barkerr.UnknownOpCtx{Op: fmt.Sprintf("%T", op)})
			}
			for _, e := range m.barkfileExpressions {
				bfNeeds[e] = true
			}
		}

		exprs := slices.Collect(maps.Keys(bfNeeds))
		if err := s.EvalAll(ctx, s.BarkfileSrc(), exprs...); err != nil {
			return err
		}
		bfCache = session.NewEvalCache(exprs...)
	}

	for _, op := range list {
		var err error
		switch op := op.(type) {
		case *ops.AddOp:
			err = Add(ctx, s, op, bfCache)
		default:
			err = barkerr.UnknownOp(barkerr.UnknownOpCtx{Op: fmt.Sprintf("%T", op)})
		}
		if err != nil {
			return err
		}
	}
	return s.FS().Commit()
}
