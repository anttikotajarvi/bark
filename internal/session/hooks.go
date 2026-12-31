package session

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"

	"github.com/apple/pkl-go/pkl"

	"github.com/anttikotajarvi/bark/internal/constants"
	"github.com/anttikotajarvi/bark/internal/hooks"
)

// hookReader answers `read("bark-hook:<name>?<args>")` by running the declared hook.
type hookReader struct{ s *Session }

func (hookReader) Scheme() string                                  { return "bark-hook" }
func (hookReader) IsGlobbable() bool                               { return false }
func (hookReader) HasHierarchicalUris() bool                       { return false }
func (hookReader) ListElements(url.URL) ([]pkl.PathElement, error) { return nil, nil }

func (r hookReader) Read(u url.URL) ([]byte, error) {
	if r.s.ws.NoHooks {
		return nil, fmt.Errorf("bark-hook:%s: hooks are disabled by --no-hooks", u.Opaque)
	}
	decl, ok := r.s.hookDecls[u.Opaque]
	if !ok {
		return nil, fmt.Errorf("bark-hook:%s: no such hook in the barkfile's hooks", u.Opaque)
	}
	// RawQuery, not Query(): form decoding turns base64 '+' into ' '.
	if _, err := base64.StdEncoding.DecodeString(u.RawQuery); err != nil {
		return nil, fmt.Errorf("bark-hook:%s: args are not base64: %w", u.Opaque, err)
	}
	cmd, err := r.s.hookCommand(u.Opaque, u.RawQuery)
	if err != nil {
		return nil, fmt.Errorf("bark-hook:%s: building the command: %w", u.Opaque, err)
	}
	// Not approved yet: any declared hook runs.
	out, err := hooks.Run(r.s.root.Name(), decl, cmd)
	if err != nil {
		return nil, fmt.Errorf("bark-hook:%s: %s: %w", u.Opaque, strings.Join(cmd.Argv, " "), err)
	}
	return out, nil
}

// hookCommand builds the command for a bark-hook: read in the side evaluator.
func (s *Session) hookCommand(name, args string) (hooks.Command, error) {
	ctx := context.Background()
	if s.side == nil {
		m := pkl.NewEvaluatorManager()
		ev, err := m.NewEvaluator(ctx, s.sideOpts...)
		if err != nil {
			m.Close()
			return hooks.Command{}, err
		}
		s.sideManager, s.side = m, ev
	}
	mod := s.Module("hook.pkl", fmt.Sprintf(`
	import %s as barkfile
	import "%scli/hookCommand.pkl"
	`, PklString(s.ImportPath(constants.BarkfilePath)), s.bfConfig.CoreRoot))
	expr := fmt.Sprintf("hookCommand.hookCommand(barkfile, %s, %s)", PklString(name), PklString(args))
	var cmd hooks.Command
	err := s.side.EvaluateExpression(ctx, mod, expr, &cmd)
	return cmd, err
}
