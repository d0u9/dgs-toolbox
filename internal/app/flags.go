package app

import (
	"fmt"
	"maps"
	"slices"

	"dgs-toolbox/internal/config"
)

// Kind is the type of value a flag takes.
type Kind int

const (
	// KindString takes one string.
	KindString Kind = iota
	// KindBool is given or not, or set with --name=false.
	KindBool
	// KindList takes a string each time it is given.
	KindList
	// KindInt takes one integer.
	KindInt
)

var flagZeros = [...]any{KindString: "", KindBool: false, KindList: []string(nil), KindInt: 0}

// kindOf is the kind a Go value belongs to.
func kindOf(value any) (Kind, bool) {
	switch value.(type) {
	case string:
		return KindString, true
	case bool:
		return KindBool, true
	case []string:
		return KindList, true
	case int:
		return KindInt, true
	}
	return 0, false
}

// Flag declares an option of a workspace or action. A workspace supplies Apply
// to set its configuration field, and an action reads the option from Flags.
type Flag struct {
	Name      string
	Shorthand string
	Usage     string
	Kind      Kind
	Default   any
	Apply     func(global *config.Config, value string) error
	// Bare is the value a string flag takes when supplied without a value.
	Bare string
	// Complete returns read-only shell completion candidates.
	Complete func(prefix string, global config.Config) ([]string, error)
}

// ConfigOverride is the name and setter config.ApplyFlags reads.
func (f Flag) ConfigOverride() (string, func(*config.Config, string) error) {
	return f.Name, f.Apply
}

// DefaultValue is the value the flag takes when it is not given: Default, or
// its kind's zero value.
func (f Flag) DefaultValue() any {
	if f.Default == nil {
		return flagZeros[f.Kind]
	}
	return f.checkedValue(f.Default)
}

func (f Flag) checkedValue(value any) any {
	if kind, ok := kindOf(value); !ok || kind != f.Kind {
		panic(fmt.Sprintf("flag --%s: expected %T, got %T", f.Name, flagZeros[f.Kind], value))
	}
	if list, ok := value.([]string); ok {
		return slices.Clone(list)
	}
	return value
}

// Flags holds typed values and tracks which ones the caller supplied.
type Flags struct {
	declared map[string]Flag
	given    map[string]any
}

// NewFlags is the one constructor of Flags: the options declared and the
// values given for them, each of its option's kind.
func NewFlags(options []Flag, given map[string]any) Flags {
	if len(options) == 0 && len(given) == 0 {
		return Flags{}
	}
	flags := Flags{declared: make(map[string]Flag, len(options)), given: make(map[string]any, len(given))}
	for _, option := range options {
		if _, exists := flags.declared[option.Name]; exists {
			panic(fmt.Sprintf("flag --%s declared twice", option.Name))
		}
		option.Default = option.DefaultValue()
		flags.declared[option.Name] = option
	}
	for name, value := range given {
		flags.given[name] = flags.flag(name).checkedValue(value)
	}
	return flags
}

// WithDefaults returns a copy with additional fallback values.
func (f Flags) WithDefaults(defaults map[string]any) Flags {
	f.declared = maps.Clone(f.declared)
	for name, value := range defaults {
		option := f.flag(name)
		option.Default = option.checkedValue(value)
		f.declared[name] = option
	}
	return f
}

// String is the value of a string flag.
func (f Flags) String(name string) string { return f.value(name, KindString).(string) }

// Bool is the value of a boolean flag.
func (f Flags) Bool(name string) bool { return f.value(name, KindBool).(bool) }

// Int is the value of an integer flag.
func (f Flags) Int(name string) int { return f.value(name, KindInt).(int) }

// List is every value given for a list flag, in order.
func (f Flags) List(name string) []string {
	return slices.Clone(f.value(name, KindList).([]string))
}

// Given reports whether the flag was given rather than defaulted.
func (f Flags) Given(name string) bool {
	f.flag(name)
	_, given := f.given[name]
	return given
}

// GivenString is a string flag's value and whether it was given.
func (f Flags) GivenString(name string) (string, bool) {
	return f.String(name), f.Given(name)
}

// AnyGiven reports whether any flag was given.
func (f Flags) AnyGiven() bool { return len(f.given) > 0 }

// Declared reports whether the command declares the flag.
func (f Flags) Declared(name string) bool {
	_, exists := f.declared[name]
	return exists
}

func (f Flags) value(name string, kind Kind) any {
	option := f.flag(name)
	if option.Kind != kind {
		panic(fmt.Sprintf("flag --%s: requested %T, declared %T", name, flagZeros[kind], flagZeros[option.Kind]))
	}
	if value, exists := f.given[name]; exists {
		return value
	}
	return option.Default
}

func (f Flags) flag(name string) Flag {
	if option, exists := f.declared[name]; exists {
		return option
	}
	panic(fmt.Sprintf("flag --%s was not declared", name))
}
