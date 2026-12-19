// Package workspace is the contract between the shell and the workspaces it
// hosts: what a workspace shows in the shared bars and which shell keys and
// messages it takes part in. Workspaces import this package, never the shell.
package workspace

import (
	tea "github.com/charmbracelet/bubbletea"

	"dgs-toolbox/internal/tui/shortcuts"
)

// RequestQuitMsg lets a mouse action inside a command request the shell-owned
// quit confirmation instead of terminating the Bubble Tea program directly.
type RequestQuitMsg struct{}

// Status is the three-part contribution rendered by the shared status bar.
type Status struct {
	Left   string
	Center string
	// Right lists the keys valid now, most immediate first. The bar shows
	// the first few; the key panel shows them all.
	Right shortcuts.List
}

// CommandModel is a leaf command component hosted by the shared shell.
type CommandModel interface {
	tea.Model
	Status() Status
}

// ShellKeyCapturer lets a command retain keys that normally belong to the
// shell. Text editors use this so q is text and Esc cancels editing.
type ShellKeyCapturer interface {
	CapturesShellKey(key string) bool
}

// IsTextKey reports whether key is both a shell key and a character that a
// text editor must receive.
func IsTextKey(key string) bool { return key == "q" || key == shortcuts.Key }

// Closer lets a command let go of what it holds — plaintext in memory, say —
// when the shell leaves it for the picker or quits. Close is called once, and
// the model is not used afterwards.
type Closer interface {
	Close()
}

// CommandPathContributor lets an active command append workflow state to the
// shell breadcrumb without taking ownership of the top bar.
type CommandPathContributor interface {
	CommandPath() []string
}

// Tab describes one command-owned session in the shell's top-left tab bar.
// Commands without a TabContributor keep the shell's derived command label.
type Tab struct {
	Label  string
	Active bool
}

// TabContributor lets a command populate the shell-owned tab bar without
// taking ownership of the rest of the top bar.
type TabContributor interface {
	Tabs() []Tab
}

// TabSelectedMsg reports a primary click on a shell-rendered tab. The shell
// owns tab hit testing; the command owns what activating that tab means.
type TabSelectedMsg struct {
	Index int
}

// DefaultContentWidth is the preferred width for command configuration
// surfaces. Commands still shrink to fit narrower terminals.
const DefaultContentWidth = 100
