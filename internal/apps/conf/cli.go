package conf

import (
	"fmt"
	"io"

	"dgs-toolbox/internal/config"
	rcli "github.com/d0u9/rhumb/cli"
)

// The command-line half of dgs conf is rhumb's: these adapt dgs's
// configuration to the directories rhumb's commands take.

func settings(g config.Config) rcli.Settings {
	return rcli.Settings{Root: g.ConfRoot(), Secrets: g.ConfSecrets(), ExportDir: g.ConfExportDir()}
}

func writeCheckReport(out io.Writer, g config.Config) error {
	return runRhumbCommand("check", nil, out, nil, nil, settings(g))
}
func writeTargetReport(out io.Writer, g config.Config) error {
	return runRhumbCommand("targets", nil, out, nil, nil, settings(g))
}

func exportAction(in io.Reader, out io.Writer, args []string, flags map[string]string, g config.Config) error {
	if flags["bundle"] == "true" {
		return exportBundles(in, out, args, flags, g)
	}
	for _, name := range []string{"download", "services", "install-root", "label-prefix"} {
		if flags[name] != "" {
			return fmt.Errorf("--%s chooses how a bundle is built; it needs --bundle", name)
		}
	}
	return runRhumbCommand("export", in, out, args, flags, settings(g))
}

func secretAction(in io.Reader, out io.Writer, args []string, flags map[string]string, g config.Config) error {
	return runRhumbCommand("secret", in, out, args, flags, settings(g))
}

func initAction(in io.Reader, out io.Writer, args []string, flags map[string]string, g config.Config) error {
	return runRhumbCommand("init", in, out, args, flags, settings(g))
}

func reservationsAction(in io.Reader, out io.Writer, args []string, flags map[string]string, g config.Config) error {
	return runRhumbCommand("reservations", in, out, args, flags, settings(g))
}

func dnsAction(in io.Reader, out io.Writer, args []string, flags map[string]string, g config.Config) error {
	return runRhumbCommand("dns", in, out, args, flags, settings(g))
}

func runRhumbCommand(name string, in io.Reader, out io.Writer, args []string, flags map[string]string, s rcli.Settings) error {
	for _, command := range rcli.Commands {
		if command.Name == name {
			return command.Run(in, out, args, flags, s)
		}
	}
	return fmt.Errorf("unknown rhumb command %q", name)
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
