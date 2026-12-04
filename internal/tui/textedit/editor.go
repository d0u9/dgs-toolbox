// Package textedit provides the single-line editor used by forms and dialogs.
package textedit

import (
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

type Model struct{ textinput.Model }

const EchoPassword = textinput.EchoPassword

func Blink() tea.Msg { return textinput.Blink() }

func New() Model {
	editor := textinput.New()
	// Bracketed terminal paste is handled by Update without a clipboard process.
	editor.KeyMap.Paste = key.NewBinding(key.WithDisabled())
	return Model{Model: editor}
}

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok && key.Paste && m.Focused() {
		m.Paste(string(key.Runes))
		return m, nil
	}
	var command tea.Cmd
	m.Model, command = m.Model.Update(msg)
	return m, command
}

// Paste inserts one sanitized line at the cursor.
func (m *Model) Paste(text string) {
	cleaned := []rune(strings.TrimRight(strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return -1
		}
		return r
	}, text), " "))
	value := []rune(m.Value())
	position := m.Position()
	m.SetValue(string(value[:position]) + string(cleaned) + string(value[position:]))
	m.SetCursor(position + len(cleaned))
}
