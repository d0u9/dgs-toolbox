package cred

import (
	"dgs-toolbox/internal/text"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"

	"dgs-toolbox/internal/cred/identities"
	"dgs-toolbox/internal/cred/record"
	"dgs-toolbox/internal/cred/seal"
	"dgs-toolbox/internal/cred/vault"
	"dgs-toolbox/internal/tui/confirm"
	"dgs-toolbox/internal/tui/form"
	"dgs-toolbox/internal/tui/pageactions"

	"dgs-toolbox/internal/tui/textedit"
	"filippo.io/age"
	tea "github.com/charmbracelet/bubbletea"
)

type editStage int

const (
	editPassphrase editStage = iota
	editRecipients
	// editChangePassphrase asks for the current passphrase of a passphrase
	// file and the new one, twice.
	editChangePassphrase
	// editDestination asks where a copy goes.
	editDestination
	editConfirm
	editRunning
)

// editFlow is changing the recipients of a file already in the vault, or the
// passphrase of a file encrypted with one, or saving a copy of a file for
// post-quantum keys.
type editFlow struct {
	stage editStage
	// saveCopy writes another file and leaves this one as it is; destination
	// is the form naming it.
	saveCopy    bool
	destination form.Model
	// rekey is changing a passphrase; fields are the current, new and repeated
	// passphrases and field the one focused.
	rekey  bool
	fields [3]textedit.Model
	field  int
	file   vault.File
	path   string
	// identity is the protected identity the file needs, and unlocked what its
	// passphrase opened; both nil for a file this machine opens as it is.
	identity *identities.Identity
	unlocked age.Identity
	input    textedit.Model
	// recorded is the file's record, nil when it has none; before are the keys
	// it lists.
	recorded *record.Record
	before   map[string]bool
	choose   *recipientPicker
	dialog   confirm.Model
	err      string
}

type unlockedMsg struct {
	identity age.Identity
	err      error
}

type resealedMsg struct {
	result seal.Result
	count  int
	err    error
}

// startEdit begins changing the recipients of the file under the cursor.
func (m *vaultModel) startEdit() tea.Cmd { return m.beginEdit(false) }

func (m *vaultModel) beginEdit(saveCopy bool) tea.Cmd {
	file, report, ok := m.selectedFile()
	if !ok {
		return nil
	}
	flow := &editFlow{saveCopy: saveCopy, file: file, path: filepath.Join(m.root, filepath.FromSlash(file.Path))}
	switch report.Status {
	case vault.Decryptable:
		flow.stage = editRecipients
	case vault.NeedsPassphrase:
		for i, identity := range m.snap.scan.Identities {
			if identity.Status == identities.Protected && len(report.Protected) > 0 && identityLabelFull(identity) == report.Protected[0] {
				flow.identity = &m.snap.scan.Identities[i]
			}
		}
		if flow.identity == nil {
			m.notice = "! The protected identity for this file is no longer found"
			return nil
		}
		flow.stage = editPassphrase
		flow.input = textedit.New()
		flow.input.Prompt = ""
		flow.input.EchoMode = textedit.EchoPassword
		flow.input.EchoCharacter = '•'
		flow.input.Focus()
	case vault.Passphrase:
		if saveCopy {
			m.notice = "! A passphrase file has no keys to replace; e changes its passphrase"
			return nil
		}
		flow.rekey = true
		flow.stage = editChangePassphrase
		for i := range flow.fields {
			flow.fields[i] = textedit.New()
			flow.fields[i].Prompt = ""
			flow.fields[i].EchoMode = textedit.EchoPassword
			flow.fields[i].EchoCharacter = '•'
		}
		flow.fields[0].Focus()
		m.edit = flow
		return textedit.Blink
	case vault.Unchecked:
		m.notice = "Still checking this file"
		return nil
	default:
		m.notice = "! Only a file this machine opens can be re-encrypted; this is " + report.Status.String()
		return nil
	}

	var initial map[string]bool
	var outside []record.Recipient
	if rec, err := record.Read(record.PathFor(flow.path)); err == nil {
		flow.recorded = &rec
		flow.before = map[string]bool{}
		initial = map[string]bool{}
		for _, r := range rec.Recipients {
			flow.before[r.PublicKey] = true
			initial[r.PublicKey] = true
			if !m.folderLists(r.PublicKey) {
				outside = append(outside, r)
			}
		}
	}
	flow.choose = newRecipientPicker(m.snap.folder, m.snap.held, initial, outside)
	if saveCopy {
		flow.choose = m.copyPicker(flow.recorded)
	}
	m.edit = flow
	if flow.stage == editPassphrase {
		return textedit.Blink
	}
	return nil
}

func (m vaultModel) folderLists(publicKey string) bool {
	for _, host := range m.snap.folder.Hosts {
		for _, key := range host.Keys {
			if key.Key == publicKey {
				return true
			}
		}
	}
	return false
}

func (m vaultModel) updateEdit(msg tea.Msg) (tea.Model, tea.Cmd) {
	flow := m.edit
	if m.open != nil {
		m.open.lastInput = time.Now()
	}
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch flow.stage {
	case editDestination:
		return m.updateCopyDestination(key)
	case editPassphrase:
		switch key.String() {
		case "esc":
			m.edit = nil
		case "enter":
			passphrase := []byte(flow.input.Value())
			flow.input.Reset()
			identity := *flow.identity
			flow.err = ""
			return m, func() tea.Msg {
				opened, err := identities.Unlock(identity, passphrase)
				clear(passphrase)
				return unlockedMsg{identity: opened, err: err}
			}
		default:
			var cmd tea.Cmd
			flow.input, cmd = flow.input.Update(key)
			return m, cmd
		}
	case editChangePassphrase:
		return m.updateChangePassphrase(key)
	case editRecipients:
		switch key.String() {
		case "esc":
			m.edit = nil
		case "enter":
			if flow.saveCopy {
				return m.toCopyDestination()
			}
			return m.confirmEdit()
		default:
			flow.choose.update(key.String())
		}
	case editConfirm:
		dialog, decision := flow.dialog.Update(key.String())
		flow.dialog = dialog
		switch decision {
		case confirm.Cancelled:
			flow.stage = editRecipients
			if flow.rekey {
				flow.stage = editChangePassphrase
			}
			if flow.saveCopy {
				flow.stage = editDestination
			}
		case confirm.Confirmed:
			flow.stage = editRunning
			return m, m.runEdit()
		}
	}
	return m, nil
}

func (m vaultModel) updateChangePassphrase(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	flow := m.edit
	switch key.String() {
	case "esc":
		m.edit = nil
		return m, nil
	case "tab", "down":
		flow.focusField((flow.field + 1) % len(flow.fields))
		return m, nil
	case "shift+tab", "up":
		flow.focusField((flow.field + len(flow.fields) - 1) % len(flow.fields))
		return m, nil
	case "enter":
		current, next, repeat := flow.fields[0].Value(), flow.fields[1].Value(), flow.fields[2].Value()
		switch {
		case current == "":
			flow.err = "Type the current passphrase."
			flow.focusField(0)
		case next == "":
			flow.err = ""
			flow.focusField(1)
		case flow.field < 2 && repeat == "":
			flow.err = ""
			flow.focusField(2)
		case next != repeat:
			flow.err = "The new passphrases do not match."
			flow.fields[2].SetValue("")
			flow.focusField(2)
		case next == current:
			flow.err = "The new passphrase is the current one."
			flow.focusField(1)
		default:
			flow.err = ""
			flow.dialog = confirm.New(confirm.Config{
				Title:        "CHANGE PASSPHRASE",
				Message:      fmt.Sprintf("Re-encrypt %s with the new passphrase?", path.Base(flow.file.Path)),
				Detail:       "The old passphrase can still open any copy of the old version — git history, a backup. If it holds a secret, change the secret too.",
				ConfirmLabel: "Re-encrypt",
				CancelLabel:  "Back",
			})
			flow.stage = editConfirm
		}
		return m, nil
	}
	var cmd tea.Cmd
	flow.fields[flow.field], cmd = flow.fields[flow.field].Update(key)
	return m, cmd
}

func (flow *editFlow) focusField(field int) {
	flow.fields[flow.field].Blur()
	flow.field = field
	flow.fields[field].Focus()
}

func (m vaultModel) finishUnlock(msg unlockedMsg) (tea.Model, tea.Cmd) {
	flow := m.edit
	switch {
	case errors.Is(msg.err, identities.ErrWrongPassphrase):
		flow.err = "Wrong passphrase. Try again."
	case msg.err != nil:
		flow.err = msg.err.Error()
	default:
		flow.unlocked, flow.err = msg.identity, ""
		flow.stage = editRecipients
	}
	return m, nil
}

func describe(r seal.Recipient) string {
	name := r.Host
	if r.Description != "" {
		name += " · " + r.Description
	}
	if name == "" {
		name = shortenText(r.PublicKey)
	}
	return name
}

// checkEditKeys refuses checked keys the file cannot be encrypted to and
// checked with.
func (m vaultModel) checkEditKeys() error {
	chosen := m.edit.choose.chosen()
	switch {
	case m.snap.folder.Errors():
		return errors.New("The recipient folder has errors; fix them in dgs cred keys first.")
	case len(chosen) == 0:
		return errors.New("Check at least one key.")
	case !m.edit.choose.mine():
		return errors.New("Keep at least one key this machine can decrypt, so the new file can be verified.")
	}
	if err := seal.CheckRecipients(chosen); err != nil {
		return sentence(err)
	}
	return nil
}

// confirmEdit checks the new recipients and asks before re-encrypting.
func (m vaultModel) confirmEdit() (tea.Model, tea.Cmd) {
	flow := m.edit
	chosen := flow.choose.chosen()
	if err := m.checkEditKeys(); err != nil {
		flow.err = err.Error()
		return m, nil
	}
	after := map[string]bool{}
	var added []string
	for _, r := range chosen {
		after[r.PublicKey] = true
		if flow.before != nil && !flow.before[r.PublicKey] {
			added = append(added, describe(r))
		}
	}
	var removed []string
	if flow.recorded != nil {
		for _, r := range flow.recorded.Recipients {
			if !after[r.PublicKey] {
				removed = append(removed, describe(seal.Recipient{PublicKey: r.PublicKey, Host: r.Host, Description: r.Description}))
			}
		}
		if len(added) == 0 && len(removed) == 0 {
			flow.err = "No change: these are the keys it is encrypted to."
			return m, nil
		}
	}
	flow.err = ""

	var message string
	if flow.recorded == nil {
		names := make([]string, len(chosen))
		for i, r := range chosen {
			names[i] = describe(r)
		}
		message = fmt.Sprintf("Re-encrypt %s for %s? It has no record, so what it was encrypted to before is not known.", path.Base(flow.file.Path), strings.Join(names, ", "))
	} else {
		var changes []string
		if len(added) > 0 {
			changes = append(changes, "add "+strings.Join(added, ", "))
		}
		if len(removed) > 0 {
			changes = append(changes, "remove "+strings.Join(removed, ", "))
		}
		message = fmt.Sprintf("Re-encrypt %s to %s?", path.Base(flow.file.Path), strings.Join(changes, "; "))
	}
	var notes []string
	if len(removed) > 0 || flow.recorded == nil {
		notes = append(notes, "A removed key can still open any copy of the old version — its own, git history, a backup. If it holds a secret, change the secret too.")
	}
	flow.dialog = confirm.New(confirm.Config{Title: "CHANGE RECIPIENTS", Message: message, Detail: strings.Join(notes, " "), ConfirmLabel: "Re-encrypt", CancelLabel: "Back"})
	flow.stage = editConfirm
	return m, nil
}

func (m vaultModel) runEdit() tea.Cmd {
	flow := m.edit
	if flow.rekey {
		current, next := flow.fields[0].Value(), flow.fields[1].Value()
		request := seal.ResealRequest{Path: flow.path, Passphrase: next}
		return func() tea.Msg {
			identity, err := age.NewScryptIdentity(current)
			if err != nil {
				return resealedMsg{err: err}
			}
			request.Open = []age.Identity{identity}
			result, err := seal.Reseal(request)
			return resealedMsg{result: result, err: err}
		}
	}
	chosen := flow.choose.chosen()
	source, destination := flow.path, ""
	if flow.saveCopy {
		destination = filepath.Join(m.root, filepath.FromSlash(formDestination(flow.destination)))
	}
	unlocked, snap := flow.unlocked, m.snap
	return func() tea.Msg {
		var usable []age.Identity
		for _, identity := range snap.scan.Identities {
			if identity.Status == identities.Usable {
				if opened, err := identities.Open(identity); err == nil {
					usable = append(usable, opened)
				}
			}
		}
		if unlocked != nil {
			usable = append(usable, unlocked)
		}
		var result seal.Result
		var err error
		if destination != "" {
			result, err = seal.Copy(seal.CopyRequest{Root: m.root, Source: source, Destination: destination, Open: usable, Recipients: chosen, Verify: usable})
		} else {
			result, err = seal.Reseal(seal.ResealRequest{Path: source, Open: usable, Recipients: chosen, Verify: usable})
		}
		return resealedMsg{result: result, count: len(chosen), err: err}
	}
}

func (m vaultModel) finishEdit(msg resealedMsg) (tea.Model, tea.Cmd) {
	flow := m.edit
	if msg.err != nil {
		flow.stage = editRecipients
		flow.err = msg.err.Error()
		if flow.saveCopy {
			flow.stage = editDestination
		}
		if flow.rekey {
			flow.stage = editChangePassphrase
			var noMatch *age.NoIdentityMatchError
			if errors.As(msg.err, &noMatch) {
				flow.err = "The current passphrase is wrong."
				flow.fields[0].SetValue("")
				flow.focusField(0)
			}
		}
		return m, nil
	}
	name := path.Base(flow.file.Path)
	m.edit = nil
	state := "verified"
	if !msg.result.Verified {
		state = "unverified"
	}
	m.notice = fmt.Sprintf("Re-encrypted %s for %s (%s)", name, text.Plural(msg.count, "key"), state)
	if flow.rekey {
		m.notice = fmt.Sprintf("Changed the passphrase of %s (%s)", name, state)
	}
	if flow.saveCopy {
		to := formDestination(flow.destination)
		m.notice = fmt.Sprintf("Saved %s for %s (%s) · %s is unchanged", to, text.Plural(msg.count, "key"), state, name)
		m.selectPath = to
	}
	scan := m.scan(m.root)
	return m, scan
}

func (m vaultModel) editView() string {
	flow := m.edit
	if flow.stage == editConfirm {
		return flow.dialog.ViewSize(min(96, m.width-4), m.height)
	}
	if flow.saveCopy && flow.stage != editPassphrase {
		return m.copyView()
	}
	w, h := pickerSize(m.width, m.height)
	inner := max(1, w-4)
	lines := []string{titleStyle.Render("CHANGE RECIPIENTS · " + strings.ToUpper(path.Base(flow.file.Path)))}
	var footer string
	switch {
	case flow.rekey:
		lines = []string{titleStyle.Render("CHANGE PASSPHRASE · " + strings.ToUpper(path.Base(flow.file.Path))), ""}
		for i, label := range []string{"Current", "New", "Repeat"} {
			marker := "  "
			if flow.field == i {
				marker = "› "
			}
			lines = append(lines, marker+mutedStyle.Render(fmt.Sprintf("%-10s", label))+flow.fields[i].View())
		}
		if flow.stage == editRunning {
			lines = append(lines, "", titleStyle.Render("Re-encrypting and checking…"))
		}
		footer = pageactions.Footer(inner, "tab Field · esc Cancel", pageactions.Inline("Continue", true))
	case flow.stage == editPassphrase:
		lines = append(lines, "")
		lines = append(lines, text.Wrapped(fmt.Sprintf("%s is encrypted to %s, which is protected. Its passphrase unlocks it to re-encrypt this file.", path.Base(flow.file.Path), identityLabelFull(*flow.identity)), inner)...)
		lines = append(lines, "", "› "+flow.input.View())
		footer = pageactions.Footer(inner, "↵ Unlock · esc Cancel", pageactions.Inline("Unlock", true))
	default:
		note := "Checked as its record lists."
		if flow.recorded == nil {
			note = "No recipient record: what it was encrypted to is not known. This machine's keys are checked."
		}
		lines = append(lines, mutedStyle.Render(note), "")
		lines = append(lines, flow.choose.view(inner, h-9))
		footer = pageactions.Footer(inner, fmt.Sprintf("space Check · esc Cancel · %s checked", text.Plural(len(flow.choose.chosen()), "key")), pageactions.Inline("Continue", true))
		if flow.stage == editRunning {
			lines = append(lines, "", titleStyle.Render("Re-encrypting and checking…"))
		}
	}
	if flow.err != "" {
		lines = append(lines, "")
		lines = append(lines, text.Wrapped(warnStyle.Render("! "+flow.err), inner)...)
	}
	return modalBox(lines, footer, w, h)
}
