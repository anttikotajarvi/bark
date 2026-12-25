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

// step is one op bound to its procedure.
type step struct {
	needs []session.AnyExpr
	run   func(*session.EvalCache) error
}

// process binds every op first, so their needs are evaluated in one batch.
func process(ws *workspace.Workspace, list []ops.Op) error {
	ctx := context.Background()
	s, err := session.Open(ctx, *ws)
	if err != nil {
		return err
	}
	defer s.Close()

	need := map[session.AnyExpr]bool{} // a set: ops share expressions
	steps := make([]step, len(list))
	for i, op := range list {
		switch op := op.(type) {
		case *ops.AddOp:
			steps[i] = step{addManifest.barkfileExpressions, func(c *session.EvalCache) error { return Add(ctx, s, op, c) }}
		default:
			return barkerr.UnknownOp(barkerr.UnknownOpCtx{Op: fmt.Sprintf("%T", op)})
		}
		for _, e := range steps[i].needs {
			need[e] = true
		}
	}

	exprs := slices.Collect(maps.Keys(need))
	if err := s.EvalAll(ctx, s.BarkfileSrc(), exprs...); err != nil {
		return err
	}
	c := session.NewEvalCache(exprs...)

	for _, st := range steps {
		if err := st.run(c); err != nil {
			return err
		}
	}
	return nil
}
