package view

import (
	"dgs-toolbox/internal/doc/country"
	"dgs-toolbox/internal/doc/dates"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"dgs-toolbox/internal/doc/tree"
)

// DateField is the field year and month are derived from, from its start
// when it is a span.
const DateField = "date"

// File is one PDF placed.
type File struct {
	Number     int    `json:"number,omitempty"`
	NumberName string `json:"numberName,omitempty"`
	Path       string `json:"path"`
	Item       string `json:"item"`
	Digest     string `json:"digest"`
	// Revision counts from 1, in the order the Item's revisions were added.
	Revision int `json:"revision"`
	// View is the rule or Snapshot that placed the file, set when combined;
	// an export sets the Outline or Case instead.
	View string `json:"view,omitempty"`
	// Node is the folder that placed it.
	Node string `json:"node,omitempty"`
}

// Missing is a selected PDF the layout cannot name, and the keys it lacks.
type Missing struct {
	Item     string   `json:"item"`
	Digest   string   `json:"digest"`
	Revision int      `json:"revision"`
	Keys     []string `json:"keys"`
	// Fields are the Item fields that, filled in, supply Keys.
	Fields []string `json:"fields"`
}

// Clash is a path more than one PDF would land on.
type Clash struct {
	Path  string `json:"path"`
	Files []File `json:"files"`
}

// Plan is where a rule puts every PDF it selects. It is complete — an export
// may write it — only when Missing and Clashes are both empty.
type Plan struct {
	Files   []File    `json:"files"`
	Missing []Missing `json:"missing"`
	Clashes []Clash   `json:"clashes"`
}

// Complete reports whether nothing stops the plan being written.
func (p Plan) Complete() bool { return len(p.Missing) == 0 && len(p.Clashes) == 0 }

// TagsKey is the key a condition reads a revision's tags from: the Item's
// and the revision's own.
const TagsKey = "tags"

// StatusKey is the key a condition reads where an Item stands from, rather
// than a field: Status names the values.
const StatusKey = "status"

// Status is what item is besides its fields: `superseded` when a later
// Item replaces it, `retired` when it is no longer used, as a superseded
// Item also is.
func Status(item tree.Item) []string {
	var out []string
	if item.SupersededBy != "" {
		out = append(out, "superseded")
	}
	if item.Retired || item.SupersededBy != "" {
		out = append(out, "retired")
	}
	return out
}

// env is what a condition asks of one revision: its keys as a layout has
// them, its tags and the Item's Status.
type env struct {
	keys  map[string]string
	tags  []string
	item  tree.Item
	types Types
}

func (e env) Values(key string) []string {
	switch key {
	case TagsKey:
		return e.tags
	case StatusKey:
		return Status(e.item)
	}
	v := e.keys[key]
	if v == "" {
		return nil
	}
	if f, ok := e.field(key); ok && f.Multiple {
		return strings.Split(v, tree.MultipleSeparator)
	}
	return []string{v}
}

// Is holds for a value equal to want, as sameValue compares; for a type
// below want; and for a value in the group want of its field.
func (e env) Is(key, value, want string) bool {
	if key == TagsKey {
		return strings.EqualFold(value, want)
	}
	if sameValue(value, want) {
		return true
	}
	if isType(key) {
		return e.types.Is(value, want)
	}
	if f, ok := e.field(key); ok {
		group, _ := f.Group(want)
		for _, v := range group {
			if sameValue(v, value) {
				return true
			}
		}
	}
	return false
}

// field is the Template field key reads: an own field of this type, or
// about.category a field of the linked Item's.
func (e env) field(key string) (tree.Field, bool) {
	typ := e.keys["type"]
	if i := strings.LastIndex(key, "."); i >= 0 {
		typ, key = e.keys[key[:i]+".type"], key[i+1:]
	}
	return e.types.Field(typ, key)
}

var isoDate = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})`)

// KeysOf is every key a layout can use for one revision of item, counting
// from 1: its fields as that revision has them, `id`, `type`, `kind`,
// `revision`, `ext`, and `year`, `month` and `date` when DateField holds a
// date.
func KeysOf(item tree.Item, revision int) map[string]string {
	keys := map[string]string{}
	fields := item.Fields
	if revision >= 1 && revision <= len(item.Revisions) {
		fields = item.FieldsAt(item.Revisions[revision-1].Ref())
	}
	for k, v := range fields {
		if v != "" {
			keys[k] = v
		}
	}
	keys["id"] = item.ID
	keys["type"] = item.Type
	if revision >= 1 && revision <= len(item.Revisions) && item.Revisions[revision-1].Type != "" {
		keys["type"] = item.Revisions[revision-1].Type
	}
	keys["kind"] = string(item.Kind)
	keys["revision"] = strconv.Itoa(revision)
	if revision >= 1 && revision <= len(item.Revisions) {
		// The paper's number: a correction keeps its revision's.
		keys["revision"] = strconv.Itoa(item.RevisionNumber(item.Revisions[revision-1].Ref()))
	}
	keys["ext"] = "pdf"
	if revision >= 1 && revision <= len(item.Revisions) && item.Revisions[revision-1].Path != "" {
		keys["ext"] = strings.TrimPrefix(path.Ext(item.Revisions[revision-1].Path), ".")
	}
	for k, v := range fields {
		if start, end, ok := tree.SplitSpan(v); ok {
			if start != "" {
				keys[k+".start"] = start
			}
			if end != "" {
				keys[k+".end"] = end
			}
		}
	}
	// year and month are the date's start's, or its end's when the span
	// is open at the start.
	if m := isoDate.FindStringSubmatch(strings.TrimPrefix(fields[DateField], tree.SpanSeparator)); m != nil {
		keys["year"], keys["month"] = m[1], m[2]
	}
	return keys
}

// FollowAt adds, for each key whose value links to another Item — an Item ID,
// or <item-id>@<revision> — that Item's keys under the key's name:
// original.level is the level of the revision original names, and an Item
// ID alone stands for its current revision. A link to an Item not in items
// adds nothing, so a layout using it finds the key missing. Of several IDs,
// at is followed when it is one of them, else the first: inside a folder made
// per anchor, a ticket about two trips takes about.* from the trip whose
// folder it is in.
func FollowAt(keys map[string]string, items map[string]tree.Item, at string) {
	for key, value := range maps.Clone(keys) {
		id, ref, ok := tree.SplitRevisionLink(value)
		if !ok {
			id, ref = value, ""
			// Of several linked Items, the first lends its keys.
			if ids := tree.ItemLinks(value); len(ids) > 1 {
				id = ids[0]
				if slices.Contains(ids, at) {
					id = at
				}
			}
		}
		linked, found := items[id]
		if !found {
			continue
		}
		if ref == "" {
			ref = linked.Current()
		}
		for i, rev := range linked.Revisions {
			if rev.Ref() != ref {
				continue
			}
			for k, v := range KeysOf(linked, i+1) {
				keys[key+"."+k] = v
			}
		}
	}
}

// FieldsFor is the Item fields that supply keys, in order and once each:
// year and month come from DateField, every other key is a field of
// its own name.
func FieldsFor(keys []string) []string {
	var fields []string
	seen := map[string]bool{}
	for _, k := range keys {
		if k == "year" || k == "month" {
			k = DateField
		}
		// original.level is filled by the field original.
		k, _, _ = strings.Cut(k, ".")
		if strings.HasPrefix(k, "type:") {
			// A type's name comes from its Template, not an Item field.
			continue
		}
		if !seen[k] {
			seen[k] = true
			fields = append(fields, k)
		}
	}
	return fields
}

// Clean makes one key's value safe as part of a file name: /, \, control
// characters and the characters Windows forbids become _, and leading and
// trailing dots and spaces are trimmed, so a value never adds a folder or
// escapes the Target. A value with nothing left is _.
func Clean(value string) string {
	var b strings.Builder
	for _, r := range value {
		switch {
		case r < 0x20 || r == 0x7f:
			b.WriteByte('_')
		case strings.ContainsRune(`/\:*?"<>|`, r):
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Trim(b.String(), ". ")
	if out == "" {
		return "_"
	}
	return out
}

// Types is what a plan needs of the Templates: each type's names by
// language, its lineage and its fields.
type Types struct {
	byType map[string]tree.Template
}

// TypesOf collects the Types of templates.
func TypesOf(templates []tree.Template) Types {
	out := Types{byType: map[string]tree.Template{}}
	for _, t := range templates {
		out.byType[t.Type] = t
	}
	return out
}

// Names is typ's names by language.
func (t Types) Names(typ string) map[string]string { return t.byType[typ].Names }

// nameValues adds, for each select field of keys' type with names, its
// value in each language: keys["category:en"] = "rent".
func (t Types) nameValues(keys map[string]string) {
	for _, f := range t.byType[keys["type"]].Fields {
		v, ok := keys[f.Key]
		if !ok {
			continue
		}
		for lang := range f.Names {
			keys[f.Key+":"+lang] = f.ValueName(v, lang)
		}
	}
}

// Is reports whether typ is want or below it.
func (t Types) Is(typ, want string) bool {
	tpl, ok := t.byType[typ]
	return ok && tpl.Is(want)
}

// Field is typ's field key.
func (t Types) Field(typ, key string) (tree.Field, bool) {
	for _, f := range t.byType[typ].Fields {
		if f.Key == key {
			return f, true
		}
	}
	return tree.Field{}, false
}

// Build computes the plan of the rule v alone, as it stands at now.
func Build(v View, items []tree.Item, types Types, now time.Time) (Plan, error) {
	built, err := BuildFolders(v.Folders, items, types, v.Defaults, nil, "", map[string]bool{}, map[string]map[int]string{}, now)
	return built.Plan, err
}

// BuildNamed names HEAD of each Item by one layout, which numbers nothing:
// PDFs landing on one path are told apart by _01, _02. Items are taken in
// ID order, so the same state gives the same names.
func BuildNamed(layout string, items []tree.Item, types Types) (Plan, error) {
	parsed, err := ParseName(layout)
	if err != nil {
		return Plan{}, err
	}
	byID := make(map[string]tree.Item, len(items))
	for _, item := range items {
		byID[item.ID] = item
	}
	sorted := slices.Clone(items)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
	plan := Plan{Files: []File{}, Missing: []Missing{}, Clashes: []Clash{}}
	var placed []File
	landed := map[string]int{}
	for _, item := range sorted {
		n := slices.IndexFunc(item.Revisions, func(r tree.Revision) bool { return r.Ref() == item.Current() })
		if n < 0 || item.Revisions[n].Digest == "" {
			continue
		}
		digest := item.Revisions[n].Digest
		name, lacking := parsed.render(types.keysOf(item, n+1, byID, ""))
		if len(lacking) > 0 {
			plan.Missing = append(plan.Missing, Missing{Item: item.ID, Digest: digest, Revision: n + 1, Keys: lacking, Fields: FieldsFor(lacking)})
			continue
		}
		key := strings.ToLower(name)
		if landed[key] > 0 {
			name = numbered(name, landed[key])
		}
		landed[key]++
		placed = append(placed, File{Path: name, Item: item.ID, Digest: digest, Revision: n + 1})
	}
	plan.Files, plan.Clashes = separate(placed)
	sort.Slice(plan.Files, func(i, j int) bool { return plan.Files[i].Path < plan.Files[j].Path })
	return plan, nil
}

// keysOf is KeysOf with the links followed, a link naming anchor among
// others following it, and type and select values in each language.
func (t Types) keysOf(item tree.Item, revision int, items map[string]tree.Item, anchor string) map[string]string {
	keys := KeysOf(item, revision)
	FollowAt(keys, items, anchor)
	for key, typ := range maps.Clone(keys) {
		if isType(key) {
			for lang, name := range t.Names(typ) {
				keys[key+":"+lang] = name
			}
		}
	}
	t.nameValues(keys)
	return keys
}

// separate splits files into those with a path of their own and the
// clashes: paths more than one file wants, ignoring case, and a file where
// another needs a folder of the same name.
func separate(files []File) ([]File, []Clash) {
	groups := map[string][]int{}
	var order []string
	for i, f := range files {
		k := strings.ToLower(f.Path)
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], i)
	}
	ok := []File{}
	clashes := []Clash{}
	for _, k := range order {
		members := groups[k]
		// A file whose path is a folder above another file's clashes too.
		var under []int
		for _, other := range order {
			if strings.HasPrefix(other, k+"/") {
				under = append(under, groups[other]...)
			}
		}
		if len(members) == 1 && len(under) == 0 {
			ok = append(ok, files[members[0]])
			continue
		}
		clash := Clash{Path: files[members[0]].Path}
		for _, i := range append(members, under...) {
			clash.Files = append(clash.Files, files[i])
		}
		clashes = append(clashes, clash)
	}
	// A file under a clashing folder is only reported with it.
	blocked := map[string]bool{}
	for _, c := range clashes {
		for _, f := range c.Files {
			blocked[strings.ToLower(f.Path)] = true
		}
	}
	kept := ok[:0]
	for _, f := range ok {
		if !blocked[strings.ToLower(f.Path)] {
			kept = append(kept, f)
		}
	}
	return kept, clashes
}

// Combined is several parts, rules and Snapshots, planned into one tree.
type Combined struct {
	// Plans are each part's own plan, by its name, their files marked with it.
	Plans map[string]Plan `json:"plans"`
	// Files are every part's files that have a path of their own.
	Files []File `json:"files"`
	// Clashes are paths wanted by files of different parts.
	Clashes []Clash `json:"clashes"`
}

// Complete reports whether every part is complete and no two want one path.
func (c Combined) Complete() bool {
	for _, p := range c.Plans {
		if !p.Complete() {
			return false
		}
	}
	return len(c.Clashes) == 0
}

// Combine puts plans, by name, into one tree: their files are marked with
// the plan they are from and checked against each other.
func Combine(plans map[string]Plan) Combined {
	out := Combined{Plans: plans, Files: []File{}, Clashes: []Clash{}}
	var all []File
	for _, name := range slices.Sorted(maps.Keys(plans)) {
		p := plans[name]
		for i := range p.Files {
			p.Files[i].View = name
		}
		for i := range p.Clashes {
			for j := range p.Clashes[i].Files {
				p.Clashes[i].Files[j].View = name
			}
		}
		all = append(all, p.Files...)
	}
	out.Files, out.Clashes = separate(all)
	sort.Slice(out.Files, func(i, j int) bool { return out.Files[i].Path < out.Files[j].Path })
	return out
}

// render fills the layout from keys. It returns the keys it lacked.
func (l Layout) render(keys map[string]string) (string, []string) {
	var lacking []string
	lack := func(key string) {
		if !slices.Contains(lacking, key) {
			lacking = append(lacking, key)
		}
	}
	segments := make([]string, len(l))
	for s, parts := range l {
		name, absent := renderParts(parts, keys)
		segments[s] = name
		for _, key := range absent {
			lack(key)
		}
		if name == "" && allGroups(parts) {
			// Only groups, all left out: the folder would vanish and the
			// path change without anyone asking, so it is lacking.
			for _, part := range parts {
				for _, p := range part.Group {
					if p.Key != "" {
						lack(p.Key)
						break
					}
				}
			}
		}
	}
	return strings.Join(segments, "/"), lacking
}

// renderParts writes one folder or file name, or a group's inside, and
// returns the keys the Item lacks. A group lacking one is left out.
func renderParts(parts []Part, keys map[string]string) (string, []string) {
	var name strings.Builder
	var absent []string
	for _, part := range parts {
		switch {
		case len(part.Group) > 0:
			text, missing := renderParts(part.Group, keys)
			if len(missing) > 0 {
				continue
			}
			if part.Folder {
				name.WriteByte('/')
			}
			name.WriteString(text)
		case part.Key == "":
			name.WriteString(part.Text)
		default:
			choice, value, ok := pick(part, keys)
			if !ok {
				absent = append(absent, choice.Key)
				continue
			}
			name.WriteString(Clean(value))
		}
	}
	return name.String(), absent
}

// allGroups reports whether every part is a group.
func allGroups(parts []Part) bool {
	for _, p := range parts {
		if len(p.Group) == 0 {
			return false
		}
	}
	return true
}

// pick is the first of part's choices an Item has, with its value as
// written. When it has none, it is the first choice, and ok is false.
func pick(part Part, keys map[string]string) (choice Part, value string, ok bool) {
	for _, c := range part.choices() {
		key := c.Key
		if isType(key) && c.Format != "" {
			// The type's name in a language, from its Template:
			// type:zh, or original.type:zh for a linked Item's.
			key += ":" + c.Format
		}
		value, ok := keys[key]
		if !ok {
			continue
		}
		start, end, span := tree.SplitSpan(value)
		span = span && strings.Contains(value, tree.SpanSeparator)
		if span && (start == "" || end == "") {
			// A span open at one end is written as the day it has.
			value, span = start+end, false
			start = value
		}
		switch {
		case c.Format == DateCompact && span:
			return c, dates.Compact(start) + "-" + dates.Compact(end), true
		case c.Format == DateCompact:
			return c, dates.Compact(value), true
		case c.Format == DateYear && span:
			return c, dates.Year(start) + "-" + dates.Year(end), true
		case c.Format == DateYear:
			return c, dates.Year(value), true
		case c.Format == DateYearMonth && span:
			return c, dates.YearMonth(start) + "-" + dates.YearMonth(end), true
		case c.Format == DateYearMonth:
			return c, dates.YearMonth(value), true
		case c.Format == DateFinancialYear:
			return c, dates.FinancialYear(start, dates.DefaultYearStart), true
		case span:
			return c, start + "-" + end, true
		}
		if named, ok := keys[key+":"+c.Format]; ok && c.Format != "" && !isType(c.Key) {
			// A select value in a language, from its field's names.
			return c, named, true
		}
		if c.Format != "" && !isType(c.Key) {
			// A value that names no country is written as it is.
			if kept, ok := country.Normalize(value, country.Format(c.Format)); ok {
				value = kept
			}
		}
		return c, value, true
	}
	first := part.choices()[0]
	if isType(first.Key) && first.Format != "" {
		first.Key += ":" + first.Format
	}
	return first, "", false
}

// A date key's formats in a layout: {start:compact} writes 20100101,
// {date:yyyy} the year, 2010, {date:yyyymm} the year and month, 201001, and
// {date:fy} the financial year, FY2024.
const (
	DateCompact       = "compact"
	DateYear          = "yyyy"
	DateYearMonth     = "yyyymm"
	DateFinancialYear = "fy"
)

func isDateFormat(format string) bool {
	return format == DateCompact || format == DateYear || format == DateYearMonth || format == DateFinancialYear
}

// isType reports whether key is an Item's type, its own or a linked one's:
// type, original.type.
func isType(key string) bool {
	return key == "type" || strings.HasSuffix(key, ".type")
}

// numbered puts _NN before the file name's extension.
func numbered(p string, n int) string {
	dir, file := path.Split(p)
	ext := path.Ext(file)
	if ext == file {
		ext = ""
	}
	return dir + strings.TrimSuffix(file, ext) + fmt.Sprintf("_%02d", n) + ext
}

// Name renders layout for one revision of item, counting from 1: the
// path, and the keys the Item lacks.
func Name(layout string, item tree.Item, revision int, types Types) (string, []string, error) {
	parsed, err := ParseName(layout)
	if err != nil {
		return "", nil, err
	}
	name, lacking := parsed.render(types.keysOf(item, revision, nil, ""))
	return name, lacking, nil
}

// ParseName parses a layout for one PDF, which numbers nothing.
func ParseName(layout string) (Layout, error) {
	parsed, err := Parse(layout)
	if err != nil {
		return nil, err
	}
	if len(parsed.Counters()) > 0 {
		return nil, fmt.Errorf("layout %q: {#} numbers a rule's PDFs, not one PDF's name", layout)
	}
	return parsed, nil
}
