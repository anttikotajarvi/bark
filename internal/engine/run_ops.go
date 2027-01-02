package engine

import (
	"context"
	"fmt"

	"github.com/anttikotajarvi/bark/internal/barkerr"
	"github.com/anttikotajarvi/bark/internal/ops"
	"github.com/anttikotajarvi/bark/internal/session"
)

func runOps(ctx context.Context, s *session.Session, list []ops.Op) error {
	for _, op := range list {
		var err error
		switch op := op.(type) {
		case *ops.AddOp:
			err = Add(ctx, s, op)
		case *ops.InsertOp:
			err = Insert(s, op)
		default:
			err = barkerr.UnknownOp(barkerr.UnknownOpCtx{Op: fmt.Sprintf("%T", op)})
		}
		if err != nil {
			return err
		}
	}

	return nil
}
