package cli

import (
	"fmt"

	dgsapp "dgs-toolbox/internal/app"
	"dgs-toolbox/internal/atomicfile"
	"dgs-toolbox/internal/buildinfo"
	"dgs-toolbox/internal/config"

	"github.com/spf13/cobra"
)

// NewRootCommand builds the dgs command hierarchy from the same app registry
// rendered by the TUI. The runner is injected so routing can be tested without
// opening a terminal.
func NewRootCommand(apps []dgsapp.App, run dgsapp.Runner) *cobra.Command {
	registry := dgsapp.ConfigRegistry(apps)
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
				written, skipped, err := registry.ExportDefault(destination, createConfigFile)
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
		if err := app.Check(); err != nil {
			panic(err)
		}
		root.AddCommand(newAppCommand(app, run, commandConfig{registry: registry, path: &configPath}))
	}
	return root
}

// createConfigFile is the config.Create of --export-config.
func createConfigFile(path string, data []byte) error {
	return atomicfile.Create(path, data, 0o755, atomicfile.Options{Mode: 0o600, Durability: atomicfile.Truth})
}

func newAppCommand(app dgsapp.App, run dgsapp.Runner, cfg commandConfig) *cobra.Command {
	if app.Direct {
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
		// The workspace flags marked Actions set the configuration for every
		// command under the app; the rest are the workspace's alone. Both
		// keep declaration order, the order they are applied in.
		var flags, sharedFlags registeredFlags
		for _, flag := range leaf.Flags {
			set := command.Flags()
			if flag.Actions {
				set = command.PersistentFlags()
			}
			one := addFlags(set, []dgsapp.Flag{flag})
			flags = flags.with(one)
			if flag.Actions {
				sharedFlags = sharedFlags.with(one)
			}
		}
		command.RunE = func(cmd *cobra.Command, _ []string) error {
			if report, ok := chosen(); ok {
				return runReport(cmd, report, cfg, app.ID, flags)
			}
			return run(dgsapp.Launch{App: app.ID, Command: leaf.ID, ConfigPath: *cfg.path, Flags: flags.given(cmd)})
		}
		addActions(command, app.ID, app.Actions, cfg, nil, sharedFlags)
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
			return runReport(cmd, report, cfg, app.ID, registeredFlags{})
		}
		if len(app.Commands) == 0 {
			// Nothing to open: an app of Actions alone lists them.
			return cmd.Help()
		}
		return run(dgsapp.Launch{App: app.ID, ConfigPath: *cfg.path})
	}

	workspaces := make(map[string]registeredFlags, len(app.Commands))
	for _, leaf := range app.Commands {
		sub := &cobra.Command{
			Use:   leaf.ID,
			Short: leaf.Description,
			Long:  leaf.Help,
			Args:  cobra.NoArgs,
		}
		flags := addFlags(sub.Flags(), leaf.Flags)
		workspaces[leaf.ID] = flags
		sub.RunE = func(cmd *cobra.Command, _ []string) error {
			return run(dgsapp.Launch{App: app.ID, Command: leaf.ID, ConfigPath: *cfg.path, Flags: flags.given(cmd)})
		}
		command.AddCommand(sub)
	}
	addActions(command, app.ID, app.Actions, cfg, workspaces, registeredFlags{})
	return command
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
func runReport(command *cobra.Command, report dgsapp.Report, cfg commandConfig, app string, flags registeredFlags) error {
	global, err := cfg.loadWithFlags(command, app, flags)
	if err != nil {
		return err
	}
	return report.Run(command.OutOrStdout(), global)
}

type commandConfig struct {
	registry config.Registry
	path     *string
}

func (c commandConfig) loadWithFlags(command *cobra.Command, part string, flags registeredFlags) (config.Config, error) {
	global, err := c.registry.LoadFor(*c.path, part)
	if err != nil {
		return global, err
	}
	return global, flags.given(command).Apply(&global)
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
