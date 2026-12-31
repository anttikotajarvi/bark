package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/anttikotajarvi/bark/internal/barkerr"
	"github.com/anttikotajarvi/bark/internal/constants"
	"github.com/anttikotajarvi/bark/internal/ops"
	"github.com/anttikotajarvi/bark/internal/session"
)

func scriptNames(ctx context.Context, s *session.Session) ([]string, error) {
	var names []string
	err := s.Eval(ctx, s.BarkfileSrc(), "module.scripts.keys.toList()", &names)
	return names, err
}

func scriptOps(ctx context.Context, s *session.Session, name string, args []string) ([]ops.Op, error) {
	names, err := scriptNames(ctx, s)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(names, name) {
		return nil, barkerr.ScriptNotFound(barkerr.ScriptNotFoundCtx{Name: name, Scripts: names})
	}

	mod := s.Module("run.pkl", fmt.Sprintf(`
import %s as barkfile
import "%scli/runScript.pkl"`,
		session.PklString(s.ImportPath(constants.BarkfilePath)), s.BfConfig().CoreRoot))

	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = session.PklString(a)
	}
	expr := fmt.Sprintf("runScript.runScript(barkfile, %s, List(%s))",
		session.PklString(name), strings.Join(quoted, ", "))

	var js string
	if err := s.Eval(ctx, mod, expr, &js); err != nil {
		return nil, err
	}
	return ops.Decode(strings.NewReader(js))
}
