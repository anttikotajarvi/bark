// Package repo locates the data repo a command runs in.
package repo

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/anttikotajarvi/bark/cmd/bark/barkerr"
)

// BarkfilePath is repo-relative, slash-separated; it marks a data repo root.
const BarkfilePath = ".bark/bark.pkl"

// Repo is the data repo a command runs in.
type Repo struct {
	Root string // absolute
	Cwd  string // absolute, at or under Root
}

// Find locates the nearest data repo at or above cwd, like git does.
func Find(cwd string) (*Repo, error) {
	cwd, err := filepath.Abs(cwd)
	if err != nil {
		return nil, err
	}
	for dir := cwd; ; {
		info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(BarkfilePath)))
		switch {
		case err == nil && info.Mode().IsRegular():
			return &Repo{Root: dir, Cwd: cwd}, nil
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			return nil, err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, barkerr.NotInRepo(barkerr.NotInRepoCtx{Cwd: cwd, Barkfile: BarkfilePath})
		}
		dir = parent
	}
}

// FromCwd is Find from the working directory.
func FromCwd() (*Repo, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return Find(cwd)
}
