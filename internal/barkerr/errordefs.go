// User error kinds: one defineError line, one context struct and its Message each.

package barkerr

import "fmt"

var (
	NotInRepo           = defineError[NotInRepoCtx]("NOT_IN_REPO")
	InvalidOpPath       = defineError[InvalidOpPathCtx]("INVALID_OP_PATH")
	EmptyInitializer    = defineError[EmptyInitializerCtx]("EMPTY_INITIALIZER")
	TargetNotInGraph    = defineError[TargetNotInGraphCtx]("TARGET_NOT_IN_GRAPH")
	UnknownOp           = defineError[UnknownOpCtx]("UNKNOWN_OP")
	TargetExists        = defineError[TargetExistsCtx]("TARGET_EXISTS")
	OutputOutsideTarget = defineError[OutputOutsideTargetCtx]("OUTPUT_OUTSIDE_TARGET")
)

type NotInRepoCtx struct {
	Cwd      string `json:"cwd"`
	Barkfile string `json:"barkfile"`
}

func (c NotInRepoCtx) Message() string {
	return fmt.Sprintf("not in a bark data repo: no %s in %s or any parent", c.Barkfile, c.Cwd)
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
	Initializer string `json:"initializer"`
	Target      string `json:"target"`
	Path        string `json:"path"`
}

func (c OutputOutsideTargetCtx) Message() string {
	return fmt.Sprintf("%s: initializer %s writes outside it: %s", c.Target, c.Initializer, c.Path)
}
