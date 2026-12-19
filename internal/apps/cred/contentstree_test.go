package cred

import (
	"errors"
	"testing"
	"time"

	"dgs-toolbox/internal/cred/opened"
	"dgs-toolbox/internal/tui/scrolllist"
)

func openArchive() vaultModel {
	m := newVaultModel()
	m.width, m.height = 120, 40
	m.open = &openFile{collapsed: map[string]bool{}, lastInput: time.Now(), list: scrolllist.New(), opened: &opened.Opened{
		Name: "box", Archive: opened.ArchiveTar, Entries: []opened.Entry{
			{Path: "dir", Kind: opened.KindDirectory}, {Path: "dir/key", Kind: opened.KindText}, {Path: "note", Kind: opened.KindText},
		}}}
	m.open.list.SetSize(30, 20)
	m.rebuildContents()
	m.fields.Set(contentsField)
	return m
}

func TestContentsUseSharedTreeKeys(t *testing.T) {
	m := openArchive()
	press := func(keys ...string) {
		for _, key := range keys {
			next, _, _ := m.updateOpenKey(key)
			m = next.(vaultModel)
		}
	}
	at := func(want string) {
		t.Helper()
		if entry, _ := m.selectedEntry(); entry.Path != want {
			t.Fatalf("at %q, want %q", entry.Path, want)
		}
	}
	press("l", "l")
	at("dir/key")
	m.open.reveal = true
	press("h")
	at("dir")
	if m.open.reveal {
		t.Fatal("reveal followed the cursor")
	}
	press("G")
	at("note")
	press("w")
	if rows := m.contentRowsForTest(); len(rows) != 1 {
		t.Fatalf("w left %q", rows)
	}
	press("o", "G", "o")
	if m.action == nil {
		t.Fatal("o on a file should open its actions")
	}
}

func TestLongActionKeepsItsError(t *testing.T) {
	m := openArchive()
	m.open.lastInput = time.Now().Add(-24 * time.Hour)
	m.action = &actionFlow{stage: actionRunning}
	next, _ := m.finishAction(actionDoneMsg{err: errors.New("refused")})
	next, _ = next.(vaultModel).updateIdle(idleTickMsg{m.open.token})
	if m = next.(vaultModel); m.open == nil || m.action == nil || m.action.err != "refused" {
		t.Fatal("the error was lost when the idle limit closed the file")
	}
}
