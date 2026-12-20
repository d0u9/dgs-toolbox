package tui

import (
	"fmt"

	dgsapp "dgs-toolbox/internal/app"
	"dgs-toolbox/internal/config"

	tea "github.com/charmbracelet/bubbletea"
)

// Run starts the one and only top-level Bubble Tea program.
func Run(apps []dgsapp.App, launch dgsapp.Launch, global config.Config) error {
	model := NewModelWithGlobalConfig(apps, launch, global)
	if model.launchErr != "" {
		return fmt.Errorf("cannot launch TUI: %s", model.launchErr)
	}
	_, err := tea.NewProgram(model, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
	return err
}
