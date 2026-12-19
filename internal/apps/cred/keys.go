package cred

import (
	"dgs-toolbox/internal/cred/diag"
	"dgs-toolbox/internal/tui/shortcuts"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"dgs-toolbox/internal/cred/identities"
	"dgs-toolbox/internal/cred/recipients"
	"dgs-toolbox/internal/desktop"
	"dgs-toolbox/internal/text"
	"dgs-toolbox/internal/tui/clipboard"
	"dgs-toolbox/internal/tui/datafield"
	"dgs-toolbox/internal/tui/fieldset"
	"dgs-toolbox/internal/tui/overlay"
	"dgs-toolbox/internal/tui/scrolllist"
	"dgs-toolbox/internal/tui/workspace"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	tabIdentities = iota
	tabHosts
	tabGroups
	tabCount
)

const (
	listField = "list"
	keysField = "keys"

	minWidth  = 60
	minHeight = 12
	// labelWidth aligns the property names on the right.
	labelWidth = 9
	// fullKeyRows is what the Hosts key pane keeps under its list for the
	// selected key written out whole.
	fullKeyRows = 8
)

var (
	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#5A56E0", Dark: "#7D7AFF"})
	mutedStyle = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#666666", Dark: "#999999"})
	warnStyle  = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#FBBF24"})
)

type loadedMsg struct{ snap snapshot }

type copiedMsg struct {
	what string
	err  error
}

// keysModel manages this machine's identities and the recipient folder.
type keysModel struct {
	width, height int
	// path is the cred/config.json to read; empty means the default location.
	path   string
	loaded bool
	snap   snapshot

	tab      int
	lists    [tabCount]scrolllist.Model
	problems [tabCount][]diag.Problem
	// messages replaces a tab's list when there is nothing to list, saying why.
	messages [tabCount]string
	keys     scrolllist.Model
	// keysHost is the host the key list was built for, so moving the cursor
	// within the same host keeps the key selection.
	keysHost string

	fields       datafield.Navigator
	detailOffset int
	pendingGG    bool
	notice       string
	copy         func(string) error
	// keyFlow is generating, importing or registering a key while it is open.
	keyFlow *keyFlow
	// deleteFlow is the confirmation in front of a delete while it is open.
	deleteFlow *deleteFlow
	// renameFlow is renaming a host while it is open.
	renameFlow *renameFlow
	// hostComment is editing a host's comment while it is open.
	hostComment *hostCommentFlow
	groupFlow   *groupFlow
	selectGroup string
	// selectHost is a host name the next rebuild puts the cursor on, since the
	// list IDs are positions and a renamed host sorts elsewhere.
	selectHost string
	// trash moves a deleted identity file aside; tests replace it.
	trash func(string) (string, error)
}

func newKeysModel() keysModel {
	return keysModel{
		fields: datafield.New(datafield.Field{ID: listField, Row: 0, Col: 0}, datafield.Field{ID: keysField, Row: 0, Col: 1}),
		copy:   clipboard.Copy,
		trash:  desktop.Trash,
		keys:   scrolllist.New(),
		lists:  [tabCount]scrolllist.Model{scrolllist.New(), scrolllist.New(), scrolllist.New()},
	}
}

func (m keysModel) Init() tea.Cmd { return m.reload() }

func (m keysModel) reload() tea.Cmd {
	path := m.path
	return func() tea.Msg { return loadedMsg{snap: loadSnapshot(path)} }
}

func (m keysModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
		return m, nil
	case loadedMsg:
		m.snap, m.loaded = msg.snap, true
		m.rebuild()
		return m, nil
	case copiedMsg:
		if msg.err != nil {
			m.notice = "! Copy failed: " + msg.err.Error()
		} else {
			m.notice = "Copied " + msg.what
		}
		return m, nil
	case keyDoneMsg:
		if m.keyFlow != nil {
			return m.finishKeyFlow(msg)
		}
		return m, nil
	case deletedMsg:
		return m.finishDelete(msg)
	case renamedMsg:
		if m.renameFlow != nil {
			return m.finishRename(msg)
		}
		return m, nil
	case groupSavedMsg:
		if m.groupFlow != nil {
			return m.finishGroup(msg)
		}
		return m, nil
	case hostCommentSavedMsg:
		if m.hostComment != nil {
			return m.finishHostComment(msg)
		}
		return m, nil
	}
	if m.groupFlow != nil {
		return m.updateGroupFlow(msg)
	}
	if m.deleteFlow != nil {
		if key, ok := msg.(tea.KeyMsg); ok {
			return m.updateDelete(key.String())
		}
		return m, nil
	}
	if m.keyFlow != nil {
		if _, ok := msg.(tea.WindowSizeMsg); !ok {
			return m.updateKeyFlow(msg)
		}
	}
	if m.renameFlow != nil {
		if _, ok := msg.(tea.WindowSizeMsg); !ok {
			return m.updateRenameFlow(msg)
		}
	}
	if m.hostComment != nil {
		if _, ok := msg.(tea.WindowSizeMsg); !ok {
			return m.updateHostComment(msg)
		}
	}
	switch msg := msg.(type) {
	case workspace.TabSelectedMsg:
		if msg.Index >= 0 && msg.Index < tabCount {
			m.setTab(msg.Index)
		}
		return m, nil
	case tea.KeyMsg:
		return m.updateKey(msg.String())
	case tea.MouseMsg:
		return m.updateMouse(msg)
	}
	return m, nil
}

func (m *keysModel) setTab(tab int) {
	m.tab = tab
	m.fields.Set(listField)
	m.pendingGG = false
	m.notice = ""
	m.syncKeys()
}

func (m keysModel) updateKey(key string) (tea.Model, tea.Cmd) {
	m.notice = ""
	if m.tab == tabGroups && (key == "n" || key == "e" || key == "r") {
		m.startGroupFlow(key)
		return m, nil
	}
	if m.tab == tabIdentities && (key == "pgup" || key == "pgdown") {
		m.scrollIdentity(key)
		return m, nil
	}
	switch key {
	case "[":
		m.setTab((m.tab + tabCount - 1) % tabCount)
		return m, nil
	case "]":
		m.setTab((m.tab + 1) % tabCount)
		return m, nil
	case "R":
		return m, m.reload()
	case "c":
		return m, m.copySelected()
	case "d":
		m.startDelete()
		return m, nil
	case "a":
		if m.tab != tabHosts || m.fields.Current() != listField {
			return m, nil
		}
		cmd := m.startKeyFlow(actionAdd)
		return m, cmd
	case "m":
		if m.tab != tabHosts || m.fields.Current() != listField {
			return m, nil
		}
		m.startHostComment()
		return m, nil
	case "n", "i", "r":
		// r renames on the Hosts tab and registers on the Identities tab.
		if key == "r" && m.tab == tabHosts {
			if m.fields.Current() == listField {
				m.startRename()
			}
			return m, nil
		}
		if m.tab != tabIdentities {
			return m, nil
		}
		action := map[string]keyAction{"n": actionGenerate, "i": actionImport, "r": actionRegister}[key]
		cmd := m.startKeyFlow(action)
		return m, cmd
	case "tab", "shift+tab":
		if m.tab == tabHosts {
			if m.fields.Current() == listField {
				m.fields.Set(keysField)
			} else {
				m.fields.Set(listField)
			}
		}
		return m, nil
	}
	if m.fields.Move(key) {
		if m.tab != tabHosts {
			m.fields.Set(listField)
		}
		return m, nil
	}
	if m.fields.Current() == keysField {
		moveKey(&m.keys, key, &m.pendingGG)
		return m, nil
	}
	moveKey(&m.lists[m.tab], key, &m.pendingGG)
	m.syncKeys()
	return m, nil
}

func moveKey(list *scrolllist.Model, key string, pendingGG *bool) {
	if key != "g" {
		*pendingGG = false
	}
	switch key {
	case "up", "k":
		list.Move(-1)
	case "down", "j":
		list.Move(1)
	case "left", "h":
		list.Pan(-4)
	case "right", "l":
		list.Pan(4)
	case "G", "end":
		list.Last()
	case "home":
		list.First()
	case "g":
		if *pendingGG {
			list.First()
		}
		*pendingGG = !*pendingGG
	}
}

func (m keysModel) updateMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	hit := m.fields.HitAt(msg.X, msg.Y)
	if hit == keysField && m.tab != tabHosts {
		return m, nil
	}
	list := &m.lists[m.tab]
	top := 0
	if hit == keysField {
		list = &m.keys
		top = m.keysTop()
	}
	if msg.Action != tea.MouseActionPress {
		return m, nil
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp, tea.MouseButtonWheelDown:
		if hit == "" {
			return m, nil
		}
		delta := 3
		if msg.Button == tea.MouseButtonWheelUp {
			delta = -3
		}
		list.Scroll(delta)
	case tea.MouseButtonLeft:
		if hit == "" {
			return m, nil
		}
		m.fields.FocusAt(msg.X, msg.Y)
		m.notice = ""
		if list.SelectRow(msg.Y-top-1) && hit == listField {
			m.syncKeys()
		}
	}
	return m, nil
}

// copySelected copies the public key of the selected identity, or of the key
// under the cursor in a host.
func (m keysModel) copySelected() tea.Cmd {
	text, what := "", ""
	switch m.tab {
	case tabIdentities:
		if identity, ok := m.selectedIdentity(); ok && identity.Public.Key != "" {
			text, what = identity.Public.Key, "public key of "+filepath.Base(identity.Path)
		}
	case tabHosts:
		if key, ok := m.selectedKey(); ok {
			text, what = key.Key, "public key: "+key.Description
		}
	}
	if text == "" {
		return nil
	}
	copyText := m.copy
	return func() tea.Msg { return copiedMsg{what: what, err: copyText(text)} }
}

// rebuild turns a snapshot into the three lists.
func (m *keysModel) rebuild() {
	snap := m.snap
	m.problems = [tabCount][]diag.Problem{}
	m.messages = [tabCount]string{}
	// A reload keeps each tab's cursor on the entry it was on.
	var previous [tabCount]string
	for tab := range m.lists {
		if item, ok := m.lists[tab].Selected(); ok {
			previous[tab] = item.ID
		}
	}

	switch {
	case snap.settingsErr != nil:
		for tab := range m.messages {
			m.messages[tab] = "! " + snap.settingsErr.Error()
		}
	case !snap.found:
		for tab := range m.messages {
			m.messages[tab] = "· No cred/config.json at " + tilde(snap.path)
		}
	}

	// Identities.
	var items []scrolllist.Item
	for i, identity := range snap.scan.Identities {
		items = append(items, scrolllist.Item{ID: "identity:" + strconv.Itoa(i), Label: identityLabel(identity), Detail: m.identitySummary(identity)})
	}
	for _, p := range snap.scan.Problems {
		m.problems[tabIdentities] = append(m.problems[tabIdentities], diag.Problem{Severity: p.Severity, Path: tilde(p.Path), Message: p.Message})
	}
	if m.messages[tabIdentities] == "" && len(items) == 0 && len(m.problems[tabIdentities]) == 0 {
		if len(snap.settings.Identities) == 0 {
			m.messages[tabIdentities] = "· cred/config.json names no identity directories"
		} else {
			m.messages[tabIdentities] = "· No identities found"
		}
	}
	m.setItems(tabIdentities, items)

	// Hosts and groups, and the folder's problems that belong to neither.
	attached := map[string]bool{}
	for _, host := range snap.folder.Hosts {
		attached[host.File] = true
	}
	for _, group := range snap.folder.Groups {
		attached[group.File] = true
	}
	for _, p := range snap.folder.Problems {
		if attached[p.Path] {
			continue
		}
		tab := tabHosts
		if strings.HasPrefix(filepath.ToSlash(p.Path), recipients.GroupsDir+"/") || filepath.ToSlash(p.Path) == recipients.GroupsDir {
			tab = tabGroups
		}
		m.problems[tab] = append(m.problems[tab], p)
	}
	folderMessage := ""
	switch {
	case snap.settings.Recipients == "":
		folderMessage = "· cred/config.json names no recipient folder"
	case snap.folderErr != nil:
		folderMessage = "! " + snap.folderErr.Error()
	}

	items = nil
	for i, host := range snap.folder.Hosts {
		label := host.Name
		if len(m.warningsFor(host.File)) > 0 {
			label = "! " + label
		}
		items = append(items, scrolllist.Item{ID: "host:" + strconv.Itoa(i), Label: label})
	}
	if m.messages[tabHosts] == "" {
		m.messages[tabHosts] = folderMessage
		if folderMessage == "" && len(items) == 0 && len(m.problems[tabHosts]) == 0 {
			m.messages[tabHosts] = "· No hosts in " + tilde(filepath.Join(snap.folder.Root, recipients.HostsDir))
		}
	}
	m.setItems(tabHosts, items)

	items = nil
	for i, group := range snap.folder.Groups {
		label := group.Name
		if len(m.warningsFor(group.File)) > 0 {
			label = "! " + label
		}
		items = append(items, scrolllist.Item{ID: "group:" + strconv.Itoa(i), Label: label})
	}
	if m.messages[tabGroups] == "" {
		m.messages[tabGroups] = folderMessage
		if folderMessage == "" && len(items) == 0 && len(m.problems[tabGroups]) == 0 {
			m.messages[tabGroups] = "· No groups in " + tilde(filepath.Join(snap.folder.Root, recipients.GroupsDir))
		}
	}
	m.setItems(tabGroups, items)
	for tab := range m.lists {
		m.lists[tab].SelectID(previous[tab])
	}
	if m.selectHost != "" {
		for i, host := range snap.folder.Hosts {
			if host.Name == m.selectHost {
				m.lists[tabHosts].SelectID("host:" + strconv.Itoa(i))
			}
		}
		m.selectHost = ""
	}
	if m.selectGroup != "" {
		for i, group := range snap.folder.Groups {
			if group.Name == m.selectGroup {
				m.lists[tabGroups].SelectID("group:" + strconv.Itoa(i))
			}
		}
		m.selectGroup = ""
	}
	m.keysHost = ""
	m.syncKeys()
	m.layout()
}

// setItems sets a tab's entries followed by its problems under a divider.
func (m *keysModel) setItems(tab int, items []scrolllist.Item) {
	if m.messages[tab] != "" {
		items = nil
		m.problems[tab] = nil
	}
	entries := len(items)
	twoRow := tab == tabIdentities
	for i, p := range m.problems[tab] {
		item := scrolllist.Item{ID: "problem:" + strconv.Itoa(i), Label: "! " + filepath.Base(p.Path)}
		if twoRow {
			item.Detail = p.Message
		}
		items = append(items, item)
	}
	m.lists[tab].SetItems(items)
	m.lists[tab].SetDivider(entries, "PROBLEMS")
}

func (m keysModel) warningsFor(file string) []recipients.Problem {
	var found []recipients.Problem
	for _, p := range m.snap.folder.Problems {
		if p.Path == file {
			found = append(found, p)
		}
	}
	return found
}

// identityLabel names an identity in the list by its file name: a full path is
// cut off before the part that tells files apart. The detail shows the path.
func identityLabel(identity identities.Identity) string {
	label := filepath.Base(identity.Path)
	if identity.Line > 0 {
		label += ":" + strconv.Itoa(identity.Line)
	}
	return label
}

func (m keysModel) identitySummary(identity identities.Identity) string {
	parts := []string{identity.Kind, identity.Status.String()}
	if identity.Public.Recipient() != nil {
		if matches := identities.Matches(identity, m.snap.folder); len(matches) > 0 {
			parts = append(parts, matches[0].Host)
		} else {
			parts = append(parts, "unregistered")
		}
	}
	return strings.Join(parts, " · ")
}

// selectedIndex returns the kind and index of the entry under the list cursor.
func (m keysModel) selectedIndex(tab int) (string, int, bool) {
	item, ok := m.lists[tab].Selected()
	if !ok {
		return "", 0, false
	}
	kind, number, found := strings.Cut(item.ID, ":")
	index, err := strconv.Atoi(number)
	return kind, index, found && err == nil
}

func (m keysModel) selectedIdentity() (identities.Identity, bool) {
	kind, index, ok := m.selectedIndex(tabIdentities)
	if !ok || kind != "identity" || index >= len(m.snap.scan.Identities) {
		return identities.Identity{}, false
	}
	return m.snap.scan.Identities[index], true
}

func (m keysModel) selectedHost() (recipients.Host, bool) {
	kind, index, ok := m.selectedIndex(tabHosts)
	if !ok || kind != "host" || index >= len(m.snap.folder.Hosts) {
		return recipients.Host{}, false
	}
	return m.snap.folder.Hosts[index], true
}

func (m keysModel) selectedKey() (recipients.Key, bool) {
	host, ok := m.selectedHost()
	if !ok {
		return recipients.Key{}, false
	}
	cursor := m.keys.Cursor()
	if cursor < 0 || cursor >= len(host.Keys) {
		return recipients.Key{}, false
	}
	return host.Keys[cursor], true
}

// syncKeys rebuilds the Hosts key list when the selected host changes.
func (m *keysModel) syncKeys() {
	m.detailOffset = 0
	host, ok := m.selectedHost()
	if !ok {
		m.keys.SetItems(nil)
		m.keysHost = ""
		if m.fields.Current() == keysField {
			m.fields.Set(listField)
		}
		return
	}
	if host.Name == m.keysHost {
		return
	}
	m.keysHost = host.Name
	items := make([]scrolllist.Item, len(host.Keys))
	for i, key := range host.Keys {
		label := key.Description
		if m.snap.held[key.Key] {
			label += "  ● this machine"
		}
		items[i] = scrolllist.Item{ID: strconv.Itoa(i), Label: label, Detail: string(key.Type) + "  " + keyText(key.PublicKey)}
	}
	m.keys = scrolllist.New()
	m.keys.SetItems(items)
	m.layout()
}

// keyText is how a key is shown in a row: an SSH key's fingerprint, an age
// key as shownKey shows it.
func keyText(key recipients.PublicKey) string {
	if key.Fingerprint != "" {
		return key.Fingerprint
	}
	return shownKey(key)
}

// shownKey is a key as text to read: whole, except a post-quantum key, whose
// two thousand characters would fill the page. Copying always copies it whole.
func shownKey(key recipients.PublicKey) string {
	if key.PostQuantum() {
		return shortenText(key.Key)
	}
	return key.Key
}

func (m keysModel) columns() (int, int) {
	left := min(90, (m.width-1)/3)
	return left, m.width - 1 - left
}

func (m keysModel) tooSmall() bool { return m.width < minWidth || m.height < minHeight }

// hostHeader is the part of the Hosts right column above the key list.
func (m keysModel) hostHeader(width int) []string {
	host, ok := m.selectedHost()
	if !ok {
		return nil
	}
	var groups []string
	for _, group := range m.snap.folder.Groups {
		for _, member := range group.Hosts {
			if member == host.Name {
				groups = append(groups, group.Name)
			}
		}
	}
	lines := []string{property("File", filepath.ToSlash(host.File)), property("Groups", orNone(strings.Join(groups, ", ")))}
	if host.Comment != "" {
		lines = append(lines, text.Wrapped(property("Comment", host.Comment), width)...)
	} else {
		lines = append(lines, property("Comment", mutedStyle.Render("none; m adds one")))
	}
	for _, p := range m.warningsFor(host.File) {
		lines = append(lines, text.Wrapped(warnStyle.Render("! "+p.Message), width)...)
	}
	return lines
}

func (m keysModel) headerHeight() int {
	_, right := m.columns()
	return min(len(m.hostHeader(max(1, right-4)))+2, m.height/2)
}

// keysTop is the row the key pane's fieldset starts on.
func (m keysModel) keysTop() int { return m.headerHeight() }

func (m *keysModel) layout() {
	if m.tooSmall() {
		return
	}
	left, right := m.columns()
	listHeight := max(1, m.height-2)
	for tab := range m.lists {
		m.lists[tab].SetSize(max(1, left-4), listHeight)
	}
	m.fields.SetBounds(listField, datafield.Bounds{X: 0, Y: 0, Width: left, Height: m.height})
	top := m.keysTop()
	m.keys.SetSize(max(1, right-4), max(1, m.height-top-2-fullKeyRows-1))
	m.fields.SetBounds(keysField, datafield.Bounds{X: left + 1, Y: top, Width: right, Height: m.height - top})
}

func (m keysModel) View() string {
	if m.tooSmall() {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, mutedStyle.Render("Resize terminal for Credentials Keys"))
	}
	left, right := m.columns()
	workspace := lipgloss.JoinHorizontal(lipgloss.Top, m.leftColumn(left), " ", m.rightColumn(right))
	if m.groupFlow != nil {
		return overlay.Place(workspace, m.groupFlowView(), m.width, m.height)
	}
	if m.keyFlow != nil {
		return overlay.Place(workspace, m.keyFlowView(), m.width, m.height)
	}
	if m.deleteFlow != nil {
		return overlay.Place(workspace, m.deleteFlow.dialog.ViewSize(min(88, m.width-4), m.height), m.width, m.height)
	}
	if m.renameFlow != nil {
		return overlay.Place(workspace, m.renameFlowView(), m.width, m.height)
	}
	if m.hostComment != nil {
		return overlay.Place(workspace, m.hostCommentView(), m.width, m.height)
	}
	return workspace
}

// CapturesShellKey keeps Esc, q and Backspace inside an open key form.
func (m keysModel) CapturesShellKey(key string) bool {
	if m.groupFlow != nil {
		return key == "esc" || workspace.IsTextKey(key) || key == "backspace"
	}
	if m.deleteFlow != nil {
		return key == "esc" || key == "q"
	}
	if m.renameFlow != nil || m.hostComment != nil {
		return key == "esc" || workspace.IsTextKey(key) || key == "backspace"
	}
	if m.keyFlow == nil {
		return false
	}
	if m.keyFlow.stage == keySource {
		return key == "esc" || (workspace.IsTextKey(key) && m.keyFlow.picker.CapturesText())
	}
	return key == "esc" || workspace.IsTextKey(key) || key == "backspace"
}

func (m keysModel) leftColumn(width int) string {
	inner := width - 4
	legend := [tabCount]string{"IDENTITIES", "HOSTS", "GROUPS"}[m.tab]
	focused := m.fields.Current() == listField
	var content string
	switch {
	case !m.loaded:
		content = mutedStyle.Render("· Loading…")
	case m.messages[m.tab] != "":
		content = strings.Join(text.Wrapped(mutedStyle.Render(m.messages[m.tab]), inner), "\n")
	default:
		content = m.lists[m.tab].View(focused, titleStyle, mutedStyle)
	}
	return fieldset.ViewFocused(legend, text.Fit(content, m.height-2, inner), width, focused)
}

func (m keysModel) rightColumn(width int) string {
	inner := width - 4
	if !m.loaded || m.messages[m.tab] != "" {
		return fieldset.View("DETAIL", text.Fit("", m.height-2, inner), width)
	}
	kind, index, ok := m.selectedIndex(m.tab)
	if !ok {
		return fieldset.View("DETAIL", text.Fit("", m.height-2, inner), width)
	}
	if kind == "problem" {
		p := m.problems[m.tab][index]
		lines := append([]string{property("Severity", p.Severity.String())}, text.Wrapped(property("Path", p.Path), inner)...)
		lines = append(lines, "")
		lines = append(lines, text.Wrapped(p.Message, inner)...)
		return fieldset.View("PROBLEM", text.Fit(strings.Join(lines, "\n"), m.height-2, inner), width)
	}
	switch m.tab {
	case tabIdentities:
		identity := m.snap.scan.Identities[index]
		lines, offset := m.identityPage(identity, inner, m.detailOffset)
		legend := strings.ToUpper(filepath.Base(identity.Path))
		if offset > 0 || len(lines) > m.height-2 {
			legend += " · PgUp/PgDn"
		}
		return fieldset.View(legend, text.Fit(strings.Join(lines, "\n"), m.height-2, inner), width)
	case tabHosts:
		host := m.snap.folder.Hosts[index]
		top := m.headerHeight()
		header := fieldset.View(strings.ToUpper(host.Name), text.Fit(strings.Join(m.hostHeader(inner), "\n"), top-2, inner), width)
		return header + "\n" + m.keysPane(width, m.height-top)
	default:
		group := m.snap.folder.Groups[index]
		return fieldset.View(strings.ToUpper(group.Name), text.Fit(strings.Join(m.groupDetail(group, inner), "\n"), m.height-2, inner), width)
	}
}

func (m keysModel) keysPane(width, height int) string {
	inner := width - 4
	focused := m.fields.Current() == keysField
	listRows := max(1, height-2-fullKeyRows-1)
	lines := []string{text.Fit(m.keys.View(focused, titleStyle, mutedStyle), listRows, inner), ""}
	if key, ok := m.selectedKey(); ok {
		lines = append(lines, keyMetaLines(key.Meta, inner)...)
		lines = append(lines, text.Wrapped(mutedStyle.Render(shownKey(key.PublicKey)), inner)...)
	}
	return fieldset.ViewFocused("KEYS", text.Fit(strings.Join(lines, "\n"), height-2, inner), width, focused)
}

func (m *keysModel) scrollIdentity(key string) {
	identity, ok := m.selectedIdentity()
	if !ok || m.tooSmall() {
		return
	}
	_, width := m.columns()
	step := m.height - 2
	if key == "pgup" {
		step = -step
	}
	_, m.detailOffset = m.identityPage(identity, width-4, m.detailOffset+step)
}

func (m keysModel) identityPage(identity identities.Identity, width, offset int) ([]string, int) {
	lines := m.identityDetail(identity, width)
	offset = max(0, min(offset, len(lines)-(m.height-2)))
	return lines[offset:], offset
}

func (m keysModel) identityDetail(identity identities.Identity, width int) []string {
	path := tilde(identity.Path)
	if identity.Line > 0 {
		path += ":" + strconv.Itoa(identity.Line)
	}
	lines := append(text.Wrapped(property("Path", path), width), property("Type", identity.Kind))
	status := identity.Status.String()
	if identity.Message != "" {
		status += " — " + identity.Message
	}
	lines = append(lines, text.Wrapped(property("Status", status), width)...)
	if identity.Public.Recipient() != nil {
		matches := identities.Matches(identity, m.snap.folder)
		if len(matches) == 0 {
			lines = append(lines, warnStyle.Render(property("Host", "unregistered")))
			lines = append(lines, text.Wrapped(mutedStyle.Render("  Add this public key to "+recipients.HostsDir+"/<name>.json in the recipient folder."), width)...)
		}
		for _, match := range matches {
			lines = append(lines, property("Host", match.Host+" · "+match.Key.Description))
		}
	}
	for _, warning := range identity.Warnings {
		lines = append(lines, text.Wrapped(warnStyle.Render("! "+warning), width)...)
	}
	if identity.Public.Key != "" {
		lines = append(lines, "", titleStyle.Render("Public key"))
		lines = append(lines, text.Wrapped(identity.Public.Key, width)...)
		if identity.Public.Fingerprint != "" {
			lines = append(lines, mutedStyle.Render(identity.Public.Fingerprint))
		}
	}
	return lines
}

func (m keysModel) groupDetail(group recipients.Group, width int) []string {
	lines := []string{property("File", filepath.ToSlash(group.File)), ""}
	for _, p := range m.warningsFor(group.File) {
		lines = append(lines, text.Wrapped(warnStyle.Render("! "+p.Message), width)...)
	}
	lines = append(lines, titleStyle.Render(fmt.Sprintf("Hosts (%d)", len(group.Hosts))))
	if len(group.Hosts) == 0 {
		lines = append(lines, mutedStyle.Render("· No hosts"))
	}
	for _, name := range group.Hosts {
		host, _ := m.snap.folder.Host(name)
		lines = append(lines, fmt.Sprintf("%s  %s", name, mutedStyle.Render(text.Plural(len(host.Keys), "key"))))
	}
	return lines
}

func (m keysModel) Status() workspace.Status {
	if m.deleteFlow != nil && m.deleteFlow.group != nil {
		return workspace.Status{Left: "DELETE GROUP"}
	}
	if m.groupFlow != nil {
		return m.groupFlowStatus()
	}
	if m.keyFlow != nil {
		return m.keyFlowStatus()
	}
	if m.renameFlow != nil {
		return m.renameFlowStatus()
	}
	if m.hostComment != nil {
		return m.hostCommentStatus()
	}
	left := [tabCount]string{"IDENTITIES", "HOSTS", "GROUPS"}[m.tab]
	if !m.loaded {
		return workspace.Status{Left: "LOADING"}
	}
	center := m.notice
	if center == "" {
		center = m.summary()
	}
	right := shortcuts.List{{"↑↓", "Move"}}
	switch {
	case m.tab == tabGroups:
		right = shortcuts.List{{"↑↓", "Move"}, {"n", "New"}, {"e", "Edit"}, {"r", "Rename"}, {"d", "Delete"}}
	case m.tab == tabHosts && m.fields.Current() == keysField:
		left = "KEYS"
		right = shortcuts.List{{"↑↓", "Move"}, {"c", "Copy"}, {"d", "Unregister"}, {"tab", "Hosts"}}
	case m.tab == tabHosts:
		right = shortcuts.List{{"↑↓", "Move"}, {"a", "Add"}, {"r", "Rename"}, {"m", "Comment"}, {"d", "Delete"}, {"tab", "Keys"}}
	case m.tab == tabIdentities:
		right = shortcuts.List{{"↑↓", "Move"}, {"n", "New"}, {"i", "Import"}}
		if identity, ok := m.selectedIdentity(); ok && identity.Public.Key != "" {
			right = shortcuts.List{{"↑↓", "Move"}, {"c", "Copy"}, {"d", "Delete"}, {"n", "New"}, {"i", "Import"}}
			if identity.CanRegister(m.snap.folder) {
				right = shortcuts.List{{"↑↓", "Move"}, {"r", "Register"}, {"c", "Copy"}, {"d", "Delete"}, {"n", "New"}, {"i", "Import"}}
			}
		}
		right = append(right, shortcuts.List{{"PgUp/PgDn", "Details"}}...)
	}
	right = append(right, shortcuts.List{{"[/]", "Tab"}, {"gg/G", "First/Last"}, {"R", "Reload"}}...)
	return workspace.Status{Left: left, Center: center, Right: right}
}

func (m keysModel) summary() string {
	switch m.tab {
	case tabIdentities:
		unregistered := 0
		for _, identity := range m.snap.scan.Identities {
			if identity.CanRegister(m.snap.folder) {
				unregistered++
			}
		}
		parts := []string{text.Plural(len(m.snap.scan.Identities), "identity")}
		if unregistered > 0 {
			parts = append(parts, fmt.Sprintf("%d unregistered", unregistered))
		}
		return strings.Join(parts, " · ")
	case tabHosts:
		return m.folderSummary(text.Plural(len(m.snap.folder.Hosts), "host"))
	default:
		return m.folderSummary(text.Plural(len(m.snap.folder.Groups), "group"))
	}
}

func (m keysModel) folderSummary(count string) string {
	errors, warnings := 0, 0
	for _, p := range m.snap.folder.Problems {
		if p.Severity == recipients.Error {
			errors++
		} else {
			warnings++
		}
	}
	parts := []string{count}
	if errors > 0 {
		parts = append(parts, text.Plural(errors, "error"))
	}
	if warnings > 0 {
		parts = append(parts, text.Plural(warnings, "warning"))
	}
	return strings.Join(parts, " · ")
}

func (m keysModel) Tabs() []workspace.Tab {
	return []workspace.Tab{
		{Label: "Identities", Active: m.tab == tabIdentities},
		{Label: "Hosts", Active: m.tab == tabHosts},
		{Label: "Groups", Active: m.tab == tabGroups},
	}
}

// keyMetaLines shows what dgs recorded about a key, the fields present only.
func keyMetaLines(meta recipients.Meta, width int) []string {
	var lines []string
	for _, field := range [][2]string{{"Origin", meta.Origin}, {"Added", meta.Added}, {"Private", meta.PrivateKey}, {"Comment", meta.Comment}} {
		if field[1] != "" {
			lines = append(lines, text.Wrapped(property(field[0], field[1]), width)...)
		}
	}
	return lines
}

func property(name, value string) string {
	return mutedStyle.Render(fmt.Sprintf("%-*s", labelWidth, name)) + value
}

func orNone(value string) string {
	if value == "" {
		return mutedStyle.Render("none")
	}
	return value
}

// wrapped breaks text into lines of width cells, breaking inside words when it
// has to, since a public key has no spaces to break at.
