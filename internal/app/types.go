// Package app declares the apps and commands shared by the CLI and shell.
package app

import (
	"fmt"
	"io"
	"log/slog"

	"dgs-toolbox/internal/config"

	tea "github.com/charmbracelet/bubbletea"
)

// Command describes a leaf command and creates a fresh model each time it is
// selected.
type Command struct {
	// Help is optional long-form CLI help, separate from the picker description.
	Help          string
	ID            string
	Name          string
	Description   string
	New           func() tea.Model
	NewWithConfig func(config.Config, *slog.Logger) tea.Model
	// Flags are command-line options of this command. The CLI registers them
	// on the command's leaf, and a value given at launch is applied to the
	// configuration before the command is built, so it wins over the file.
	Flags []Flag
}

// Report writes something an app knows about itself to stdout instead of
// opening its TUI: what it supports, what it loaded, why a file was rejected.
// The CLI turns each one into a flag on the app's command, so an app adds a
// report without the command hierarchy learning anything app-specific.
type Report struct {
	Flag        string
	Description string
	Run         func(out io.Writer, global config.Config) error
}

// Action is a CLI-only subcommand such as `dgs photo organize <folder>`. It
// reads answers from in and writes progress to out instead of opening the TUI.
type Action struct {
	// Aliases are alternative CLI names for the same action.
	Aliases []string
	// Actions groups CLI subcommands; a group does not run an action itself.
	Actions []Action
	// Help explains examples, argument defaults and effects of this CLI action.
	Help        string
	ID          string
	Usage       string
	Description string
	Args        int
	// MinArgs, when set, accepts that many positional arguments or more,
	// in place of Args' exact count. A selector is one or more terms.
	MinArgs int
	// MaxArgs, when set, caps MinArgs' open end. A directory that defaults
	// to a configured one is none or one, and a second would be a typo
	// worth reporting rather than ignoring.
	MaxArgs int
	Flags   []Flag
	// Run receives the typed values of the action's declared flags.
	Run func(in io.Reader, out io.Writer, args []string, flags Flags) error
	// RunWithConfig is Run for an action that reads the toolbox's own
	// configuration — a generator root, a destination directory — the same
	// way Command.NewWithConfig is New for a command that does. An action
	// declaring it is called through it, and Run is not consulted.
	RunWithConfig func(in io.Reader, out, errOut io.Writer, args []string, flags Flags, global config.Config) error
}

// App describes a command domain and its leaf commands.
type App struct {
	// Help explains a command group when it does not launch a direct leaf.
	Help        string
	ID          string
	Name        string
	Description string
	// ConfigPart describes the app configuration file, when it has one.
	ConfigPart config.Registration
	// Direct exposes an app with one command as `dgs <app>` and launches that
	// command immediately instead of opening an app-scoped picker.
	Direct   bool
	Commands []Command
	// Reports are the app's non-interactive outputs, exposed as flags on its
	// command.
	Reports []Report
	// Actions are non-interactive subcommands that take positional arguments
	// and run in the shell. They are not listed in the TUI picker.
	Actions []Action
}

// Launch identifies the navigation root selected by the CLI. Empty fields
// mean the global picker; App alone means a domain picker; both fields mean a
// direct leaf command.
type Launch struct {
	App        string
	Command    string
	ConfigPath string
	Flags      Flags
	Logger     *slog.Logger
}

// Runner is injected into the command tree to keep CLI tests independent of a
// terminal and to make the boundary between Cobra and Bubble Tea explicit.
type Runner func(Launch) error

// Check reports a declaration the CLI cannot run as written: a workspace
// flag that is not a string with Apply (it sets the configuration), an action
// flag with Apply (it is handed to the action), a leaf action without exactly
// one of Run and RunWithConfig, a direct app without exactly one command, a group that runs or takes flags, and a report
// flag a workspace flag of the same command also names.
func (a App) Check() error {
	if name := a.ConfigPart.Name(); name != "" && name != a.ID {
		return fmt.Errorf("dgs %s: configuration part has name %s", a.ID, name)
	}
	if a.Direct && len(a.Commands) != 1 {
		return fmt.Errorf("dgs %s: a direct app has exactly one command", a.ID)
	}
	names := map[string]bool{}
	for _, report := range a.Reports {
		names[report.Flag] = true
	}
	for _, command := range a.Commands {
		for _, flag := range command.Flags {
			if flag.Apply == nil || flag.Kind != KindString {
				return fmt.Errorf("dgs %s %s --%s: a workspace flag is a string with Apply", a.ID, command.ID, flag.Name)
			}
			if a.Direct && names[flag.Name] {
				return fmt.Errorf("dgs %s --%s: a report and a workspace flag share the name", a.ID, flag.Name)
			}
			if flag.Actions && !a.Direct {
				return fmt.Errorf("dgs %s %s --%s: only a direct app's workspace flag reaches its actions", a.ID, command.ID, flag.Name)
			}
		}
	}
	shared := map[string]bool{}
	if a.Direct {
		for _, flag := range a.Commands[0].Flags {
			shared[flag.Name] = flag.Actions
		}
	}
	return checkActions(a.ID, a.Actions, shared)
}

// checkActions checks actions under path. shared are a direct app's
// workspace flags that reach every action.
func checkActions(path string, actions []Action, shared map[string]bool) error {
	for _, action := range actions {
		where := path + " " + action.ID
		if len(action.Actions) > 0 {
			if action.Run != nil || action.RunWithConfig != nil || len(action.Flags) > 0 {
				return fmt.Errorf("dgs %s: a group neither runs nor takes flags", where)
			}
			if err := checkActions(where, action.Actions, shared); err != nil {
				return err
			}
			continue
		}
		if (action.Run == nil) == (action.RunWithConfig == nil) {
			return fmt.Errorf("dgs %s: an action has exactly one of Run and RunWithConfig", where)
		}
		for _, flag := range action.Flags {
			if flag.Apply != nil || flag.Actions {
				return fmt.Errorf("dgs %s --%s: an action flag has no Apply and does not reach other actions", where, flag.Name)
			}
			if shared[flag.Name] {
				return fmt.Errorf("dgs %s --%s: the workspace already gives this flag to every action", where, flag.Name)
			}
		}
	}
	return nil
}
