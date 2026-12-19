package tree

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// clickView supplies a single row to exercise click timing without a real clock.
type clickView struct {
	node Node
}

func (v *clickView) Current() (Node, bool)  { return v.node, true }
func (v *clickView) Move(int)               {}
func (v *clickView) First()                 {}
func (v *clickView) Last()                  {}
func (v *clickView) Focus(string)           {}
func (v *clickView) CollapseAll()           {}
func (v *clickView) Scroll(int)             {}
func (v *clickView) SelectRow(row int) bool { return row == 0 }
func (v *clickView) SetExpanded(expanded bool) tea.Cmd {
	v.node.Expanded = expanded
	return nil
}

func TestClickTiming(t *testing.T) {
	view := &clickView{node: Node{ID: "folder", Directory: true}}
	var nav Navigator
	click := tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress}
	start := time.Unix(1, 0)
	if activate, _ := nav.Mouse(view, click, 0, start); activate || view.node.Expanded {
		t.Fatal("the initial click changed expansion")
	}
	later := start.Add(time.Second)
	if activate, _ := nav.Mouse(view, click, 0, later); activate || view.node.Expanded {
		t.Fatal("two separate clicks changed expansion")
	}
	if activate, _ := nav.Mouse(view, click, 0, later.Add(100*time.Millisecond)); activate || !view.node.Expanded {
		t.Fatal("double click did not expand directory")
	}
	if activate, _ := nav.Mouse(view, click, 0, later.Add(200*time.Millisecond)); activate || !view.node.Expanded {
		t.Fatal("a third click was treated as another double click")
	}
}

func TestFileDoubleClickRequestsActivation(t *testing.T) {
	view := &clickView{node: Node{ID: "file"}}
	var nav Navigator
	click := tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress}
	start := time.Unix(1, 0)
	if activate, _ := nav.Mouse(view, click, 0, start); activate {
		t.Fatal("a single click activated the file")
	}
	if activate, _ := nav.Mouse(view, click, 0, start.Add(100*time.Millisecond)); !activate {
		t.Fatal("double click did not request file activation")
	}
}
