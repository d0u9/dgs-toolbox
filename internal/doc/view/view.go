// Package view is one rule of an Outline: which Items it selects, and the
// path each selected PDF has in the Outline's tree and in an export of it.
// It computes a plan and writes nothing; Outlines keep their rules, and the
// rules are in docs/apps/doc/index.md.
package view

import (
	"dgs-toolbox/internal/doc/country"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Selection is which revisions of a document a rule takes.
type Selection string

const (
	// Head takes a document's HEAD only, and a record's one PDF.
	Head Selection = "head"
	// All takes every revision once: its current snapshot, never the
	// corrections before it.
	All Selection = "all"
)

// Values is one query condition's accepted values. In YAML it is one value or
// a list.
type Values []string

// UnmarshalYAML reads a scalar or a sequence.
func (v *Values) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		*v = Values{node.Value}
		return nil
	}
	var list []string
	if err := node.Decode(&list); err != nil {
		return err
	}
	*v = list
	return nil
}

// MarshalYAML writes one value as a scalar.
func (v Values) MarshalYAML() (any, error) {
	if len(v) == 1 {
		return v[0], nil
	}
	return []string(v), nil
}

// View is one rule: the folders it makes and the PDFs each takes.
type View struct {
	Name     string   `yaml:"name" json:"name"`
	Folders  []Folder `yaml:"folders" json:"folders"`
	Defaults Defaults `yaml:"defaults,omitempty" json:"defaults,omitempty"`
}

var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// CheckName refuses a rule name that is not one file's name.
func CheckName(name string) error {
	if !namePattern.MatchString(name) {
		return fmt.Errorf("rule %q: use lowercase letters, digits, _ and -", name)
	}
	return nil
}

// Validate reports the first thing wrong with v.
func (v View) Validate() error {
	if err := CheckName(v.Name); err != nil {
		return err
	}
	if v.Folders == nil {
		return fmt.Errorf("rule %s needs folders", v.Name)
	}
	if err := v.Defaults.Validate(); err != nil {
		return fmt.Errorf("rule %s: %w", v.Name, err)
	}
	if err := ValidateFolders(v.Folders); err != nil {
		return fmt.Errorf("rule %s: %w", v.Name, err)
	}
	return nil
}

// Part is a piece of a layout: fixed text, a key, {#}, or an optional
// group. A key written {key:format} is a country written in that format —
// zh, en, alpha2 or alpha3 — whatever form the Item keeps it in. Keys
// written {a|b} are alternatives: the first one an Item has is written.
//
// A group, [...], is optional: it is written only when the Item has every
// key in it, and otherwise leaves nothing, its text included: [-{degree}]
// writes -本科 or nothing. Groups do not nest. A group starting with /, at
// the end of a folder or file name, is a folder of its own:
// license[/{language}]/x puts a translation in license/en/ and the
// original in license/. A folder group may add several folders, all or
// none: [/bill/{service}] puts a bill in bill/水/.
//
// {#} is where a folder or file name has its number, written by the folder
// that holds it; Of is the first key after it, whose values it numbers.
type Part struct {
	Text    string
	Key     string
	Format  string
	Counter bool
	Of      string
	// Or holds the alternatives after the first, tried in order.
	Or []Part
	// Group holds an optional group's parts, written only when the Item
	// has every key among them.
	Group []Part
	// Folder is a group written [/...]: a folder of its own after the name
	// it ends.
	Folder bool
}

// choices is p and its alternatives, in the order they are tried.
func (p Part) choices() []Part {
	return append([]Part{{Key: p.Key, Format: p.Format}}, p.Or...)
}

// Layout is a parsed layout, one list of parts per path segment.
type Layout [][]Part

// keyPattern is a key, or a key of the Item a field links to:
// original.level is the level of the revision original names.
var keyPattern = regexp.MustCompile(`^[a-z0-9_-]+(\.[a-z0-9_-]+)*$`)

// Parse splits a layout into segments and parts. A layout is relative: no
// leading /, no empty segment, and no segment that is only . or .., so a path
// it makes stays inside the Target.
func Parse(layout string) (Layout, error) {
	if strings.TrimSpace(layout) == "" {
		return nil, errors.New("layout is empty")
	}
	if strings.Contains(layout, `\`) {
		return nil, errors.New(`layout: use / between folders, not \`)
	}
	var out Layout
	for _, segment := range splitSegments(layout) {
		if segment == "" {
			return nil, fmt.Errorf("layout %q: empty folder name (a leading, trailing or doubled /)", layout)
		}
		if segment == "." || segment == ".." {
			return nil, fmt.Errorf("layout %q: %s is not a folder name", layout, segment)
		}
		parts, written, err := parseParts(layout, segment, false)
		if err != nil {
			return nil, err
		}
		for i, p := range parts {
			if p.Folder && (i == 0 || i != len(parts)-1) {
				return nil, fmt.Errorf("layout %q: %s: a group that adds a folder ends a name that has more before it, as license[/{language}]", layout, written[i])
			}
		}
		if err := counted(layout, parts); err != nil {
			return nil, err
		}
		out = append(out, parts)
	}
	return out, nil
}

// parseParts reads one folder or file name, or a group's inside, into
// parts, with each part as the layout writes it.
func parseParts(layout, text string, group bool) ([]Part, []string, error) {
	var parts []Part
	var written []string
	rest := text
	for rest != "" {
		at := strings.IndexAny(rest, "{}[]")
		if at < 0 {
			parts = append(parts, Part{Text: rest})
			written = append(written, rest)
			break
		}
		if at > 0 {
			parts = append(parts, Part{Text: rest[:at]})
			written = append(written, rest[:at])
		}
		switch rest[at] {
		case '}':
			return nil, nil, fmt.Errorf("layout %q: } without {", layout)
		case ']':
			return nil, nil, fmt.Errorf("layout %q: ] without [", layout)
		case '[':
			if group {
				return nil, nil, fmt.Errorf("layout %q: a group is not put in another", layout)
			}
			end := strings.IndexByte(rest[at:], ']')
			if end < 0 {
				return nil, nil, fmt.Errorf("layout %q: [ without ]", layout)
			}
			inner := rest[at+1 : at+end]
			if strings.Contains(inner, "[") {
				return nil, nil, fmt.Errorf("layout %q: a group is not put in another", layout)
			}
			rest = rest[at+end+1:]
			body, folder := strings.CutPrefix(inner, "/")
			nested := strings.Contains(body, "/")
			if nested && !folder {
				return nil, nil, fmt.Errorf("layout %q: [%s]: a group holds a / only after one at its start, where it adds folders", layout, inner)
			}
			if nested {
				// [/bill/{service}] adds bill/水 or nothing.
				for _, name := range splitSegments(body) {
					if name == "" || name == "." || name == ".." {
						return nil, nil, fmt.Errorf("layout %q: [%s]: %q is not a folder name", layout, inner, name)
					}
				}
			}
			inside, _, err := parseParts(layout, body, true)
			if err != nil {
				return nil, nil, err
			}
			keyed := false
			for _, p := range inside {
				keyed = keyed || p.Key != ""
				if p.Counter && !folder {
					return nil, nil, fmt.Errorf("layout %q: [%s]: {#} in a group numbers only the folder it adds, as [/{#}-{language}]", layout, inner)
				}
				if p.Counter && nested {
					return nil, nil, fmt.Errorf("layout %q: [%s]: {#} numbers a group that adds one folder, not several", layout, inner)
				}
			}
			if !keyed {
				return nil, nil, fmt.Errorf("layout %q: [%s] holds no key", layout, inner)
			}
			if folder {
				if err := counted(layout, inside); err != nil {
					return nil, nil, err
				}
			}
			parts = append(parts, Part{Group: inside, Folder: folder})
			written = append(written, "["+inner+"]")
		case '{':
			end := strings.IndexByte(rest[at:], '}')
			if end < 0 {
				return nil, nil, fmt.Errorf("layout %q: { without }", layout)
			}
			inner := rest[at+1 : at+end]
			if strings.ContainsAny(inner, "{[]") {
				return nil, nil, fmt.Errorf("layout %q: { without }", layout)
			}
			rest = rest[at+end+1:]
			written = append(written, "{"+inner+"}")
			if inner == "#" {
				parts = append(parts, Part{Counter: true})
				continue
			}
			if strings.HasSuffix(inner, "#") {
				return nil, nil, fmt.Errorf("layout %q: {%s}: number the whole name with {#}, as {#}-{%s}", layout, inner, strings.TrimSuffix(inner, "#"))
			}
			var choices []Part
			for _, one := range strings.Split(inner, "|") {
				choice, err := parseKey(layout, one)
				if err != nil {
					return nil, nil, err
				}
				choices = append(choices, choice)
			}
			if strings.HasPrefix(rest, "#") {
				return nil, nil, fmt.Errorf("layout %q: {%s}#: number the whole name with {#}, as {#}-{%s}", layout, inner, inner)
			}
			part := choices[0]
			part.Or = choices[1:]
			parts = append(parts, part)
		}
	}
	return parts, written, nil
}

// splitSegments splits a layout at each / outside braces and brackets: the
// / in [/{language}] belongs to its group.
func splitSegments(layout string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(layout); i++ {
		switch layout[i] {
		case '{', '[':
			depth++
		case '}', ']':
			depth--
		case '/':
			if depth == 0 {
				out = append(out, layout[start:i])
				start = i + 1
			}
		}
	}
	return append(out, layout[start:])
}

// counted sets what a name's {#} numbers: the first key after it. A name
// has one {#} at most, and a key besides .{ext} after it.
func counted(layout string, parts []Part) error {
	at := -1
	for i, p := range parts {
		if !p.Counter {
			continue
		}
		if at >= 0 {
			return fmt.Errorf("layout %q: one {#} to a folder or file name", layout)
		}
		at = i
	}
	if at < 0 {
		return nil
	}
	parts[at].Of = firstKey(parts[at+1:])
	if parts[at].Of == "" || parts[at].Of == "ext" {
		return fmt.Errorf("layout %q: {#} numbers the keys after it, and there is none", layout)
	}
	return nil
}

// firstKey is the first key among parts, a group's included.
func firstKey(parts []Part) string {
	for _, p := range parts {
		if p.Key != "" {
			return p.Key
		}
		if key := firstKey(p.Group); key != "" {
			return key
		}
	}
	return ""
}

// parseKey reads one key as written between { and }: key or key:format.
func parseKey(layout, written string) (Part, error) {
	if strings.Contains(written, "#") {
		return Part{}, fmt.Errorf("layout %q: {%s}: number the whole name with {#}, as {#}-{key}", layout, written)
	}
	key, format, _ := strings.Cut(written, ":")
	if !keyPattern.MatchString(key) {
		return Part{}, fmt.Errorf("layout %q: {%s} is not a key", layout, written)
	}
	if isType(key) && strings.Contains(written, ":") && format != "zh" && format != "en" {
		return Part{}, fmt.Errorf("layout %q: {%s}: a type is written zh or en", layout, written)
	}
	if strings.Contains(written, ":") && !isType(key) && !isDateFormat(format) && !country.Format(format).Valid() {
		return Part{}, fmt.Errorf("layout %q: {%s}: a country is written zh, en, alpha2 or alpha3, a date compact, yyyy, yyyymm or fy", layout, written)
	}
	return Part{Key: key, Format: format}, nil
}

// Counters is every {#} of the layout, a folder group's included.
func (l Layout) Counters() []Part {
	var out []Part
	var walk func([]Part)
	walk = func(parts []Part) {
		for _, p := range parts {
			if p.Counter {
				out = append(out, p)
			}
			walk(p.Group)
		}
	}
	for _, segment := range l {
		walk(segment)
	}
	return out
}

// sameValue reports whether a and b are one value: one country however each
// is written, or else equal ignoring case.
func sameValue(a, b string) bool {
	x, okA := country.Normalize(a, country.Alpha3)
	y, okB := country.Normalize(b, country.Alpha3)
	if okA && okB {
		return x == y
	}
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}
