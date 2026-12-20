package web

import (
	"dgs-toolbox/internal/doc/tree"
	"dgs-toolbox/internal/logging"
	"dgs-toolbox/internal/verifiedcopy"
	"dgs-toolbox/internal/webui"
	"net/http"
	"sync"
)

// allowCheckRename lets a tree on a filesystem that can neither refuse an
// existing name on rename nor hard-link (an SMB mount on macOS) publish by
// checking then renaming, holding verifiedcopy.LockName in its root while
// the server runs. Only dgs writes a tree, so the remaining risk, another
// program writing the same name in between, is accepted for usability.
// Without the lock, as when another host holds it, publication is refused
// as before.
func (s server) allowCheckRename(root string) {
	if _, err := verifiedcopy.AllowCheckRenameWhereUnsafe(root); err != nil {
		logging.OrDiscard(s.logger).Warn("Check-then-rename unavailable", "error", logging.SafeError(err))
	}
}

func (s server) requireTree() error {
	if s.treeError != nil {
		return s.treeError
	}
	return s.documents.Require()
}
func (s server) templates() ([]tree.Template, error) {
	if err := s.requireTree(); err != nil {
		return nil, err
	}
	return s.documents.LoadTemplates()
}

// treeReady keeps local source browsing available without manufacturing a
// Store over an invalid tree. Every tree operation sees the original Open error.
func (s server) treeReady(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.treeError != nil {
			local := r.URL.Path == "/api/init" || r.URL.Path == "/api/state" || r.URL.Path == "/api/source" || r.URL.Path == "/api/source/file" || r.URL.Path == "/api/reveal" || r.URL.Path == "/api/ahead"
			if (r.URL.Path == "/api/pages" || r.URL.Path == "/api/page" || r.URL.Path == "/api/text") && r.URL.Query().Get("item") == "" {
				local = true
			}
			if !local {
				webui.WriteJSON(w, http.StatusConflict, map[string]string{"error": s.treeError.Error()})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// apiWhenReady retains source browsing before init. If the marker is later
// created or corrected, Open supplies the Store for subsequent requests.
// A successfully opened Store is retained, never replaced by an unchecked one.
func (s server) apiWhenReady(cacheDir string) http.Handler {
	var opening sync.Mutex
	current := s.treeReady(s.api())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		opening.Lock()
		if s.documents == nil {
			if store, err := tree.Open(s.root); err == nil {
				s.allowCheckRename(s.root)
				s.documents, s.treeError = store, nil
				s.bindItemChanges(cacheDir)
				current = s.api()
			}
		}
		handler := current
		opening.Unlock()
		handler.ServeHTTP(w, r)
	})
}

func (s server) initialize(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Layout   string `json:"layout"`
		Outlines int    `json:"outlines"`
	}
	if !decode(w, r, &request) {
		return
	}
	if request.Outlines == 0 {
		request.Outlines = 1
	}
	s.writing.Lock()
	defer s.writing.Unlock()
	if err := tree.InitWithOptions(s.root, s.now(), request.Layout, request.Outlines); err != nil {
		webui.WriteJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	webui.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
