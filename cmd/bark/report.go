package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/apple/pkl-go/pkl"

	"github.com/anttikotajarvi/bark/cmd/bark/barkerr"
)

// Exit codes.
const (
	exitExpected = 1  // a BarkError, or the user's Pkl failing
	exitUsage    = 2  // cobra rejected the command line
	exitSystem   = 70 // anything else: I/O, pkl server, bark bugs
)

// report prints err by class and returns the exit code.
func report(w io.Writer, err error, f flags) int {
	var be barkerr.BarkError
	var ev *pkl.EvalError
	switch {
	case errors.As(err, &be):
		fmt.Fprintf(w, "error[%s]: %v\n", be.Code(), err)
		if f.verbose {
			if js, err := json.MarshalIndent(be, "", "  "); err == nil {
				fmt.Fprintf(w, "%s\n", js)
			}
			if cause := errors.Unwrap(be); cause != nil {
				fmt.Fprintf(w, "cause: %v\n", cause)
			}
		}
		return exitExpected
	case errors.As(err, &ev):
		fmt.Fprintln(w, ev.ErrorOutput)
		return exitExpected
	case !f.ran:
		fmt.Fprintf(w, "error: %v\nRun 'bark --help' for usage.\n", err)
		return exitUsage
	default:
		fmt.Fprintf(w, "internal error: %v\n", err)
		return exitSystem
	}
}
