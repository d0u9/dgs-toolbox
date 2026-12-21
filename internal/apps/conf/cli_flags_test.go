package conf

import (
	"io"
	"maps"
	"slices"
	"strings"
	"testing"

	dgsapp "dgs-toolbox/internal/app"
	"dgs-toolbox/internal/config"
	rcli "github.com/d0u9/rhumb/cli"
)

// rhumbValues passes rhumb the flags given, as given, and none of dgs's own.
func TestRhumbValuesPassesOnlyGivenFlags(t *testing.T) {
	got := rhumbValues(rhumbCommand("export"), confFlags("export", map[string]any{
		"to": "out", "overwrite": false, "yes": true, "bundle": true,
	}))
	want := rcli.Values{"to": {"out"}, "overwrite": {"false"}, "yes": {"true"}}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("values = %v, want %v", got, want)
	}
}

// Every flag export takes from deploy build only means something with
// --bundle, so each is refused without it.
func TestExportRefusesBundleFlagsWithoutBundle(t *testing.T) {
	for _, name := range bundleOnly {
		var value any = "x"
		if name == "asset" {
			value = []string{"example.tar.gz=example.tar.gz"}
		}
		err := exportAction(nil, io.Discard, io.Discard, []string{"*"}, confFlags("export", map[string]any{name: value}), config.Config{})
		if err == nil || !strings.Contains(err.Error(), "needs --bundle") {
			t.Errorf("--%s without --bundle: %v", name, err)
		}
	}
}

// A conf action offers the flags rhumb declares for the command it runs,
// with the conf setting each defaults to.
func TestRhumbFlagsNameConfDefaults(t *testing.T) {
	for _, f := range rhumbFlags([]string{"export"}) {
		if f.Name == "to" && !strings.Contains(f.Usage, "conf.export.dir") {
			t.Errorf("export --to usage = %q", f.Usage)
		}
		if f.Name == "yes" && f.Shorthand != "y" {
			t.Errorf("export --yes shorthand = %q", f.Shorthand)
		}
	}
	for _, f := range rhumbFlags([]string{"deploy", "build"}) {
		if f.Name == "to" && strings.Contains(f.Usage, "conf.export.dir") {
			t.Errorf("bundle --to names the export default: %q", f.Usage)
		}
	}
}

func confFlags(action string, given map[string]any) dgsapp.Flags {
	for _, candidate := range New().Actions {
		if candidate.ID == action {
			return dgsapp.NewFlags(candidate.Flags, given)
		}
	}
	panic("unknown Conf action " + action)
}

func rhumbTestFlags(path []string, given map[string]any) dgsapp.Flags {
	return dgsapp.NewFlags(rhumbFlags(path), given)
}

func TestAssetFlagsReachRhumb(t *testing.T) {
	want := []string{"one.tar.gz=one.tar.gz", "two.tar.gz=two.tar.gz"}
	for _, action := range []string{"export", "bundle"} {
		flags := confFlags(action, map[string]any{"asset": want})
		opt, err := bundleOptions(flags, config.Config{})
		if err != nil || !slices.Equal(opt.Assets, want) {
			t.Fatalf("%s: %v, %v", action, opt.Assets, err)
		}
	}
}
