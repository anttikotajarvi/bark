package engine

import (
	"context"

	"github.com/anttikotajarvi/bark/internal/ops"
	"github.com/anttikotajarvi/bark/internal/session"
	"github.com/anttikotajarvi/bark/internal/workspace"
)

func run(ws *workspace.Workspace, list []ops.Op) error {

	ctx := context.Background()
	s, err := session.Open(ctx, *ws)
	if err != nil {
		return err
	}
	defer s.Close()

	if err := s.EvalAll(ctx, s.BarkfileSrc(), CacheExprs...); err != nil {
		return err
	}
	c := session.NewEvalCache(CacheExprs...)

	for _, op := range list {
		switch op.Kind() {
		case ops.KindAdd:
			if err := Add(ctx, s, op.(*ops.AddOp), c); err != nil {
				return err
			}
		}
	}
	return nil
}
