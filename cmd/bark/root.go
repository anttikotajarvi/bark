package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/anttikotajarvi/bark/internal/barkerr"
	"github.com/anttikotajarvi/bark/internal/engine"
	"github.com/anttikotajarvi/bark/internal/ops"
	"github.com/anttikotajarvi/bark/internal/workspace"
)

// flags are the persistent flags every command sees.
type flags struct {
	noHooks bool
	verbose bool
	ran     bool // set once the command line is accepted, so usage errors can be told apart
}

func new_BARK_cmd(f *flags) *cobra.Command {
	root := &cobra.Command{
		Use:              "bark",
		Short:            "Work with a bark data repo",
		Version:          bark_VERSION(),
		SilenceUsage:     true, // errors are not usage mistakes
		SilenceErrors:    true, // report prints them
		PersistentPreRun: func(*cobra.Command, []string) { f.ran = true },
	}
	root.PersistentFlags().BoolVar(&f.noHooks, "no-hooks", false, "fail any hook read, for a reproducible run")
	root.PersistentFlags().BoolVarP(&f.verbose, "verbose", "v", false, "show error context and causes")
	root.AddCommand(new_INIT_cmd(), new_ROOT_cmd(), new_ADD_cmd(f), new_INSERT_cmd(f), new_RUN_cmd(f), new_PROJECT_cmd(f))
	return root
}

func new_INIT_cmd() *cobra.Command {
	var only string
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Set up the current directory as a data repo",
		Long: `Set up the current directory as a data repo.

Creates PklProject with the bark dependency, and .bark/bark.pkl. Existing files are
kept; an existing PklProject only gains the dependency.`,
		// Checks --only here, so a bad value counts as a usage mistake.
		Args: func(cmd *cobra.Command, args []string) error {
			if only != "" && only != "repo" && only != "bark" {
				return fmt.Errorf("--only must be repo or bark, not %q", only)
			}
			return cobra.NoArgs(cmd, args)
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			return engine.Init(cwd, only != "bark", only != "repo", cmd.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&only, "only", "", "set up just one part: repo (PklProject) or bark (.bark/)")
	cmd.RegisterFlagCompletionFunc("only", cobra.FixedCompletions([]string{"repo", "bark"}, cobra.ShellCompDirectiveNoFileComp))
	return cmd
}

func new_ROOT_cmd() *cobra.Command {
	return &cobra.Command{
		Use:   "root",
		Short: "Print the data repo root",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			r, err := workspace.FromCwd()
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), r.Root)
			return nil
		},
	}
}

func new_ADD_cmd(f *flags) *cobra.Command {
	var initializer string
	cmd := &cobra.Command{
		Use:   "add <path>",
		Short: "Create a path in the graph by running its initializer",
		Long: `Create a path in the graph by running its initializer.

<path> is relative to the current directory. A leading / means the data repo root.`,
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completePath,
		RunE: func(_ *cobra.Command, args []string) error {
			ws, err := workspace.FromCwd()
			if err != nil {
				return err
			}
			ws.NoHooks = f.noHooks
			target, err := ws.QueryPath(args[0])
			if err != nil {
				return err
			}
			op, err := ops.NewAdd(target, initializer)
			if err != nil {
				return err
			}
			return engine.RunOps(ws, []ops.Op{op})
		},
	}
	cmd.Flags().StringVar(&initializer, "init", "default", "initializer to run")
	cmd.RegisterFlagCompletionFunc("init", completeInitializer)
	return cmd
}

func new_INSERT_cmd(f *flags) *cobra.Command {
	var initializer string
	cmd := &cobra.Command{
		Use:   "insert <path> --init <file>",
		Short: "Create any path by running an initializer file",
		Long: `Create any path by running an initializer file. The path need not be in the graph.

<path> and <file> are relative to the current directory. A leading / means the data repo root.`,
		DisableFlagsInUseLine: true,
		// Checks --init here, so leaving it out counts as a usage mistake.
		Args: func(cmd *cobra.Command, args []string) error {
			if initializer == "" {
				return errors.New("--init is required: the initializer file to run")
			}
			return cobra.ExactArgs(1)(cmd, args)
		},
		RunE: func(_ *cobra.Command, args []string) error {
			ws, err := workspace.FromCwd()
			if err != nil {
				return err
			}
			ws.NoHooks = f.noHooks
			target, err := ws.QueryPath(args[0])
			if err != nil {
				return err
			}
			initPath, err := ws.QueryPath(initializer)
			if err != nil {
				return err
			}
			return engine.RunInsert(ws, target, string(initPath))
		},
	}
	cmd.Flags().StringVar(&initializer, "init", "", "initializer file to run")
	cmd.MarkFlagFilename("init", "pkl")
	return cmd
}

func new_RUN_cmd(f *flags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "run [flags] <script> [args...]",
		Short: "Run a script from the barkfile",
		Long: `Run a script from the barkfile.

Everything after <script> goes to the script as is, so bark's own flags go before it.`,
		Args:                  cobra.MinimumNArgs(1),
		ValidArgsFunction:     completeScript,
		DisableFlagsInUseLine: true,
		RunE: func(_ *cobra.Command, args []string) error {
			ws, err := workspace.FromCwd()
			if err != nil {
				return err
			}
			ws.NoHooks = f.noHooks
			return engine.RunScript(ws, args[0], args[1:])
		},
	}
	cmd.Flags().SetInterspersed(false)
	return cmd
}

func new_PROJECT_cmd(f *flags) *cobra.Command {
	return &cobra.Command{
		Use:   "project",
		Short: "Project the data repo and print the output as JSON",
		Long: `Project the data repo and print the output as JSON.

Fails if the checks raise errors, but still prints the output.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ws, err := workspace.FromCwd()
			if err != nil {
				return err
			}
			ws.NoHooks = f.noHooks
			out, err := engine.FullProject(ws)
			if err != nil {
				return err
			}
			enc := json.NewEncoder(cmd.OutOrStdout())
			enc.SetIndent("", "  ")
			enc.SetEscapeHTML(false)
			if err := enc.Encode(out); err != nil {
				return err
			}
			if len(out.Result.Errors) > 0 {
				return barkerr.ProjectionErrors(barkerr.ProjectionErrorsCtx{Errors: out.Result.Errors})
			}
			return nil
		},
	}
}
