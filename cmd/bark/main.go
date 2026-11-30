// Command bark runs the bark pipeline by driving the bark-core Pkl package
// through `pkl server`. See cli-revision.md.
package main

import (
	"fmt"
	"os"
)

const usage = `usage: bark <command> [arguments]

commands:
  project    run the projection pipeline on a data repo (not implemented)
`

func project() {
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Print(usage)
		return 0
	case "project":
		fmt.Fprintln(os.Stderr, "bark project: not implemented yet")
		return 1
	default:
		fmt.Fprintf(os.Stderr, "bark: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}
