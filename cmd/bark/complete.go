package main

import (
	"path"

	"github.com/spf13/cobra"

	"github.com/anttikotajarvi/bark/internal/engine"
	"github.com/anttikotajarvi/bark/internal/workspace"
)

// completeWorkspace is the workspace for a completion: TAB must never run a hook.
func completeWorkspace() (*workspace.Workspace, error) {
	ws, err := workspace.FromCwd()
	if err != nil {
		return nil, err
	}
	ws.NoHooks = true
	return ws, nil
}

func completeScript(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveDefault // the script's own args: offer files
	}
	ws, err := completeWorkspace()
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}
	names, err := engine.ScriptNames(ws)
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}

func completePath(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	ws, err := completeWorkspace()
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}
	typed, _ := path.Split(toComplete) // "lots/L" completes inside "lots/"
	dir, err := ws.QueryPath(typed)
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}
	names, err := engine.ChildNodes(ws, dir)
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}
	for i := range names {
		names[i] = typed + names[i]
	}
	return names, cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace
}

func completeInitializer(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	if len(args) == 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp // no path yet, so nothing to look up
	}
	ws, err := completeWorkspace()
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}
	target, err := ws.QueryPath(args[0])
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}
	names, err := engine.InitializerNames(ws, target)
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}
