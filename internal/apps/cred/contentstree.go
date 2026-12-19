package cred

import (
	"strconv"

	"dgs-toolbox/internal/cred/actions"
	"dgs-toolbox/internal/cred/opened"
	"dgs-toolbox/internal/tui/tree"

	tea "github.com/charmbracelet/bubbletea"
)

// contentsTree connects an open file's entries to tree navigation.
type contentsTree struct{ model *vaultModel }

// id is the row of the entry at p, or empty when no row stands for it.
func (v contentsTree) id(p string) string {
	if p == actions.RootPath {
		return rootItemID
	}
	for i, entry := range v.model.open.opened.Entries {
		if entry.Path == p {
			return strconv.Itoa(i)
		}
	}
	return ""
}

func (v contentsTree) Current() (tree.Node, bool) {
	m := v.model
	entry, ok := m.selectedEntry()
	if !ok {
		return tree.Node{}, false
	}
	node := tree.Node{ID: v.id(entry.Path), Directory: entry.Kind == opened.KindDirectory}
	if parent := m.parentOf(entry.Path); parent != "" {
		node.ParentID = v.id(parent)
	}
	node.Expanded = node.Directory && !m.open.collapsed[entry.Path]
	if node.Expanded {
		next, ok := m.open.list.ItemAt(m.open.list.Cursor() + 1)
		if child, found := m.entryOf(next.ID); ok && found {
			node.HasVisibleChild = m.parentOf(child.Path) == entry.Path
		}
	}
	return node, true
}

func (v contentsTree) Move(delta int)         { v.model.open.list.Move(delta) }
func (v contentsTree) First()                 { v.model.open.list.First() }
func (v contentsTree) Last()                  { v.model.open.list.Last() }
func (v contentsTree) Focus(id string)        { v.model.open.list.SelectID(id) }
func (v contentsTree) SelectRow(row int) bool { return v.model.open.list.SelectRow(row) }
func (v contentsTree) Scroll(delta int)       { v.model.open.list.Scroll(delta) }

func (v contentsTree) SetExpanded(expanded bool) tea.Cmd {
	if entry, ok := v.model.selectedEntry(); ok && entry.Kind == opened.KindDirectory {
		v.model.open.collapsed[entry.Path] = !expanded
		v.model.rebuildContents()
	}
	return nil
}

func (v contentsTree) CollapseAll() {
	m := v.model
	if root, ok := m.rootEntry(); ok {
		m.open.collapsed[root.Path] = true
	}
	for _, entry := range m.open.opened.Entries {
		if entry.Kind == opened.KindDirectory {
			m.open.collapsed[entry.Path] = true
		}
	}
	m.rebuildContents()
}

// navigateContents runs one navigation step and starts the preview over when
// it lands on another entry, so a revealed key is never carried along.
func (m *vaultModel) navigateContents(step func(tree.View)) {
	before, _ := m.open.list.Selected()
	step(contentsTree{m})
	if after, _ := m.open.list.Selected(); after.ID != before.ID {
		m.open.scroll, m.open.reveal = 0, false
	}
}
