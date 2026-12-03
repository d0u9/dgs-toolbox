package fileexplorer

import (
	"dgs-toolbox/internal/desktop"
	"dgs-toolbox/internal/filebrowse"
	"fmt"
	"os"
	"path/filepath"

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

func runOperation(id int64, kind operationKind, source, destination string) tea.Cmd {
	return func() tea.Msg {
		var err error
		switch kind {
		case createDirectory:
			err = os.Mkdir(destination, 0o755)
		case renameEntry:
			// Never over an existing name; see filebrowse.Rename.
			_, err = filebrowse.Rename(source, filepath.Base(destination))
		case deleteEntry:
			// Into the trash, where a mistaken delete can be taken back.
			_, err = desktop.Trash(source)
		}
		return operationMsg{id: id, kind: kind, source: source, destination: destination, err: err}
	}
}

func childPath(parent, name string) (string, error) {
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name {
		return "", fmt.Errorf("enter a single valid name")
	}
	return filepath.Join(parent, name), nil
}
