package capture

import (
	dgsapp "dgs-toolbox/internal/app"
	capturesettings "dgs-toolbox/internal/apps/capture/settings"
	"dgs-toolbox/internal/config"
	"log/slog"

	tea "github.com/charmbracelet/bubbletea"
)

// New returns the direct Capture application. Scan is the initial session;
// it is modeled as an internal leaf so `dgs capture` needs no subcommand.
func New() dgsapp.App {
	return dgsapp.App{
		ConfigPart:  capturesettings.Part.Registration(),
		ID:          "capture",
		Name:        "Capture",
		Description: "Organize captured data",
		Direct:      true,
		Reports: []dgsapp.Report{{
			Flag:        "recipes",
			Description: "list the recipes this binary offers and what each one needs",
			Run:         writeRecipeReport,
		}, {
			Flag:        "init",
			Description: "write the recipes and workflow descriptions this version ships into the configuration",
			Run:         writeStarters,
		}, {
			Flag:        "actions",
			Description: "list the actions a recipe may name, and what each one does",
			Run:         writeActionReport,
		}},
		Commands: []dgsapp.Command{{
			ID:          "scan",
			Help:        scanHelp,
			Name:        "Scan",
			Description: "Open the Capture workspace",
			New: func() tea.Model {
				return newSession()
			},
			NewWithConfig: func(global config.Config, _ *slog.Logger) tea.Model {
				root, indexFile := capturesettings.Of(global).CaptureScanSettings()
				archiveRoot, rejectRoot := capturesettings.Of(global).CaptureArchiveFolders()
				return newSessionWithSettings(root, indexFile, archiveRoot, rejectRoot, loadRecipes(global).Set, obsidianSettings(global))
			},
		}},
	}
}
