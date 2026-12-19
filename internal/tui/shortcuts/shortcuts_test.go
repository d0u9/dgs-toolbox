package shortcuts

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestListReadsAsHints(t *testing.T) {
	if got := (List{{"↑↓", "Move"}, {"A", "New folder"}}).String(); got != "↑↓ Move  A New folder" {
		t.Fatal(got)
	}
}

func TestViewShowsEveryKeyInAShortTerminal(t *testing.T) {
	keys := List{{"a", "One"}, {"b", "Two"}, {"c", "Three"}, {"d", "Four"}, {"e", "Five"}}
	view := View("TEST", keys, 60, 9)
	for _, k := range keys {
		if !strings.Contains(view, k[1]) {
			t.Errorf("missing %v:\n%s", k, view)
		}
	}
	if lipgloss.Height(view) > 9 || lipgloss.Width(view) > 60 {
		t.Fatalf("panel is %dx%d", lipgloss.Width(view), lipgloss.Height(view))
	}
}
