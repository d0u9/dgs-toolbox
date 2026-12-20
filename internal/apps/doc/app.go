package doc

import (
	docsettings "dgs-toolbox/internal/apps/doc/settings"
	"fmt"
	"log/slog"
	"strconv"

	dgsapp "dgs-toolbox/internal/app"
	docweb "dgs-toolbox/internal/apps/doc/web"
	"dgs-toolbox/internal/config"

	tea "github.com/charmbracelet/bubbletea"
)

// New returns the Doc app definition: `dgs doc`, which starts the local page,
// `dgs doc init`, `dgs doc verify`, `dgs doc export`, `dgs doc link` and
// `dgs doc explain`.
func New() dgsapp.App {
	return dgsapp.App{
		ConfigPart:  docsettings.Part.Registration(),
		ID:          "doc",
		Name:        "Doc",
		Description: "Important documents: identity, licences, records",
		Direct:      true,
		Commands:    []dgsapp.Command{command()},
		Actions: []dgsapp.Action{{
			ID:            "init",
			Help:          actionHelp["init"],
			Usage:         "[<dir>]",
			Description:   "Make a folder a doc tree, by writing its marker and an example Template.",
			MaxArgs:       1,
			Flags:         []dgsapp.Flag{{Name: "layout", Usage: "in-place to record files where they are; omitted uses by-Item"}, {Name: "outlines", Usage: "paths for Doc 1 rules (default); folders for folder skeletons"}},
			RunWithConfig: initAction,
		}, {
			ID:          "verify",
			Help:        actionHelp["verify"],
			Usage:       "[<dir>]",
			Description: "Check every PDF against its sidecar and digest. Changes nothing.",
			MaxArgs:     1,
			Flags: []dgsapp.Flag{
				{Name: "tree", Shorthand: "t", Usage: "the tree in doc.trees to use, when there are several"},
				{Name: "quiet", Shorthand: "q", Kind: dgsapp.KindBool, Usage: "report only the result, not every file as it is read"},
			},
			RunWithConfig: verifyAction,
		}, {
			ID:          "export",
			Help:        actionHelp["export"],
			Usage:       "[<outline>...]",
			Description: "Export Outlines into their folders: those given, or every one with a folder. Checks everything first; a conflict writes nothing.",
			MaxArgs:     64,
			Flags: []dgsapp.Flag{
				{Name: "tree", Shorthand: "t", Usage: "the tree in doc.trees to use, when there are several"},
				{Name: "to", Usage: "a folder for an Outline this time, instead of its own: <outline>=<folder>, comma separated"},
				{Name: "dry-run", Shorthand: "n", Kind: dgsapp.KindBool, Usage: "plan and check, and write nothing"},
			},
			RunWithConfig: exportAction,
		}, {
			ID:          "link",
			Help:        actionHelp["link"],
			Usage:       "[<dir>]",
			Description: "Fill each empty link field whose within finds exactly one Item, such as a bill's tenancy by its date. Lists them; writes only with --apply.",
			MaxArgs:     1,
			Flags: []dgsapp.Flag{
				{Name: "tree", Shorthand: "t", Usage: "the tree in doc.trees to use, when there are several"},
				{Name: "apply", Kind: dgsapp.KindBool, Usage: "write the links listed"},
			},
			RunWithConfig: linkAction,
		}, {
			ID:          "explain",
			Help:        actionHelp["explain"],
			Usage:       "<item-id> [<outline>...]",
			Description: "Show how each Outline, or those given, places an Item's PDFs, or why it does not: each condition, branch and key. Changes nothing.",
			MinArgs:     1,
			MaxArgs:     64,
			Flags: []dgsapp.Flag{
				{Name: "tree", Shorthand: "t", Usage: "the tree in doc.trees to use, when there are several"},
			},
			RunWithConfig: explainAction,
		}},
	}
}

func command() dgsapp.Command {
	build := func(global config.Config, logger *slog.Logger) tea.Model {
		settings := docweb.SettingsFrom(global)
		settings.Logger = logger
		return NewModel(settings)
	}
	return dgsapp.Command{
		ID:            "doc",
		Help:          docHelp,
		Name:          "Doc",
		Description:   "Start the local page for the document tree.",
		New:           func() tea.Model { return build(config.Default(), nil) },
		NewWithConfig: build,
		Flags: []dgsapp.Flag{{
			Name:  "root",
			Usage: "the tree to open (default: the trees in doc/config.json, else the working directory)",
			Apply: func(global *config.Config, value string) error {
				docsettings.Part.Update(global, func(part *docsettings.Doc) { part.Trees = map[string]string{"": value} })
				return nil
			},
		}, {
			Name:  "port",
			Usage: fmt.Sprintf("port for the local page (default %d)", docsettings.DefaultDocWebPort),
			Apply: func(global *config.Config, value string) error {
				port, err := strconv.Atoi(value)
				if err != nil || port < 1 || port > 65535 {
					return fmt.Errorf("%q is not a port between 1 and 65535", value)
				}
				docsettings.Part.Update(global, func(part *docsettings.Doc) {
					part.Web = config.SetWeb(part.Web, docsettings.DocPagesServer, func(w *config.Web) { w.Port = port })
				})
				return nil
			},
		}},
	}
}
