package cli

import (
	"fmt"
	"slices"

	dgsapp "dgs-toolbox/internal/app"

	"github.com/spf13/cobra"
)

// addActions registers an app's shell-only subcommands. An action's
// configuration takes the flags of the workspace it shares a name with, or
// else shared, a direct app's workspace flags.
func addActions(command *cobra.Command, part string, actions []dgsapp.Action, cfg commandConfig, workspaces map[string]registeredFlags, shared registeredFlags) {
	for _, action := range actions {
		if len(action.Actions) > 0 {
			group := &cobra.Command{Use: action.ID, Short: action.Description, Long: action.Help}
			addActions(group, part, action.Actions, cfg, nil, shared)
			command.AddCommand(group)
			continue
		}
		workspace, ok := workspaces[action.ID]
		if !ok {
			workspace = shared
		}
		sub := newActionCommand(action, part, cfg, workspace)
		mergeActionWithWorkspace(command, sub, action, part)
		command.AddCommand(sub)
	}
}

func newActionCommand(action dgsapp.Action, part string, cfg commandConfig, workspace registeredFlags) *cobra.Command {
	sub := &cobra.Command{
		Use:               action.ID + " " + action.Usage,
		Aliases:           action.Aliases,
		Short:             action.Description,
		Long:              action.Help,
		Args:              actionArgs(action),
		ValidArgsFunction: actionCompletionArgs(action),
	}
	options := addFlags(sub.Flags(), action.Flags)
	sub.RunE = func(cmd *cobra.Command, args []string) error {
		flags := options.given(cmd)
		if action.RunWithConfig == nil {
			if cfg.start != nil {
				global, err := cfg.registry.LoadFor(*cfg.path, "")
				if err != nil {
					return err
				}
				cfg.startLogging(global)
			}
			return action.Run(cmd.InOrStdin(), cmd.OutOrStdout(), args, flags)
		}
		global, err := cfg.loadWithFlags(cmd, part, workspace)
		if err != nil {
			return err
		}
		cfg.startLogging(global)
		return action.RunWithConfig(cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr(), args, flags, global)
	}
	addActionFlagCompletions(sub, action.Flags, cfg, part, workspace)
	return sub
}

func actionCompletionArgs(action dgsapp.Action) func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return func(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
		max := action.Args
		if action.MaxArgs > 0 {
			max = action.MaxArgs
		} else if action.MinArgs > 0 {
			return nil, cobra.ShellCompDirectiveDefault
		}
		if len(args) >= max {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return nil, cobra.ShellCompDirectiveDefault
	}
}

// addActionFlagCompletions completes an action's flag values from the
// configuration as the action would read it, workspace flags applied.
func addActionFlagCompletions(command *cobra.Command, flags []dgsapp.Flag, cfg commandConfig, part string, workspace registeredFlags) {
	for _, flag := range flags {
		if flag.Complete == nil {
			continue
		}
		err := command.RegisterFlagCompletionFunc(flag.Name, func(cmd *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
			global, err := cfg.loadWithFlags(cmd, part, workspace)
			if err != nil {
				return nil, cobra.ShellCompDirectiveError | cobra.ShellCompDirectiveNoFileComp
			}
			values, err := flag.Complete(prefix, global)
			if err != nil {
				return nil, cobra.ShellCompDirectiveError | cobra.ShellCompDirectiveNoFileComp
			}
			return values, cobra.ShellCompDirectiveNoFileComp
		})
		if err != nil {
			panic(err)
		}
	}
}

// A shared command name routes to the action when it has positional arguments
// or action flags. The other invocations launch the workspace.
func mergeActionWithWorkspace(parent, sub *cobra.Command, action dgsapp.Action, part string) {
	children := parent.Commands()
	index := slices.IndexFunc(children, func(cmd *cobra.Command) bool { return cmd.Name() == action.ID })
	if index < 0 {
		return
	}
	workspace := children[index]
	launch := workspace.RunE
	execute, validate := sub.RunE, sub.Args
	requested := func(cmd *cobra.Command, args []string) bool {
		return len(args) > 0 || slices.ContainsFunc(action.Flags, func(flag dgsapp.Flag) bool {
			return cmd.Flags().Changed(flag.Name)
		})
	}
	sub.Args = func(cmd *cobra.Command, args []string) error {
		if requested(cmd, args) {
			return validate(cmd, args)
		}
		return nil
	}
	sub.RunE = func(cmd *cobra.Command, args []string) error {
		if requested(cmd, args) {
			return execute(cmd, args)
		}
		return launch(cmd, args)
	}
	for _, flag := range action.Flags {
		if workspace.Flags().Lookup(flag.Name) != nil {
			panic(fmt.Sprintf("dgs %s %s: action and workspace both define --%s", part, action.ID, flag.Name))
		}
	}
	sub.Flags().AddFlagSet(workspace.Flags())
	parent.RemoveCommand(workspace)
}

// actionArgs is how many positional arguments an action takes: exactly
// Args, at least MinArgs, or between MinArgs and MaxArgs.
func actionArgs(action dgsapp.Action) cobra.PositionalArgs {
	switch {
	case action.MaxArgs > 0:
		return cobra.RangeArgs(action.MinArgs, action.MaxArgs)
	case action.MinArgs > 0:
		return cobra.MinimumNArgs(action.MinArgs)
	}
	return cobra.ExactArgs(action.Args)
}
