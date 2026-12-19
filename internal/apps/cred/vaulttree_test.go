package cred

import (
	"testing"

	"dgs-toolbox/internal/cred/vault"

	tea "github.com/charmbracelet/bubbletea"
)

func vaultNavigationFixture() vaultModel {
	m := newVaultModel()
	m.width, m.height = 140, 30
	m.loaded, m.root = true, "vault"
	m.listing = vault.Listing{
		Directories: []string{"a", "a/child", "b"},
		Files:       []vault.File{{Path: "a/child/note.age"}, {Path: "top.age"}},
	}
	m.reports = make([]vault.Report, len(m.listing.Files))
	m.rebuild()
	return m
}

func TestVaultTreeNavigation(t *testing.T) {
	m := vaultNavigationFixture()
	check := func(want string) {
		t.Helper()
		item, ok := m.list.Selected()
		if !ok || item.ID != want {
			t.Fatalf("selected %q, want %q", item.ID, want)
		}
	}
	check("dir:a")
	m = vaultKeys(t, m, "l", "l")
	check("file:0")
	m = vaultKeys(t, m, "O")
	check("dir:a/child")
	if !m.collapsed["a/child"] {
		t.Fatal("O did not collapse the parent")
	}
	m = vaultKeys(t, m, "h", "o")
	check("dir:a")
	if !m.collapsed["a"] {
		t.Fatal("o did not collapse the directory")
	}
	m = vaultKeys(t, m, "l")
	check("dir:a")
	m = vaultKeys(t, m, "right")
	check("dir:a/child")
	m = vaultKeys(t, m, "w")
	check("dir:a")
	if !m.collapsed["a"] || !m.collapsed["a/child"] || !m.collapsed["b"] {
		t.Fatal("w did not collapse all directories")
	}
	m = vaultKeys(t, m, "G", "g")
	check("file:1")
	m = vaultKeys(t, m, "g")
	check("dir:a")
	m = vaultKeys(t, m, "j", "l")
	check("dir:b")
	m = vaultKeys(t, m, "l")
	check("dir:b")
}

func TestVaultTreeMouseNavigation(t *testing.T) {
	m := vaultNavigationFixture()
	click := tea.MouseMsg{X: 4, Y: 1, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress}
	updated, _ := m.Update(click)
	m = updated.(vaultModel)
	if m.collapsed["a"] {
		t.Fatal("single click collapsed directory")
	}
	updated, _ = m.Update(click)
	m = updated.(vaultModel)
	if !m.collapsed["a"] {
		t.Fatal("double click did not collapse directory")
	}
	updated, _ = m.Update(click)
	m = updated.(vaultModel)
	if !m.collapsed["a"] {
		t.Fatal("single click expanded directory")
	}
	updated, _ = m.Update(click)
	m = updated.(vaultModel)
	if m.collapsed["a"] {
		t.Fatal("double click did not expand directory")
	}
}

func TestVaultTreeOOpensFile(t *testing.T) {
	m := vaultNavigationFixture()
	m.reports[1].Status = vault.Passphrase
	m = vaultKeys(t, m, "G", "o")
	if m.prompt == nil || m.prompt.file.Path != "top.age" {
		t.Fatal("o did not open the selected file's passphrase prompt")
	}
}
