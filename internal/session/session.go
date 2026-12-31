// Package session is one bark run against one data repo: a pkl server with the
// repo's PklProject, and the readers bark answers.
package session

import (
	"context"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/apple/pkl-go/pkl"

	"github.com/anttikotajarvi/bark/internal/barkerr"
	"github.com/anttikotajarvi/bark/internal/constants"
	"github.com/anttikotajarvi/bark/internal/coretypes"
	"github.com/anttikotajarvi/bark/internal/hooks"
	"github.com/anttikotajarvi/bark/internal/stagefs"
	"github.com/anttikotajarvi/bark/internal/std"
	"github.com/anttikotajarvi/bark/internal/workspace"
)

// Session is one bark run against one data repo.
type Session struct {
	ws          workspace.Workspace
	ev          pkl.Evaluator
	root        *os.Root // the data repo root
	fs          *stagefs.FS
	barkfileSrc *pkl.ModuleSource

	// From the barkfile, set by configure.
	hookDecls   map[string]hooks.Decl
	bfConfig    coretypes.Config
	bfConstants coretypes.Constants

	// side builds hook commands, started lazily; ev is blocked during a read.
	sideOpts    []func(*pkl.EvaluatorOptions)
	sideManager pkl.EvaluatorManager
	side        pkl.Evaluator
}

// Open starts pkl server for the data repo at root, with its PklProject, so `@bark/` resolves.
func Open(ctx context.Context, ws workspace.Workspace) (*Session, error) {
	r, err := os.OpenRoot(ws.Root)
	if err != nil {
		return nil, err
	}

	if err := checkVirtualDir(r.FS()); err != nil {
		r.Close()
		return nil, err
	}

	proj, err := pkl.LoadProject(ctx, filepath.Join(r.Name(), "PklProject"))
	if err != nil {
		r.Close()
		return nil, err
	}

	s := &Session{ws: ws, root: r, fs: stagefs.New(r), barkfileSrc: pkl.FileSource(filepath.Join(r.Name(), filepath.FromSlash(constants.BarkfilePath)))}
	s.sideOpts = []func(*pkl.EvaluatorOptions){
		pkl.PreconfiguredOptions,
		pkl.WithProject(proj),
		pkl.WithResourceReader(std.New()),
		func(o *pkl.EvaluatorOptions) {
			// WithProject skips modulePath; entries are relative to the project.
			for _, p := range proj.EvaluatorSettings.ModulePath {
				if !filepath.IsAbs(p) {
					p = filepath.Join(r.Name(), p)
				}
				o.ModulePaths = append(o.ModulePaths, p)
			}
			o.Logger = pkl.StderrLogger // shows trace() output
		},
	}
	s.ev, err = pkl.NewEvaluator(ctx, append(s.sideOpts, pkl.WithResourceReader(hookReader{s}))...)
	if err != nil {
		r.Close()
		return nil, err
	}

	if err := s.checkBarkfile(ctx); err != nil {
		s.Close()
		return nil, err
	}
	if err := s.configure(ctx); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// FS is the data repo root. Writes to it are staged until its Commit; Pkl sees only the disk.
func (s *Session) FS() *stagefs.FS {
	return s.fs
}

// Disk is the data repo root as it is on disk, which is what Pkl sees.
func (s *Session) Disk() fs.FS {
	return s.root.FS()
}

func (s *Session) Close() error {
	s.root.Close()
	if s.sideManager != nil {
		s.sideManager.Close()
	}
	return s.ev.Close()
}

// Eval evaluates expr inside mod and decodes the result into out.
func (s *Session) Eval(ctx context.Context, mod *pkl.ModuleSource, expr string, out any) error {
	return s.ev.EvaluateExpression(ctx, mod, expr, out)
}

// BfConfig is the barkfile's config.
func (s *Session) BfConfig() coretypes.Config {
	return s.bfConfig
}

// BfConstants is the barkfile's constants.
func (s *Session) BfConstants() coretypes.Constants {
	return s.bfConstants
}

func (s *Session) BarkfileSrc() *pkl.ModuleSource {
	return s.barkfileSrc
}

// module is an in-memory module at VirtualDir/name. Its URI is absolute, since
// Pkl resolves imports from it. Its Contents count only the first time the
// evaluator sees that URI.
func (s *Session) Module(name, contents string) *pkl.ModuleSource {
	return &pkl.ModuleSource{
		Uri:      &url.URL{Scheme: "file", Path: path.Join(s.root.Name(), constants.VirtualDir, name)},
		Contents: contents,
	}
}

// importPath is how a module in VirtualDir imports p, a repo-relative path.
func (s *Session) ImportPath(p string) string {
	rel, err := filepath.Rel(constants.VirtualDir, p)
	if err != nil {
		panic(err) // both are relative, so Rel can't fail
	}
	return filepath.ToSlash(rel)
}

// SchemaImportPath is ImportPath for a schema URI. Schemas outside the repo,
// such as ones from a package, keep their URI.
func (s *Session) SchemaImportPath(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return uri
	}
	p, ok := strings.CutPrefix(u.Path, s.root.Name()+"/")
	if !ok {
		return uri
	}
	return s.ImportPath(p)
}

// checkVirtualDir fails if a real file is at VirtualDir, since it could
// answer an import meant for a generated module.
func checkVirtualDir(fsys fs.FS) error {
	if _, err := fs.Stat(fsys, constants.VirtualDir); err == nil {
		return barkerr.VirtualDirExists(barkerr.VirtualDirExistsCtx{Path: constants.VirtualDir})
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
