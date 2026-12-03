package cli

import (
	"fmt"
	"slices"

	dgsapp "dgs-toolbox/internal/app"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

type registeredFlags struct {
	options []dgsapp.Flag
	read    []func() any
}

func addFlags(set *pflag.FlagSet, flags []dgsapp.Flag) registeredFlags {
	registered := registeredFlags{options: flags, read: make([]func() any, 0, len(flags))}
	for _, flag := range flags {
		registered.read = append(registered.read, registerFlag(set, flag))
	}
	return registered
}

// splitShared separates the flags a direct app's actions also take.
func splitShared(flags []dgsapp.Flag) (own, shared []dgsapp.Flag) {
	for _, flag := range flags {
		if flag.Actions {
			shared = append(shared, flag)
		} else {
			own = append(own, flag)
		}
	}
	return own, shared
}

// with is f and g registered together.
func (f registeredFlags) with(g registeredFlags) registeredFlags {
	return registeredFlags{options: slices.Concat(f.options, g.options), read: slices.Concat(f.read, g.read)}
}

func registerFlag(set *pflag.FlagSet, flag dgsapp.Flag) func() any {
	switch flag.Kind {
	case dgsapp.KindString:
		value := set.StringP(flag.Name, flag.Shorthand, flag.DefaultValue().(string), flag.Usage)
		set.Lookup(flag.Name).NoOptDefVal = flag.Bare
		return func() any { return *value }
	case dgsapp.KindBool:
		value := set.BoolP(flag.Name, flag.Shorthand, flag.DefaultValue().(bool), flag.Usage)
		return func() any { return *value }
	case dgsapp.KindInt:
		value := set.IntP(flag.Name, flag.Shorthand, flag.DefaultValue().(int), flag.Usage)
		return func() any { return *value }
	case dgsapp.KindList:
		value := set.StringArrayP(flag.Name, flag.Shorthand, flag.DefaultValue().([]string), flag.Usage)
		return func() any { return *value }
	default:
		panic(fmt.Sprintf("flag --%s has unknown kind %d", flag.Name, flag.Kind))
	}
}

func (f registeredFlags) given(command *cobra.Command) dgsapp.Flags {
	values := make(map[string]any)
	for index, flag := range f.options {
		if command.Flags().Changed(flag.Name) {
			values[flag.Name] = f.read[index]()
		}
	}
	return dgsapp.NewFlags(f.options, values)
}
