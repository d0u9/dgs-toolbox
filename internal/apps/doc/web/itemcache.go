package web

import (
	"dgs-toolbox/internal/logging"
	"dgs-toolbox/internal/webui"
	"net/http"

	"dgs-toolbox/internal/doc/itemcache"
)

// bindItemChanges follows successful writes at the Store's publication boundary.
func (s *server) bindItemChanges(cacheDir string) {
	s.items = itemcache.New(s.documents, cacheDir, func(err error) {
		logging.OrDiscard(s.logger).Warn("Item cache save failed", "error", logging.SafeError(err))
	})
	if s.documents == nil {
		return
	}
	s.documents.UseForChecks(s.items.Items)
	s.documents.ReportChanges(func(ids []string) {
		var err error
		if len(ids) == 0 {
			err = s.items.Marked()
		} else {
			err = s.items.Wrote(ids...)
		}
		if err != nil {
			logging.OrDiscard(s.logger).Warn("Item cache refresh failed", "error", logging.SafeError(err))
		}
	})
}

// reloadItems reads every sidecar again, for one edited by hand.
func (s server) reloadItems(w http.ResponseWriter, _ *http.Request) {
	if err := s.items.Reload(); err != nil {
		webui.WriteError(w, http.StatusInternalServerError, err)
		return
	}
	webui.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
