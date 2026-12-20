package session

import (
	"context"
	"fmt"

	gm "github.com/anttikotajarvi/bark/internal/graphmodel"
	"github.com/anttikotajarvi/bark/internal/hooks"
	"github.com/anttikotajarvi/bark/internal/workspace"
)

const (
	barkfileMarker = "barkfile"
	apiVersion     = 1 // the core API version this CLI supports
)

// Barkfile is what the CLI reads from .bark/bark.pkl.
type Barkfile struct {
	Graph     gm.Node
	Files     []string // repo-relative
	Config    Config
	Constants Constants
	Hooks     map[string]hooks.Decl
}

type Config struct {
	CoreRoot string
}

type Constants struct {
	IndexFilename  string
	ManifestSuffix string
	VirtualDir     string
}

// Barkfile reads the barkfile with expressions evaluated in it, and configures the session from it.
func (s *Session) Barkfile(ctx context.Context) (Barkfile, error) {
	if err := s.checkBarkfile(ctx); err != nil {
		return Barkfile{}, err
	}
	var bf Barkfile
	for expr, out := range map[string]any{
		"graph":                    &bf.Graph,
		"files.keys.toList()":      &bf.Files,
		"config.coreRoot":          &bf.Config.CoreRoot,
		"constants.indexFilename":  &bf.Constants.IndexFilename,
		"constants.manifestSuffix": &bf.Constants.ManifestSuffix,
		"constants.virtualDir":     &bf.Constants.VirtualDir,
		"hooks":                    &bf.Hooks,
	} {
		if err := s.Eval(ctx, s.barkfile, expr, out); err != nil {
			return Barkfile{}, err
		}
	}
	s.hookDecls = bf.Hooks
	s.coreRoot = bf.Config.CoreRoot
	return bf, s.setVirtualDir(bf.Constants.VirtualDir)
}

// checkBarkfile checks the marker and API version before anything else is read.
func (s *Session) checkBarkfile(ctx context.Context) error {
	var marker, version any
	if err := s.Eval(ctx, s.barkfile, `module.getPropertyOrNull("__bark")`, &marker); err != nil {
		return err
	}
	if marker != barkfileMarker {
		return fmt.Errorf("%s is not a barkfile: it must amend @bark/Barkfile.pkl", workspace.BarkfilePath)
	}
	if err := s.Eval(ctx, s.barkfile, `module.getPropertyOrNull("__apiVersion")`, &version); err != nil {
		return err
	}
	if v, ok := version.(int); !ok || v != apiVersion {
		return fmt.Errorf("%s uses bark core API version %v, but this CLI supports version %d", workspace.BarkfilePath, version, apiVersion)
	}
	return nil
}
