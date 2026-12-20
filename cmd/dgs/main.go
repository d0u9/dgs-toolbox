package main

import (
	"dgs-toolbox/internal/config"
	"dgs-toolbox/internal/logging"
	"errors"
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

func execute() (err error) {
	registry := apps.All()
	logger := logging.OrDiscard(nil)
	closeLog := func() error { return nil }
	start := func(global config.Config) {
		logger, closeLog = openLogger(dgsapp.ShellPart.Get(global).Log, os.Stderr)
		log.SetOutput(logging.StandardLogWriter(logger.Handler()))
		log.SetFlags(0)
	}
	defer func() { err = errors.Join(err, closeLog()) }()
	run := func(launch dgsapp.Launch) error {
		global, err := dgsapp.ConfigRegistry(registry).LoadFor(launch.ConfigPath, launch.App)
		if err != nil {
			return err
		}
		start(global)
		launch.Logger = logger
		logger.Info("TUI started")
		defer logger.Info("TUI stopped")
		return tui.Run(registry, launch, global)
	}
	return cli.NewRootCommand(registry, run, start).Execute()
}

func openLogger(settings logging.Settings, warnings io.Writer) (*slog.Logger, func() error) {
	logger, file, err := logging.Open(settings)
	if err != nil {
		fmt.Fprintln(warnings, "Cannot open diagnostic log; continuing without logging:", logging.SafeError(err))
		return logging.OrDiscard(nil), func() error { return nil }
	}
	return logger, file.Close
}
