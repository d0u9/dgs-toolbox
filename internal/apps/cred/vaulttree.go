package cred

import (
	"path"
	"strconv"
	"strings"
	"time"

	"dgs-toolbox/internal/tui/tree"

	tea "github.com/charmbracelet/bubbletea"
)

// vaultTree connects the vault listing and its scroll list to tree navigation.
type vaultTree struct{ model *vaultModel }

func (v vaultTree) node(id string) tree.Node {
	m := v.model
	kind, value, _ := strings.Cut(id, ":")
	node := tree.Node{ID: id, Directory: kind == "dir"}
	switch kind {
	case "dir":
		node.Expanded = !m.collapsed[value]
	case "file":
		index, err := strconv.Atoi(value)
		if err != nil || index < 0 || index >= len(m.listing.Files) {
			return node
		}
		value = m.listing.Files[index].Path
	default:
		return node
	}
	if parent := path.Dir(value); parent != "." {
		node.ParentID = "dir:" + parent
	}
	return node
}

func (v vaultTree) Current() (tree.Node, bool) {
	m := v.model
	item, ok := m.list.Selected()
	if !ok {
		return tree.Node{}, false
	}
	node := v.node(item.ID)
	if node.Expanded {
		if next, ok := m.list.ItemAt(m.list.Cursor() + 1); ok {
			node.HasVisibleChild = v.node(next.ID).ParentID == node.ID
		}
	}
	return node, true
}

func (v vaultTree) Move(delta int)         { v.model.list.Move(delta) }
func (v vaultTree) First()                 { v.model.list.First() }
func (v vaultTree) Last()                  { v.model.list.Last() }
func (v vaultTree) Focus(id string)        { v.model.list.SelectID(id) }
func (v vaultTree) SelectRow(row int) bool { return v.model.list.SelectRow(row) }

func (v vaultTree) SetExpanded(expanded bool) tea.Cmd {
	m := v.model
	if dir, ok := m.selectedDir(); ok {
		m.collapsed[dir] = !expanded
		m.rebuild()
	}
	return nil
}

func (v vaultTree) CollapseAll() {
	m := v.model
	for _, dir := range m.listing.Directories {
		m.collapsed[dir] = true
	}
	m.rebuild()
}

func (v vaultTree) Scroll(delta int) { v.model.list.Scroll(delta) }

func (m vaultModel) updateVaultTreeMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if msg.Button == tea.MouseButtonLeft {
		m.notice = ""
	}
	activate, cmd := m.navigation.Mouse(vaultTree{&m}, msg, msg.Y-1, time.Now())
	if activate {
		return m.updateKey("enter")
	}
	return m, cmd
}
