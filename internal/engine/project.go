package engine

import (
	"context"

	"github.com/anttikotajarvi/bark/internal/codegen"
	"github.com/anttikotajarvi/bark/internal/coretypes"
	"github.com/anttikotajarvi/bark/internal/session"
	"github.com/anttikotajarvi/bark/internal/workspace"
)

func FullProject(ws *workspace.Workspace) error {

	/* Setup */

	ctx := context.Background()
	s, err := session.Open(ctx, *ws)
	if err != nil {
		return err
	}
	defer s.Close()
	var (
		graph  = &session.Expr[coretypes.Node]{Src: "graph"}
		config = &session.Expr[coretypes.Config]{Src: "config"}
	)

	if err := s.EvalAll(ctx, s.BarkfileSrc(), graph, config); err != nil {
		return err
	}

	// ======================================================
	// Preprocess
	// ======================================================
	var (
		tree *codegen.Dir
		meta = coretypes.Metadata{Errors: []coretypes.Problem{}}
	)
	{
		var problems 
	}

}
