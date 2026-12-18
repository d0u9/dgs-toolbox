package cred

import (
	"context"
	"fmt"
	"io"
	"strings"

	"dgs-toolbox/internal/processgate"
	"dgs-toolbox/internal/tui/confirm"
	"dgs-toolbox/internal/tui/form"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	fieldRemoteHost = "remote_host"
	fieldRemoteDir  = "remote_dir"
	fieldMode       = "mode"
	fieldOverwrite  = "overwrite"
)

func sendFields(name string) []form.Field {
	return []form.Field{
		{ID: fieldRemoteHost, Kind: form.Text, Label: "Host"},
		{ID: fieldRemoteDir, Kind: form.Text, Label: "Directory", Value: "~"},
		{ID: fieldName, Kind: form.Text, Label: "Name", Value: name},
		{ID: fieldMode, Kind: form.Text, Label: "Mode", Value: defaultSendMode},
		{ID: fieldOverwrite, Kind: form.Checkbox, Label: "Overwrite existing file"},
	}
}

func (m vaultModel) planSend(config confirm.Config) (confirm.Config, error) {
	host, dir := m.value(fieldRemoteHost), m.value(fieldRemoteDir)
	name := m.action.form.Value(fieldName)
	if strings.Contains(host, ":") {
		return config, fmt.Errorf("enter only the SSH host or user@host")
	}
	if dir == "" || strings.TrimSpace(name) == "" || strings.Contains(name, "/") {
		return config, fmt.Errorf("enter a remote directory and a single filename")
	}
	target := host + ":" + strings.TrimSuffix(dir, "/") + "/" + name
	plan, err := NewSendPlan(target, m.value(fieldMode), m.action.form.Checked(fieldOverwrite))
	if err != nil {
		return config, err
	}
	m.action.remote = plan
	config.ConfirmLabel = "Send"
	config.Message = fmt.Sprintf("Send %s to %s with mode %04o?", m.entryLabel(m.action.entry), plan.destination, plan.mode)
	config.Detail = "Do not overwrite. OpenSSH may prompt for authentication."
	if plan.force {
		config.Detail = "Replace an existing regular file. OpenSSH may prompt for authentication."
	}
	return config, nil
}

func (m vaultModel) sendConfirmationFits() bool {
	width, height := lipgloss.Size(m.action.dialog.View(m.actionDialogWidth()))
	return width <= m.width && height <= m.height
}

// tea.Exec releases the terminal for OpenSSH's own authentication prompts.
// The process gate owns stdin (file data), stdout (receipt) and diagnostics.
type terminalSend struct {
	plan sendPlan
	data []byte
	gate processgate.Publisher
}

func (terminalSend) SetStdin(io.Reader)  {}
func (terminalSend) SetStdout(io.Writer) {}
func (terminalSend) SetStderr(io.Writer) {}
func (s terminalSend) Run() error {
	return s.plan.publish(context.Background(), s.gate, s.data)
}

func (flow *actionFlow) sendCommand() tea.Cmd {
	send := terminalSend{flow.remote, flow.entry.Data, processgate.OpenSSH{}}
	return send.command()
}

func (send terminalSend) command() tea.Cmd {
	// Bubble Tea releases mouse tracking for Exec but only restores keyboard input.
	run := tea.Exec(send, func(err error) tea.Msg {
		return actionDoneMsg{summary: "Sent " + send.plan.destination.String(), err: err}
	})
	return tea.Sequence(run, tea.EnableMouseCellMotion)
}
