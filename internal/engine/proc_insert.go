package engine

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/anttikotajarvi/bark/internal/barkerr"
	"github.com/anttikotajarvi/bark/internal/constants"
	"github.com/anttikotajarvi/bark/internal/coretypes"
	"github.com/anttikotajarvi/bark/internal/ops"
	"github.com/anttikotajarvi/bark/internal/session"
)

// insertOps is the op that creates target with the initializer at initPath, repo-relative.
func insertOps(ctx context.Context, s *session.Session, target coretypes.QueryPath, initPath string) ([]ops.Op, error) {
	core := s.BfConfig().CoreRoot
	mod := s.Module("insert.pkl", fmt.Sprintf(`
import %s as barkfile
import %s as initializer
import "%sOps.pkl"
import "%scli/renderOps.pkl"`,
		session.PklString(s.ImportPath(constants.BarkfilePath)), session.PklString(s.ImportPath(initPath)), core, core))
	expr := fmt.Sprintf("renderOps.renderOps(barkfile, new Listing { Ops.insert(%s, initializer) })", session.PklString(string(target)))

	var js string
	if err := s.Eval(ctx, mod, expr, &js); err != nil {
		return nil, err
	}
	return ops.Decode(strings.NewReader(js))
}

// Insert writes the op's files. Missing parent directories are created without initializers.
func Insert(s *session.Session, op *ops.InsertOp) error {
	target := string(op.Path)

	// A directory must be new as a whole, not just the files in it.
	if _, isFile := op.Files[target+".pkl"]; !isFile {
		if ok, err := s.FS().Exists(target); err != nil {
			return err
		} else if ok {
			return barkerr.TargetExists(barkerr.TargetExistsCtx{Path: target})
		}
	}

	paths := slices.Sorted(maps.Keys(op.Files))

	// Catch bad output files
	for _, p := range paths {
		if !insideTarget(op.Path, p) {
			return barkerr.OutputOutsideTarget(barkerr.OutputOutsideTargetCtx{Target: target, Path: p})
		}
		if ok, err := s.FS().Exists(p); err != nil {
			return err
		} else if ok {
			return barkerr.TargetExists(barkerr.TargetExistsCtx{Path: p})
		}
	}

	for _, p := range paths {
		if err := s.FS().WriteNew(p, op.Files[p]); err != nil {
			return err
		}
	}

	// Git drops empty directories, so keep it with a file.
	if len(paths) == 0 {
		return s.FS().WriteNew(path.Join(target, ".gitkeep"), "")
	}
	return nil
}
