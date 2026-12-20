package workspace

import (
	"dgs-toolbox/internal/desktop"
	"dgs-toolbox/internal/logging"
	"log/slog"
)

// OpenPage records the result in the operation itself, so leaving the
// workspace before the asynchronous command completes cannot lose the error.
func OpenPage(url string, logger *slog.Logger) error {
	return openPage(url, logger, desktop.Open)
}

func openPage(url string, logger *slog.Logger, open func(string) error) error {
	err := open(url)
	if err != nil {
		logging.OrDiscard(logger).Error("Open web page failed", "error", logging.SafeError(err))
	}
	return err
}
