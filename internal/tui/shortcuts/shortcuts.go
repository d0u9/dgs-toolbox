// Package shortcuts holds the keys a workspace lists in its status and shows
// them all in one panel. That list is the only list of keys: the status
// bar shows the first few, and the panel shows every one.
package shortcuts

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"dgs-toolbox/internal/text"
)

// Key opens the panel.
const Key = "?"

// Shortcut is one key, or several alternatives, and then what it does.
type Shortcut [2]string

// Open advertises the panel itself in the status bar.
var Open = Shortcut{Key, "Keys"}

// List is the keys of one state, most immediate first.
type List []Shortcut

// String writes the keys as hints for one row.
func (l List) String() string {
	hints := make([]string, len(l))
	for i, s := range l {
		hints[i] = s[0] + " " + s[1]
	}
	return strings.Join(hints, "  ")
}

var (
	accent     = lipgloss.AdaptiveColor{Light: "#5A56E0", Dark: "#7D7AFF"}
	frameStyle = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(accent).Padding(0, 2)
	keyStyle   = lipgloss.NewStyle().Bold(true).Foreground(accent)
	noteStyle  = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#666666", Dark: "#999999"})
)

const (
	frameWidth  = 6 // border and padding
	frameHeight = 6 // border, title, footer and the blank rows around the keys
	columnGap   = 4
)

// View renders the panel within width and height, using as many columns as the
// height needs.
func View(title string, keys List, width, height int) string {
	rows := max(1, height-frameHeight)
	var columns []string
	for start := 0; start < len(keys); start += rows {
		if start > 0 {
			columns = append(columns, strings.Repeat(" ", columnGap))
		}
		columns = append(columns, column(keys[start:min(len(keys), start+rows)]))
	}
	content := keyStyle.Render("KEYS · "+title) + "\n\n" +
		lipgloss.JoinHorizontal(lipgloss.Top, columns...) + "\n\n" +
		noteStyle.Render(Key+" or esc Close")
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		lines[i] = text.Truncate(line, max(1, width-frameWidth))
	}
	return frameStyle.Render(strings.Join(lines, "\n"))
}

func column(keys List) string {
	wide := 0
	for _, k := range keys {
		wide = max(wide, lipgloss.Width(k[0]))
	}
	lines := make([]string, len(keys))
	for i, k := range keys {
		lines[i] = keyStyle.Render(k[0]) + strings.Repeat(" ", wide-lipgloss.Width(k[0])+2) + k[1]
	}
	return strings.Join(lines, "\n")
}
