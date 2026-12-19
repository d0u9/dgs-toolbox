package cred

import (
	"fmt"
	"path"
	"strings"

	"dgs-toolbox/internal/cred/record"
	"dgs-toolbox/internal/cred/seal"
	"dgs-toolbox/internal/text"
	"dgs-toolbox/internal/tui/confirm"
	"dgs-toolbox/internal/tui/pageactions"
	"dgs-toolbox/internal/tui/shortcuts"
	"dgs-toolbox/internal/tui/workspace"

	tea "github.com/charmbracelet/bubbletea"
)

// startCopy begins saving the file under the cursor as another file encrypted
// to post-quantum keys. It is an edit that ends in a new file.
func (m *vaultModel) startCopy() tea.Cmd {
	for _, host := range postQuantumFolder(m.snap.folder).Hosts {
		if len(host.Keys) > 0 {
			return m.beginEdit(true)
		}
	}
	m.notice = "! No post-quantum key in the recipient folder; generate one in dgs cred keys"
	return nil
}

// copyPicker lists only post-quantum keys. Those of this machine and of the
// hosts the file was encrypted to start checked.
func (m vaultModel) copyPicker(recorded *record.Record) *recipientPicker {
	folder := postQuantumFolder(m.snap.folder)
	hosts := map[string]bool{}
	if recorded != nil {
		for _, r := range recorded.Recipients {
			hosts[r.Host] = true
		}
	}
	initial := map[string]bool{}
	for _, host := range folder.Hosts {
		for _, key := range host.Keys {
			if hosts[host.Name] || m.snap.held[key.Key] {
				initial[key.Key] = true
			}
		}
	}
	return newRecipientPicker(folder, m.snap.held, initial, nil)
}

func (m vaultModel) toCopyDestination() (tea.Model, tea.Cmd) {
	flow := m.edit
	if err := m.checkEditKeys(); err != nil {
		flow.err = err.Error()
		return m, nil
	}
	flow.err = ""
	flow.destination = newDestinationForm(flow.file.Path, "Save copy")
	flow.stage = editDestination
	return m, nil
}

func (m vaultModel) updateCopyDestination(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	flow := m.edit
	if key.Paste {
		flow.destination.Paste(string(key.Runes))
		return m, nil
	}
	switch updateDestinationForm(&flow.destination, key.String()) {
	case destinationCancelled:
		flow.err = ""
		flow.stage = editRecipients
	case destinationContinued:
		if err := m.checkDestinationForm(flow.destination); err != nil {
			flow.err = err.Error()
			return m, nil
		}
		flow.err = ""
		flow.dialog = confirm.New(m.copyConfirmConfig())
		flow.stage = editConfirm
	}
	return m, nil
}

func (m vaultModel) copyConfirmConfig() confirm.Config {
	flow := m.edit
	to := formDestination(flow.destination)
	chosen := flow.choose.chosen()
	names := make([]string, len(chosen))
	for i, r := range chosen {
		names[i] = describe(r)
	}
	notes := []string{"For " + strings.Join(names, ", ") + "."}
	if without := hostsWithout(flow.recorded, chosen); len(without) > 0 {
		notes = append(notes, "These can open the original but not the copy: "+strings.Join(without, ", ")+".")
	}
	if flow.recorded == nil {
		notes = append(notes, "The original has no record, so what it was encrypted to is not known.")
	}
	if dir := path.Dir(to); dir != "." && !m.hasFolder(dir) {
		notes = append(notes, dir+" does not exist yet and is created.")
	}
	notes = append(notes, "The original stays as it is.")
	return confirm.Config{
		Title:        "SAVE POST-QUANTUM COPY",
		Message:      fmt.Sprintf("Encrypt %s again as %s?", flow.file.Path, to),
		Detail:       strings.Join(notes, " "),
		ConfirmLabel: "Save copy",
		CancelLabel:  "Back",
	}
}

// hostsWithout names the recorded recipients whose host has no chosen key.
func hostsWithout(recorded *record.Record, chosen []seal.Recipient) []string {
	if recorded == nil {
		return nil
	}
	covered := map[string]bool{}
	for _, r := range chosen {
		covered[r.Host] = true
	}
	var without []string
	for _, r := range recorded.Recipients {
		if r.Host == "" || !covered[r.Host] {
			without = append(without, describe(seal.Recipient{PublicKey: r.PublicKey, Host: r.Host, Description: r.Description}))
		}
	}
	return without
}

func (m vaultModel) copyView() string {
	flow := m.edit
	w, h := pickerSize(m.width, m.height)
	inner := max(1, w-4)
	lines := []string{titleStyle.Render("SAVE POST-QUANTUM COPY"), mutedStyle.Render(flow.file.Path), ""}
	var footer string
	if flow.stage == editRecipients {
		lines = append(lines, flow.choose.view(inner, h-9))
		footer = pageactions.Footer(inner, fmt.Sprintf("space Check · esc Cancel · %s checked", text.Plural(len(flow.choose.chosen()), "key")), pageactions.Inline("Continue", true))
	} else {
		lines = append(lines,
			flow.destination.ViewFocusedWidth([]string{vaultNameFieldID, vaultFolderFieldID}, true, inner),
			"",
			mutedStyle.Render("Choose a name or a folder that is free. An empty folder is the vault's own."))
		if folders := m.vaultFolders(); len(folders) > 0 {
			lines = append(lines, text.Wrapped(mutedStyle.Render("Folders: "+strings.Join(folders, ", ")), inner)...)
		}
		if flow.stage == editRunning {
			lines = append(lines, "", titleStyle.Render("Encrypting and checking…"))
		}
		hints := "↑↓ Field · ↵ Edit · esc Back"
		if flow.destination.IsActive() {
			hints = "Type to edit · ↵ Next field · esc Undo"
		}
		footer = pageactions.Footer(inner, hints, pageactions.Inline("Save copy", flow.destination.FocusedID() == continueFieldID))
	}
	if flow.err != "" {
		lines = append(lines, "")
		lines = append(lines, text.Wrapped(warnStyle.Render("! "+flow.err), inner)...)
	}
	return modalBox(lines, footer, w, h)
}

func (m vaultModel) copyStatus() workspace.Status {
	status := workspace.Status{Left: "SAVE COPY", Center: m.edit.file.Path}
	switch m.edit.stage {
	case editPassphrase:
		status.Right = shortcuts.List{{"↵", "Unlock"}, {"esc", "Cancel"}}
	case editRecipients:
		status.Right = shortcuts.List{{"↑↓", "Move"}, {"space", "Check"}, {"↵", "Continue"}, {"esc", "Cancel"}}
	case editDestination:
		status.Right = shortcuts.List{{"↑↓", "Field"}, {"↵", "Edit"}, {"esc", "Back"}}
	}
	return status
}
