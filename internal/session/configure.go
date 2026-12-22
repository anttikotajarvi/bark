package session

/*
// Configure sets up the session from the barkfile. Run it once, before any procedure.
func (s *Session) Configure(ctx context.Context) error {
	var (
		decls      = &Expr[map[string]hooks.Decl]{Src: "hooks"}
		coreRoot   = &Expr[string]{Src: "config.coreRoot"}
		virtualDir = &Expr[string]{Src: "constants.virtualDir"}
	)
	if err := s.EvalAll(ctx, s.barkfile, decls, coreRoot, virtualDir); err != nil {
		return err
	}
	s.hookDecls = decls.Val
	s.coreRoot = coreRoot.Val
	return s.setVirtualDir(virtualDir.Val)
}*

// checkBarkfile checks the marker and API version before anything else is read.
/*
func (s *Session) checkBarkfile(ctx context.Context) error {
	var marker, version any
	if err := s.Eval(ctx, s.barkfile, `module.getPropertyOrNull("__bark")`, &marker); err != nil {
		return err
	}
	if marker != constants.BarkfileMarker {
		return fmt.Errorf("%s is not a barkfile: it must amend @bark/Barkfile.pkl", constants.BarkfilePath)
	}
	if err := s.Eval(ctx, s.barkfile, `module.getPropertyOrNull("__constants.APIVersion")`, &version); err != nil {
		return err
	}
	if v, ok := version.(int); !ok || v != constants.APIVersion {
		return fmt.Errorf("%s uses bark core API version %v, but this CLI supports version %d", constants.BarkfilePath, version, constants.APIVersion)
	}
	return nil
}
*/
