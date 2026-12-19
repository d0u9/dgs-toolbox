package cred

import (
	"path"
	"strings"

	"dgs-toolbox/internal/cred/vault"
	"dgs-toolbox/internal/filebrowse"
	"dgs-toolbox/internal/text"
	"dgs-toolbox/internal/tui/pageactions"
	"dgs-toolbox/internal/tui/textedit"

	tea "github.com/charmbracelet/bubbletea"
)

// selectedFolder is the relative directory for operations applied inside the
// selected directory or beside the selected file.
func (m vaultModel) selectedFolder() string {
	if dir, ok := m.selectedDir(); ok {
		return dir
	}
	if file, _, ok := m.selectedFile(); ok {
		return path.Dir(file.Path)
	}
	return "."
}

type folderFlow struct {
	parent  string
	input   textedit.Model
	err     string
	running bool
}

type folderCreatedMsg struct {
	name string
	err  error
}

func (m *vaultModel) startFolder() tea.Cmd {
	if m.root == "" || !m.loaded || m.listErr != nil || m.snap.settingsErr != nil {
		m.notice = "! Choose a usable vault folder first"
		return nil
	}
	input := textedit.New()
	input.Prompt = ""
	input.Focus()
	m.folder = &folderFlow{parent: m.selectedFolder(), input: input}
	return textedit.Blink
}

func (m vaultModel) updateFolder(msg tea.Msg) (tea.Model, tea.Cmd) {
	flow := m.folder
	if flow.running {
		return m, nil
	}
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "esc":
			m.folder = nil
			return m, nil
		case "enter":
			name := strings.TrimSpace(flow.input.Value())
			if err := filebrowse.CheckName(name); err != nil {
				flow.err = err.Error()
				return m, nil
			}
			if strings.HasPrefix(name, ".") {
				flow.err = "Hidden folders are not listed in the vault."
				return m, nil
			}
			flow.running = true
			return m, createVaultFolder(m.root, flow.parent, name)
		}
		flow.err = ""
	}
	var cmd tea.Cmd
	flow.input, cmd = flow.input.Update(msg)
	return m, cmd
}

func createVaultFolder(root, parent, name string) tea.Cmd {
	return func() tea.Msg {
		directory, err := vault.OpenDirectory(root, parent)
		if err != nil {
			return folderCreatedMsg{err: err}
		}
		defer directory.Close()
		created, err := filebrowse.CreateFolderIn(directory, name)
		return folderCreatedMsg{name: created, err: err}
	}
}

func (m vaultModel) finishFolder(msg folderCreatedMsg) (tea.Model, tea.Cmd) {
	flow := m.folder
	if msg.err != nil {
		flow.running = false
		flow.err = msg.err.Error()
		return m, nil
	}
	m.folder = nil
	m.collapsed[flow.parent] = false
	m.selectPath = path.Join(flow.parent, msg.name)
	m.notice = "Created " + m.selectPath + " · Git publishes it once it holds a file"
	scan := m.scan(m.root)
	return m, scan
}

func (m vaultModel) folderView() string {
	flow := m.folder
	w, h := pickerSize(m.width, m.height)
	inner := max(1, w-4)
	lines := []string{titleStyle.Render("NEW FOLDER"), "", mutedStyle.Render("In " + flow.parent), "", "› " + flow.input.View()}
	if flow.err != "" {
		lines = append(lines, "")
		lines = append(lines, text.Wrapped(warnStyle.Render("! "+flow.err), inner)...)
	}
	return modalBox(lines, pageactions.Footer(inner, "esc Cancel", pageactions.Inline("Create", !flow.running)), w, h)
}
