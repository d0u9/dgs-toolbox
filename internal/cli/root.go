package cli

import (
	"encoding/json"
	"fmt"
	"slices"

	dgsapp "dgs-toolbox/internal/app"
	"dgs-toolbox/internal/buildinfo"
	"dgs-toolbox/internal/config"

	"github.com/spf13/cobra"
)

// NewRootCommand builds the dgs command hierarchy from the same app registry
// rendered by the TUI. The runner is injected so routing can be tested without
// opening a terminal.
func NewRootCommand(apps []dgsapp.App, run dgsapp.Runner) *cobra.Command {
	var exportConfig bool
	var configPath string
	root := &cobra.Command{
		Use:           "dgs",
		Short:         "A small workflow toolbox",
		Long:          rootHelp,
		Version:       buildinfo.String(),
		SilenceErrors: true,
		SilenceUsage:  true,
		Args: func(command *cobra.Command, args []string) error {
			if exportConfig {
				return cobra.MaximumNArgs(1)(command, args)
			}
			return cobra.NoArgs(command, args)
		},
		RunE: func(command *cobra.Command, args []string) error {
			if exportConfig {
				destination := ""
				if len(args) == 1 {
					destination = args[0]
				}
				written, skipped, err := config.ExportDefault(destination)
				for _, path := range written {
					fmt.Fprintf(command.OutOrStdout(), "Wrote %s\n", path)
				}
				for _, path := range skipped {
					fmt.Fprintf(command.OutOrStdout(), "Kept %s, which exists\n", path)
				}
				return err
			}
			return run(dgsapp.Launch{ConfigPath: configPath})
		},
	}
	root.Flags().BoolVar(&exportConfig, "export-config", false, "write a default config.json for every command into a directory")
	root.PersistentFlags().StringVarP(&configPath, "config", "c", "", "read configuration from this directory")

	for _, app := range apps {
		root.AddCommand(newAppCommand(app, run, &configPath))
	}
	return root
}

func newAppCommand(app dgsapp.App, run dgsapp.Runner, configPath *string) *cobra.Command {
	if app.Direct && len(app.Commands) == 1 {
		leaf := app.Commands[0]
		command := &cobra.Command{
			Use:   app.ID,
			Short: app.Description,
			Long:  leaf.Help,
			Args:  cobra.NoArgs,
		}
		if command.Long == "" {
			command.Long = app.Help
		}
		chosen := addReports(command, app.Reports)
		given := addFlags(command, leaf.Flags)
		command.RunE = func(cmd *cobra.Command, _ []string) error {
			if report, ok := chosen(); ok {
				return runReport(cmd, report, *configPath, app.ID, leaf.Flags)
			}
			return run(dgsapp.Launch{App: app.ID, Command: leaf.ID, ConfigPath: *configPath, Flags: given(cmd)})
		}
		addActions(command, app.ID, app.Actions, configPath, nil)
		return command
	}
	command := &cobra.Command{
		Use:   app.ID,
		Short: app.Description,
		Long:  app.Help,
		Args:  cobra.NoArgs,
	}
	chosen := addReports(command, app.Reports)
	command.RunE = func(cmd *cobra.Command, _ []string) error {
		if report, ok := chosen(); ok {
			return runReport(cmd, report, *configPath, app.ID, nil)
		}
		if len(app.Commands) == 0 {
			// Nothing to open: an app of Actions alone lists them.
			return cmd.Help()
		}
		return run(dgsapp.Launch{App: app.ID, ConfigPath: *configPath})
	}

	for _, leaf := range app.Commands {
		leaf := leaf
		sub := &cobra.Command{
			Use:   leaf.ID,
			Short: leaf.Description,
			Long:  leaf.Help,
			Args:  cobra.NoArgs,
		}
		given := addFlags(sub, leaf.Flags)
		sub.RunE = func(cmd *cobra.Command, _ []string) error {
			return run(dgsapp.Launch{App: app.ID, Command: leaf.ID, ConfigPath: *configPath, Flags: given(cmd)})
		}
		command.AddCommand(sub)
	}
	addActions(command, app.ID, app.Actions, configPath, app.Commands)
	return command
}

// addActions registers an app's shell-only subcommands.
func addActions(command *cobra.Command, part string, actions []dgsapp.Action, configPath *string, workspaces []dgsapp.Command) {
	for _, action := range actions {
		action := action
		if len(action.Actions) > 0 {
			group := &cobra.Command{Use: action.ID, Short: action.Description, Long: action.Help}
			addActions(group, part, action.Actions, configPath, nil)
			command.AddCommand(group)
			continue
		}
		sub := &cobra.Command{
			Use:     action.ID + " " + action.Usage,
			Aliases: action.Aliases,
			Short:   action.Description,
			Long:    action.Help,
			Args:    actionArgs(action),
			RunE: func(cmd *cobra.Command, args []string) error {
				flags := make(map[string]string, len(action.Flags)+1)
				var givenNames []string
				for _, flag := range action.Flags {
					if cmd.Flags().Changed(flag.Name) {
						givenNames = append(givenNames, flag.Name)
					}
				}
				encodedGiven, _ := json.Marshal(givenNames)
				flags[dgsapp.GivenFlags] = string(encodedGiven)
				for _, flag := range action.Flags {
					if flag.Repeatable {
						values, err := cmd.Flags().GetStringArray(flag.Name)
						if err != nil {
							return err
						}
						encoded, err := json.Marshal(values)
						if err != nil {
							return err
						}
						flags[flag.Name] = string(encoded)
					} else {
						flags[flag.Name] = cmd.Flags().Lookup(flag.Name).Value.String()
					}
				}
				if action.RunWithConfig != nil {
					global, err := loadWithFlags(cmd, *configPath, part, workspaceFlags(workspaces, action.ID))
					if err != nil {
						return err
					}
					return action.RunWithConfig(cmd.InOrStdin(), cmd.OutOrStdout(), args, flags, global)
				}
				return action.Run(cmd.InOrStdin(), cmd.OutOrStdout(), args, flags)
			},
		}
		sub.ValidArgsFunction = func(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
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
		for _, flag := range action.Flags {
			if flag.Repeatable {
				sub.Flags().StringArrayP(flag.Name, flag.Shorthand, nil, flag.Usage)
			} else if flag.Bool {
				sub.Flags().BoolP(flag.Name, flag.Shorthand, flag.Default == "true", flag.Usage)
			} else {
				sub.Flags().StringP(flag.Name, flag.Shorthand, flag.Default, flag.Usage)
				sub.Flags().Lookup(flag.Name).NoOptDefVal = flag.Bare
			}
		}
		for _, flag := range action.Flags {
			if flag.Complete == nil {
				continue
			}
			complete := flag.Complete
			err := sub.RegisterFlagCompletionFunc(flag.Name, func(_ *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
				global, err := config.LoadFor(*configPath, part)
				if err != nil {
					return nil, cobra.ShellCompDirectiveError | cobra.ShellCompDirectiveNoFileComp
				}
				values, err := complete(prefix, global)
				if err != nil {
					return nil, cobra.ShellCompDirectiveError | cobra.ShellCompDirectiveNoFileComp
				}
				return values, cobra.ShellCompDirectiveNoFileComp
			})
			if err != nil {
				panic(err)
			}
		}

		// An action may share a workspace's name: positional arguments run
		// the action; no arguments or action flags retain the TUI entry point.
		for _, workspace := range command.Commands() {
			if workspace.Name() != action.ID {
				continue
			}
			launch := workspace.RunE
			execute, validate := sub.RunE, sub.Args
			actionRequested := func(cmd *cobra.Command, args []string) bool {
				if len(args) > 0 {
					return true
				}
				for _, flag := range action.Flags {
					if cmd.Flags().Changed(flag.Name) {
						return true
					}
				}
				return false
			}
			sub.Args = func(cmd *cobra.Command, args []string) error {
				if actionRequested(cmd, args) {
					return validate(cmd, args)
				}
				return nil
			}
			sub.RunE = func(cmd *cobra.Command, args []string) error {
				if actionRequested(cmd, args) {
					return execute(cmd, args)
				}
				return launch(cmd, args)
			}
			// AddFlagSet keeps the first of two flags with one name, which
			// would leave the workspace reading a value nobody sets.
			for _, flag := range action.Flags {
				if workspace.Flags().Lookup(flag.Name) != nil {
					panic(fmt.Sprintf("dgs %s %s: action and workspace both define --%s", part, action.ID, flag.Name))
				}
			}
			sub.Flags().AddFlagSet(workspace.Flags())
			command.RemoveCommand(workspace)
			break
		}
		command.AddCommand(sub)
	}
}

// actionArgs is how many positional arguments an action takes: exactly
// Args; at least MinArgs when it accepts a variable number, since a selector
// is one or more terms; or between the two when it also has a ceiling, since
// a directory that defaults to a configured one is none or one.
func actionArgs(action dgsapp.Action) cobra.PositionalArgs {
	switch {
	case action.MaxArgs > 0:
		return cobra.RangeArgs(action.MinArgs, action.MaxArgs)
	case action.MinArgs > 0:
		return cobra.MinimumNArgs(action.MinArgs)
	}
	return cobra.ExactArgs(action.Args)
}

// addFlags registers a command's flags and returns the ones given on the
// command line, so flags left out keep the configured values.
func addFlags(command *cobra.Command, flags []dgsapp.Flag) func(*cobra.Command) map[string]string {
	for _, flag := range flags {
		command.Flags().String(flag.Name, "", flag.Usage)
	}
	return func(cmd *cobra.Command) map[string]string {
		var given map[string]string
		for _, flag := range flags {
			if value, supplied := workspaceValue(cmd, flag.Name); supplied {
				if given == nil {
					given = map[string]string{}
				}
				given[flag.Name] = value
			}
		}
		return given
	}
}

func workspaceValue(command *cobra.Command, name string) (string, bool) {
	if !command.Flags().Changed(name) {
		return "", false
	}
	return command.Flags().Lookup(name).Value.String(), true
}

func workspaceFlags(workspaces []dgsapp.Command, id string) []dgsapp.Flag {
	if index := slices.IndexFunc(workspaces, func(workspace dgsapp.Command) bool { return workspace.ID == id }); index >= 0 {
		return workspaces[index].Flags
	}
	return nil
}

// addReports turns an app's reports into flags on its command and returns the
// one the caller asked for. A report answers on stdout and never opens the TUI.
func addReports(command *cobra.Command, reports []dgsapp.Report) func() (dgsapp.Report, bool) {
	selected := make([]bool, len(reports))
	for index, report := range reports {
		command.Flags().BoolVar(&selected[index], report.Flag, false, report.Description)
	}
	return func() (dgsapp.Report, bool) {
		for index, chosen := range selected {
			if chosen {
				return reports[index], true
			}
		}
		return dgsapp.Report{}, false
	}
}

// runReport loads the configuration the report reads and writes it to stdout.
func runReport(command *cobra.Command, report dgsapp.Report, configPath, app string, flags []dgsapp.Flag) error {
	global, err := loadWithFlags(command, configPath, app, flags)
	if err != nil {
		return err
	}
	return report.Run(command.OutOrStdout(), global)
}

func loadWithFlags(command *cobra.Command, path, part string, flags []dgsapp.Flag) (config.Config, error) {
	global, err := config.LoadFor(path, part)
	if err != nil {
		return global, err
	}
	err = config.ApplyFlags(&global, flags, func(name string) (string, bool) {
		return workspaceValue(command, name)
	})
	return global, err
}

const rootHelp = `A workflow toolbox with terminal workspaces, local web pages and CLI actions.

Examples:
  dgs                         Open the command picker.
  dgs photo                   Open the Photo picker.
  dgs photo import            Open a workspace directly.
  dgs conf --check            Run a CLI report, print results, and return.
  dgs photo encode --help     Read help without starting a workspace.
  dgs completion bash         Generate Bash completion.
  dgs completion zsh          Generate Zsh completion.
  dgs --export-config /path/to/config-directory

--export-config writes a default <part>/config.json for each app. With no
argument it uses the working directory; existing files are kept.
Configuration directory selection: --config / -c, then DGS_TOOLBOX_CONFIG,
then $XDG_CONFIG_HOME/dgs-toolbox (or ~/.config/dgs-toolbox).
Each app reads its own <part>/config.json. Command flags override configuration
for this process only. Omitted flags retain configured values.

In terminal forms, Tab / Shift+Tab move focus and Enter edits or selects.
Arrow keys and h j k l navigate; printable keys belong to an active editor.
Esc backs out of an interaction; leaving a workspace and quitting are confirmed.
Ctrl+C requests a safe-default exit confirmation; Ctrl+Z suspends the process.
CLI actions are listed below but do not appear in the interactive picker.`
