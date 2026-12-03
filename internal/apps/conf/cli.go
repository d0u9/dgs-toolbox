package conf

import (
	"cmp"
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
	return rcli.Check(nil, out, nil, nil, settings(g))
}
func writeTargetReport(out io.Writer, g config.Config) error {
	return rcli.Targets(nil, out, nil, nil, settings(g))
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
	return rcli.Export(in, out, args, flags, settings(g))
}

func secretAction(in io.Reader, out io.Writer, args []string, flags map[string]string, g config.Config) error {
	return rcli.Secret(in, out, args, flags, settings(g))
}

func initAction(in io.Reader, out io.Writer, args []string, flags map[string]string, g config.Config) error {
	s := settings(g)
	s.Secrets = cmp.Or(flags["secrets"], s.Secrets)
	return rcli.Init(in, out, args, flags, s)
}

func reservationsAction(in io.Reader, out io.Writer, args []string, flags map[string]string, g config.Config) error {
	return rcli.Reservations(in, out, args, flags, settings(g))
}

func dnsAction(in io.Reader, out io.Writer, args []string, flags map[string]string, g config.Config) error {
	return rcli.DNS(in, out, args, flags, settings(g))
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
