// Package tree provides shared keyboard and mouse interaction for tree views.
package tree

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"dgs-toolbox/internal/tui/shortcuts"
)

// Node describes the selected row's relationships, independently of its data.
// IDs identify nodes across changes to the visible rows.
type Node struct {
	ID, ParentID                         string
	Directory, Expanded, HasVisibleChild bool
}

// View is the contract between navigation and the tree's data and renderer.
// Expanding may return a command to populate children asynchronously.
type View interface {
	Current() (Node, bool)
	Move(delta int)
	First()
	Last()
	Focus(id string)
	SetExpanded(expanded bool) tea.Cmd
	CollapseAll()
	SelectRow(row int) bool
	Scroll(delta int)
}

// Navigator holds the input state for one tree session.
type Navigator struct {
	pendingG    bool
	lastClickID string
	lastClickAt time.Time
}

// Reset clears unfinished gestures when the tree loses focus or changes root.
func (n *Navigator) Reset() { *n = Navigator{} }

const doubleClickInterval = 500 * time.Millisecond
const wheelRows = 3

// Hint describes the directory disclosure keys shared by tree views.
var Hint = shortcuts.List{{"←→", "Fold"}, {"o", "Toggle/Open"}, {"O", "Parent"}, {"w", "Fold all"}, {"gg/G", "First/Last"}}

// Key applies shared navigation and returns the key for the caller to handle,
// or an empty key when navigation consumed it. File activation uses Enter.
func (n *Navigator) Key(view View, key string) (string, tea.Cmd) {
	previousG := n.pendingG
	n.pendingG = key == "g" && !previousG
	n.lastClickID = ""
	node, ok := view.Current()
	if !ok {
		n.pendingG = false
		return key, nil
	}
	switch key {
	case "up", "k":
		view.Move(-1)
	case "down", "j":
		view.Move(1)
	case "home", "gg":
		view.First()
	case "g":
		if previousG {
			view.First()
		}
	case "end", "G":
		view.Last()
	case "right", "l":
		if node.Directory && !node.Expanded {
			return "", view.SetExpanded(true)
		}
		if node.HasVisibleChild {
			view.Move(1)
		}
	case "left", "h":
		if node.Directory && node.Expanded {
			return "", view.SetExpanded(false)
		}
		if node.ParentID != "" {
			view.Focus(node.ParentID)
		}
	case "o":
		if node.Directory {
			return "", view.SetExpanded(!node.Expanded)
		}
		return "enter", nil
	case "O":
		if node.ParentID != "" {
			view.Focus(node.ParentID)
			return "", view.SetExpanded(false)
		}
	case "w":
		view.CollapseAll()
		view.First()
	default:
		return key, nil
	}
	return "", nil
}

// Mouse applies wheel scrolling or row clicks. The row is relative to the
// viewport; a double-click on a file requests activation from the caller.
func (n *Navigator) Mouse(view View, msg tea.MouseMsg, row int, now time.Time) (bool, tea.Cmd) {
	if msg.Action != tea.MouseActionPress {
		return false, nil
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp, tea.MouseButtonWheelDown:
		n.pendingG, n.lastClickID = false, ""
		delta := wheelRows
		if msg.Button == tea.MouseButtonWheelUp {
			delta = -delta
		}
		view.Scroll(delta)
	case tea.MouseButtonLeft:
		return n.click(view, row, now)
	}
	return false, nil
}

// A click focuses a row. Separate clicks never change expansion.
func (n *Navigator) click(view View, row int, now time.Time) (activate bool, cmd tea.Cmd) {
	n.pendingG = false
	if !view.SelectRow(row) {
		n.lastClickID = ""
		return false, nil
	}
	node, ok := view.Current()
	if !ok {
		return false, nil
	}
	double := n.lastClickID == node.ID && now.Sub(n.lastClickAt) <= doubleClickInterval
	n.lastClickID, n.lastClickAt = node.ID, now
	if !double {
		return false, nil
	}
	n.lastClickID = ""
	if node.Directory {
		return false, view.SetExpanded(!node.Expanded)
	}
	return true, nil
}
