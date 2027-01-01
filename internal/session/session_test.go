package session

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/anttikotajarvi/bark/internal/workspace"
)

// Needs pkl on PATH; reads the repo's example data repo, resolved with `pkl project resolve example`.
func TestOpenExample(t *testing.T) {
	if _, err := exec.LookPath("pkl"); err != nil {
		t.Skip("pkl not on PATH")
	}
	ctx := context.Background()
	root, err := filepath.Abs("../../example")
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(ctx, workspace.Workspace{Root: root, Cwd: root})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.hookDecls["FetchProduct"].Timeout.Value == 0 || s.BfConfig().CoreRoot == "" || s.BfConstants().ManifestSuffix == "" {
		t.Errorf("barkfile looks empty: %+v %+v %+v", s.hookDecls, s.BfConfig(), s.BfConstants())
	}
}
