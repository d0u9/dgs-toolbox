package conf

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"

	dgsapp "dgs-toolbox/internal/app"
	"dgs-toolbox/internal/config"
	rcli "github.com/d0u9/rhumb/cli"
)

// The command-line half of dgs conf is rhumb's: these adapt dgs's
// configuration to the settings rhumb's commands take, and offer the flags
// rhumb declares for them.

func settings(g config.Config) rcli.Settings {
	return rcli.Settings{Root: g.ConfRoot(), Secrets: g.ConfSecrets(), ExportDir: g.ConfExportDir(), Deploy: configBundleOptions(g)}
}

// confDefaults names the conf setting a rhumb flag defaults to in dgs, by
// flag name, or by command and flag name where one command differs.
var confDefaults = map[string]string{
	"export to":    "conf.export.dir",
	"services":     "conf.services",
	"install-root": "conf.install_root",
	"label-prefix": "conf.label_prefix",
	"tool":         "conf.tool, else " + config.DefaultConfTool,
}

// rhumbCommand is rhumb's command at path, which dgs offers as an action.
func rhumbCommand(path ...string) rcli.Command {
	c, ok := rcli.Lookup(path...)
	if !ok {
		panic("rhumb has no command " + strings.Join(path, " "))
	}
	return c
}

// rhumbFlags offers the flags rhumb's command at path declares, or only
// those named, each with the conf setting it defaults to, if any.
func rhumbFlags(path []string, only ...string) []dgsapp.ActionFlag {
	c := rhumbCommand(path...)
	var flags []dgsapp.ActionFlag
	for _, o := range c.Options {
		if len(only) > 0 && !slices.Contains(only, o.Name) {
			continue
		}
		usage := o.Help
		if d := cmp.Or(confDefaults[c.Name+" "+o.Name], confDefaults[o.Name]); d != "" {
			usage += " (default: " + d + ")"
		}
		flags = append(flags, dgsapp.ActionFlag{Name: o.Name, Shorthand: o.Alias, Usage: usage, Bool: o.Kind == rcli.KindBool})
	}
	return flags
}

// rhumbValues are the values given for the flags rhumb's command c
// declares. dgs hands every declared flag to an action, given or not; an
// empty string, or false, is a flag not given.
func rhumbValues(c rcli.Command, flags map[string]string) rcli.Values {
	values := rcli.Values{}
	for _, o := range c.Options {
		if v := flags[o.Name]; v != "" && !(o.Kind == rcli.KindBool && v == "false") {
			values[o.Name] = []string{v}
		}
	}
	return values
}

// callRhumb runs rhumb's command at path with the values given for its flags.
func callRhumb(path []string, in io.Reader, out io.Writer, args []string, flags map[string]string, s rcli.Settings) error {
	return rcli.Call(in, out, slices.Concat(path, args), rhumbValues(rhumbCommand(path...), flags), s)
}

// rhumbAction is an action that runs rhumb's command at path as it is.
func rhumbAction(path ...string) func(io.Reader, io.Writer, []string, map[string]string, config.Config) error {
	return func(in io.Reader, out io.Writer, args []string, flags map[string]string, g config.Config) error {
		return callRhumb(path, in, out, args, flags, settings(g))
	}
}

func writeCheckReport(out io.Writer, g config.Config) error {
	return rcli.Call(nil, out, []string{"check"}, nil, settings(g))
}

func writeTargetReport(out io.Writer, g config.Config) error {
	return rcli.Call(nil, out, []string{"targets"}, nil, settings(g))
}

// bundleOnly are the flags export offers from deploy build, for --bundle.
var bundleOnly = []string{"download", "services", "install-root", "label-prefix", "tool"}

func exportAction(in io.Reader, out io.Writer, args []string, flags map[string]string, g config.Config) error {
	if flags["bundle"] == "true" {
		return exportBundles(in, out, args, flags, g)
	}
	for _, name := range bundleOnly {
		if flags[name] != "" {
			return fmt.Errorf("--%s chooses how a bundle is built; it needs --bundle", name)
		}
	}
	return callRhumb([]string{"export"}, in, out, args, flags, settings(g))
}

// initAction runs rhumb init, into --secrets when given: dgs offers it
// because conf.secrets is otherwise the only way to name one.
func initAction(in io.Reader, out io.Writer, args []string, flags map[string]string, g config.Config) error {
	s := settings(g)
	s.Secrets = cmp.Or(flags["secrets"], s.Secrets)
	return callRhumb([]string{"init"}, in, out, args, flags, s)
}

func exists(n int) string {
	if n == 1 {
		return "exists"
	}
	return "exist"
}

func them(n int) string {
	if n == 1 {
		return "it"
	}
	return "them"
}
