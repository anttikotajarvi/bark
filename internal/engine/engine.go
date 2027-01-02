package engine

import (
	"context"

	"github.com/anttikotajarvi/bark/internal/coretypes"
	"github.com/anttikotajarvi/bark/internal/ops"
	"github.com/anttikotajarvi/bark/internal/session"
	"github.com/anttikotajarvi/bark/internal/workspace"
)

// RunOps runs the ops in order in one session.
// Ops only stage their writes: if one fails, nothing is written.
func RunOps(ws *workspace.Workspace, list []ops.Op) error {
	ctx := context.Background()
	s, err := session.Open(ctx, *ws)
	if err != nil {
		return err
	}
	defer s.Close()

	if err := runOps(ctx, s, list); err != nil {
		return err
	}

	return s.FS().Commit()
}

// RunInsert creates target with the initializer at initPath, repo-relative.
func RunInsert(ws *workspace.Workspace, target coretypes.QueryPath, initPath string) error {
	ctx := context.Background()
	s, err := session.Open(ctx, *ws)
	if err != nil {
		return err
	}
	defer s.Close()

	list, err := insertOps(ctx, s, target, initPath)
	if err != nil {
		return err
	}
	if err := runOps(ctx, s, list); err != nil {
		return err
	}
	return s.FS().Commit()
}

func RunScript(ws *workspace.Workspace, name string, args []string) error {
	ctx := context.Background()
	s, err := session.Open(ctx, *ws)
	if err != nil {
		return err
	}
	defer s.Close()

	list, err := scriptOps(ctx, s, name, args)
	if err != nil {
		return err
	}
	if err := runOps(ctx, s, list); err != nil {
		return err
	}
	return s.FS().Commit()
}
