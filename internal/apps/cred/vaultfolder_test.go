package cred

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestVaultCreateFolder(t *testing.T) {
	root := t.TempDir()
	m := vaultWith(t, root)
	m = vaultKeys(t, m, "A")
	if m.folder == nil || !m.CapturesShellKey("esc") || !m.CapturesShellKey("q") {
		t.Fatal("new folder editor did not capture input")
	}
	m = vaultKeys(t, m, "projects")
	m = send(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.folder != nil {
		t.Fatal("folder editor remained open")
	}
	if dir, ok := m.selectedDir(); !ok || dir != "projects" {
		t.Fatalf("new folder was not selected: %q", dir)
	}
	m = vaultKeys(t, m, "o", "A")
	m = vaultKeys(t, m, "nested")
	m = send(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if dir, ok := m.selectedDir(); !ok || dir != "projects/nested" {
		t.Fatalf("new nested folder was not selected: %q", dir)
	}
	if info, err := os.Stat(filepath.Join(root, "vault", "projects", "nested")); err != nil || !info.IsDir() {
		t.Fatalf("created folder missing: %v", err)
	}
}

func TestVaultCreateFolderRefusesInvalidAndExistingNames(t *testing.T) {
	root := t.TempDir()
	m := vaultWith(t, root)
	for _, name := range []string{".hidden", "../outside", "top.age"} {
		m = vaultKeys(t, m, "A")
		m = vaultKeys(t, m, name)
		m = send(t, m, tea.KeyMsg{Type: tea.KeyEnter})
		if m.folder == nil || m.folder.err == "" {
			t.Fatalf("accepted invalid or existing name %q", name)
		}
		m = send(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	}
	m = vaultKeys(t, m, "A")
	m = vaultKeys(t, m, "cancelled")
	m = send(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if _, err := os.Stat(filepath.Join(root, "vault", "cancelled")); !os.IsNotExist(err) {
		t.Fatalf("cancelled creation changed disk: %v", err)
	}
}

func TestVaultDeleteNonemptyFolderToTrash(t *testing.T) {
	root := t.TempDir()
	m := vaultWith(t, root)
	folder := filepath.Join(root, "vault", "project")
	for _, name := range []string{"nested/file.age", ".hidden", "notes.txt"} {
		writeFile(t, filepath.Join(folder, name), "example", 0o600)
	}
	m = send(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'R'}})
	if !m.list.SelectID("dir:project") {
		t.Fatalf("project missing in %v", m.listing.Directories)
	}
	trashed := filepath.Join(root, "trashed-project")
	var calls int
	m.trash = func(target string) (string, error) {
		calls++
		return trashed, os.Rename(target, trashed)
	}
	m = vaultKeys(t, m, "d")
	if m.del == nil || !m.CapturesShellKey("esc") || !strings.Contains(stripVault(m), "all its contents") {
		t.Fatalf("folder deletion confirmation missing: dialog %v, notice %q", m.del != nil, m.notice)
	}
	m = send(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if calls != 0 || m.del != nil {
		t.Fatal("cancelling folder deletion changed the filesystem")
	}
	m = vaultKeys(t, m, "d", "l")
	m = send(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if calls != 1 || m.del != nil {
		t.Fatalf("folder deletion made %d trash calls", calls)
	}
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Fatalf("folder remains: %v", err)
	}
	for _, name := range []string{"nested/file.age", ".hidden", "notes.txt"} {
		if data, err := os.ReadFile(filepath.Join(trashed, name)); err != nil || string(data) != "example" {
			t.Fatalf("trashed contents changed: %s: %v", name, err)
		}
	}
}

func TestVaultDeleteRefusesReplacedFolder(t *testing.T) {
	root := t.TempDir()
	m := vaultWith(t, root)
	folder := filepath.Join(root, "vault", "project")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	m = send(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'R'}})
	if !m.list.SelectID("dir:project") {
		t.Fatalf("project missing in %v", m.listing.Directories)
	}
	m = vaultKeys(t, m, "d", "l")
	if m.del == nil {
		t.Fatalf("folder delete dialog missing: %q", m.notice)
	}
	if err := os.Rename(folder, filepath.Join(root, "original")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	m.trash = func(string) (string, error) {
		t.Fatal("trashed a replacement folder")
		return "", nil
	}
	m = send(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if !strings.Contains(m.notice, "folder changed while confirming") {
		t.Fatalf("notice = %q", m.notice)
	}
}

func TestVaultCreateFolderRefusesDirectoryReplacedByLink(t *testing.T) {
	root := t.TempDir()
	m := vaultWith(t, root)
	folder := filepath.Join(root, "vault", "project")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	m = send(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'R'}})
	if !m.list.SelectID("dir:project") {
		t.Fatal("project folder missing")
	}
	m = vaultKeys(t, m, "A", "new")
	outside := t.TempDir()
	if err := os.Rename(folder, filepath.Join(root, "original")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, folder); err != nil {
		t.Fatal(err)
	}
	m = send(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.folder == nil || m.folder.err == "" {
		t.Fatal("creation accepted a replacement symlink")
	}
	if _, err := os.Stat(filepath.Join(outside, "new")); !os.IsNotExist(err) {
		t.Fatalf("creation escaped the vault: %v", err)
	}
}
