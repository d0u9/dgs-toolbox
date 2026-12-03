package layout

// Selection combines file placement with the selected layout's initialization policy.
type Selection struct {
	Layout
	Name           string
	RecordsPaths   bool
	SeparateMeta   bool
	CreateItemsDir bool
	LockExample    bool
}

var layouts = map[string]Selection{
	"":         {Layout: ByItem()},
	"in-place": {Layout: RecordedPaths(), RecordsPaths: true, SeparateMeta: true, CreateItemsDir: true, LockExample: true},
}

// Select looks up a layout by its marker name. An omitted name selects by-Item.
func Select(name *string) (Selection, bool) {
	if name == nil {
		return Default(), true
	}
	if *name == "" {
		return Selection{}, false
	}
	selected, ok := layouts[*name]
	if ok {
		selected.Name = *name
	}
	return selected, ok
}

// Default is the layout for a marker without a layout field.
func Default() Selection { return layouts[""] }
