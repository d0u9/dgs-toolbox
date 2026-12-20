package tree

import (
	"dgs-toolbox/internal/diagnostic"
	"dgs-toolbox/internal/doc/country"

	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	// Time zones are looked up in dgs itself, whatever the host has.
	_ "time/tzdata"

	"gopkg.in/yaml.v3"
)

// Kind is what an Item is: a document, with revisions and HEAD, or a record,
// with one PDF.
type Kind string

const (
	KindDocument Kind = "document"
	KindRecord   Kind = "record"
)

// AllPatterns is Pattern, when set, then Patterns: every expression that may
// suggest the field's value, in the order they are tried.
func (f Field) AllPatterns() []string {
	var out []string
	if f.Pattern != "" {
		out = append(out, f.Pattern)
	}
	for _, p := range f.Patterns {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Field is one key a Template asks for.
type Field struct {
	Key            string `yaml:"key" json:"key"`
	Required       bool   `yaml:"required,omitempty" json:"required"`
	Distinguishing bool   `yaml:"distinguishing,omitempty" json:"distinguishing"`
	// Description says what the field holds, for the reader filling it in:
	// "the original's country, not where it is used".
	Description string `yaml:"description,omitempty" json:"description,omitempty"`
	// Pattern, when set, is a regular expression (Go's RE2 syntax) that finds
	// the field's value in a document's recognised text: the first capture
	// group when it has one, else the whole match. It only suggests; a person
	// accepts the value by importing.
	Pattern string `yaml:"pattern,omitempty" json:"pattern,omitempty"`
	// Patterns are more regular expressions, for a value written more than
	// one way. They are tried after Pattern, in order, and the first to find
	// a value that fits the field suggests it.
	Patterns []string `yaml:"patterns,omitempty" json:"patterns,omitempty"`
	// Type checks the value and picks the control the page shows. Empty is
	// FieldText.
	Type FieldType `yaml:"type,omitempty" json:"type,omitempty"`
	// Options are a FieldSelect's values or a FieldCountry's suggestions;
	// a text field that Suggests offers
	// them first, before the values saved, and takes any other.
	Options []string `yaml:"options,omitempty" json:"options,omitempty"`
	// Multiple lets a FieldSelect hold several Options, kept in the
	// Options' order joined by MultipleSeparator: 电, 水. A text field
	// holds several values the same way, in the order typed: alice, bob,
	// and a FieldItem several Items' IDs: a ticket about two trips.
	Multiple bool `yaml:"multiple,omitempty" json:"multiple,omitempty"`
	// Suggest offers, for a text field, its Options and then the values
	// Items of this type have saved for it; any other value can still be
	// typed.
	Suggest bool `yaml:"suggest,omitempty" json:"suggest,omitempty"`
	// Format is how a FieldCountry is written, and only its: zh (the
	// default), en, alpha2 or alpha3.
	Format string `yaml:"format,omitempty" json:"format,omitempty"`
	// PerRevision keeps the value with each revision of a document rather
	// than with the Item: a renewed card has a new number and expiry, and the
	// old card keeps its own. Adding a revision asks for these fields.
	PerRevision bool `yaml:"per_revision,omitempty" json:"per_revision"`
	// Match narrows an item or revision field to the Items that agree with
	// this form: each entry names a field of the linked Item (or "type") and
	// the field here that it must equal. A translation's original has
	// {type: of, owner: owner}: pick driver_licence and only licences are
	// offered. A field here left empty narrows nothing. A value starting
	// with = is the value itself: {type: =tenancy} offers only tenancies.
	Match map[string]string `yaml:"match,omitempty" json:"match,omitempty"`
	// Within suggests, for an item or revision field, the Item whose span
	// holds this form's date: a bill's tenancy is the one it was issued in.
	// It only suggests; any Item match allows can be chosen.
	Within *Within `yaml:"within,omitempty" json:"within,omitempty"`
	// Shape is what a date field holds: day, span, or both. Empty is day.
	Shape Shapes `yaml:"shape,omitempty" json:"shape,omitempty"`
	// Values are a select field's values in named groups, in place of
	// Options: {utility: [水, 电, 气]}. Options then lists them all.
	Values ValueGroups `yaml:"values,omitempty" json:"values,omitempty"`
	// Names are a select field's values in other languages, for a layout's
	// {key:en}: {en: {房租: rent}}. A value without one is written as kept.
	Names map[string]map[string]string `yaml:"names,omitempty" json:"names,omitempty"`
	// When asks for the field only while each named field of this form holds
	// one of the listed values: {form: [发票, 收据]}. A multiple field holds
	// one when any of its values is listed. Otherwise the page hides the
	// field, and saving drops its value and does not require it.
	When map[string][]string `yaml:"when,omitempty" json:"when,omitempty"`
}

// asked is whether f's When holds for fields: always, without one.
func (f Field) asked(fields map[string]string) bool {
	for key, allowed := range f.When {
		held := false
		for _, v := range strings.Split(fields[key], MultipleSeparator) {
			held = held || slices.Contains(allowed, strings.TrimSpace(v))
		}
		if !held {
			return false
		}
	}
	return true
}

// ValueName is value in lang, as Names give it; value itself when they
// do not. Several values, joined by MultipleSeparator, are named each.
func (f Field) ValueName(value, lang string) string {
	names := f.Names[lang]
	if len(names) == 0 {
		return value
	}
	parts := strings.Split(value, MultipleSeparator)
	for i, v := range parts {
		if n, ok := names[v]; ok {
			parts[i] = n
		}
	}
	return strings.Join(parts, MultipleSeparator)
}

// Within names the date on this form and the linked Item's fields that
// begin and end its span: from and to, or from alone when it is a span
// field. An end left empty on an Item is open.
type Within struct {
	Date string `yaml:"date" json:"date"`
	From string `yaml:"from" json:"from"`
	To   string `yaml:"to,omitempty" json:"to,omitempty"`
}

// AnchorKey, in a match, is whether the linked Item's Template is an
// anchor: match: {anchor: =true} offers every Item others hang under.
const AnchorKey = "anchor"

// Theirs is the value a match compares for key on it: its type for type,
// "true" or "false" for AnchorKey by anchors, the anchor types, and
// otherwise its field as its current revision has it.
func Theirs(key string, it Item, anchors map[string]bool) string {
	switch key {
	case "type":
		return it.Type
	case AnchorKey:
		return strconv.FormatBool(anchors[it.Type])
	}
	return it.FieldsAt(it.Current())[key]
}

// AnchorTypes is the types of the Templates marked anchor.
func AnchorTypes(templates []Template) map[string]bool {
	out := map[string]bool{}
	for _, t := range templates {
		if t.Anchor {
			out[t.Type] = true
		}
	}
	return out
}

// MatchValue is what the field ours of a match wants, given this form's
// fields: the value itself when ours starts with =.
func MatchValue(ours string, fields map[string]string) string {
	if v, ok := strings.CutPrefix(ours, "="); ok {
		return v
	}
	return fields[ours]
}

// FieldType is what a field's value is.
type FieldType string

const (
	FieldText FieldType = "text"
	// FieldDate is YYYY-MM-DD.
	FieldDate FieldType = "date"
	// FieldMonth is YYYY-MM.
	FieldMonth FieldType = "month"
	// FieldTime is a time of day and the IANA time zone it was read in:
	// 15:30 Asia/Shanghai, or 15:30:05 Asia/Shanghai. Its Options, when
	// given, are the zones offered.
	FieldTime FieldType = "time"
	// FieldSelect is one of the field's Options.
	FieldSelect FieldType = "select"
	// FieldItem is another Item's ID.
	FieldItem FieldType = "item"
	// FieldRevision is one revision of another Item, written
	// <item-id>@<revision>: the licence a translation was made from, not
	// whichever licence is HEAD now.
	FieldRevision FieldType = "revision"
	// FieldCountry is a country, however it is typed — cn, CHN, China,
	// 中国 — kept in the field's Format.
	FieldCountry FieldType = "country"
)

// Template is one type's fields and defaults.
type Template struct {
	// Locked is the initial lock setting for imports into in-place trees.
	Locked bool   `yaml:"locked,omitempty" json:"locked,omitempty"`
	Type   string `yaml:"type" json:"type"`
	// Extends names the type this one inherits fields from.
	Extends string `yaml:"extends,omitempty" json:"extends,omitempty"`
	// Abstract types only pass fields down: no Item is of one.
	Abstract    bool   `yaml:"abstract,omitempty" json:"abstract,omitempty"`
	Description string `yaml:"description,omitempty" json:"description,omitempty"`
	Kind        Kind   `yaml:"kind" json:"kind"`
	// Anchor marks a Template other documents hang under: a tenancy, a
	// vehicle. A link field with match {anchor: =true} offers its Items.
	Anchor bool `yaml:"anchor,omitempty" json:"anchor,omitempty"`
	// Single marks a type whose Items never take a second revision: a used
	// ticket is not reissued. Import offers no Item to add to.
	Single bool `yaml:"single,omitempty" json:"single,omitempty"`
	// Replaces are the fields an Item of this type must share with the one
	// it replaces: [owner, country] lets a visa replace only a visa of the
	// same owner and country. Left out, it is ReplacesKeys' default.
	Replaces []string          `yaml:"replaces,omitempty" json:"replaces,omitempty"`
	Fields   []Field           `yaml:"fields" json:"fields"`
	Defaults map[string]string `yaml:"defaults" json:"defaults"`
	// IgnoreDates are dates, YYYY-MM-DD, never suggested for a date field: a
	// birthday printed on every page of a person's documents.
	IgnoreDates []string `yaml:"ignore_dates,omitempty" json:"ignore_dates,omitempty"`
	// Names are the type's names for people, by language: zh and en. A View
	// layout writes one with {type:zh} or {type:en}.
	Names map[string]string `yaml:"names,omitempty" json:"names,omitempty"`
	// Lineage is the type and those it extends, nearest first. Resolve
	// sets it.
	Lineage []string `yaml:"-" json:"lineage,omitempty"`
}

// ReplacesKeys are t's Replaces. Naming none, a visa shares its owner and
// country, as before Templates could say; any other type its owner.
func (t Template) ReplacesKeys() []string {
	if len(t.Replaces) > 0 {
		return t.Replaces
	}
	if t.Type == "visa" {
		return []string{"owner", "country"}
	}
	return []string{"owner"}
}

// NameLanguages are the languages a Template may name its type in.
var NameLanguages = []string{"zh", "en"}

// MandatoryKeys are the fields every Template requires besides its type: whose
// document it is. A country, where a Template has one, is of type country.
var MandatoryKeys = []string{"owner"}

var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// Validate reports the first thing wrong with t.
func (t Template) Validate() error {
	if !namePattern.MatchString(t.Type) {
		return fmt.Errorf("type %q: use lowercase letters, digits, _ and -", t.Type)
	}
	if t.Extends != "" && !namePattern.MatchString(t.Extends) {
		return fmt.Errorf("type %s: extends %q: use lowercase letters, digits, _ and -", t.Type, t.Extends)
	}
	if t.Abstract {
		if t.Kind != "" {
			return fmt.Errorf("type %s is abstract, so it has no kind: each type below states its own", t.Type)
		}
		if t.Anchor {
			return fmt.Errorf("type %s is abstract, so no Item hangs under it: anchor belongs to a type below", t.Type)
		}
	} else if t.Kind != KindDocument && t.Kind != KindRecord {
		return fmt.Errorf("type %s: kind %q is neither document nor record", t.Type, t.Kind)
	}
	for lang, name := range t.Names {
		if lang != "zh" && lang != "en" {
			return fmt.Errorf("type %s: names %s: name the type in zh or en", t.Type, lang)
		}
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("type %s: names %s is empty", t.Type, lang)
		}
	}
	seen := map[string]bool{}
	for _, f := range t.Fields {
		if !namePattern.MatchString(f.Key) {
			return fmt.Errorf("type %s: key %q: use lowercase letters, digits, _ and -", t.Type, f.Key)
		}
		if seen[f.Key] {
			return fmt.Errorf("type %s: key %s is listed twice", t.Type, f.Key)
		}
		seen[f.Key] = true
		for _, p := range f.AllPatterns() {
			if _, err := regexp.Compile(p); err != nil {
				return fmt.Errorf("type %s: key %s: pattern %q: %w", t.Type, f.Key, p, err)
			}
		}
		if len(f.Match) > 0 && f.Type != FieldItem && f.Type != FieldRevision {
			return fmt.Errorf("type %s: key %s: match belongs to an item or revision field", t.Type, f.Key)
		}
		for theirs, ours := range f.Match {
			if theirs == AnchorKey && ours != "=true" && ours != "=false" {
				return fmt.Errorf("type %s: key %s: match anchor is =true or =false", t.Type, f.Key)
			}
			if strings.HasPrefix(ours, "=") {
				if strings.TrimSpace(ours[1:]) == "" {
					return fmt.Errorf("type %s: key %s: match %s: = needs a value after it", t.Type, f.Key, theirs)
				}
				continue
			}
			if !t.hasField(ours) || ours == f.Key {
				return fmt.Errorf("type %s: key %s: match %s: %s is not another field of this Template", t.Type, f.Key, theirs, ours)
			}
		}
		if w := f.Within; w != nil {
			if f.Type != FieldItem && f.Type != FieldRevision {
				return fmt.Errorf("type %s: key %s: within belongs to an item or revision field", t.Type, f.Key)
			}
			if d, ok := t.fieldOK(w.Date); !ok || d.Type != FieldDate && d.Type != FieldMonth {
				return fmt.Errorf("type %s: key %s: within date %q is not a date or month field of this Template", t.Type, f.Key, w.Date)
			}
			if w.From == "" {
				return fmt.Errorf("type %s: key %s: within needs from, the linked Item's span field, or from and to", t.Type, f.Key)
			}
		}
		if f.Format != "" && f.Type != FieldCountry {
			return fmt.Errorf("type %s: key %s: format belongs to a country field", t.Type, f.Key)
		}
		if f.Format != "" && !country.Format(f.Format).Valid() {
			return fmt.Errorf("type %s: key %s: format %q is not zh, en, alpha2 or alpha3", t.Type, f.Key, f.Format)
		}
		if f.Suggest && f.Type != "" && f.Type != FieldText {
			return fmt.Errorf("type %s: key %s: suggest belongs to a text field", t.Type, f.Key)
		}
		if f.Multiple && f.Type != FieldSelect && f.Type != "" && f.Type != FieldText && f.Type != FieldItem {
			return fmt.Errorf("type %s: key %s: multiple belongs to a select, text or item field", t.Type, f.Key)
		}
		if len(f.Shape) > 0 && f.Type != FieldDate {
			return fmt.Errorf("type %s: key %s: shape belongs to a date field", t.Type, f.Key)
		}
		for _, s := range f.Shape {
			if s != ShapeDay && s != ShapeSpan {
				return fmt.Errorf("type %s: key %s: shape %q is neither day nor span", t.Type, f.Key, s)
			}
		}
		groups := map[string]bool{}
		for _, g := range f.Values {
			if groups[g.Name] || slices.Contains(f.Options, g.Name) {
				return fmt.Errorf("type %s: key %s: %s names a group twice, or a group and a value", t.Type, f.Key, g.Name)
			}
			groups[g.Name] = true
			if len(g.Values) == 0 {
				return fmt.Errorf("type %s: key %s: group %s holds no values", t.Type, f.Key, g.Name)
			}
		}
		for key, allowed := range f.When {
			if key == f.Key || !t.has(key) {
				return fmt.Errorf("type %s: key %s: when %s is not another field of this Template", t.Type, f.Key, key)
			}
			if len(allowed) == 0 {
				return fmt.Errorf("type %s: key %s: when %s lists no values", t.Type, f.Key, key)
			}
		}
		if len(f.Names) > 0 && f.Type != FieldSelect {
			return fmt.Errorf("type %s: key %s: names belong to a select field", t.Type, f.Key)
		}
		for lang, names := range f.Names {
			if lang != "zh" && lang != "en" {
				return fmt.Errorf("type %s: key %s: names are given in zh or en, not %s", t.Type, f.Key, lang)
			}
			for v, n := range names {
				known := slices.Contains(f.Options, v)
				for _, g := range f.Values {
					known = known || slices.Contains(g.Values, v)
				}
				if !known || strings.TrimSpace(n) == "" {
					return fmt.Errorf("type %s: key %s: names.%s: %s is not one of its values, or its name is empty", t.Type, f.Key, lang, v)
				}
			}
		}
		switch f.Type {
		case "", FieldText, FieldDate, FieldMonth, FieldItem, FieldRevision, FieldCountry:
			if f.Type == FieldCountry && len(f.Values) == 0 {
				break // Country suggestions do not restrict manual input.
			}
			if f.Suggest && len(f.Values) == 0 {
				break // a suggesting text field's options are offered first
			}
			if len(f.Options) > 0 || len(f.Values) > 0 {
				return fmt.Errorf("type %s: key %s: options and values belong to a select field", t.Type, f.Key)
			}
		case FieldTime:
			for _, zone := range f.Options {
				if _, err := time.LoadLocation(zone); err != nil || zone == "" || zone == "Local" {
					return fmt.Errorf("type %s: key %s: option %q is not an IANA time zone such as Asia/Shanghai", t.Type, f.Key, zone)
				}
			}
		case FieldSelect:
			if len(f.Options) == 0 {
				return fmt.Errorf("type %s: key %s: a select field needs options", t.Type, f.Key)
			}
			for _, o := range f.Options {
				if f.Multiple && strings.Contains(o, ",") {
					return fmt.Errorf("type %s: key %s: option %q holds a comma, which separates a multiple field's values", t.Type, f.Key, o)
				}
			}
		default:
			return fmt.Errorf("type %s: key %s: type %q is not text, date, month, time, select, item, revision or country", t.Type, f.Key, f.Type)
		}
		if f.PerRevision && t.Kind != KindDocument {
			return fmt.Errorf("type %s: key %s: per_revision belongs to a document; a record has one PDF", t.Type, f.Key)
		}
		if f.PerRevision && f.Distinguishing {
			return fmt.Errorf("type %s: key %s names the document, so it cannot change per revision", t.Type, f.Key)
		}
		// An optional distinguishing field counts empty as a value of its
		// own: a clean copy and an annotated one are two documents.
	}
	for _, key := range MandatoryKeys {
		if t.Abstract {
			break
		}
		f, ok := t.fieldOK(key)
		if !ok || !f.Required {
			return fmt.Errorf("type %s: every document has %s, so the Template needs each as a required field", t.Type, strings.Join(MandatoryKeys, " and "))
		}
	}
	if f, ok := t.fieldOK("country"); ok && !t.Abstract && f.Type != FieldCountry {
		return fmt.Errorf("type %s: key country must be of type country", t.Type)
	}
	for key, value := range t.Defaults {
		if !seen[key] {
			return fmt.Errorf("type %s: default for %s, which is not a field", t.Type, key)
		}
		if _, err := t.field(key).clean(value); err != nil {
			return fmt.Errorf("type %s: default for %s: %w", t.Type, key, err)
		}
	}
	for _, key := range t.Replaces {
		if !seen[key] {
			return fmt.Errorf("type %s: replaces %s, which is not a field", t.Type, key)
		}
	}
	for _, d := range t.IgnoreDates {
		if !validDate(d) {
			return fmt.Errorf("type %s: ignore_dates: %q is not a date written YYYY-MM-DD", t.Type, d)
		}
	}
	return nil
}

// LoadAllTemplates reads every templates/*.yaml under root, abstract ones
// included, each resolved against those it extends, sorted by type. A file
// whose name is not its type is refused: the name is how a person finds the
// Template to edit.
func (st *Store) LoadAllTemplates() ([]Template, error) {
	raw, err := st.loadRawTemplates()
	if err != nil {
		return nil, err
	}
	return Resolve(raw)
}

// loadRawTemplates reads the Template files as written, unresolved.
func (st *Store) loadRawTemplates() ([]Template, error) {
	return ListDefinitions(st, DefinitionKind[Template]{Dir: TemplatesDir, Name: func(t Template) string { return t.Type }, Decode: func(_ *Store, data []byte) (Template, error) { return ParseTemplate(data) }})

}

// LoadTemplates is every Template an Item can be of: LoadAllTemplates
// without the abstract ones.
func (st *Store) LoadTemplates() ([]Template, error) {
	all, err := st.LoadAllTemplates()
	if err != nil {
		return nil, diagnostic.WithReason(err, "Document templates cannot be read")
	}
	return slices.DeleteFunc(all, func(t Template) bool { return t.Abstract }), nil
}

// ParseTemplate reads one Template file's content. A key the Template does
// not know is refused, so a misspelt one is not silently lost. One that
// extends no type is validated here; one that does is validated by Resolve,
// against what it inherits.
func ParseTemplate(data []byte) (Template, error) {
	var t Template
	decoder := yaml.NewDecoder(strings.NewReader(string(data)))
	decoder.KnownFields(true)
	if err := decoder.Decode(&t); err != nil {
		return Template{}, err
	}
	for _, f := range t.Fields {
		if len(f.Values) > 0 && len(f.Options) > 0 {
			return Template{}, fmt.Errorf("type %s: key %s: write options or values, not both", t.Type, f.Key)
		}
	}
	for i, f := range t.Fields {
		for _, g := range f.Values {
			t.Fields[i].Options = append(t.Fields[i].Options, g.Values...)
		}
	}
	if t.Extends != "" {
		return t, nil
	}
	t.Lineage = []string{t.Type}
	return t, t.Validate()
}

// Split divides cleaned fields into the Item's and a revision's own.
func (t Template) Split(fields map[string]string) (item, revision map[string]string) {
	item, revision = map[string]string{}, map[string]string{}
	for k, v := range fields {
		if t.field(k).PerRevision {
			revision[k] = v
		} else {
			item[k] = v
		}
	}
	if len(revision) == 0 {
		revision = nil
	}
	return item, revision
}

// RevisionFields is CleanFields over only the per_revision fields: what a
// new revision is asked for.
func RevisionFields(t Template, given map[string]string) (map[string]string, error) {
	only := t
	only.Fields = nil
	for _, f := range t.Fields {
		if f.PerRevision {
			only.Fields = append(only.Fields, f)
		}
	}
	only.Defaults = nil
	for key := range given {
		if !only.has(key) {
			return nil, fmt.Errorf("%s is not a per_revision field of %s", key, t.Type)
		}
	}
	fields, err := CleanFields(only, given)
	if len(fields) == 0 {
		fields = nil
	}
	return fields, err
}

func (t Template) field(key string) Field {
	for _, f := range t.Fields {
		if f.Key == key {
			return f
		}
	}
	return Field{Key: key}
}

func (t Template) fieldOK(key string) (Field, bool) {
	for _, f := range t.Fields {
		if f.Key == key {
			return f, true
		}
	}
	return Field{}, false
}

// MultipleSeparator joins a multiple select field's values.
const MultipleSeparator = ", "

// cleanMultiple keeps each comma-separated value once, in the Options'
// order, and refuses one that is not an Option.
func (f Field) cleanMultiple(value string) (string, error) {
	chosen := map[string]bool{}
	for _, v := range strings.Split(value, ",") {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if !slices.Contains(f.Options, v) {
			return "", fmt.Errorf("%s: %q is not one of %s", f.Key, v, strings.Join(f.Options, ", "))
		}
		chosen[v] = true
	}
	var kept []string
	for _, o := range f.Options {
		if chosen[o] {
			kept = append(kept, o)
		}
	}
	return strings.Join(kept, MultipleSeparator), nil
}

// clean reports whether value suits the field's type, and answers it as it
// is kept: a country in the field's Format. An Item field is checked only
// for its shape here; that the Item exists is checked against the tree.
func (f Field) clean(value string) (string, error) {
	switch f.Type {
	case FieldMonth:
		if _, err := time.Parse("2006-01", value); err != nil {
			return "", fmt.Errorf("%s: %q is not a month written YYYY-MM", f.Key, value)
		}
	case FieldDate:
		return f.cleanDate(value)
	case FieldTime:
		return f.cleanTime(value)
	case FieldSelect:
		if f.Multiple {
			return f.cleanMultiple(value)
		}
		for _, o := range f.Options {
			if o == value {
				return value, nil
			}
		}
		return "", fmt.Errorf("%s: %q is not one of %s", f.Key, value, strings.Join(f.Options, ", "))
	case FieldItem:
		if f.Multiple {
			var kept []string
			for _, v := range strings.Split(value, ",") {
				v = strings.TrimSpace(v)
				if v == "" || slices.Contains(kept, v) {
					continue
				}
				if !idPattern.MatchString(v) {
					return "", fmt.Errorf("%s: %q is not an Item ID", f.Key, v)
				}
				kept = append(kept, v)
			}
			return strings.Join(kept, MultipleSeparator), nil
		}
		if !idPattern.MatchString(value) {
			return "", fmt.Errorf("%s: %q is not an Item ID", f.Key, value)
		}
	case FieldRevision:
		if _, _, ok := SplitRevisionLink(value); !ok {
			return "", fmt.Errorf("%s: %q is not a revision written <item-id>@<revision>", f.Key, value)
		}
	case FieldCountry:
		kept, ok := country.Normalize(value, country.Format(f.Format))
		if !ok {
			return "", fmt.Errorf("%s: %q is not a country dgs knows: try its code, such as CN or CHN", f.Key, value)
		}
		return kept, nil
	}
	return value, nil
}

// cleanTime keeps a time field's value as HH:MM[:SS] Zone. A full-width
// colon, as a Chinese keyboard types it, is taken as a colon.
func (f Field) cleanTime(value string) (string, error) {
	clock, zone, _ := strings.Cut(strings.TrimSpace(strings.ReplaceAll(value, "：", ":")), " ")
	zone = strings.TrimSpace(zone)
	parsed, err := time.Parse("15:04:05", clock)
	layout := "15:04:05"
	if err != nil {
		parsed, err = time.Parse("15:04", clock)
		layout = "15:04"
	}
	if err != nil {
		return "", fmt.Errorf("%s: %q is not a time written HH:MM or HH:MM:SS", f.Key, value)
	}
	if _, err := time.LoadLocation(zone); err != nil || zone == "" || zone == "Local" {
		return "", fmt.Errorf("%s: %q needs its time zone, such as 15:30 Asia/Shanghai", f.Key, value)
	}
	return parsed.Format(layout) + " " + zone, nil
}

func (t Template) hasField(key string) bool {
	for _, f := range t.Fields {
		if f.Key == key {
			return true
		}
	}
	return false
}

// ItemLinks reads an item field's value as the Item IDs it names: one, or
// several joined by MultipleSeparator. A value that is not wholly IDs
// names none.
func ItemLinks(value string) []string {
	ids := strings.Split(value, MultipleSeparator)
	for _, id := range ids {
		if !idPattern.MatchString(id) {
			return nil
		}
	}
	return ids
}

// SplitRevisionLink reads a revision field's value, <item-id>@<revision>.
func SplitRevisionLink(value string) (id, ref string, ok bool) {
	id, ref, found := strings.Cut(value, "@")
	if !found || !idPattern.MatchString(id) || !refPattern.MatchString(ref) {
		return "", "", false
	}
	return id, ref, true
}

var refPattern = regexp.MustCompile(`^[0-9A-Za-z]+$`)

var idPattern = regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{26}$`)

func validDate(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}
