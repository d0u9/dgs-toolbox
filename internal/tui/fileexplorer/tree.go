package fileexplorer

import (
	"dgs-toolbox/internal/tui/tree"

	tea "github.com/charmbracelet/bubbletea"
)

// explorerTree connects the lazy filesystem tree and its viewport to navigation.
type explorerTree struct{ model *Model }

func (v explorerTree) Current() (tree.Node, bool) {
	t := v.model
	if len(t.visible) == 0 {
		return tree.Node{}, false
	}
	node := t.visible[t.selected]
	result := tree.Node{ID: node.path, Directory: node.isDir, Expanded: node.expanded,
		HasVisibleChild: node.expanded && len(node.children) > 0}
	if node.parent != nil {
		result.ParentID = node.parent.path
	}
	return result, true
}

func (v explorerTree) Move(delta int) {
	t := v.model
	t.selected = min(len(t.visible)-1, max(0, t.selected+delta))
}

func (v explorerTree) First() { v.model.selected = 0 }
func (v explorerTree) Last()  { v.model.selected = max(0, len(v.model.visible)-1) }
func (v explorerTree) Focus(id string) {
	if node := v.model.find(id); node != nil {
		v.model.focusNode(node)
	}
}

func (v explorerTree) SetExpanded(expanded bool) tea.Cmd {
	t := v.model
	node := t.visible[t.selected]
	if !node.isDir {
		return nil
	}
	node.expanded = expanded
	if expanded && !node.loaded && !node.loading {
		node.loading = true
		return readDirectory(t.id, node.path, t.filter, t.showHidden)
	}
	return nil
}

func (v explorerTree) CollapseAll() {
	collapseRecursively(v.model.root)
}

func (v explorerTree) SelectRow(row int) bool {
	t := v.model
	index := t.viewport.YOffset + row
	if row < 0 || row >= t.viewport.Height || index >= len(t.visible) {
		return false
	}
	t.selected = index
	return true
}

func (v explorerTree) Scroll(delta int) {
	t := v.model
	t.viewport.SetYOffset(t.viewport.YOffset + delta)
	t.selected = min(max(t.selected, t.viewport.YOffset), min(len(t.visible)-1, t.viewport.YOffset+t.viewport.Height-1))
}
