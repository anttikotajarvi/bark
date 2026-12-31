// Package workspace locates the data repo a command runs in.
package workspace

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/anttikotajarvi/bark/internal/barkerr"
	"github.com/anttikotajarvi/bark/internal/constants"
	"github.com/anttikotajarvi/bark/internal/coretypes"
)

// Workspace is the data repo a command runs in.
type Workspace struct {
	Root string // absolute
	Cwd  string // absolute, at or under Root

	NoHooks bool // fail every hook read
}

// Find locates the nearest data repo at or above cwd, like git does.
func Find(cwd string) (*Workspace, error) {
	cwd, err := filepath.Abs(cwd)
	if err != nil {
		return nil, err
	}
	for dir := cwd; ; {
		info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(constants.BarkfilePath)))
		switch {
		case err == nil && info.Mode().IsRegular():
			return &Workspace{Root: dir, Cwd: cwd}, nil
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			return nil, err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, barkerr.NotInRepo(barkerr.NotInRepoCtx{Cwd: cwd, Barkfile: constants.BarkfilePath})
		}
		dir = parent
	}
}

// QueryPath turns a path typed in Cwd into a QueryPath. A leading / means Root, not the filesystem root.
func (w *Workspace) QueryPath(arg string) (coretypes.QueryPath, error) {
	base := w.Cwd
	if strings.HasPrefix(arg, "/") {
		base = w.Root
	}
	rel, err := filepath.Rel(w.Root, filepath.Join(base, arg))
	if err != nil || !filepath.IsLocal(rel) {
		return "", barkerr.PathOutsideRepo(barkerr.PathOutsideRepoCtx{Path: arg, Root: w.Root})
	}
	return coretypes.QueryPath(filepath.ToSlash(rel)), nil
}

// FromCwd is Find from the working directory.
func FromCwd() (*Workspace, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return Find(cwd)
}
