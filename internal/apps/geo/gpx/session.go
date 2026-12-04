package gpx

import (
	"sync"

	"dgs-toolbox/internal/geo/sidecar"
)

// session owns the page's unsaved edits, focus and editing transactions.
type session struct {
	drafts  draftStore
	pending pendingStore
	history historyStore
	board   *focusBoard
	editMu  sync.RWMutex
}

func newSession(board *focusBoard) *session {
	if board == nil {
		board = newFocusBoard()
	}
	s := &session{board: board}
	s.drafts = draftStore{session: s, drafts: make(map[string]sidecar.File)}
	s.pending = pendingStore{session: s, edits: make(map[string]sidecar.File)}
	s.history = historyStore{session: s, files: make(map[string]*fileHistory)}
	return s
}
