package tui

import (
	"fmt"
	"log/slog"
	"strings"
	"time"

	dgsapp "dgs-toolbox/internal/app"
	dgsconfig "dgs-toolbox/internal/config"
	"dgs-toolbox/internal/tui/confirm"
	"dgs-toolbox/internal/tui/shortcuts"
	"dgs-toolbox/internal/tui/workspace"

	tea "github.com/charmbracelet/bubbletea"
)

type choice struct {
	appIndex     int
	commandIndex int
}

// Model is the single shell model. It owns the picker and exactly one active
// leaf command; replacing or leaving a command discards its model.
type Model struct {
	logger        *slog.Logger
	apps          []dgsapp.App
	pickerApp     int
	selected      int
	active        workspace.CommandModel
	activeApp     int
	activeCommand int
	// showKeys is the panel listing every key valid now.
	showKeys    bool
	confirmQuit bool
	quitDialog  confirm.Model
	// confirmLeave guards the way out of a command. Leaving throws away what
	// the session was holding — a Capture half filled in, a plan not yet run —
	// and esc is one key away from the esc that walks back a column, so it is
	// asked about rather than done.
	confirmLeave     bool
	leaveDialog      confirm.Model
	width            int
	height           int
	now              time.Time
	metrics          shellMetrics
	topBarVisibility dgsapp.TopBarVisibility
	globalConfig     dgsconfig.Config
	launchErr        string
}

type tickMsg time.Time

// NewModel creates either a scoped picker or a directly active leaf command.
func NewModel(apps []dgsapp.App, launch dgsapp.Launch) Model {
	return NewModelWithGlobalConfig(apps, launch, dgsconfig.Default())
}

func NewModelWithConfig(apps []dgsapp.App, launch dgsapp.Launch, topBar dgsapp.TopBarVisibility) Model {
	global := dgsconfig.Default()
	dgsapp.ShellPart.Set(&global, dgsapp.Shell{TopBar: dgsapp.TopBar{
		Disk: boolPointer(topBar.Disk), Network: boolPointer(topBar.Network),
		CPU: boolPointer(topBar.CPU), Time: boolPointer(topBar.Time),
	}})
	return NewModelWithGlobalConfig(apps, launch, global)
}

func boolPointer(value bool) *bool { return &value }

func NewModelWithGlobalConfig(apps []dgsapp.App, launch dgsapp.Launch, global dgsconfig.Config) Model {
	m := Model{
		apps:             apps,
		logger:           launch.Logger,
		pickerApp:        -1,
		activeApp:        -1,
		activeCommand:    -1,
		width:            80,
		height:           24,
		now:              time.Now(),
		topBarVisibility: dgsapp.ShellPart.Get(global).Visibility(),
		globalConfig:     global,
	}

	if launch.App == "" {
		return m
	}

	appIndex := findApp(apps, launch.App)
	if appIndex < 0 {
		m.launchErr = fmt.Sprintf("unknown app %q", launch.App)
		return m
	}
	m.pickerApp = appIndex

	if launch.Command == "" {
		return m
	}

	commandIndex := findCommand(apps[appIndex], launch.Command)
	if commandIndex < 0 {
		m.launchErr = fmt.Sprintf("unknown command %q for app %q", launch.Command, launch.App)
		return m
	}
	m.selected = commandIndex
	if err := launch.Flags.Apply(&m.globalConfig); err != nil {
		m.launchErr = err.Error()
		return m
	}
	return m.activate(choice{appIndex: appIndex, commandIndex: commandIndex})
}

func (m Model) Init() tea.Cmd {
	metrics := tea.Cmd(nil)
	if m.topBarVisibility.Disk || m.topBarVisibility.Network || m.topBarVisibility.CPU {
		metrics = sampleMetricsCmd()
	}
	if m.active == nil {
		return tea.Batch(tick(), metrics)
	}
	return tea.Batch(tick(), metrics, m.active.Init())
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case workspace.RequestQuitMsg:
		m.openQuitConfirmation()
		return m, nil
	case tickMsg:
		m.now = time.Time(msg)
		if m.topBarVisibility.Disk || m.topBarVisibility.Network || m.topBarVisibility.CPU {
			return m, tea.Batch(tick(), sampleMetricsCmd())
		}
		return m, tick()
	case metricsMsg:
		if msg.err == nil {
			m.metrics.update(msg.counters)
		}
		return m, nil
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.active != nil {
			return m.forwardToActive(m.workspaceSizeMsg())
		}
		return m, nil
	case tea.KeyMsg:
		return m.updateKey(msg)
	case tea.MouseMsg:
		if m.showKeys {
			m.showKeys = msg.Action != tea.MouseActionPress
			return m, nil
		}
		if m.active != nil && msg.Y == 0 && msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
			if index, ok := m.tabAtX(msg.X); ok {
				return m.forwardToActive(workspace.TabSelectedMsg{Index: index})
			}
			return m, nil
		}
		if m.active != nil && msg.Y > 0 && msg.Y < m.height-1 {
			msg.Y--
			return m.forwardToActive(msg)
		}
		return m, nil
	default:
		if m.active != nil {
			return m.forwardToActive(msg)
		}
		return m, nil
	}
}

func (m Model) updateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+z" {
		// Raw mode delivers Ctrl+Z as a key rather than SIGTSTP; hand it back
		// to the terminal so job control works as it does outside dgs.
		return m, tea.Suspend
	}
	if key == "ctrl+c" {
		if m.captures(key) {
			return m.forwardToActive(msg)
		}
		m.openQuitConfirmation()
		return m, nil
	}
	if m.confirmQuit {
		var decision confirm.Decision
		m.quitDialog, decision = m.quitDialog.Update(key)
		switch decision {
		case confirm.Confirmed:
			m.closeActive()
			return m, tea.Quit
		case confirm.Cancelled:
			m.confirmQuit = false
		}
		return m, nil
	}
	if m.confirmLeave {
		var decision confirm.Decision
		m.leaveDialog, decision = m.leaveDialog.Update(key)
		switch decision {
		case confirm.Confirmed:
			m.confirmLeave = false
			return m.leaveCommand(), nil
		case confirm.Cancelled:
			m.confirmLeave = false
		}
		return m, nil
	}
	if m.showKeys {
		m.showKeys = false
		return m, nil
	}
	if m.captures(key) {
		return m.forwardToActive(msg)
	}
	if key == shortcuts.Key {
		m.showKeys = true
		return m, nil
	}
	if key == "q" {
		m.openQuitConfirmation()
		return m, nil
	}
	if key == "esc" {
		if m.active != nil {
			m.openLeaveConfirmation()
			return m, nil
		}
		m.openQuitConfirmation()
		return m, nil
	}

	if m.active != nil {
		return m.forwardToActive(msg)
	}
	if m.launchErr != "" {
		return m, nil
	}

	switch key {
	case "up", "k":
		choices := m.choices()
		if len(choices) > 0 {
			m.selected = (m.selected - 1 + len(choices)) % len(choices)
		}
	case "down", "j":
		choices := m.choices()
		if len(choices) > 0 {
			m.selected = (m.selected + 1) % len(choices)
		}
	case "enter":
		choices := m.choices()
		if len(choices) > 0 {
			m = m.activate(choices[m.selected])
			if m.active != nil {
				return m, m.active.Init()
			}
		}
	}
	return m, nil
}

// captures reports whether the active command keeps a shell key for itself.
func (m Model) captures(key string) bool {
	capturer, ok := m.active.(workspace.ShellKeyCapturer)
	return ok && capturer.CapturesShellKey(key)
}

func (m *Model) openQuitConfirmation() {
	m.confirmQuit = true
	m.quitDialog = confirm.New(confirm.Config{
		Title: "QUIT DGS?", Message: "Exit the application?",
		Detail:       "No active file operation will be interrupted.",
		ConfirmLabel: "Yes", CancelLabel: "No",
	})
}

// openLeaveConfirmation asks before going back to the picker. The command is
// named in the question because the reader's hand is already on esc, and a
// dialog that does not say what it is about is read as the one they expected.
func (m *Model) openLeaveConfirmation() {
	name := "this command"
	if m.active != nil {
		app := m.apps[m.activeApp]
		name = app.Name
		if !app.Direct {
			name += " " + app.Commands[m.activeCommand].Name
		}
	}
	m.confirmLeave = true
	m.leaveDialog = confirm.New(confirm.Config{
		Title:        "LEAVE " + strings.ToUpper(name) + "?",
		Message:      "Go back to the command picker?",
		Detail:       "Anything filled in but not yet run is lost. What has already been written stays written.",
		ConfirmLabel: "Leave", CancelLabel: "Stay",
	})
}

// leaveCommand drops the active command and returns to the picker.
func (m Model) leaveCommand() Model {
	m.closeActive()
	m.active = nil
	m.activeApp = -1
	m.activeCommand = -1
	return m
}

// closeActive tells the active command it is being dropped.
func (m Model) closeActive() {
	if closer, ok := m.active.(workspace.Closer); ok {
		closer.Close()
	}
}

func (m Model) activate(selected choice) Model {
	command := m.apps[selected.appIndex].Commands[selected.commandIndex]
	if command.New == nil && command.NewWithConfig == nil {
		m.launchErr = fmt.Sprintf("command %q has no model factory", command.ID)
		return m
	}
	if err := m.globalConfig.PartErr(m.apps[selected.appIndex].ID); err != nil {
		m.launchErr = err.Error()
		return m
	}
	var model tea.Model
	if command.NewWithConfig != nil {
		model = command.NewWithConfig(m.globalConfig, m.logger)
	} else {
		model = command.New()
	}
	active, ok := model.(workspace.CommandModel)
	if !ok {
		m.launchErr = fmt.Sprintf("command %q returned incompatible model %T", command.ID, model)
		return m
	}
	m.active = active
	m.activeApp = selected.appIndex
	m.activeCommand = selected.commandIndex
	updated, _ := m.active.Update(m.workspaceSizeMsg())
	if active, ok := updated.(workspace.CommandModel); ok {
		m.active = active
	}
	return m
}

func (m Model) forwardToActive(msg tea.Msg) (tea.Model, tea.Cmd) {
	updated, cmd := m.active.Update(msg)
	active, ok := updated.(workspace.CommandModel)
	if !ok {
		m.launchErr = fmt.Sprintf("command returned incompatible model %T", updated)
		m.active = nil
		return m, cmd
	}
	m.active = active
	return m, cmd
}

func (m Model) workspaceSizeMsg() tea.WindowSizeMsg {
	height := m.height - 2
	if height < 0 {
		height = 0
	}
	return tea.WindowSizeMsg{Width: m.width, Height: height}
}

func (m Model) choices() []choice {
	if m.pickerApp >= 0 {
		commands := m.apps[m.pickerApp].Commands
		choices := make([]choice, len(commands))
		for i := range commands {
			choices[i] = choice{appIndex: m.pickerApp, commandIndex: i}
		}
		return choices
	}

	var choices []choice
	for appIndex, app := range m.apps {
		for commandIndex := range app.Commands {
			choices = append(choices, choice{appIndex: appIndex, commandIndex: commandIndex})
		}
	}
	return choices
}

func (m Model) choiceLabel(selected choice) string {
	app := m.apps[selected.appIndex]
	command := app.Commands[selected.commandIndex]
	if app.Direct {
		return app.Name
	}
	if m.pickerApp >= 0 {
		return command.Name
	}
	return app.Name + " / " + command.Name
}

func findApp(apps []dgsapp.App, id string) int {
	for i := range apps {
		if apps[i].ID == id {
			return i
		}
	}
	return -1
}

func findCommand(app dgsapp.App, id string) int {
	for i := range app.Commands {
		if app.Commands[i].ID == id {
			return i
		}
	}
	return -1
}

func tick() tea.Cmd {
	return tea.Tick(time.Second, func(now time.Time) tea.Msg {
		return tickMsg(now)
	})
}
