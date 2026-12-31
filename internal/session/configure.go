package session

import (
	"context"

	"github.com/anttikotajarvi/bark/internal/barkerr"
	"github.com/anttikotajarvi/bark/internal/constants"
	"github.com/anttikotajarvi/bark/internal/coretypes"
	"github.com/anttikotajarvi/bark/internal/hooks"
)

// configure sets up the session from the barkfile. Run it after checkBarkfile.
func (s *Session) configure(ctx context.Context) error {
	var (
		decls     = &Expr[map[string]hooks.Decl]{Src: "module.hooks"}
		config    = &Expr[coretypes.Config]{Src: "module.config"}
		constants = &Expr[coretypes.Constants]{Src: "module.constants"}
	)
	if err := s.EvalAll(ctx, s.barkfileSrc, decls, config, constants); err != nil {
		return err
	}
	s.hookDecls = decls.Val
	s.bfConfig = config.Val
	s.bfConstants = constants.Val
	return nil
}

// checkBarkfile checks the marker and API version before anything else is read.
func (s *Session) checkBarkfile(ctx context.Context) error {
	var (
		marker  = &Expr[any]{Src: `module.getPropertyOrNull("__bark")`}
		version = &Expr[any]{Src: `module.getPropertyOrNull("__apiVersion")`}
	)
	if err := s.EvalAll(ctx, s.barkfileSrc, marker, version); err != nil {
		return err
	}
	if marker.Val != constants.BarkfileMarker {
		return barkerr.NotABarkfile(barkerr.NotABarkfileCtx{Path: constants.BarkfilePath})
	}
	if v, ok := version.Val.(int); !ok || v != constants.APIVersion {
		return barkerr.UnsupportedAPIVersion(barkerr.UnsupportedAPIVersionCtx{
			Barkfile:  constants.BarkfilePath,
			Version:   version.Val,
			Supported: constants.APIVersion,
		})
	}
	return nil
}
