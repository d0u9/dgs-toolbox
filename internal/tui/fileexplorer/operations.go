package fileexplorer

import (
	"dgs-toolbox/internal/filebrowse"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type actionMode int

const (
	actionNone actionMode = iota
	actionCreate
	actionRename
	actionDelete
	actionPath
)

type operationKind int

const (
	createDirectory operationKind = iota
	renameEntry
	deleteEntry
)

type operationMsg struct {
	id          int64
	kind        operationKind
	source      string
	destination string
	err         error
}

func runOperation(id int64, kind operationKind, source, destination string, trash func(string) (string, error)) tea.Cmd {
	return func() tea.Msg {
		var err error
		switch kind {
		case createDirectory:
			_, err = filebrowse.CreateFolder(filepath.Dir(destination), filepath.Base(destination))
		case renameEntry:
			// Never over an existing name; see filebrowse.Rename.
			_, err = filebrowse.Rename(source, filepath.Base(destination))
		case deleteEntry:
			// Into the trash, where a mistaken delete can be taken back.
			_, err = trash(source)
		}
		return operationMsg{id: id, kind: kind, source: source, destination: destination, err: err}
	}
}

func childPath(parent, name string) (string, error) {
	if err := filebrowse.CheckName(name); err != nil {
		return "", err
	}
	return filepath.Join(parent, strings.TrimSpace(name)), nil
}
