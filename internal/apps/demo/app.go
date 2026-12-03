package demo

import (
	dgsapp "dgs-toolbox/internal/app"

	tea "github.com/charmbracelet/bubbletea"
)

// New returns the root-level interactive component gallery.
func New() dgsapp.App {
	return dgsapp.App{
		ID:           "demo",
		Help:         demoHelp,
		Name:         "Component Demo",
		Description:  "Interactive gallery of reusable TUI components",
		Direct:       true,
		NoConfigPart: true,
		Commands: []dgsapp.Command{{
			ID:          "demo",
			Name:        "Component Demo",
			Description: "Explore reusable TUI components",
			New: func() tea.Model {
				return newModel()
			},
		}},
	}
}
