package conf

import (
	"cmp"
	confsettings "dgs-toolbox/internal/apps/conf/settings"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	dgsapp "dgs-toolbox/internal/app"
	"dgs-toolbox/internal/config"
	"dgs-toolbox/internal/destination"
	rcli "github.com/d0u9/rhumb/cli"
	"github.com/d0u9/rhumb/deploy"
)

// The command-line half of dgs conf is rhumb's: these adapt dgs's
// configuration to the settings rhumb's commands take, and offer the flags
// rhumb declares for them.

func settings(g config.Config) rcli.Settings {
	return rcli.Settings{Destination: destination.Resolve, Root: confsettings.Of(g).ConfRoot(), Secrets: confsettings.Of(g).ConfSecrets(), ExportDir: confsettings.Of(g).ConfExportDir(), Deploy: configBundleOptions(g)}
}

// confDefaults is what a rhumb flag defaults to in dgs, in place of rhumb's
// own, by flag name, or by command and flag name where one command differs.
var confDefaults = map[string]string{
	"export to":    "conf.export.dir",
	"install-root": "conf.install_root, else " + deploy.DefaultInstallRoot,
	"label-prefix": "conf.label_prefix, else " + deploy.DefaultLabelPrefix,
	"tool":         "conf.tool, else " + confsettings.DefaultConfTool,
}

// rhumbCommand is rhumb's command at path, which dgs offers as an action.
func rhumbCommand(path ...string) rcli.Command {
	c, ok := rcli.Lookup(path...)
	if !ok {
		panic("rhumb has no command " + strings.Join(path, " "))
	}
	return c
}

// flagKinds is the dgs flag kind of each rhumb option kind.
var flagKinds = map[rcli.Kind]dgsapp.Kind{
	rcli.KindString: dgsapp.KindString,
	rcli.KindBool:   dgsapp.KindBool,
	rcli.KindList:   dgsapp.KindList,
}

// rhumbFlags offers the flags rhumb's command at path declares, or only
// those named, each with the conf setting it defaults to, if any.
func rhumbFlags(path []string, only ...string) []dgsapp.Flag {
	c := rhumbCommand(path...)
	var flags []dgsapp.Flag
	for _, o := range c.Options {
		if len(only) > 0 && !slices.Contains(only, o.Name) || slices.ContainsFunc(settingFlags, func(f dgsapp.Flag) bool { return f.Name == o.Name }) {
			continue
		}
		o.Default = cmp.Or(confDefaults[c.Name+" "+o.Name], confDefaults[o.Name], o.Default)
		usage := o.Usage()
		if (o.Name == "to" || o.Name == "zip") && (c.Name == "export" || slices.Equal(path, []string{"deploy", "build"})) {
			usage += " (local or [user@]host:path)"
		}
		kind, ok := flagKinds[o.Kind]
		if !ok {
			panic(fmt.Sprintf("rhumb --%s has a kind dgs does not offer", o.Name))
		}
		flags = append(flags, dgsapp.Flag{Name: o.Name, Shorthand: o.Alias, Usage: usage, Kind: kind})
	}
	return flags
}

// rhumbValues are the values given for the flags rhumb's command c declares.
func rhumbValues(c rcli.Command, flags dgsapp.Flags) rcli.Values {
	values := make(rcli.Values)
	for _, o := range c.Options {
		if !flags.Declared(o.Name) || !flags.Given(o.Name) {
			continue
		}
		switch o.Kind {
		case rcli.KindBool:
			values[o.Name] = []string{strconv.FormatBool(flags.Bool(o.Name))}
		case rcli.KindList:
			values[o.Name] = flags.List(o.Name)
		default:
			values[o.Name] = []string{flags.String(o.Name)}
		}
	}
	return values
}

// callRhumb runs rhumb's command at path with the values given for its flags.
func callRhumb(path []string, in io.Reader, out, errOut io.Writer, args []string, flags dgsapp.Flags, s rcli.Settings) error {
	return rcli.Call(in, out, errOut, slices.Concat(path, args), rhumbValues(rhumbCommand(path...), flags), s)
}

// rhumbAction is an action that runs rhumb's command at path as it is.
func rhumbAction(path ...string) func(io.Reader, io.Writer, io.Writer, []string, dgsapp.Flags, config.Config) error {
	return func(in io.Reader, out, errOut io.Writer, args []string, flags dgsapp.Flags, g config.Config) error {
		return callRhumb(path, in, out, errOut, args, flags, settings(g))
	}
}

func writeCheckReport(out io.Writer, g config.Config) error {
	return rcli.Call(nil, out, io.Discard, []string{"check"}, nil, settings(g))
}

func writeTargetReport(out io.Writer, g config.Config) error {
	return rcli.Call(nil, out, io.Discard, []string{"targets"}, nil, settings(g))
}

// bundleOnly are the flags export offers from deploy build, for --bundle.
var bundleOnly = []string{"asset", "download", "go-toolchain", "install-root", "label-prefix", "tool"}

// bundleFlags are bundleOnly as export offers them: each says it needs
// --bundle.
func bundleFlags() []dgsapp.Flag {
	flags := rhumbFlags([]string{"deploy", "build"}, bundleOnly...)
	for i := range flags {
		flags[i].Usage = "with --bundle, " + flags[i].Usage
	}
	return flags
}

func exportAction(in io.Reader, out, errOut io.Writer, args []string, flags dgsapp.Flags, g config.Config) error {
	if flags.Bool("bundle") {
		return exportBundles(in, out, args, flags, g)
	}
	for _, name := range bundleOnly {
		if flags.Given(name) {
			return fmt.Errorf("--%s chooses how a bundle is built; it needs --bundle", name)
		}
	}
	return callRhumb([]string{"export"}, in, out, errOut, args, flags, settings(g))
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
