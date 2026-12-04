package textedit

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestBracketedPasteUsesFormRules(t *testing.T) {
	editor := New()
	editor.SetValue("xy")
	editor.SetCursor(1)
	editor.Focus()
	editor, _ = editor.Update(tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune("A\nB  ")})
	if editor.Value() != "xABy" || editor.Position() != 3 {
		t.Fatalf("value = %q, cursor = %d", editor.Value(), editor.Position())
	}
}
