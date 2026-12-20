package main

import (
	"dgs-toolbox/internal/logging"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"

	dgsapp "dgs-toolbox/internal/app"
	"dgs-toolbox/internal/apps"
	"dgs-toolbox/internal/cli"
	"dgs-toolbox/internal/tui"
)

func main() {
	if err := execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func execute() error {
	registry := apps.All()
	run := func(launch dgsapp.Launch) error {
		global, err := dgsapp.ConfigRegistry(registry).LoadFor(launch.ConfigPath, launch.App)
		if err != nil {
			return err
		}
		logger, closeLog := openLogger(dgsapp.ShellPart.Get(global).Log, os.Stderr)
		defer closeLog()
		log.SetOutput(logging.StandardLogWriter(logger.Handler()))
		log.SetFlags(0)
		launch.Logger = logger
		logger.Info("TUI started")
		defer logger.Info("TUI stopped")
		return tui.Run(registry, launch, global)
	}
	return cli.NewRootCommand(registry, run).Execute()
}

// openLogger returns the diagnostic log and what closes it. The log is
// discardable, so its failures are warnings and never the command's result.
func openLogger(settings logging.Settings, warnings io.Writer) (*slog.Logger, func()) {
	logger, file, err := logging.Open(settings)
	if err != nil {
		fmt.Fprintln(warnings, "Cannot open diagnostic log; continuing without logging:", logging.SafeError(err))
		return logging.OrDiscard(nil), func() {}
	}
	return logger, func() {
		if err := file.Close(); err != nil {
			fmt.Fprintln(warnings, "Diagnostic log is incomplete:", logging.SafeError(err))
		}
	}
}
