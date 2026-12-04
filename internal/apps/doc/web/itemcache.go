package web

import (
	"dgs-toolbox/internal/webui"
	"log"
	"net/http"

	"dgs-toolbox/internal/doc/itemcache"
)

// bindItemChanges follows successful writes at the Store's publication boundary.
func (s *server) bindItemChanges(cacheDir string) {
	s.items = itemcache.New(s.documents, cacheDir)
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
			log.Printf("doc: item cache after %s: %v", s.root, err)
		}
	})
}

// reloadItems reads every sidecar again, for one edited by hand.
func (s server) reloadItems(w http.ResponseWriter, _ *http.Request) {
	if err := s.items.Reload(); err != nil {
		webui.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	webui.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
