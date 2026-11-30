package conf

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	rcli "github.com/d0u9/rhumb/cli"
	"github.com/d0u9/rhumb/migrate"

	"github.com/d0u9/rhumb/engine"

	"dgs-toolbox/internal/config"
	"dgs-toolbox/internal/cred/publish"
	"dgs-toolbox/internal/tui"
	"dgs-toolbox/internal/tui/clipboard"
	"dgs-toolbox/internal/tui/fieldset"
	"dgs-toolbox/internal/tui/fileexplorer"
	"dgs-toolbox/internal/tui/form"
	"dgs-toolbox/internal/tui/overlay"
	"dgs-toolbox/internal/tui/scrolllist"
	"dgs-toolbox/internal/tui/text"

	"github.com/d0u9/rhumb/derive"
	"github.com/d0u9/rhumb/inventory"
	"github.com/d0u9/rhumb/secretstore"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type migrationRow struct {
	kind, label, source, before, after string
	instance, port, network            string
	host, iface, address               string
}

type migrationTable struct {
	reportDigest  string
	l             engine.Loaded
	root, secrets string
	planDir       string
	planName      string
	planPath      string
	planDigest    *[32]byte
	dirty         bool
	confirmLeave  bool
	nodes         []inventory.Node
	selectedNode  string
	scenario      string // migrate.Relocate or migrate.Replace
	rows          []migrationRow
	list          scrolllist.Model
	mode          string // plans, scenario, nodes, table, report, save, plan-name
	picking       string // open, plan-dir, report-dir
	picker        fileexplorer.Model
	outputDir     string
	form          form.Model
	editRow       int
	report        []byte
	reportScroll  int
	notice        string
	copy          func(string) error
}

func newMigrationTable(l engine.Loaded, root, secrets string) *migrationTable {
	m := &migrationTable{l: l, root: root, secrets: secrets, planDir: filepath.Join(root, "migrations"), outputDir: filepath.Join(root, "migrations"), list: scrolllist.New(), mode: "plans", copy: clipboard.Copy}
	m.list.HideNumbers(true)
	m.nodes = usableNodes(l)
	m.refreshPlans()
	return m
}

func (m *migrationTable) refreshNodes() {
	items := make([]scrolllist.Item, 0, len(m.nodes))
	for _, node := range m.nodes {
		items = append(items, scrolllist.Item{ID: node.ID, Label: node.ID, Detail: node.Path})
	}
	m.list.SetItems(items)
}

// listMode reports whether the left pane is a pick list rather than the table.
func (m *migrationTable) listMode() bool {
	return m.mode == "plans" || m.mode == "scenario" || m.mode == "nodes"
}

func (m *migrationTable) refreshScenarios() {
	items := make([]scrolllist.Item, 0, len(migrate.Scenarios))
	for _, scenario := range migrate.Scenarios {
		items = append(items, scrolllist.Item{ID: scenario.ID, Label: scenario.Label, Detail: scenario.Detail})
	}
	m.list.SetItems(items)
	m.list.First()
	if m.scenario != "" {
		m.list.SelectID(m.scenario)
	}
}

func (m *migrationTable) refreshPlans() {
	names, err := listMigrationPlans(m.planDir)
	if err != nil {
		m.notice = err.Error()
	}
	items := []scrolllist.Item{{ID: "new", Label: "+ New migration", Detail: "Choose a source node"}, {ID: "open", Label: "Open migration file…", Detail: "Browse anywhere"}}
	for _, name := range names {
		items = append(items, scrolllist.Item{ID: "plan:" + name, Label: name, Detail: filepath.Join(m.planDir, name+".yaml")})
	}
	m.list.SetItems(items)
	m.list.First()
}

func (m *migrationTable) editing() bool { return m.form.IsActive() }

func (m *migrationTable) captures(key string) bool {
	if m.picking != "" {
		return key == "esc" || (key == "q" && m.picker.CapturesText())
	}
	if m.editing() {
		return key == "esc" || key == "q"
	}
	return key == "esc" && m.mode != "plans"
}

func (m *migrationTable) openPlan(name string) {
	path, err := migrationPlanPath(m.planDir, name)
	if err != nil {
		m.notice = err.Error()
		return
	}
	m.openPlanPath(path)
}

func (m *migrationTable) openPlanPath(path string) {
	p, digest, err := readMigrationPlan(path)
	if err != nil {
		m.notice = err.Error()
		return
	}
	if err = applyMigrationPlan(m, p); err != nil {
		m.mode = "plans"
		m.refreshPlans()
		m.notice = err.Error()
		return
	}
	m.planName, m.planPath, m.planDigest, m.notice = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), path, &digest, "Opened: "+path
	m.dirty, m.confirmLeave = false, false
}

func (m *migrationTable) savePlan(name string) {
	path, err := migrationPlanPath(m.outputDir, name)
	if err != nil {
		m.notice = err.Error()
		return
	}
	if m.planPath != "" && name == m.planName && filepath.Dir(m.planPath) == m.outputDir {
		path = m.planPath
	}
	var known *[32]byte
	if path == m.planPath {
		known = m.planDigest
	}
	digest, err := writeMigrationPlan(path, migrationPlanFromTable(m), known)
	if err != nil {
		m.notice = err.Error()
		return
	}
	m.planName, m.planPath, m.planDigest, m.notice = name, path, &digest, "Saved: "+path
	m.dirty, m.confirmLeave = false, false
}

// usableNodes are the nodes a migration can start from: loaded without error
// and, when bound to a host, bound to one that exists.
func usableNodes(l engine.Loaded) []inventory.Node {
	var out []inventory.Node
	for _, node := range l.Inv.Nodes {
		if _, ok := l.Inv.Hosts[node.Host]; node.Broken == "" && (node.Host == "" || ok) {
			out = append(out, node)
		}
	}
	return out
}

func (m *migrationTable) selectNode(id string) {
	if id == m.selectedNode && len(m.rows) != 0 {
		m.mode = "table"
		m.refreshRows()
		m.selectFirstRow()
		return
	}
	var node *inventory.Node
	for i := range m.nodes {
		if m.nodes[i].ID == id {
			node = &m.nodes[i]
			break
		}
	}
	if node == nil {
		return
	}
	m.selectedNode, m.mode, m.report, m.notice = id, "table", nil, ""
	m.dirty, m.confirmLeave = true, false
	m.rows = []migrationRow{{kind: "node", label: "NODE ID", source: node.Path + ": id", before: id, after: id}}
	var networks []string
	if node.Host != "" {
		networks = hostNetworks(m.l.Inv.Hosts[node.Host])
	}
	for _, name := range networks {
		source := inventory.HostSource(node.Host) + ": network scope " + name
		m.rows = append(m.rows, migrationRow{kind: "network", label: "NETWORK " + name, source: source, before: name, after: name, network: name})
	}
	if node.Host != "" {
		m.rows = append(m.rows, hostMigrationRows(node.Host, m.l.Inv.Hosts[node.Host])...)
	}
	instances := map[string]bool{}
	var publishedRows []migrationRow
	for _, inst := range node.Instances {
		if inst.Service == "" {
			continue
		}
		local := inventory.LocalName(inst.ID)
		instances[inst.ID] = true
		m.rows = append(m.rows, migrationRow{kind: "instance", label: "INSTANCE " + local, source: inst.Path + ": id", before: local, after: local})
		ports := make([]string, 0, len(inst.Ports))
		for name, port := range inst.Ports {
			if port.Published != "" {
				ports = append(ports, name)
			}
		}
		sort.Strings(ports)
		for _, name := range ports {
			publishedRows = append(publishedRows, migrationRow{kind: "published", label: "PUBLISHED " + inventory.LocalName(inst.ID) + ":" + name, source: inst.Path + ": ports." + name + ".published", before: inst.Ports[name].Published, after: inst.Ports[name].Published, instance: inventory.LocalName(inst.ID), port: name})
		}
	}
	m.rows = append(m.rows, publishedRows...)
	routes := make([]string, 0, len(m.l.Inv.Routes))
	for name, route := range m.l.Inv.Routes {
		for _, raw := range route.Hops {
			hop, err := derive.ParseHop(raw)
			if err == nil && instances[hop.Instance] {
				routes = append(routes, name)
				break
			}
		}
	}
	sort.Strings(routes)
	for _, name := range routes {
		m.rows = append(m.rows, migrationRow{kind: "route", label: "ROUTE " + name, source: "routes.yaml: routes." + name, before: name, after: name})
	}
	m.refreshSecretRows()
	m.selectFirstRow()
}

func (m *migrationTable) editableRows() []migrationRow {
	for i, row := range m.rows {
		if row.kind == "secret" {
			return m.rows[:i]
		}
	}
	return m.rows
}

func (m *migrationTable) refreshSecretRows() {
	m.rows = m.editableRows()
	before, after := m.l, m.l
	if m.hasMigrationEdits() {
		err := migrate.Snapshot(io.Discard, m.options(), func(old, next engine.Loaded) bool {
			before, after = old, next
			return true
		})
		if err != nil {
			m.rows = append(m.rows, migrationRow{kind: "secret", label: "SECRET PATHS", before: "preview unavailable", after: err.Error(), source: "Fix the proposed migration, then regenerate the report"})
			m.refreshRows()
			return
		}
	}
	oldPaths := engine.ImpliedSecrets(before.Inv, before.Manifests, before.Derived)
	newPaths := engine.ImpliedSecrets(after.Inv, after.Manifests, after.Derived)
	newSet := map[secretstore.Path]bool{}
	for _, path := range newPaths {
		newSet[path] = true
	}
	used := map[secretstore.Path]bool{}
	instanceTo := map[string]string{}
	for _, row := range m.editableRows() {
		if row.kind == "instance" {
			instanceTo[row.before] = row.after
		}
	}
	newNode := m.selectedNode
	for _, row := range m.editableRows() {
		if row.kind == "node" {
			newNode = row.after
			break
		}
	}
	for _, old := range oldPaths {
		candidate := old
		if to := instanceTo[old.Instance]; to != "" {
			candidate.Instance = to
		} else if newNode != m.selectedNode && strings.HasPrefix(old.Instance, m.selectedNode+"-") {
			candidate.Instance = newNode + strings.TrimPrefix(old.Instance, m.selectedNode)
		}
		_, related := instanceTo[old.Instance]
		related = related || strings.HasPrefix(old.Instance, m.selectedNode+"-")
		if newSet[candidate] {
			used[candidate] = true
			if related || candidate != old {
				m.rows = append(m.rows, migrationRow{kind: "secret", label: "SECRET " + old.Instance, before: old.String(), after: candidate.String(), source: "Derived secret path; move manually if changed"})
			}
		} else {
			m.rows = append(m.rows, migrationRow{kind: "secret", label: "SECRET " + old.Instance, before: old.String(), after: "(no implied target)", source: "Derived secret path; review manually"})
		}
	}
	for _, path := range newPaths {
		if used[path] {
			continue
		}
		oldExists := false
		for _, old := range oldPaths {
			if old == path {
				oldExists = true
				break
			}
		}
		if !oldExists {
			m.rows = append(m.rows, migrationRow{kind: "secret", label: "SECRET " + path.Instance, before: "(new)", after: path.String(), source: "Derived secret path; review manually"})
		}
	}
	if len(m.rows) == len(m.editableRows()) {
		m.rows = append(m.rows, migrationRow{kind: "secret", label: "SECRET PATHS", before: "none implied", after: "none implied", source: "No secret path is implied for this migration"})
	}
	m.refreshRows()
}

func (m *migrationTable) hasMigrationEdits() bool {
	for _, row := range m.editableRows() {
		if row.after != row.before {
			return true
		}
	}
	return false
}

func (m *migrationTable) refreshRows() {
	selected := ""
	if item, ok := m.list.Selected(); ok && strings.HasPrefix(item.ID, "row:") {
		selected = item.ID
	}
	items := make([]scrolllist.Item, 0, len(m.rows))
	sections := map[int]string{}
	lastSection := ""
	for i, row := range m.rows {
		section := migrationSection(row.kind)
		if section != lastSection {
			sections[i] = section
			lastSection = section
		}
		items = append(items, scrolllist.Item{ID: fmt.Sprintf("row:%d", i), Label: "  " + row.label, Detail: "    " + row.before + " → " + row.after})
	}
	m.list.SetItems(items)
	m.list.SetDividers(sections)
	if selected != "" {
		m.list.SelectID(selected)
	}
}

func migrationSection(kind string) string {
	switch kind {
	case "node":
		return "NODE"
	case "network":
		return "NETWORKS"
	case "host-mac", "host-ip":
		return "INTERFACE ADDRESSES"
	case "host-endpoint", "host-target":
		return "CONNECTION ENDPOINTS"
	case "instance":
		return "INSTANCES"
	case "published":
		return "PUBLISHED"
	case "secret":
		return "SECRETS"
	default:
		return "ROUTES"
	}
}

func (m *migrationTable) selectedRow() int {
	index := m.list.Cursor()
	if index < 0 || index >= len(m.rows) {
		return -1
	}
	return index
}

func (m *migrationTable) selectFirstRow() {
	if len(m.rows) > 0 {
		m.list.SelectID("row:0")
	}
}

func (m *migrationTable) moveRow(delta int) {
	m.list.Move(delta)
}

func (m *migrationTable) updateMouse(msg tea.MouseMsg, width, height int) tea.Cmd {
	if m.picking != "" {
		foreground := m.pickerView(width)
		startY := max(0, (height-lipgloss.Height(foreground))/2) + 4
		if msg.Y < startY || msg.Y >= startY+max(6, height-9) {
			return nil
		}
		msg.Y -= startY
		picker, selected, cmd := m.picker.Update(msg)
		m.picker = picker
		if selected != "" {
			m.acceptPicked(selected)
		}
		return cmd
	}
	if m.editing() || msg.Action != tea.MouseActionPress {
		return nil
	}
	left, _ := migrationColumns(width)
	if msg.Y <= 0 || msg.Y >= height-1 {
		return nil
	}
	if msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown {
		delta := -3
		if msg.Button == tea.MouseButtonWheelDown {
			delta = 3
		}
		if msg.X > left && msg.X < width-1 {
			if m.mode == "report" {
				m.scrollReport(delta, width, height)
			}
		} else if msg.X > 0 && msg.X < left-1 {
			m.list.Move(delta)
		}
		return nil
	}
	if msg.Button != tea.MouseButtonLeft || msg.X <= 0 || msg.X >= left-1 {
		return nil
	}
	if !m.list.SelectRow(msg.Y - 1) {
		return nil
	}
	if m.mode == "report" {
		m.mode = "table"
	}
	return nil
}

func (m *migrationTable) scrollReport(delta, width, height int) {
	_, right := migrationColumns(width)
	lines := text.Hanging(string(m.report), right-4)
	last := max(0, len(lines)-max(1, height-2))
	m.reportScroll = min(last, max(0, m.reportScroll+delta))
}

func (m *migrationTable) openPicker(purpose string, width, height int) tea.Cmd {
	start := m.planDir
	if m.planPath != "" {
		start = filepath.Dir(m.planPath)
	}
	if purpose == "report-dir" && m.outputDir != "" {
		start = m.outputDir
	}
	if info, err := os.Stat(start); err != nil || !info.IsDir() {
		start, _ = os.Getwd()
	}
	filter := fileexplorer.Directories()
	if purpose == "open" {
		filter = fileexplorer.Extensions("yaml", "yml")
	}
	m.picker = fileexplorer.New(start, max(20, min(86, width-8)), max(6, height-9), fileexplorer.WithFilter(filter))
	m.picking = purpose
	return m.picker.Init()
}

func (m *migrationTable) acceptPicked(path string) {
	purpose := m.picking
	m.picking = ""
	switch purpose {
	case "open":
		m.openPlanPath(path)
	case "plan-dir":
		m.outputDir = path
		m.mode = "plan-name"
		m.form = form.New(form.Field{ID: "value", Kind: form.Text, Label: "Plan name", Value: m.planName})
		m.form.HandleInteraction("enter")
	case "report-dir":
		m.outputDir = path
		m.mode = "save"
		m.form = form.New(form.Field{ID: "value", Kind: form.Text, Label: "Report filename", Value: "migration-report.md"})
		m.form.HandleInteraction("enter")
	}
}

func (m *migrationTable) updateMsg(msg tea.Msg) tea.Cmd {
	if m.picking == "" {
		return nil
	}
	picker, selected, cmd := m.picker.Update(msg)
	m.picker = picker
	if selected != "" {
		m.acceptPicked(selected)
	}
	return cmd
}

type migrationCopiedMsg struct{ err error }

func (m *migrationTable) copyReport() tea.Cmd {
	if len(m.report) > clipboard.MaxSize {
		m.notice = fmt.Sprintf("! Report is larger than %d KiB; export it with p instead", clipboard.MaxSize/1024)
		return nil
	}
	copyText := m.copy
	if copyText == nil {
		copyText = clipboard.Copy
	}
	text := string(m.report)
	return func() tea.Msg {
		return migrationCopiedMsg{err: copyText(text)}
	}
}

func (m *migrationTable) update(msg tea.KeyMsg, width, height int) tea.Cmd {
	key := msg.String()
	if m.picking != "" {
		if key == "esc" && !m.picker.HasDialog() {
			m.picking = ""
			return nil
		}
		return m.updateMsg(msg)
	}
	if m.editing() {
		m.form.HandleInteraction(key)
		if !m.editing() {
			if key == "enter" {
				value := strings.TrimSpace(m.form.Value("value"))
				if m.mode == "save" {
					m.save(filepath.Join(m.outputDir, value))
				} else if m.mode == "plan-name" {
					m.mode = "table"
					m.savePlan(value)
				} else if value != "" && m.editRow >= 0 && m.editRow < len(m.rows) {
					m.rows[m.editRow].after = value
					m.dirty, m.confirmLeave = true, false
					m.report = nil
					m.notice = ""
					m.refreshSecretRows()
				}
			} else if m.mode == "save" || m.mode == "plan-name" {
				if m.mode == "save" {
					m.mode = "report"
				} else {
					m.mode = "table"
				}
			}
		}
		return nil
	}
	if m.mode == "save" {
		m.mode = "report"
	}
	if m.mode == "confirm-apply" {
		m.mode = "report"
		if key == "y" {
			m.applyPlan()
		} else {
			m.notice = "Apply cancelled; no files changed"
		}
		return nil
	}
	if key != "esc" {
		m.confirmLeave = false
	}
	switch key {
	case "up", "k":
		if m.mode == "report" {
			m.scrollReport(-1, width, height)
		} else {
			if m.listMode() {
				m.list.Move(-1)
			} else {
				m.moveRow(-1)
			}
		}
	case "down", "j":
		if m.mode == "report" {
			m.scrollReport(1, width, height)
		} else {
			if m.listMode() {
				m.list.Move(1)
			} else {
				m.moveRow(1)
			}
		}
	case "g", "home":
		if m.mode == "report" {
			m.reportScroll = 0
		} else {
			if m.listMode() {
				m.list.First()
			} else {
				m.selectFirstRow()
			}
		}
	case "G", "end":
		if m.mode == "report" {
			m.scrollReport(len(m.report), width, height)
		} else {
			m.list.Last()
			if !m.listMode() && m.selectedRow() < 0 {
				m.moveRow(-1)
			}
		}
	case "enter":
		if m.mode == "plans" {
			if item, ok := m.list.Selected(); ok {
				if item.ID == "new" {
					m.planName, m.planPath, m.planDigest, m.notice = "", "", nil, ""
					m.selectedNode, m.rows, m.scenario = "", nil, ""
					m.mode = "scenario"
					m.refreshScenarios()
				} else if item.ID == "open" {
					return m.openPicker("open", width, height)
				} else if strings.HasPrefix(item.ID, "plan:") {
					m.openPlan(strings.TrimPrefix(item.ID, "plan:"))
				}
			}
		} else if m.mode == "scenario" {
			if item, ok := m.list.Selected(); ok {
				m.scenario = item.ID
				m.mode = "nodes"
				m.refreshNodes()
			}
		} else if m.mode == "nodes" {
			if item, ok := m.list.Selected(); ok {
				m.selectNode(item.ID)
			}
		} else if m.mode == "table" && len(m.rows) > 0 {
			m.editRow = m.selectedRow()
			if m.editRow < 0 || m.rows[m.editRow].kind == "secret" {
				return nil
			}
			m.form = form.New(form.Field{ID: "value", Kind: form.Text, Label: "New value", Value: m.rows[m.editRow].after})
			m.form.HandleInteraction("enter")
		}
	case "r":
		if m.mode == "table" || m.mode == "report" {
			m.generateReport()
		}
	case "s":
		if m.mode == "table" || m.mode == "report" {
			if m.planPath != "" {
				m.outputDir = filepath.Dir(m.planPath)
				m.savePlan(m.planName)
			} else {
				return m.openPicker("plan-dir", width, height)
			}
		}
	case "S":
		if m.mode == "table" || m.mode == "report" {
			return m.openPicker("plan-dir", width, height)
		}
	case "p":
		if m.mode == "report" {
			return m.openPicker("report-dir", width, height)
		}
	case "c", "y":
		if m.mode == "report" {
			return m.copyReport()
		}
	case "a":
		if m.mode == "report" {
			m.mode = "confirm-apply"
			m.notice = "Apply the local inventory edits and secret copies? y applies; any other key cancels"
		}
	case "esc":
		if m.mode == "report" {
			m.mode = "table"
		} else if m.mode == "table" {
			if m.dirty && !m.confirmLeave {
				m.confirmLeave = true
				m.notice = "Unsaved plan: press s to save or Esc again to discard"
				return nil
			}
			m.dirty, m.confirmLeave = false, false
			m.mode = "plans"
			m.refreshPlans()
			if m.planName != "" {
				m.list.SelectID("plan:" + m.planName)
			}
		} else if m.mode == "nodes" {
			m.mode = "scenario"
			m.refreshScenarios()
		} else if m.mode == "scenario" {
			m.mode, m.rows, m.selectedNode = "plans", nil, ""
			m.refreshPlans()
		}
	}
	return nil
}

func (m *migrationTable) generateReport() {
	digest, err := migrate.InputDigest(m.root)
	if err != nil {
		m.notice = err.Error()
		return
	}
	report, err := migrate.Report(m.options())
	if err != nil {
		m.notice = err.Error()
		return
	}
	after, err := migrate.InputDigest(m.root)
	if err != nil {
		m.notice = err.Error()
		return
	}
	if digest != after {
		m.notice = "Inventory changed while building the report; regenerate it"
		return
	}
	m.reportDigest = digest
	m.report, m.reportScroll, m.mode, m.notice = report, 0, "report", ""
}

// applyPlan writes the validated inventory edits, backing up every original.
// The loaded inventory is reread afterwards: the plan's "before" values no
// longer describe it, so the table cannot be applied twice.
func (m *migrationTable) applyPlan() {
	if m.reportDigest == "" {
		m.notice = "Generate and review the report before applying"
		return
	}
	flags := m.flags()
	flags["expected-inputs"] = m.reportDigest
	flags["apply"], flags["yes"] = "true", "true"
	cfg := config.Config{}
	cfg.Conf.Root, cfg.Conf.Secrets = m.root, m.secrets
	var out bytes.Buffer
	err := rcli.Migrate(nil, &out, []string{"node"}, flags, settings(cfg))
	result := strings.TrimSpace(out.String())
	// The apply output starts with the report already on screen; keep what
	// follows it.
	for _, marker := range []string{"Secret copies to create", "Local inventory files to replace", "No local inventory edits"} {
		if i := strings.Index(result, marker); i >= 0 {
			result = result[i:]
			break
		}
	}
	if err != nil {
		m.notice = "Apply failed: " + err.Error()
		result += "\n\nApply failed: " + err.Error()
	} else {
		m.notice = "Applied; exact originals are listed at the end of the report"
		if l, loadErr := engine.Load(m.root); loadErr == nil {
			m.l = l
			m.nodes = usableNodes(l)
		}
		// The table's "before" values describe the replaced inventory.
		m.selectedNode, m.rows, m.reportDigest = "", nil, ""
		m.dirty = false
	}
	m.report = append(m.report, []byte("\n## Apply result\n\n```text\n"+result+"\n```\n")...)
	m.reportScroll = len(m.report)
}

var hostRowHints = map[string]string{
	"host-target": "Target format: interface/address. This switches the endpoint; it does not edit either IP.",
	"host-ip":     "This edits the interface IP. All references, DNS and reservations follow it.",
}

// options is the table's typed migration plan, shared by preview and apply.
func (m *migrationTable) options() migrate.Options {
	o := migrate.Options{Root: m.root, Secrets: m.secrets, Scenario: m.scenario, Node: migrate.Rename{From: m.selectedNode, To: m.selectedNode}}
	for _, row := range m.rows {
		switch row.kind {
		case "host-ip", "host-mac", "host-endpoint", "host-target":
			if row.after != row.before {
				o.Hosts = append(o.Hosts, hostChangeFromRow(row))
			}
		case "node":
			o.Node.To = row.after
		case "network":
			if row.after != row.before {
				o.Networks = append(o.Networks, migrate.Rename{From: row.network, To: row.after})
			}
		case "instance":
			if row.after != row.before {
				o.Instances = append(o.Instances, migrate.Rename{From: row.before, To: row.after})
			}
		case "route":
			if row.after != row.before {
				change := migrate.Rename{From: row.before, To: row.after}
				change.To = change.Target()
				o.Routes = append(o.Routes, change)
			}
		case "published":
			if row.after != row.before {
				o.Published = append(o.Published, migrate.PublishedChange{Instance: row.instance, Port: row.port, To: row.after})
			}
		}
	}
	sort.Slice(o.Networks, func(i, j int) bool { return o.Networks[i].From < o.Networks[j].From })
	return o
}

func (m *migrationTable) flags() map[string]string {
	o := m.options()
	flags := map[string]string{"node": "from=" + o.Node.From + ",to=" + o.Node.To, "scenario": o.Scenario}
	var networks, instances, routes, published []string
	for _, c := range o.Networks {
		networks = append(networks, "from="+c.From+",to="+c.To)
	}
	for _, c := range o.Instances {
		instances = append(instances, "from="+c.From+",to="+c.To)
	}
	for _, c := range o.Routes {
		routes = append(routes, "from="+c.From+",to="+c.To)
	}
	for _, c := range o.Published {
		published = append(published, "instance="+c.Instance+",port="+c.Port+",to="+c.To)
	}
	for key, value := range map[string][]string{"network": networks, "instance": instances, "route": routes, "published": published} {
		data, _ := json.Marshal(value)
		flags[key] = string(data)
	}
	if len(o.Hosts) != 0 {
		data, _ := json.Marshal(o.Hosts)
		flags["host-edit"] = string(data)
	}
	return flags
}

func (m *migrationTable) save(path string) {
	m.mode = "report"
	if path == "" {
		return
	}
	if err := publish.Create(path, m.report, 0o600, 0o700); err != nil {
		m.notice = fmt.Sprintf("saving report: %v", err)
		return
	}
	m.notice = "Report saved: " + path
}

func (m *migrationTable) view(width, height int) string {
	if len(m.nodes) == 0 {
		return "No valid node is available for migration."
	}
	left, right := migrationColumns(width)
	contentHeight := max(1, height-2)
	m.list.SetSize(left-4, contentHeight)
	title := "MIGRATION PLANS"
	if m.mode == "scenario" {
		title = "SELECT SCENARIO"
	}
	if m.mode == "nodes" {
		title = "SELECT NODE"
	}
	if !m.listMode() {
		title = "MIGRATION TABLE"
	}
	leftBox := fieldset.ViewFocused(title, text.Fit(m.list.View(true, titleStyle, mutedStyle), contentHeight, left-4), left, true)
	body, detailTitle := "Choose New migration or Open migration file.\n\nRecent plans: "+m.planDir, "MIGRATION"
	if m.mode == "scenario" {
		body = "What kind of move is this?\n\nRelocate: the same machine moves to a new place. Its disks, Docker volumes and bind paths come along; the report backs data up but imports nothing.\n\nReplace: the node moves onto a new machine that starts empty. The report archives each container mount and imports it on the new machine.\n\nThe inventory cannot tell these apart; the choice only shapes the report's procedure."
	}
	if m.mode == "nodes" {
		body = "Choose a source node with ↑↓ and Enter."
	}
	if !m.listMode() && len(m.rows) > 0 {
		index := m.selectedRow()
		if index < 0 {
			index = 0
		}
		row := m.rows[index]
		body = "Before:\n    " + row.before + "\nAfter:\n    " + row.after + "\nSource:\n    " + row.source + "\n\nScenario: " + m.scenario + "\n\nEnter edits. s saves the plan; r builds the report."
		if hint := hostRowHints[row.kind]; hint != "" {
			body += "\n\n" + hint
		}
		if row.kind == "secret" {
			body = "Before:\n    " + row.before + "\nAfter:\n    " + row.after + "\n\n" + row.source + "\n\nSecret paths are derived and read-only."
		}
		detailTitle = row.label
	}
	if m.editing() {
		body = m.form.ViewFocusedWidth([]string{"value"}, true, right-4) + "\n\nEnter applies; Esc cancels editing."
		detailTitle = "EDIT TARGET"
		if m.mode == "plan-name" {
			detailTitle = "SAVE MIGRATION PLAN"
		}
	} else if m.mode == "report" {
		body = string(m.report)
		detailTitle = "UPGRADE REPORT"
	}
	lines := text.Hanging(body, right-4)
	scroll := 0
	if m.mode == "report" {
		m.reportScroll = min(m.reportScroll, max(0, len(lines)-contentHeight))
		scroll = m.reportScroll
	}
	visible := lines[scroll:min(len(lines), scroll+contentHeight)]
	rightBox := fieldset.View(detailTitle, text.Fit(strings.Join(visible, "\n"), contentHeight, right-4), right)
	page := lipgloss.JoinHorizontal(lipgloss.Top, leftBox, " ", rightBox)
	if m.picking != "" {
		return overlay.Place(page, m.pickerView(width), width, height)
	}
	return page
}

func (m *migrationTable) pickerView(width int) string {
	w := max(24, min(90, width-4))
	title := "MIGRATION · OPEN"
	if m.picking != "open" {
		title = "MIGRATION · SAVE DIRECTORY"
	}
	body := title + "\n" + m.picker.SelectedPath() + "\n\n" + m.picker.View() + "\n" + m.picker.Hint()
	return fieldset.View(title, body, w)
}

func migrationColumns(width int) (left, right int) {
	available := max(3, width-1)
	left = min(90, available/3)
	return left, available - left
}

func (m *migrationTable) status() tui.Status {
	center := m.planName
	if center == "" {
		center = m.selectedNode
	}
	if m.scenario != "" && !m.listMode() {
		center += " · " + m.scenario
	}
	if m.dirty {
		center += " * unsaved"
	}
	if m.notice != "" {
		center = m.notice
	}
	right := "↑↓/Click Select  Enter Open  [/] Tabs"
	switch m.mode {
	case "table":
		right = "↑↓/Click Move  Enter Edit  s Save  r Report  Esc Plans"
	case "report":
		right = "↑↓ Scroll  c/y Copy  a Apply  s Save Plan  p Export Report  Esc Table"
	case "confirm-apply":
		right = "y Apply  any other key Cancel"
	case "save":
		right = "Enter Export  Esc Cancel"
	case "plan-name":
		right = "Enter Save Plan  Esc Cancel"
	}
	if m.editing() && m.mode != "save" {
		right = "Enter Apply  Esc Cancel"
	}
	if m.picking != "" {
		right = m.picker.Hint()
	}
	return tui.Status{Left: "MIGRATE", Center: center, Right: right}
}
