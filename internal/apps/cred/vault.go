package cred

import (
	"context"
	"dgs-toolbox/internal/cred/diag"
	"dgs-toolbox/internal/text"
	"dgs-toolbox/internal/tui/shortcuts"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"dgs-toolbox/internal/cred/identities"
	"dgs-toolbox/internal/cred/record"
	"dgs-toolbox/internal/cred/vault"
	"dgs-toolbox/internal/desktop"
	"dgs-toolbox/internal/gitrepo"
	"dgs-toolbox/internal/homepath"
	"dgs-toolbox/internal/tui/clipboard"
	"dgs-toolbox/internal/tui/datafield"
	"dgs-toolbox/internal/tui/fieldset"
	"dgs-toolbox/internal/tui/fileexplorer"
	"dgs-toolbox/internal/tui/overlay"
	"dgs-toolbox/internal/tui/scrolllist"
	"dgs-toolbox/internal/tui/tree"
	"dgs-toolbox/internal/tui/workspace"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// inspectWorkers is how many headers are read at once.
const inspectWorkers = 4

var modalStyle = lipgloss.NewStyle().
	Border(lipgloss.RoundedBorder()).
	BorderForeground(lipgloss.AdaptiveColor{Light: "#0F766E", Dark: "#5EEAD4"}).
	Background(lipgloss.AdaptiveColor{Light: "#EAF4F4", Dark: "#243447"})

// vaultListedMsg is a folder listed and the keyring its headers are checked
// against. results delivers the reports as they are made.
type vaultListedMsg struct {
	generation  int
	snap        snapshot
	root        string
	listing     vault.Listing
	err         error
	keyProblems []string
	results     <-chan inspected
}

type inspected struct {
	index  int
	report vault.Report
}

type inspectedMsg struct {
	generation int
	inspected
	done bool
}

// vaultModel is dgs cred vault's browsing page.
type vaultModel struct {
	width, height int
	path          string

	loaded bool
	snap   snapshot
	// root is the folder shown; empty until one is configured or chosen.
	root        string
	listing     vault.Listing
	listErr     error
	keyProblems []string
	reports     []vault.Report
	pending     int

	generation int
	cancel     context.CancelFunc
	results    <-chan inspected

	list       scrolllist.Model
	collapsed  map[string]bool
	fields     datafield.Navigator
	navigation tree.Navigator
	notice     string

	picking bool
	picker  fileexplorer.Model
	// add is the add flow while it is open.
	add *addFlow
	// open is the file decrypted into memory; prompt asks for a passphrase
	// before one opens.
	open   *openFile
	prompt *passphrasePrompt
	// action is an Action being run on an entry of the open file.
	action *actionFlow
	// edit is changing a file's recipients.
	edit *editFlow
	// comment is editing the owner-supplied explanation in a file's record.
	comment *commentFlow
	// move is renaming a file or moving it to another folder of the vault.
	move   *moveFlow
	folder *folderFlow
	// selectPath is an entry the next rebuild puts the cursor on, since the list
	// IDs are positions and a moved file sorts elsewhere.
	selectPath string
	// del is deleting a file from the vault, and git is publishing the folder
	// it is in.
	del *vaultDeleteFlow
	git *gitFlow
	// update is fetching and fast-forwarding the folder the vault is in.
	update *updateFlow
	// trash moves a deleted file aside and gitRunner runs git; tests replace
	// both.
	trash     func(string) (string, error)
	gitRunner gitrepo.Runner
	// copy puts text on the clipboard; tests replace it.
	copy func(string) error
}

func newVaultModel() vaultModel {
	return vaultModel{
		list:      scrolllist.New(),
		collapsed: map[string]bool{},
		copy:      clipboard.Copy,
		trash:     desktop.Trash,
		fields: datafield.New(
			datafield.Field{ID: listField, Row: 0, Col: 0},
			datafield.Field{ID: contentsField, Row: 0, Col: 1},
			datafield.Field{ID: previewField, Row: 0, Col: 2},
		),
	}
}

func (m vaultModel) Init() tea.Cmd { return m.scan("") }

// scan lists root — or, when root is empty, the configured vault — and starts
// checking headers. A newer scan makes the results of an older one ignored.
func (m *vaultModel) scan(root string) tea.Cmd {
	if m.cancel != nil {
		m.cancel()
	}
	m.generation++
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	generation, credentialsPath := m.generation, m.path
	return func() tea.Msg {
		snap := loadSnapshot(credentialsPath)
		msg := vaultListedMsg{generation: generation, snap: snap, root: root}
		if msg.root == "" {
			msg.root = snap.settings.Vault
		}
		if snap.settingsErr != nil || msg.root == "" {
			return msg
		}
		msg.listing, msg.err = vault.List(msg.root)
		if msg.err != nil {
			return msg
		}
		ring, problems := keyring(snap)
		msg.keyProblems = problems
		msg.results = inspectAll(ctx, msg.root, msg.listing.Files, ring)
		return msg
	}
}

// keyring opens the usable identities and collects the tags of protected SSH
// identities and of the hosts' SSH keys.
func keyring(snap snapshot) (vault.Keyring, []string) {
	var ring vault.Keyring
	var problems []string
	for _, identity := range snap.scan.Identities {
		name := tilde(identity.Path)
		if identity.Line > 0 {
			name += ":" + strconv.Itoa(identity.Line)
		}
		switch identity.Status {
		case identities.Usable:
			opened, err := identities.Open(identity)
			if err != nil {
				problems = append(problems, name+": "+err.Error())
				continue
			}
			ring.Openers = append(ring.Openers, vault.Opener{Name: name, Identity: opened})
		case identities.Protected:
			if tag, ok := vault.TagOf(identity.Public.Key); ok {
				ring.Protected = append(ring.Protected, vault.Tagged{Name: name, Tag: tag})
			}
		}
	}
	for _, host := range snap.folder.Hosts {
		for _, key := range host.Keys {
			if tag, ok := vault.TagOf(key.Key); ok {
				ring.Hosts = append(ring.Hosts, vault.Tagged{Name: host.Name + " · " + key.Description, Tag: tag})
			}
		}
	}
	return ring, problems
}

// inspectAll reads headers inspectWorkers at a time. The channel is buffered
// for every file, so workers never block on a page that has stopped reading.
func inspectAll(ctx context.Context, root string, files []vault.File, ring vault.Keyring) <-chan inspected {
	results := make(chan inspected, len(files))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range inspectWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				results <- inspected{index: index, report: vault.Inspect(filepath.Join(root, filepath.FromSlash(files[index].Path)), ring)}
			}
		}()
	}
	go func() {
		defer func() {
			close(jobs)
			wg.Wait()
			close(results)
		}()
		for index := range files {
			select {
			case <-ctx.Done():
				return
			case jobs <- index:
			}
		}
	}()
	return results
}

func waitInspected(generation int, results <-chan inspected) tea.Cmd {
	return func() tea.Msg {
		result, ok := <-results
		return inspectedMsg{generation: generation, inspected: result, done: !ok}
	}
}

func (m vaultModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
		if m.picking {
			w, h := pickerSize(m.width, m.height)
			m.picker.SetSize(w-2, h-6)
		}
		return m, nil
	case vaultListedMsg:
		// Init scans from a copy of the model, so its generation is not stored;
		// only a scan older than the one on screen is ignored.
		if msg.generation < m.generation {
			return m, nil
		}
		m.generation = msg.generation
		m.loaded, m.snap, m.root = true, msg.snap, msg.root
		m.listing, m.listErr, m.keyProblems = msg.listing, msg.err, msg.keyProblems
		m.reports = make([]vault.Report, len(msg.listing.Files))
		m.pending = len(msg.listing.Files)
		m.results = msg.results
		m.rebuild()
		if msg.results == nil {
			return m, nil
		}
		return m, waitInspected(msg.generation, msg.results)
	case inspectedMsg:
		if msg.generation != m.generation || msg.done {
			return m, nil
		}
		if msg.index < len(m.reports) {
			m.reports[msg.index] = msg.report
			m.pending--
		}
		m.rebuild()
		return m, waitInspected(msg.generation, m.results)
	}

	switch msg := msg.(type) {
	case copiedMsg:
		if msg.err != nil {
			m.notice = "! Copy failed: " + msg.err.Error()
		} else {
			m.notice = "Copied " + msg.what
		}
		return m, nil
	case openedMsg:
		return m.finishOpen(msg)
	case unlockedMsg:
		if m.edit != nil {
			return m.finishUnlock(msg)
		}
		return m, nil
	case resealedMsg:
		if m.edit != nil {
			return m.finishEdit(msg)
		}
		return m, nil
	case commentSavedMsg:
		if m.comment != nil {
			return m.finishComment(msg)
		}
		return m, nil
	case actionDoneMsg:
		if m.action != nil {
			return m.finishAction(msg)
		}
		return m, nil
	case folderCreatedMsg:
		if m.folder != nil {
			return m.finishFolder(msg)
		}
		return m, nil
	case vaultDeletedMsg:
		if m.del != nil {
			return m.finishDelete(msg)
		}
		return m, nil
	case movedMsg:
		if m.move != nil {
			return m.finishMove(msg)
		}
		return m, nil
	case gitStatusMsg:
		return m.finishGitStatus(msg)
	case gitFetchedMsg:
		return m.finishFetch(msg)
	case gitUpdatedMsg:
		if m.update != nil {
			return m.finishUpdate(msg)
		}
		return m, nil
	case gitPublishedMsg:
		if m.git != nil {
			return m.finishGit(msg)
		}
		return m, nil
	case idleTickMsg:
		return m.updateIdle(msg)
	}
	if m.prompt != nil {
		return m.updatePrompt(msg)
	}
	if m.action != nil {
		if _, ok := msg.(tea.WindowSizeMsg); !ok {
			return m.updateAction(msg)
		}
	}
	if m.edit != nil {
		if _, ok := msg.(tea.WindowSizeMsg); !ok {
			return m.updateEdit(msg)
		}
	}
	if m.comment != nil {
		if _, ok := msg.(tea.WindowSizeMsg); !ok {
			return m.updateComment(msg)
		}
	}
	if m.folder != nil {
		return m.updateFolder(msg)
	}
	if m.del != nil {
		if _, ok := msg.(tea.WindowSizeMsg); !ok {
			return m.updateDelete(msg)
		}
	}
	if m.move != nil {
		if _, ok := msg.(tea.WindowSizeMsg); !ok {
			return m.updateMove(msg)
		}
	}
	if m.git != nil {
		if _, ok := msg.(tea.WindowSizeMsg); !ok {
			return m.updateGit(msg)
		}
	}
	if m.update != nil {
		if _, ok := msg.(tea.WindowSizeMsg); !ok {
			return m.updateUpdate(msg)
		}
	}
	if sealed, ok := msg.(sealedMsg); ok && m.add != nil {
		return m.finishAdd(sealed)
	}
	if m.add != nil {
		return m.updateAdd(msg)
	}
	if m.picking {
		return m.updatePicker(msg)
	}
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if m.open != nil {
			m.notice = ""
			if msg.String() == "esc" {
				m.closeOpen()
				return m, nil
			}
			if updated, cmd, used := m.updateOpenKey(msg.String()); used {
				return updated, cmd
			}
		}
		return m.updateKey(msg.String())
	case tea.MouseMsg:
		if m.open != nil {
			return m.updateOpenMouse(msg)
		}
		return m.updateMouse(msg)
	}
	return m, nil
}

func (m vaultModel) updateOpenMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	m.open.lastInput = time.Now()
	hit := m.fields.HitAt(msg.X, msg.Y)
	if hit == "" || msg.Action != tea.MouseActionPress {
		return m, nil
	}
	if hit == listField {
		if msg.Button == tea.MouseButtonLeft {
			m.fields.FocusAt(msg.X, msg.Y)
		}
		return m.updateVaultTreeMouse(msg)
	}
	if hit == contentsField {
		if msg.Button == tea.MouseButtonLeft {
			m.fields.FocusAt(msg.X, msg.Y)
		}
		_, center, _ := m.openColumns()
		row := msg.Y - 1 - len(m.contentsHeader(center-4))
		var activate bool
		var cmd tea.Cmd
		m.navigateContents(func(view tree.View) { activate, cmd = m.navigation.Mouse(view, msg, row, time.Now()) })
		if activate {
			m.startAction()
		}
		return m, cmd
	}
	m.navigation.Reset()
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		m.open.scroll = max(0, m.open.scroll-3)
	case tea.MouseButtonWheelDown:
		m.open.scroll += 3
	case tea.MouseButtonLeft:
		m.fields.FocusAt(msg.X, msg.Y)
	}
	return m, nil
}

func (m vaultModel) updatePicker(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok && key.String() == "esc" && !m.picker.HasDialog() {
		m.picking = false
		return m, nil
	}
	picker, selected, cmd := m.picker.Update(msg)
	m.picker = picker
	if selected == "" {
		return m, cmd
	}
	m.picking = false
	m.closeOpen()
	m.collapsed = map[string]bool{}
	m.navigation.Reset()
	m.list = scrolllist.New()
	m.layout()
	scan := m.scan(selected)
	return m, tea.Batch(cmd, scan)
}

func (m vaultModel) updateKey(key string) (tea.Model, tea.Cmd) {
	m.notice = ""
	key, cmd := m.navigation.Key(vaultTree{&m}, key)
	if key == "" {
		return m, cmd
	}
	switch key {
	case "R":
		scan := m.scan(m.root)
		return m, scan
	case "A":
		cmd := m.startFolder()
		return m, cmd
	case "a":
		cmd := m.startAdd()
		return m, cmd
	case "e":
		cmd := m.startEdit()
		return m, cmd
	case "s":
		cmd := m.startCopy()
		return m, cmd
	case "m":
		cmd := m.startComment()
		return m, cmd
	case "d":
		cmd := m.startVaultDelete()
		return m, cmd
	case "r":
		m.startMove()
		return m, nil
	case "p":
		cmd := m.startGit()
		return m, cmd
	case "f":
		cmd := m.startUpdate()
		return m, cmd
	case "/":
		start := m.root
		if start == "" {
			start = "~"
		}
		w, h := pickerSize(m.width, m.height)
		m.picker = fileexplorer.New(expandTilde(start), w-2, h-6, fileexplorer.WithFilter(fileexplorer.Directories()))
		m.picking = true
		return m, m.picker.Init()
	case "enter":
		if dir, ok := m.selectedDir(); ok {
			cmd := (vaultTree{&m}).SetExpanded(m.collapsed[dir])
			return m, cmd
		}
		if _, _, ok := m.selectedFile(); ok {
			cmd := m.startOpen()
			return m, cmd
		}
	}
	return m, nil
}

func (m vaultModel) updateMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.fields.HitAt(msg.X, msg.Y) != listField || msg.Action != tea.MouseActionPress {
		return m, nil
	}
	return m.updateVaultTreeMouse(msg)
}

// rebuild lays the listing out as a tree, directories first, and keeps the
// cursor on the entry it was on.
func (m *vaultModel) rebuild() {
	previous := ""
	if item, ok := m.list.Selected(); ok {
		previous = item.ID
	}
	type node struct {
		dirs  map[string]*node
		files []int
	}
	root := &node{dirs: map[string]*node{}}
	directory := func(parts []string) *node {
		current := root
		for _, part := range parts {
			next, ok := current.dirs[part]
			if !ok {
				next = &node{dirs: map[string]*node{}}
				current.dirs[part] = next
			}
			current = next
		}
		return current
	}
	for _, dir := range m.listing.Directories {
		directory(strings.Split(dir, "/"))
	}
	for index, file := range m.listing.Files {
		parts := strings.Split(file.Path, "/")
		current := directory(parts[:len(parts)-1])
		current.files = append(current.files, index)
	}
	var items []scrolllist.Item
	var walk func(n *node, prefix string, depth int)
	walk = func(n *node, prefix string, depth int) {
		indent := strings.Repeat("  ", depth)
		names := make([]string, 0, len(n.dirs))
		for name := range n.dirs {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			dir := path.Join(prefix, name)
			marker := "▾ "
			if m.collapsed[dir] {
				marker = "▸ "
			}
			items = append(items, scrolllist.Item{ID: "dir:" + dir, Label: indent + marker + name + "/"})
			if !m.collapsed[dir] {
				walk(n.dirs[name], dir, depth+1)
			}
		}
		for _, index := range n.files {
			mark := statusMark(m.reports[index].Status)
			// The open file is marked where a narrow column still shows it.
			if m.open != nil && m.open.file.Path == m.listing.Files[index].Path {
				mark = "●"
			}
			label := indent + mark + " " + path.Base(m.listing.Files[index].Path)
			items = append(items, scrolllist.Item{ID: "file:" + strconv.Itoa(index), Label: label})
		}
	}
	walk(root, "", 0)
	entries := len(items)
	for i, p := range m.problems() {
		items = append(items, scrolllist.Item{ID: "problem:" + strconv.Itoa(i), Label: "! " + p.Path})
	}
	m.list.SetItems(items)
	m.list.SetDivider(entries, "PROBLEMS")
	m.restoreSelection(previous)
	m.layout()
}

func (m *vaultModel) restoreSelection(previous string) {
	if m.selectPath != "" {
		previous = "dir:" + m.selectPath
		for index, file := range m.listing.Files {
			if file.Path == m.selectPath {
				previous = "file:" + strconv.Itoa(index)
			}
		}
		m.selectPath = ""
	}
	if previous != "" {
		m.list.SelectID(previous)
	}
}

func (m vaultModel) problems() []diag.Problem {
	var found []diag.Problem
	for _, p := range m.listing.Problems {
		found = append(found, p)
	}
	for _, p := range m.keyProblems {
		found = append(found, diag.Problem{Severity: diag.Warning, Path: "identity", Message: p})
	}
	return found
}

func statusMark(status vault.Status) string {
	switch status {
	case vault.Decryptable:
		return "✓"
	case vault.NeedsPassphrase, vault.Passphrase:
		return "⚿"
	case vault.NotForThisMachine, vault.Unsupported:
		return "✗"
	case vault.Damaged:
		return "!"
	}
	return "·"
}

func (m vaultModel) selected() (kind string, value string, ok bool) {
	item, found := m.list.Selected()
	if !found {
		return "", "", false
	}
	kind, value, ok = strings.Cut(item.ID, ":")
	return kind, value, ok
}

func (m vaultModel) selectedDir() (string, bool) {
	kind, value, ok := m.selected()
	return value, ok && kind == "dir"
}

func (m vaultModel) selectedFile() (vault.File, vault.Report, bool) {
	kind, value, ok := m.selected()
	index, err := strconv.Atoi(value)
	if !ok || kind != "file" || err != nil || index >= len(m.listing.Files) {
		return vault.File{}, vault.Report{}, false
	}
	return m.listing.Files[index], m.reports[index], true
}

func (m vaultModel) tooSmall() bool { return m.width < minWidth || m.height < minHeight }

func (m vaultModel) columns() (int, int) {
	left := min(90, (m.width-1)/3)
	return left, m.width - 1 - left
}

func (m *vaultModel) layout() {
	if m.tooSmall() {
		return
	}
	if m.open != nil {
		m.layoutOpen()
		return
	}
	left, _ := m.columns()
	m.list.SetSize(max(1, left-4), max(1, m.height-2))
	m.fields.SetBounds(listField, datafield.Bounds{X: 0, Y: 0, Width: left, Height: m.height})
}

func pickerSize(width, height int) (int, int) {
	return max(20, min(96, width-4)), max(8, min(30, height-2))
}

func (m vaultModel) View() string {
	if m.tooSmall() {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, mutedStyle.Render("Resize terminal for Credentials Vault"))
	}
	left, right := m.columns()
	workspace := lipgloss.JoinHorizontal(lipgloss.Top, m.leftColumn(left), " ", m.rightColumn(right))
	if m.open != nil {
		workspace = m.openView()
	}
	if m.prompt != nil {
		return overlay.Place(workspace, m.promptView(), m.width, m.height)
	}
	if m.action != nil {
		return overlay.Place(workspace, m.actionView(), m.width, m.height)
	}
	if m.edit != nil {
		return overlay.Place(workspace, m.editView(), m.width, m.height)
	}
	if m.comment != nil {
		return overlay.Place(workspace, m.commentView(), m.width, m.height)
	}
	if m.folder != nil {
		return overlay.Place(workspace, m.folderView(), m.width, m.height)
	}
	if m.del != nil {
		return overlay.Place(workspace, m.deleteView(), m.width, m.height)
	}
	if m.move != nil {
		return overlay.Place(workspace, m.moveView(), m.width, m.height)
	}
	if m.git != nil {
		return overlay.Place(workspace, m.gitView(), m.width, m.height)
	}
	if m.update != nil {
		return overlay.Place(workspace, m.updateView(), m.width, m.height)
	}
	if m.add != nil {
		return overlay.Place(workspace, m.addView(), m.width, m.height)
	}
	if m.picking {
		return overlay.Place(workspace, m.pickerView(), m.width, m.height)
	}
	return workspace
}

func (m vaultModel) message() string {
	switch {
	case !m.loaded:
		return "· Loading…"
	case m.snap.settingsErr != nil:
		return "! " + m.snap.settingsErr.Error()
	case m.root == "":
		return "· No vault folder. Press / to choose one, or set vault in cred/config.json."
	case m.listErr != nil:
		return "! " + m.listErr.Error()
	case len(m.listing.Files) == 0 && len(m.listing.Directories) == 0 && len(m.problems()) == 0:
		return "· No .age files in " + tilde(m.root)
	}
	return ""
}

func (m vaultModel) leftColumn(width int) string {
	inner := width - 4
	var content string
	if message := m.message(); message != "" {
		content = strings.Join(text.Wrapped(mutedStyle.Render(message), inner), "\n")
	} else {
		content = m.list.View(true, titleStyle, mutedStyle)
	}
	legend := "VAULT"
	if m.root != "" {
		legend += " · " + tilde(m.root)
	}
	return fieldset.ViewFocused(legend, text.Fit(content, m.height-2, inner), width, m.fields.Current() == listField)
}

func (m vaultModel) rightColumn(width int) string {
	inner := width - 4
	empty := fieldset.View("DETAIL", text.Fit("", m.height-2, inner), width)
	if m.message() != "" {
		return empty
	}
	kind, value, ok := m.selected()
	if !ok {
		return empty
	}
	var legend string
	var lines []string
	switch kind {
	case "dir":
		count := 0
		for _, file := range m.listing.Files {
			if strings.HasPrefix(file.Path, value+"/") {
				count++
			}
		}
		legend = strings.ToUpper(path.Base(value))
		lines = []string{property("Folder", value), property("Files", strconv.Itoa(count))}
	case "problem":
		index, _ := strconv.Atoi(value)
		p := m.problems()[index]
		legend = "PROBLEM"
		lines = append(text.Wrapped(property("Path", p.Path), inner), "")
		lines = append(lines, text.Wrapped(p.Message, inner)...)
	case "file":
		file, report, _ := m.selectedFile()
		legend = strings.ToUpper(path.Base(file.Path))
		lines = m.fileDetail(file, report, inner)
	}
	return fieldset.View(legend, text.Fit(strings.Join(lines, "\n"), m.height-2, inner), width)
}

func (m vaultModel) fileDetail(file vault.File, report vault.Report, width int) []string {
	lines := text.Wrapped(property("Path", file.Path), width)
	lines = append(lines,
		property("Size", text.Bytes(file.Size)),
		property("Modified", file.ModTime.Local().Format("2006-01-02 15:04")),
	)
	status := statusMark(report.Status) + " " + report.Status.String()
	if report.Status == vault.Unchecked {
		status = "· checking…"
	}
	lines = append(lines, "", property("Status", status))
	if rec, err := record.Read(record.PathFor(filepath.Join(m.root, filepath.FromSlash(file.Path)))); err == nil && rec.Comment != "" {
		lines = append(lines, "")
		lines = append(lines, text.Wrapped(property("Comment", rec.Comment), width)...)
	}
	switch {
	case report.OpenedBy != "":
		lines = append(lines, text.Wrapped(property("Opens", report.OpenedBy), width)...)
	case len(report.Protected) > 0:
		lines = append(lines, text.Wrapped(property("Needs", strings.Join(report.Protected, ", ")+" (passphrase)"), width)...)
	case report.Message != "":
		lines = append(lines, text.Wrapped(warnStyle.Render(property("Problem", report.Message)), width)...)
	}
	if report.Armored {
		lines = append(lines, property("Format", "armored"))
	}
	if len(report.Stanzas) > 0 {
		lines = append(lines, "", titleStyle.Render("Recipients in the header"))
		counts := map[string]int{}
		var order []string
		for _, stanza := range report.Stanzas {
			if counts[stanza.Type] == 0 {
				order = append(order, stanza.Type)
			}
			counts[stanza.Type]++
		}
		for _, kind := range order {
			lines = append(lines, fmt.Sprintf("%s ×%d", kind, counts[kind]))
		}
	}
	if len(report.Hosts) > 0 {
		lines = append(lines, "", titleStyle.Render("Hosts by SSH key"))
		for _, host := range report.Hosts {
			lines = append(lines, host)
		}
		lines = append(lines, text.Wrapped(mutedStyle.Render("SSH keys only, matched by a four-byte tag; age recipients are not shown."), width)...)
	}
	return lines
}

func (m vaultModel) pickerView() string {
	w, h := pickerSize(m.width, m.height)
	headerWidth := max(1, w-4)
	header := titleStyle.Render("FILE EXPLORER · VAULT")
	selected := ansi.Truncate(tilde(m.picker.SelectedPath()), headerWidth, "…")
	if notice := m.picker.Notice(); notice != "" {
		selected = ansi.Truncate(notice, headerWidth, "…")
	}
	body := lipgloss.JoinVertical(lipgloss.Left, header, mutedStyle.Render(selected), "", m.picker.View(), mutedStyle.Render(m.picker.Hint()))
	return modalStyle.Width(w - 2).Height(h - 2).MaxWidth(w).MaxHeight(h).Render(body)
}

func (m vaultModel) CapturesShellKey(key string) bool {
	if key == shortcuts.Key && m.action != nil {
		return m.action.stage == actionForm || (m.action.stage == actionFolder && m.action.picker.CapturesText())
	}
	if m.git != nil {
		return key == "esc" || (m.git.stage == gitMessage && (workspace.IsTextKey(key) || key == "backspace"))
	}
	if m.del != nil {
		return key == "esc"
	}
	if m.prompt != nil || m.action != nil || m.edit != nil || m.comment != nil || m.move != nil || m.folder != nil {
		return key == "esc" || workspace.IsTextKey(key) || key == "backspace"
	}
	if m.open != nil && key == "esc" {
		return true
	}
	if m.add != nil {
		switch m.add.stage {
		case addSource, addDirectory:
			return key == "esc" || (workspace.IsTextKey(key) && m.add.picker.CapturesText())
		case addName:
			return key == "esc" || workspace.IsTextKey(key) || key == "backspace"
		}
		return key == "esc" || key == "q"
	}
	return m.picking && (key == "esc" || (workspace.IsTextKey(key) && m.picker.CapturesText()))
}

func (m vaultModel) Status() workspace.Status {
	if m.prompt != nil {
		return workspace.Status{Left: "PASSPHRASE", Center: m.prompt.file.Path, Right: shortcuts.List{{"↵", "Open"}, {"esc", "Cancel"}}}
	}
	if m.edit != nil && m.edit.rekey {
		return workspace.Status{Left: "CHANGE PASSPHRASE", Center: m.edit.file.Path, Right: shortcuts.List{{"tab", "Field"}, {"↵", "Continue"}, {"esc", "Cancel"}}}
	}
	if m.edit != nil && m.edit.saveCopy {
		return m.copyStatus()
	}
	if m.edit != nil {
		return workspace.Status{Left: "CHANGE RECIPIENTS", Center: m.edit.file.Path, Right: shortcuts.List{{"↑↓", "Move"}, {"space", "Check"}, {"↵", "Continue"}, {"esc", "Cancel"}}}
	}
	if m.comment != nil {
		return workspace.Status{Left: "EDIT COMMENT", Center: m.comment.file.Path, Right: shortcuts.List{{"↵", "Continue"}, {"esc", "Cancel"}}}
	}
	if m.folder != nil {
		return workspace.Status{Left: "NEW FOLDER", Center: m.folder.parent, Right: shortcuts.List{{"↵", "Create"}, {"esc", "Cancel"}}}
	}
	if m.del != nil {
		return workspace.Status{Left: "DELETE", Center: m.del.name, Right: shortcuts.List{{"←→", "Choose"}, {"↵", "Confirm"}, {"esc", "Cancel"}}}
	}
	if m.move != nil {
		return m.moveStatus()
	}
	if m.git != nil {
		left, right := m.gitStatus()
		return workspace.Status{Left: left, Center: tilde(m.root), Right: right}
	}
	if m.update != nil {
		left, right := m.updateStatus()
		return workspace.Status{Left: left, Center: tilde(m.root), Right: right}
	}
	if m.action != nil {
		left, right := m.actionStatus()
		return workspace.Status{Left: left, Center: m.action.entry.Path, Right: right}
	}
	if m.open != nil && m.add == nil && !m.picking {
		left, center, right := m.openStatus()
		return workspace.Status{Left: left, Center: center, Right: right}
	}
	if m.add != nil {
		left, right := m.addStatus()
		return workspace.Status{Left: left, Center: tilde(m.add.directory), Right: right}
	}
	if m.picking {
		return workspace.Status{Left: "BROWSE", Center: "VAULT FOLDER", Right: m.picker.Keys()}
	}
	left := "VAULT"
	if m.pending > 0 {
		left = "VAULT · CHECKING"
	}
	center := m.notice
	if center == "" {
		center = m.summary()
	}
	right := shortcuts.List{{"↑↓", "Move"}}
	if _, report, ok := m.selectedFile(); ok {
		recipients := "Recipients"
		if report.Status == vault.Passphrase {
			recipients = "Passphrase"
		}
		right = shortcuts.List{{"↑↓", "Move"}, {"↵", "Open"}, {"e", recipients}, {"s", "Save copy"}, {"m", "Comment"}, {"r", "Rename"}, {"d", "Delete"}}
	} else if _, ok := m.selectedDir(); ok {
		right = append(right, shortcuts.Shortcut{"d", "Delete"})
	}
	right = slices.Concat(right, tree.Hint, shortcuts.List{{"/", "Folder"}, {"a", "Add"}, {"A", "New folder"}, {"p", "Publish"}, {"f", "Update"}, {"R", "Reload"}})
	return workspace.Status{Left: left, Center: center, Right: right}
}

func (m vaultModel) summary() string {
	if m.message() != "" {
		return ""
	}
	decryptable := 0
	for _, report := range m.reports {
		if report.Status == vault.Decryptable {
			decryptable++
		}
	}
	parts := []string{text.Plural(len(m.listing.Files), "file"), fmt.Sprintf("%d decryptable", decryptable)}
	if m.pending > 0 {
		parts = append(parts, fmt.Sprintf("%d checking", m.pending))
	}
	return strings.Join(parts, " · ")
}

func expandTilde(p string) string {
	if home := homeDir(); home != "" {
		p, _ = homepath.ExpandWith(p, home, homepath.KeepSuffix)
	}
	return p
}
