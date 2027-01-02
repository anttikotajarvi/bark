package engine

import (
	"context"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/anttikotajarvi/bark/internal/barkerr"
	"github.com/anttikotajarvi/bark/internal/constants"
	"github.com/anttikotajarvi/bark/internal/coretypes"
	"github.com/anttikotajarvi/bark/internal/ops"
	"github.com/anttikotajarvi/bark/internal/session"
	"github.com/anttikotajarvi/bark/internal/stagefs"
)

// resolvePath is what target is in the graph; nil if the graph declares nothing there.
func resolvePath(ctx context.Context, s *session.Session, target coretypes.QueryPath) (*pathInfo, error) {
	mod := s.Module("resolve.pkl", fmt.Sprintf(`
import %s as barkfile
import "%scli/pathResolver.pkl"`,
		session.PklString(s.ImportPath(constants.BarkfilePath)), s.BfConfig().CoreRoot))
	expr := fmt.Sprintf("pathResolver.resolvePath(barkfile.graph, %s)", session.PklString(string(target)))

	var info *pathInfo
	err := s.Eval(ctx, mod, expr, &info)
	return info, err
}

func Add(ctx context.Context, s *session.Session, op *ops.AddOp) error {
	barkImportPath := s.ImportPath(constants.BarkfilePath)
	target := op.Path
	info, err := resolvePath(ctx, s, target)
	if err != nil {
		return err
	}

	// i.e. target not in graph
	if info == nil {
		return barkerr.TargetNotInGraph(barkerr.TargetNotInGraphCtx{Path: string(target)})
	}

	// check if target already exists
	targetExists, err := s.FS().Exists(info.FilePath)
	if err != nil {
		return err
	}
	if targetExists {
		return barkerr.TargetExists(barkerr.TargetExistsCtx{Path: info.FilePath})
	}

	var run runInit = func(target coretypes.QueryPath, name string) (map[string]fileOut, error) {
		// repo-relative path -> text; none means an empty directory.
		// pkl-go can't decode into a named string type, so decode plain strings.
		var raw map[string]string

		mod := s.Module("add.pkl", fmt.Sprintf(`
		import %s as barkfile
		import "%scli/initialize.pkl"
		`, session.PklString(barkImportPath), s.BfConfig().CoreRoot))
		expr := fmt.Sprintf("initialize.initialize(barkfile, %s, %s)", session.PklString(filepath.ToSlash(string(target))), session.PklString(name))

		if err := s.Eval(ctx, mod, expr, &raw); err != nil {
			return nil, err
		}

		files := make(map[string]fileOut, len(raw))
		for p, text := range raw {
			files[p] = fileOut(text)
		}
		return files, nil
	}

	writePlan := plan{files: map[string]fileOut{}}
	{
		err := initGather(s.FS(), run, op.Initializer, target, &writePlan)
		if err != nil {
			return err
		}
	}

	paths := slices.Sorted(maps.Keys(writePlan.files))

	// Catch bad output files
	for _, p := range paths {
		if ok, err := s.FS().Exists(p); err != nil {
			return err
		} else if ok {
			return barkerr.TargetExists(barkerr.TargetExistsCtx{Path: p})
		}
	}

	for _, p := range paths {
		if err := s.FS().WriteNew(p, string(writePlan.files[p])); err != nil {
			return err
		}
	}

	// A node is its directory. Git drops empty ones, so keep it with a file.
	if !info.IsFile {
		if ok, err := s.FS().Exists(info.FilePath); err != nil {
			return err
		} else if !ok {
			if err := s.FS().WriteNew(path.Join(info.FilePath, ".gitkeep"), ""); err != nil {
				return err
			}
		}
	}

	return nil
}

type pathInfo struct {
	FilePath         string   `pkl:"filePath"`
	IsFile           bool     `pkl:"isFile"`
	InitializerNames []string `pkl:"initializerNames"`
}
type fileOut string
type plan struct {
	files map[string]fileOut
}
type runInit func(target coretypes.QueryPath, name string) (map[string]fileOut, error)

func initGather(fs *stagefs.FS, init runInit, iName string, target coretypes.QueryPath, p *plan) error {
	// Terminate self
	if target == "." {
		return nil
	}
	exists, err := fs.Exists(string(target)) // ancestors are nodes: their QueryPath is their path on disk
	if err != nil {
		return err
	}
	if exists {
		return nil
	}

	// Gather up
	// - only the top most initializer can be specified by name, so fallback to default
	if err := initGather(fs, init, "default", logicalParent(target), p); err != nil {
		return err
	}

	// Initilize self
	files, err := init(target, iName)
	if err != nil {
		return err
	}
	// An initializer may only write its own entry file, or under its own directory.
	for f := range files {
		if !insideTarget(target, f) {
			return barkerr.OutputOutsideTarget(barkerr.OutputOutsideTargetCtx{Initializer: iName, Target: string(target), Path: f})
		}
	}
	// This overwrites duplicate entries.
	// Due to the order of recursion, the lower initializers output overwrites the
	// parents output. This seems reasonable.
	maps.Copy(p.files, files)
	return nil
}

// insideTarget reports whether file f is target's own entry file or under its directory.
func insideTarget(target coretypes.QueryPath, f string) bool {
	c := path.Clean(f)
	return c == string(target)+".pkl" || strings.HasPrefix(c, string(target)+"/")
}
func logicalParent(path coretypes.QueryPath) coretypes.QueryPath {
	return coretypes.QueryPath(filepath.Dir(filepath.Clean(string(path))))
}
