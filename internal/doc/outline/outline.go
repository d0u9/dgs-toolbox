// Package outline is a doc tree's Outlines and the rules they use. An
// Outline is a tree of PDFs made by its rules and its Snapshots: each rule
// draws folders and says what each takes, and each Snapshot is a fixed
// subtree put in as a folder at a path the Outline gives it. Together they are the tree, browsed and, into a folder chosen
// then, exported. Rules and Snapshots are kept apart from the Outlines,
// under rules/ and snapshots/, so several Outlines use one. The rules are
// in docs/apps/doc/index.md.
package outline

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"dgs-toolbox/internal/doc/snapshot"
	"dgs-toolbox/internal/doc/tree"
	"dgs-toolbox/internal/doc/view"

	"gopkg.in/yaml.v3"
)

// Dir is the folder under a tree's root that holds one file per Outline,
// and RulesDir the one that holds one file per rule.
const (
	Dir      = "outlines"
	RulesDir = "rules"
)

// Outline is one file under outlines/.
type Outline struct {
	Name string `yaml:"name" json:"name"`
	// About says what it is for: "read on the phone".
	About string `yaml:"about,omitempty" json:"about,omitempty"`
	// Folder is where it is exported unless another is chosen then. A
	// leading ~ is the home directory of the machine exporting. Empty asks
	// every time.
	Folder   string        `yaml:"folder,omitempty" json:"folder,omitempty"`
	Defaults view.Defaults `yaml:"defaults,omitempty" json:"defaults,omitempty"`
	// Mount puts rules and Snapshots in the tree, in order.
	Mount []Assembly          `yaml:"mount" json:"mount"`
	Pins  map[string]view.Pin `yaml:"pins,omitempty" json:"pins,omitempty"`
	// Rules are those Mount names, read from rules/, each once.
	Rules []view.View `yaml:"-" json:"rules"`
}

// Assembly puts one rule or one Snapshot in an Outline's tree, in the
// folder At, under the name As. A Snapshot without As has its own name.
type Assembly struct {
	Rule     string `yaml:"rule,omitempty" json:"rule,omitempty"`
	Snapshot string `yaml:"snapshot,omitempty" json:"snapshot,omitempty"`
	At       string `yaml:"at,omitempty" json:"at,omitempty"`
	As       string `yaml:"as,omitempty" json:"as,omitempty"`
}

var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// Validate reports the first thing wrong with o.
func (o Outline) Validate() error {
	if !namePattern.MatchString(o.Name) {
		return fmt.Errorf("outline %q: use lowercase letters, digits, _ and -", o.Name)
	}
	if o.Folder != "" && !strings.HasPrefix(o.Folder, "~") && !filepath.IsAbs(o.Folder) {
		return fmt.Errorf("outline %s: the folder %q is neither absolute nor under ~", o.Name, o.Folder)
	}
	if o.Mount == nil {
		return fmt.Errorf("outline %s needs mount", o.Name)
	}
	if err := o.Defaults.Validate(); err != nil {
		return err
	}
	for _, m := range o.Mount {
		if err := m.validate(); err != nil {
			return err
		}
	}
	for folder, pin := range o.Pins {
		if !tree.Inside(folder) {
			return fmt.Errorf("pin path is not inside the Outline")
		}
		used := map[int]bool{}
		for _, n := range pin.Numbers {
			if n < 1 || used[n] {
				return fmt.Errorf("pinned numbers must be positive and unique")
			}
			used[n] = true
		}
	}
	for _, r := range o.Rules {
		if err := r.Validate(); err != nil {
			return err
		}
	}
	return nil
}

func (m Assembly) validate() error {
	if (m.Rule == "") == (m.Snapshot == "") {
		return fmt.Errorf("mount needs one rule or snapshot")
	}
	if !namePattern.MatchString(cmp.Or(m.Rule, m.Snapshot)) {
		return fmt.Errorf("invalid mount name")
	}
	if m.At != "" && !tree.Inside(m.At) {
		return fmt.Errorf("mount path is not inside the Outline")
	}
	if m.As != "" && (!tree.Inside(m.As) || strings.Contains(m.As, "/")) {
		return fmt.Errorf("mount as must be one folder name")
	}
	return nil
}

// WithRules is o with the rules its Mount names, found in rules.
func (o Outline) WithRules(rules map[string]view.View) (Outline, error) {
	o.Rules = []view.View{}
	seen := map[string]bool{}
	for _, m := range o.Mount {
		if m.Rule == "" || seen[m.Rule] {
			continue
		}
		r, ok := rules[m.Rule]
		if !ok {
			return o, fmt.Errorf("outline %s: no rule named %s in %s/", o.Name, m.Rule, RulesDir)
		}
		o.Rules = append(o.Rules, r)
		seen[m.Rule] = true
	}
	return o, nil
}

// LoadRules reads every rules/*.yaml under root, by name. A file whose name
// is not its rule's name is refused.
func LoadRules(st *tree.Store) (map[string]view.View, error) {
	rules, err := tree.ListDefinitions(st, ruleKind())
	if err != nil {
		return nil, err
	}
	out := map[string]view.View{}
	for _, r := range rules {
		out[r.Name] = r
	}
	return out, nil
}

func ruleKind() tree.DefinitionKind[view.View] {
	return tree.DefinitionKind[view.View]{Dir: RulesDir, Name: func(r view.View) string { return r.Name },
		Validate: func(_ *tree.Store, r view.View) error { return r.Validate() }}
}

// ReadRule reads one rule file: it must parse, be a valid rule, and be named
// for its rule.
func ReadRule(st *tree.Store, path string) (view.View, error) {
	return tree.ReadDefinitionFile(st, ruleKind(), path)
}

// Rules is every rule under root, sorted by name, and the Outlines using
// each.
func Rules(st *tree.Store) ([]view.View, map[string][]string, error) {
	rules, err := tree.ListDefinitions(st, ruleKind())
	if err != nil {
		return nil, nil, err
	}
	outlines, err := Load(st)
	if err != nil {
		return nil, nil, err
	}
	used := map[string][]string{}
	for _, o := range outlines {
		for _, r := range o.Rules {
			used[r.Name] = append(used[r.Name], o.Name)
		}
	}
	return rules, used, nil
}

// Load reads every outlines/*.yaml under root, sorted by name, each with its
// rules. A file whose name is not its Outline's name is refused.
func Load(st *tree.Store) ([]Outline, error) {
	rules, err := LoadRules(st)
	if err != nil {
		return nil, err
	}
	return tree.ListDefinitions(st, outlineKind(rules))
}

// ReadFile reads one Outline file, its rules named from rules: it must
// parse, name only rules there, be valid, and be named for its Outline.
func ReadFile(st *tree.Store, path string, rules map[string]view.View) (Outline, error) {
	return tree.ReadDefinitionFile(st, outlineKind(rules), path)
}

func outlineKind(rules map[string]view.View) tree.DefinitionKind[Outline] {
	return tree.DefinitionKind[Outline]{Dir: Dir, Name: func(o Outline) string { return o.Name }, Decode: func(_ *tree.Store, data []byte) (Outline, error) {
		var o Outline
		d := yaml.NewDecoder(strings.NewReader(string(data)))
		d.KnownFields(true)
		if err := d.Decode(&o); err != nil {
			return Outline{}, err
		}
		o, err := o.WithRules(rules)
		if err != nil {
			return Outline{}, err
		}
		return o, o.Validate()
	}}
}

// Save writes o to outlines/<name>.yaml, once it is valid and the tree has
// every rule it names. Previous, when it names another Outline, is moved to
// the trash after.
func Save(st *tree.Store, previous string, o Outline, now time.Time) error {
	rules, err := LoadRules(st)
	if err != nil {
		return err
	}
	if o, err = o.WithRules(rules); err != nil {
		return err
	}
	if err := o.Validate(); err != nil {
		return err
	}
	return tree.SaveDefinition(st, tree.DefinitionKind[Outline]{Dir: Dir, Name: func(o Outline) string { return o.Name }}, previous, o, now)
}

// Fresh refuses any of names a rule under root already has: a rule made new
// in one Outline must not replace another Outline's.
func Fresh(st *tree.Store, names []string) error {
	for _, n := range names {
		exists, err := st.DefinitionExists(RulesDir, n)
		if err != nil {
			return err
		}
		if exists {
			return fmt.Errorf("a rule is named %s already: add it as it is, or choose another name", n)
		}
	}
	return nil
}

// SaveRule writes r to rules/<name>.yaml, replacing the rule of that name:
// every Outline using it sees the change. With previous empty r is new and
// must not replace a rule; with previous another name, that rule is
// renamed first, in every Outline naming it.
func SaveRule(st *tree.Store, previous string, r view.View, now time.Time) error {
	if err := r.Validate(); err != nil {
		return err
	}
	switch {
	case previous == "":
		if err := Fresh(st, []string{r.Name}); err != nil {
			return err
		}
	case previous != r.Name:
		if err := RenameRule(st, previous, r.Name, now); err != nil {
			return err
		}
	}
	if previous != "" {
		previous = r.Name
	}
	return tree.SaveDefinition(st, ruleKind(), previous, r, now)
}

// RenameRule renames the rule from to to, in its file and in every Outline
// naming it.
func RenameRule(st *tree.Store, from string, to string, now time.Time) error {
	if from == to {
		return nil
	}
	if err := view.CheckName(to); err != nil {
		return err
	}
	if err := Fresh(st, []string{to}); err != nil {
		return err
	}
	rules, err := LoadRules(st)
	if err != nil {
		return err
	}
	r, ok := rules[from]
	if !ok {
		return fmt.Errorf("no rule named %s", from)
	}
	outlines, err := Load(st)
	if err != nil {
		return err
	}
	r.Name = to
	if err := tree.SaveDefinition(st, ruleKind(), "", r, now); err != nil {
		return err
	}
	for _, o := range outlines {
		uses := false
		for i := range o.Mount {
			if o.Mount[i].Rule == from {
				o.Mount[i].Rule = to
				uses = true
			}
		}
		if uses {
			if err := Save(st, o.Name, o, now); err != nil {
				return err
			}
		}
	}
	_, err = TrashRule(st, from, now)
	return err
}

// TrashRule moves a rule no Outline uses into the tree's trash.
func TrashRule(st *tree.Store, name string, now time.Time) (string, error) {
	if err := view.CheckName(name); err != nil {
		return "", err
	}
	_, used, err := Rules(st)
	if err != nil {
		return "", err
	}
	if len(used[name]) > 0 {
		return "", fmt.Errorf("the rule %s is used by %s", name, strings.Join(used[name], ", "))
	}
	exists, err := st.DefinitionExists(RulesDir, name)
	if err != nil {
		return "", err
	}
	if !exists {
		return "", fmt.Errorf("no rule named %s", name)
	}
	return st.TrashDefinition(RulesDir, name, now)
}

// Trash moves an Outline's file into the tree's trash and answers where it
// went. One that is not there is not an error and answers an empty path.
func Trash(st *tree.Store, name string, now time.Time) (string, error) {
	if !namePattern.MatchString(name) {
		return "", fmt.Errorf("outline %q: not an outline name", name)
	}
	exists, err := st.DefinitionExists(Dir, name)
	if err != nil {
		return "", err
	}
	if !exists {
		return "", nil
	}
	return st.TrashDefinition(Dir, name, now)
}

// Node is one folder: its name, the PDFs directly in it, and its folders.
type Node struct {
	Name string `json:"name"`
	// Snapshot is set on a Snapshot's folder: the Snapshot's name.
	Snapshot string `json:"snapshot,omitempty"`
	// Path is the folder's segments joined by /.
	Path string `json:"path"`
	// Count is every PDF in the folder and beneath it.
	Count int `json:"count"`
	// Files are the PDFs directly in the folder, each with its whole path.
	Files    []view.File `json:"files"`
	Children []*Node     `json:"children"`
}

// Grouping is an Outline's rules and Snapshots planned together, and the
// tree of the PDFs with a path of their own. What the tree lacks is in the
// plans' Missing and Clashes, in Clashes between rules and Snapshots, and
// in Lost, the Snapshots' files the tree no longer has, each at its path
// in the Outline.
type Grouping struct {
	view.Combined
	Lost     []snapshot.Lost `json:"lost"`
	Root     *Node           `json:"root"`
	Unplaced []string        `json:"unplaced,omitempty"`
}

// Complete reports whether nothing stops the tree being exported.
func (g Grouping) Complete() bool { return g.Combined.Complete() && len(g.Lost) == 0 }

// Group plans o's rules and Snapshots, found in snapshots, in the order of
// Mount, and puts every placed PDF in its folder. An Item belongs to the
// first folder that takes it; a Snapshot is fixed and always whole.
func Group(o Outline, snapshots []snapshot.Snapshot, items []tree.Item, names view.Types, now time.Time) (Grouping, error) {
	out := Grouping{Combined: view.Combined{Plans: map[string]view.Plan{}, Files: []view.File{}, Clashes: []view.Clash{}}, Lost: []snapshot.Lost{}}
	if err := o.Validate(); err != nil {
		return out, err
	}
	rules := map[string]view.View{}
	for _, r := range o.Rules {
		rules[r.Name] = r
	}
	fixed := map[string]snapshot.Snapshot{}
	for _, s := range snapshots {
		fixed[s.Name] = s
	}
	assigned := map[string]bool{}
	folderNumbers := map[string]map[int]string{}
	plans := map[string]view.Plan{}
	var folders []string
	of := map[string]string{} // the Snapshot each of its folders is
	for index, m := range o.Mount {
		name := fmt.Sprintf("%02d-%s", index+1, cmp.Or(m.Rule, m.Snapshot))
		if m.Rule != "" {
			r, ok := rules[m.Rule]
			if !ok {
				return out, fmt.Errorf("no rule named %s", m.Rule)
			}
			built, err := view.BuildFolders(r.Folders, items, names, r.Defaults.Inherit(o.Defaults), o.Pins, path.Join(m.At, m.As), assigned, folderNumbers, now)
			if err != nil {
				return out, err
			}
			plans[name] = built.Plan
			folders = append(folders, built.Folders...)
			continue
		}
		s, ok := fixed[m.Snapshot]
		if !ok {
			return out, fmt.Errorf("no Snapshot named %s", m.Snapshot)
		}
		folder := path.Join(m.At, cmp.Or(m.As, s.Name))
		plan, lost := mounted(s, folder, items)
		for _, f := range plan.Files {
			assigned[f.Item] = true
		}
		plans[name] = plan
		folders, of[folder] = append(folders, folder), s.Name
		out.Lost = append(out.Lost, lost...)
	}
	for _, folder := range folders {
		for _, p := range plans {
			for _, f := range p.Files {
				if strings.EqualFold(folder, f.Path) {
					return out, fmt.Errorf("folder %s conflicts with a file", folder)
				}
			}
		}
	}
	out.Combined = view.Combine(plans)
	out.Root = Nest(out.Files)
	for _, folder := range folders {
		// Empty folders must remain valid pin and drop targets.
		out.Root.add(folder)
	}
	out.Root.sort()
	for folder, name := range of {
		if n := find(out.Root, folder); n != nil {
			n.Snapshot = name
		}
	}
	for _, item := range items {
		if !assigned[item.ID] {
			out.Unplaced = append(out.Unplaced, item.ID)
		}
	}
	for folder := range o.Pins {
		if find(out.Root, folder) == nil {
			return out, fmt.Errorf("pin names a folder the rules do not make: %s", folder)
		}
	}
	return out, nil
}

// mounted is s's files as items have them now, each under folder, and those
// the tree has lost. A Snapshot is fixed by hand and always whole: an Item
// placed earlier still appears here, so an export may hold it twice.
func mounted(s snapshot.Snapshot, folder string, items []tree.Item) (view.Plan, []snapshot.Lost) {
	plan := view.Plan{Files: []view.File{}, Missing: []view.Missing{}, Clashes: []view.Clash{}}
	resolved := snapshot.Resolve(s, items)
	for _, f := range resolved.Files {
		f.Path, f.Node = path.Join(folder, f.Path), folder
		plan.Files = append(plan.Files, f)
	}
	for i := range resolved.Lost {
		resolved.Lost[i].Path = path.Join(folder, resolved.Lost[i].Path)
	}
	return plan, resolved.Lost
}

// add makes the folder at p under n where it is missing.
func (n *Node) add(p string) {
	prefix := ""
	for _, name := range strings.Split(p, "/") {
		if name == "" || name == "." {
			continue
		}
		prefix = path.Join(prefix, name)
		at := slices.IndexFunc(n.Children, func(c *Node) bool { return c.Name == name })
		if at < 0 {
			n.Children = append(n.Children, &Node{Name: name, Path: prefix, Files: []view.File{}, Children: []*Node{}})
			at = len(n.Children) - 1
		}
		n = n.Children[at]
	}
}

// sort puts every folder's folders in the order of their names.
func (n *Node) sort() {
	sort.Slice(n.Children, func(i, j int) bool { return n.Children[i].Name < n.Children[j].Name })
	for _, c := range n.Children {
		c.sort()
	}
}

// Explain is where o places each PDF of the Item id, or why it does not.
func Explain(o Outline, snapshots []snapshot.Snapshot, items []tree.Item, names view.Types, id string, now time.Time) ([]view.Explanation, error) {
	g, err := Group(o, snapshots, items, names, now)
	if err != nil {
		return nil, err
	}
	var out []view.Explanation
	for _, f := range g.Files {
		if f.Item == id {
			out = append(out, view.Explanation{Rule: f.View, Item: id, Digest: f.Digest, Revision: f.Revision, Result: view.Placed, Path: f.Path})
		}
	}
	clashing := func(clashes []view.Clash) {
		for _, c := range clashes {
			for _, f := range c.Files {
				if f.Item == id {
					out = append(out, view.Explanation{Rule: f.View, Item: id, Digest: f.Digest, Revision: f.Revision, Result: view.Clashing, Path: c.Path, Clash: c.Files})
				}
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(g.Plans)) {
		for _, m := range g.Plans[name].Missing {
			if m.Item == id {
				out = append(out, view.Explanation{Rule: name, Item: id, Digest: m.Digest, Revision: m.Revision, Result: view.Lacking, Lacking: m.Keys})
			}
		}
		clashing(g.Plans[name].Clashes)
	}
	clashing(g.Clashes)
	if len(out) == 0 {
		out = append(out, view.Explanation{Item: id, Result: view.NotSelected})
	}
	return out, nil
}

// find is the folder at p under n, or nil.
func find(n *Node, p string) *Node {
	for _, c := range n.Children {
		if strings.EqualFold(c.Path, p) {
			return c
		}
		if strings.HasPrefix(strings.ToLower(p), strings.ToLower(c.Path)+"/") {
			return find(c, p)
		}
	}
	return nil
}

// SnapshotUsers is the Outlines using each Snapshot, by its name.
func SnapshotUsers(outlines []Outline) map[string][]string {
	used := map[string][]string{}
	for _, o := range outlines {
		for _, m := range o.Mount {
			if m.Snapshot != "" {
				used[m.Snapshot] = append(used[m.Snapshot], o.Name)
			}
		}
	}
	return used
}

// RenameSnapshot renames the Snapshot from to to, in its file and in
// every Outline putting it in its tree.
func RenameSnapshot(st *tree.Store, from string, to string, now time.Time) error {
	outlines, err := Load(st)
	if err != nil {
		return err
	}
	list, err := snapshot.Load(st)
	if err != nil {
		return err
	}
	var s *snapshot.Snapshot
	for i := range list {
		if list[i].Name == from {
			s = &list[i]
		}
	}
	if s == nil {
		return fmt.Errorf("no Snapshot named %s", from)
	}
	s.Name = to
	if err := snapshot.Save(st, from, *s, false, now); err != nil {
		return err
	}
	for _, o := range outlines {
		uses := false
		for i := range o.Mount {
			if o.Mount[i].Snapshot == from {
				o.Mount[i].Snapshot = to
				uses = true
			}
		}
		if uses {
			if err := Save(st, o.Name, o, now); err != nil {
				return err
			}
		}
	}
	return nil
}

// Nest puts files, each at a path of its own, into folders.
func Nest(files []view.File) *Node {
	root := &Node{Files: []view.File{}, Children: []*Node{}}
	for _, f := range files {
		segments := strings.Split(f.Path, "/")
		node := root
		node.Count++
		for i, s := range segments[:len(segments)-1] {
			node = child(node, s, strings.Join(segments[:i+1], "/"))
			node.Count++
		}
		node.Files = append(node.Files, f)
	}
	tidy(root)
	return root
}

func child(n *Node, name, path string) *Node {
	for _, c := range n.Children {
		if strings.EqualFold(c.Name, name) {
			return c
		}
	}
	c := &Node{Name: name, Path: path, Files: []view.File{}, Children: []*Node{}}
	n.Children = append(n.Children, c)
	return c
}

func tidy(n *Node) {
	sort.Slice(n.Children, func(i, j int) bool { return n.Children[i].Name < n.Children[j].Name })
	sort.Slice(n.Files, func(i, j int) bool { return n.Files[i].Path < n.Files[j].Path })
	for _, c := range n.Children {
		tidy(c)
	}
}
