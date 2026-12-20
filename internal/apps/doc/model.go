// Package doc is the dgs doc command: a tree of important documents. The
// terminal starts the local page and says where it is; the page does the rest.
//
// The design is docs/apps/doc/.
package doc

import (
	"strings"

	docweb "dgs-toolbox/internal/apps/doc/web"
	"dgs-toolbox/internal/tui/shortcuts"
	"dgs-toolbox/internal/tui/workspace"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var (
	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(
		lipgloss.AdaptiveColor{Light: "#024ad8", Dark: "#296ef9"},
	)
	hintStyle = lipgloss.NewStyle().Foreground(
		lipgloss.AdaptiveColor{Light: "#636363", Dark: "#999999"},
	)
	warnStyle = lipgloss.NewStyle().Foreground(
		lipgloss.AdaptiveColor{Light: "#b3262b", Dark: "#ff8a8a"},
	)
)

type browserOpenedMsg struct{ err error }

type servedMsg struct {
	url string
	err error
}

// Model is dgs doc: it starts the page and says where it is.
type Model struct {
	openErr  error
	settings docweb.Settings
	url      string
	err      error
	width    int
	height   int
}

// NewModel builds the command model.
func NewModel(settings docweb.Settings) Model {
	return Model{settings: settings, width: 80, height: 22}
}

func (m Model) Init() tea.Cmd {
	return func() tea.Msg {
		url, err := docweb.Serve(m.settings)
		return servedMsg{url: url, err: err}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case browserOpenedMsg:
		m.openErr = msg.err
	case servedMsg:
		m.url, m.err = msg.url, msg.err
	case tea.KeyMsg:
		if msg.String() == "o" && m.url != "" {
			url := m.url
			return m, func() tea.Msg {
				return browserOpenedMsg{err: workspace.OpenPage(url, m.settings.Logger)}
			}
		}
	}
	return m, nil
}

func (m Model) View() string {
	// Labels are padded to the widest so every value starts in one column.
	trees := m.settings.ResolvedTrees()
	labels := make([]string, len(trees))
	width := len("Page")
	for i, tree := range trees {
		labels[i] = "Tree"
		if tree.Name != "" {
			labels[i] += " " + tree.Name
		}
		width = max(width, lipgloss.Width(labels[i]))
	}
	label := func(text string) string {
		return hintStyle.Render(text + strings.Repeat(" ", width-lipgloss.Width(text)+2))
	}
	lines := []string{}
	switch {
	case m.err != nil:
		lines = append(lines, warnStyle.Render("Web server failed: "+m.err.Error()))
	case m.url == "":
		lines = append(lines, hintStyle.Render("Starting the local page…"))
	default:
		lines = append(lines, label("Page")+m.url)
	}
	if m.openErr != nil {
		lines = append(lines, warnStyle.Render("Open page failed: "+m.openErr.Error()))
	}
	for i, tree := range trees {
		lines = append(lines, label(labels[i])+tree.Root)
	}
	lines = append(lines, "", hintStyle.Render("Import copies a PDF in after reading it back. The original is never touched."))
	content := titleStyle.Render("DOC") + "\n\n" + lipgloss.JoinVertical(lipgloss.Left, lines...)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}

func (m Model) Status() workspace.Status {
	state := "STARTING"
	if m.url != "" {
		state = "SERVING"
	}
	if m.err != nil {
		state = "FAILED"
	}
	return workspace.Status{Left: state, Center: "Doc", Right: shortcuts.List{{"o", "Open page"}, {"esc", "Back"}, {"q", "Quit"}}}
}
