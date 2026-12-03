package app

import (
	"slices"
	"testing"

	"dgs-toolbox/internal/config"
)

func TestFlagsSeparateValuesFromWhetherTheyWereGiven(t *testing.T) {
	options := []Flag{
		{Name: "source", Default: "camera"},
		{Name: "move", Kind: KindBool, Default: true},
		{Name: "dest", Kind: KindList},
	}
	destinations := []string{"first", "second"}
	flags := NewFlags(options, map[string]any{"move": false, "dest": destinations})
	destinations[0] = "changed after construction"
	flags.List("dest")[0] = "changed after reading"
	if got := flags.List("dest"); !slices.Equal(got, []string{"first", "second"}) {
		t.Fatalf("destinations = %v", got)
	}
	withDefaults := flags.WithDefaults(map[string]any{"source": "profile", "move": true})
	if flags.String("source") != "camera" || withDefaults.String("source") != "profile" || withDefaults.Given("source") {
		t.Fatal("overriding the default changed the original or marked the flag given")
	}
	if withDefaults.Bool("move") || !withDefaults.Given("move") {
		t.Fatal("explicit false was lost when applying defaults")
	}
}

func TestFlagsRejectAnUndeclaredName(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("an undeclared flag could be read")
		}
	}()
	NewFlags([]Flag{{Name: "source"}}, nil).String("unregistered")
}

func TestAppCheckRefusesFlagsAgainstTheirCommandKind(t *testing.T) {
	apply := func(*config.Config, string) error { return nil }
	for name, app := range map[string]App{
		"workspace without Apply": {ID: "a", Commands: []Command{{ID: "w", Flags: []Flag{{Name: "root"}}}}},
		"bool workspace flag":     {ID: "a", Commands: []Command{{ID: "w", Flags: []Flag{{Name: "on", Kind: KindBool, Apply: apply}}}}},
		"action with Apply":       {ID: "a", Actions: []Action{{ID: "g", Actions: []Action{{ID: "x", Flags: []Flag{{Name: "dest", Apply: apply}}}}}}},
	} {
		if err := app.Check(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	ok := App{ID: "a", Commands: []Command{{ID: "w", Flags: []Flag{{Name: "root", Apply: apply}}}}, Actions: []Action{{ID: "x", Flags: []Flag{{Name: "dest"}}}}}
	if err := ok.Check(); err != nil {
		t.Fatal(err)
	}
}
