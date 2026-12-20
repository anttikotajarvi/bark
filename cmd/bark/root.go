package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/anttikotajarvi/bark/cmd/bark/repo"
)

// flags are the persistent flags every command sees.
type flags struct {
	noHooks bool
	verbose bool
	ran     bool // set once the command line is accepted, so usage errors can be told apart
}

func newRootCmd(f *flags) *cobra.Command {
	root := &cobra.Command{
		Use:              "bark",
		Short:            "Work with a bark data repo",
		SilenceUsage:     true, // errors are not usage mistakes
		SilenceErrors:    true, // report prints them
		PersistentPreRun: func(*cobra.Command, []string) { f.ran = true },
	}
	root.PersistentFlags().BoolVar(&f.noHooks, "no-hooks", false, "fail any hook read, for a reproducible run")
	root.PersistentFlags().BoolVarP(&f.verbose, "verbose", "v", false, "show error context and causes")
	root.AddCommand(newRootDirCmd())
	return root
}

// newRootDirCmd prints the data repo root, like `git rev-parse --show-toplevel`.
func newRootDirCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "root",
		Short: "Print the data repo root",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			r, err := repo.FromCwd()
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), r.Root)
			return nil
		},
	}
}
