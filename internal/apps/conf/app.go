package conf

import (
	confsettings "dgs-toolbox/internal/apps/conf/settings"
	"errors"
	"log/slog"
	"path/filepath"
	"slices"

	dgsapp "dgs-toolbox/internal/app"
	"dgs-toolbox/internal/config"

	tea "github.com/charmbracelet/bubbletea"
	rcli "github.com/d0u9/rhumb/cli"
)

// New returns the Conf app definition: the inspect page, the export action
// and the two reports.
func New() dgsapp.App {
	return dgsapp.App{
		ConfigPart:  confsettings.Part.Registration(),
		ID:          "conf",
		Name:        "Conf",
		Description: "Configuration generation",
		// One command, so `dgs conf` opens it rather than a picker holding a
		// single entry. Exporting is `dgs conf export` on the command line
		// and x inside the page; see rhumb docs/export.md.
		Direct: true,
		Reports: []dgsapp.Report{{
			Flag:        "check",
			Description: "report every problem in the inventory, the manifests and the secrets store, without opening the TUI",
			Run:         writeCheckReport,
		}, {
			Flag:        "targets",
			Description: "list every target the generator root holds, grouped by node",
			Run:         writeTargetReport,
		}},
		Actions: []dgsapp.Action{{
			ID: "artifact", Help: artifactHelp, Description: "Export node artifacts with their declared files.",
			Actions: []dgsapp.Action{{ID: "export", Usage: "node:<id> <name>", Args: 2, Description: "Write one node artifact to a directory or ZIP.", Help: artifactHelp, Flags: rhumbFlags([]string{"artifact", "export"}), RunWithConfig: rhumbAction("artifact", "export")}},
		}, {
			ID:            "init",
			Help:          actionHelp["init"],
			Usage:         "[<dir>]",
			Description:   "Write the scaffold a generator root starts from, overwriting nothing.",
			MaxArgs:       1,
			Flags:         rhumbFlags([]string{"init"}),
			RunWithConfig: rhumbAction("init"),
		}, {
			ID:          "export",
			Help:        actionHelp["export"],
			Usage:       "<selector>...",
			Description: "Render the targets a selector matches and write them to a folder, a zip or deploy bundles.",
			MinArgs:     1,
			Flags: slices.Concat(rhumbFlags([]string{"export"}), []dgsapp.Flag{
				{Name: "bundle", Kind: dgsapp.KindBool, Usage: "build a deploy bundle per instance with a manifest, as rhumb deploy build does"},
			}, bundleFlags()),
			RunWithConfig: exportAction,
		}, {
			ID:            "bundle",
			Help:          actionHelp["bundle"],
			Usage:         "<export-dir>",
			Description:   "Build the deploy bundle for one exported instance, as rhumb deploy build does.",
			MinArgs:       1,
			MaxArgs:       1,
			Flags:         rhumbFlags([]string{"deploy", "build"}),
			RunWithConfig: rhumbAction("deploy", "build"),
		}, {
			ID:            "bundle-gc",
			Help:          actionHelp["bundle-gc"],
			Description:   "List what installed bundles left behind when deleted without ctl uninstall.",
			MaxArgs:       0,
			Flags:         rhumbFlags([]string{"deploy", "gc"}),
			RunWithConfig: rhumbAction("deploy", "gc"),
		}, {
			ID:          "secret",
			Help:        actionHelp["secret"],
			Description: "Generate the credentials the inventory implies, or move a secret path after a rename.",
			Actions: []dgsapp.Action{{
				ID:            "sync",
				Help:          actionHelp["secret sync"],
				Description:   "Generate the credentials the inventory implies.",
				MaxArgs:       0,
				Flags:         rhumbFlags([]string{"secret", "sync"}),
				RunWithConfig: rhumbAction("secret", "sync"),
			}, {
				ID:            "mv",
				Help:          actionHelp["secret mv"],
				Usage:         "<old> <new>",
				Description:   "Move a secret path after a rename.",
				MinArgs:       2,
				MaxArgs:       2,
				RunWithConfig: rhumbAction("secret", "mv"),
			}},
		}, {
			ID:          "migrate",
			Help:        actionHelp["migrate"],
			Description: "Report, or apply, a migration without the TUI.",
			Actions: []dgsapp.Action{{
				ID:            "node",
				Help:          actionHelp["migrate node"],
				Description:   "Report, or apply, moving a node's workload and renaming what it names.",
				MaxArgs:       0,
				Flags:         rhumbFlags([]string{"migrate", "node"}),
				RunWithConfig: rhumbAction("migrate", "node"),
			}},
		}, {
			ID:            "defaults",
			Help:          actionHelp["defaults"],
			Usage:         "<service>",
			Description:   "Print service defaults as JSON.",
			MinArgs:       1,
			MaxArgs:       1,
			RunWithConfig: rhumbAction("defaults"),
		}, {
			ID:            "nodes",
			Help:          actionHelp["nodes"],
			Description:   "List declared nodes as JSON, including nodes without targets.",
			Flags:         rhumbFlags([]string{"nodes"}),
			RunWithConfig: rhumbAction("nodes"),
		}, {
			ID:            "dns",
			Help:          actionHelp["dns"],
			Usage:         "<network>",
			Description:   "Print backend-neutral DNS records for a network as JSON.",
			MinArgs:       1,
			MaxArgs:       1,
			Flags:         rhumbFlags([]string{"dns"}),
			RunWithConfig: rhumbAction("dns"),
		}, {
			ID:            "reservations",
			Help:          actionHelp["reservations"],
			Usage:         "<network>",
			Description:   "Print the address reservations a network's router should hold, in address order.",
			MinArgs:       1,
			MaxArgs:       1,
			RunWithConfig: rhumbAction("reservations"),
		}},
		Commands: []dgsapp.Command{
			{
				ID:          "inspect",
				Help:        inspectHelp,
				Name:        "Inspect",
				Description: "Look up a node, an instance, a user or a secret in the inventory.",
				New: func() tea.Model {
					return newInspectModel("", "")
				},
				NewWithConfig: func(global config.Config, logger *slog.Logger) tea.Model {
					m := newInspectModel(confsettings.Of(global).ConfRoot(), confsettings.Of(global).ConfSecrets())
					m.logger = logger
					m.exportDir = confsettings.Of(global).ConfExportDir()
					m.bundleBase = configBundleOptions(global)
					if m.migration != nil {
						m.migration.planDir = filepath.Join(global.AppDir("conf"), "migrations")
						m.migration.outputDir = m.migration.planDir
						m.migration.refreshPlans()
					}
					return m
				},
				Flags: settingFlags,
			},
		},
	}
}

// settingFlags override the conf settings rhumb's commands read. They are
// the workspace's flags, and as conf is a direct app, every action's too.
var settingFlags = []dgsapp.Flag{
	{
		Name:    "root",
		Usage:   "generator root, one subdirectory per service (default: conf.root)",
		Actions: true,
		Apply: func(global *config.Config, value string) error {
			confsettings.Part.Update(global, func(part *confsettings.Conf) { part.Root = value })
			return nil
		},
	},
	{
		Name:    "secrets",
		Usage:   "directory a manifest's secrets file is named relative to (default: conf.secrets)",
		Actions: true,
		Apply: func(global *config.Config, value string) error {
			confsettings.Part.Update(global, func(part *confsettings.Conf) { part.Secrets = value })
			return nil
		},
	},
	{
		Name:    "services",
		Usage:   "no longer taken",
		Actions: true,
		Apply:   func(*config.Config, string) error { return errors.New(rcli.NoServicesDir) },
	},
	{
		Name:    "install-root",
		Usage:   "no longer taken",
		Actions: true,
		Apply:   func(*config.Config, string) error { return errors.New(rcli.NoInstallRoot) },
	},
}
