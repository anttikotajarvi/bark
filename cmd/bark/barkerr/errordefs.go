// User error kinds: one defineError line, one context struct and its Message each.

package barkerr

import "fmt"

var (
	NotInRepo = defineError[NotInRepoCtx]("NOT_IN_REPO")
)

type NotInRepoCtx struct {
	Cwd      string `json:"cwd"`
	Barkfile string `json:"barkfile"`
}

func (c NotInRepoCtx) Message() string {
	return fmt.Sprintf("not in a bark data repo: no %s in %s or any parent", c.Barkfile, c.Cwd)
}
