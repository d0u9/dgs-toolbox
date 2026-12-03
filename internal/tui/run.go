package tui

import (
	"fmt"

	dgsapp "dgs-toolbox/internal/app"
	"dgs-toolbox/internal/config"

	tea "github.com/charmbracelet/bubbletea"
)

// Run starts the one and only top-level Bubble Tea program.
func Run(apps []dgsapp.App, launch dgsapp.Launch) error {
	global, err := config.LoadFor(launch.ConfigPath, launch.App)
	if err != nil {
		return err
	}
	model := NewModelWithGlobalConfig(apps, launch, global)
	if model.launchErr != "" {
		return fmt.Errorf("cannot launch TUI: %s", model.launchErr)
	}
	_, err = tea.NewProgram(model, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
	return err
}
