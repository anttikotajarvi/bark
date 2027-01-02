// User error kinds: one defineError line, one context struct and its Message each.

package barkerr

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/anttikotajarvi/bark/internal/coretypes"
)

var (
	NotInRepo             = defineError[NotInRepoCtx]("NOT_IN_REPO")
	PathOutsideRepo       = defineError[PathOutsideRepoCtx]("PATH_OUTSIDE_REPO")
	NotABarkfile          = defineError[NotABarkfileCtx]("NOT_A_BARKFILE")
	UnsupportedAPIVersion = defineError[UnsupportedAPIVersionCtx]("UNSUPPORTED_API_VERSION")
	VirtualDirExists      = defineError[VirtualDirExistsCtx]("VIRTUAL_DIR_EXISTS")
	InvalidOpPath         = defineError[InvalidOpPathCtx]("INVALID_OP_PATH")
	EmptyInitializer      = defineError[EmptyInitializerCtx]("EMPTY_INITIALIZER")
	TargetNotInGraph      = defineError[TargetNotInGraphCtx]("TARGET_NOT_IN_GRAPH")
	UnknownOp             = defineError[UnknownOpCtx]("UNKNOWN_OP")
	TargetExists          = defineError[TargetExistsCtx]("TARGET_EXISTS")
	OutputOutsideTarget   = defineError[OutputOutsideTargetCtx]("OUTPUT_OUTSIDE_TARGET")
	ScriptNotFound        = defineError[ScriptNotFoundCtx]("SCRIPT_NOT_FOUND")
	ProjectionErrors      = defineError[ProjectionErrorsCtx]("PROJECTION_ERRORS")
	DependencyNotAdded    = defineError[DependencyNotAddedCtx]("DEPENDENCY_NOT_ADDED")
	ResolveFailed         = defineError[ResolveFailedCtx]("RESOLVE_FAILED")
)

type NotInRepoCtx struct {
	Cwd      string `json:"cwd"`
	Barkfile string `json:"barkfile"`
}

func (c NotInRepoCtx) Message() string {
	return fmt.Sprintf("not in a bark data repo: no %s in %s or any parent", c.Barkfile, c.Cwd)
}

type PathOutsideRepoCtx struct {
	Path string `json:"path"` // as the user typed it
	Root string `json:"root"`
}

func (c PathOutsideRepoCtx) Message() string {
	return fmt.Sprintf("%s is outside the data repo %s", c.Path, c.Root)
}

type NotABarkfileCtx struct {
	Path string `json:"path"`
}

func (c NotABarkfileCtx) Message() string {
	return fmt.Sprintf("%s is not a barkfile: it must amend @bark/Barkfile.pkl", c.Path)
}

type UnsupportedAPIVersionCtx struct {
	Barkfile  string `json:"barkfile"`
	Version   any    `json:"version"` // as the core has it; nil if it has none
	Supported int    `json:"supported"`
}

func (c UnsupportedAPIVersionCtx) Message() string {
	return fmt.Sprintf("%s uses bark core API version %v, but this CLI supports version %d", c.Barkfile, c.Version, c.Supported)
}

type VirtualDirExistsCtx struct {
	Path string `json:"path"`
}

func (c VirtualDirExistsCtx) Message() string {
	return fmt.Sprintf("%s must not exist: bark uses it for in-memory modules", c.Path)
}

type InvalidOpPathCtx struct {
	Path string `json:"path"`
}

func (c InvalidOpPathCtx) Message() string {
	return fmt.Sprintf("%s: want a repo-relative path without .pkl", c.Path)
}

type EmptyInitializerCtx struct {
	Path string `json:"path"`
}

func (c EmptyInitializerCtx) Message() string {
	return fmt.Sprintf("%s: empty initializer", c.Path)
}

type TargetNotInGraphCtx struct {
	Path string `json:"path"`
}

func (c TargetNotInGraphCtx) Message() string {
	return fmt.Sprintf("%s: not in the graph", c.Path)
}

type UnknownOpCtx struct {
	Op string `json:"op"`
}

func (c UnknownOpCtx) Message() string {
	return fmt.Sprintf("unknown op %q", c.Op)
}

type TargetExistsCtx struct {
	Path string `json:"path"`
}

func (c TargetExistsCtx) Message() string {
	return fmt.Sprintf("%s: already exists", c.Path)
}

type OutputOutsideTargetCtx struct {
	Initializer string `json:"initializer,omitempty"` // empty for an insert
	Target      string `json:"target"`
	Path        string `json:"path"`
}

func (c OutputOutsideTargetCtx) Message() string {
	if c.Initializer == "" {
		return fmt.Sprintf("%s: the initializer writes outside it: %s", c.Target, c.Path)
	}
	return fmt.Sprintf("%s: initializer %s writes outside it: %s", c.Target, c.Initializer, c.Path)
}

type ScriptNotFoundCtx struct {
	Name    string   `json:"name"`
	Scripts []string `json:"scripts"` // what the barkfile declares
}

func (c ScriptNotFoundCtx) Message() string {
	if len(c.Scripts) == 0 {
		return fmt.Sprintf("no script %q: the barkfile declares none", c.Name)
	}
	return fmt.Sprintf("no script %q: the barkfile declares %s", c.Name, strings.Join(c.Scripts, ", "))
}

type ProjectionErrorsCtx struct {
	Errors []coretypes.Problem `json:"errors"` // what the checks raised
}

func (c ProjectionErrorsCtx) Message() string {
	var b strings.Builder
	fmt.Fprintf(&b, "the checks raised %d error(s)", len(c.Errors))
	for _, p := range c.Errors {
		ctx, err := json.Marshal(p.Ctx)
		if err != nil {
			ctx = []byte(err.Error())
		}
		fmt.Fprintf(&b, "\n  %s %s", p.Code, ctx)
	}
	return b.String()
}

type DependencyNotAddedCtx struct {
	Path  string `json:"path"`
	Entry string `json:"entry"` // the line to add by hand
}

func (c DependencyNotAddedCtx) Message() string {
	return fmt.Sprintf("can't edit %s safely, so nothing was written. Add this to its dependencies and run init again:\n  %s", c.Path, c.Entry)
}

type ResolveFailedCtx struct {
	Dir    string `json:"dir"`
	Output string `json:"output"` // what pkl printed
}

func (c ResolveFailedCtx) Message() string {
	return fmt.Sprintf("the files are in place, but `pkl project resolve` failed in %s. Run it again before using bark.\n%s", c.Dir, c.Output)
}
