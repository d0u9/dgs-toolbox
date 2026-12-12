// This file is the command line's two ways to a deploy bundle:
// `dgs conf bundle`, which is `rhumb deploy build` over an export already on
// disk, and `dgs conf export --bundle`, the inspect page's Bundle format,
// where a selector chooses the instances and each one whose export has a
// manifest becomes a bundle.
package conf

import (
	confsettings "dgs-toolbox/internal/apps/conf/settings"
	"dgs-toolbox/internal/cliprompt"
	"dgs-toolbox/internal/text"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	dgsapp "dgs-toolbox/internal/app"
	"dgs-toolbox/internal/config"
	"dgs-toolbox/internal/homepath"
	rcli "github.com/d0u9/rhumb/cli"
	"github.com/d0u9/rhumb/deploy"
	"github.com/d0u9/rhumb/engine"
)

// bundleOptions are the deploy options export --bundle's flags give over
// the conf settings, as rhumb deploy build reads them.
func bundleOptions(flags dgsapp.Flags, g config.Config) (deploy.Options, error) {
	c := rhumbCommand("deploy", "build")
	f, err := c.Flags(rhumbValues(c, flags))
	if err != nil {
		return deploy.Options{}, err
	}
	opt := rcli.BundleOptions(f, configBundleOptions(g))
	return opt, deploy.CheckDownload(opt.Download)
}

// configBundleOptions are the deploy options the conf settings give: every
// way to a bundle starts from them.
func configBundleOptions(g config.Config) deploy.Options {
	return deploy.Options{Services: confsettings.Of(g).ConfServices(), InstallRoot: confsettings.Of(g).ConfInstallRoot(), LabelPrefix: confsettings.Of(g).ConfLabelPrefix(), Tool: confsettings.Of(g).ConfTool()}
}

// exportBundles runs `dgs conf export <selector>... --bundle`.
func exportBundles(in io.Reader, out io.Writer, args []string, flags dgsapp.Flags, g config.Config) error {
	s := settings(g)
	where := flags.String("to")
	switch {
	case flags.String("zip") != "":
		return fmt.Errorf("--bundle writes a directory per instance; it does not take --zip")
	case where == "-":
		return fmt.Errorf("--bundle writes a directory per instance; it cannot write to stdout")
	case flags.String("format") != "":
		return fmt.Errorf("--format writes one document to stdout; --bundle does not")
	}
	opt, err := bundleOptions(flags, g)
	if err != nil {
		return err
	}
	if where == "" {
		where = s.ExportDir
	}
	if where == "" {
		return fmt.Errorf("no destination: give --to <dir>")
	}
	where = homepath.User(where)
	l, err := rcli.LoadValid(s)
	if err != nil {
		return err
	}
	r := engine.Renderer{Data: l, RootPath: s.Root, Secrets: engine.SecretsAt(s.Secrets)}
	instances, err := rcli.SelectTargets(&r, strings.Join(args, " "))
	if err != nil {
		return err
	}

	// Render and describe everything before building anything, so a bundle
	// that cannot be built stops the export before the first is written.
	files, err := r.RenderAll(instances)
	if err != nil {
		return err
	}
	dirs := bundleDirs(files)
	if len(dirs) == 0 {
		return fmt.Errorf("no matched instance has a manifest to build a bundle from")
	}
	described, err := describeBundles(files, opt)
	if err != nil {
		return err
	}

	var existing []string
	fmt.Fprintf(out, "%s in %s:\n", text.Plural(len(dirs), "bundle"), where)
	for _, dir := range dirs {
		suffix := ""
		if _, err := os.Lstat(filepath.Join(where, dir)); err == nil {
			existing = append(existing, dir)
			suffix = "  (rebuilds)"
		}
		fmt.Fprintf(out, "  %s/%s\n    %s\n", dir, suffix, described[dir])
	}
	fmt.Fprintln(out, "\nEach holds ctl and the rendered files, plaintext, with every credential in them.")

	// As for any export, --yes answers the question but does not decide
	// that replacing a bundle already on disk is what was meant.
	if len(existing) > 0 && !flags.Bool("overwrite") {
		if flags.Bool("yes") {
			return fmt.Errorf("%s already %s; pass --overwrite to rebuild %s",
				text.Plural(len(existing), "bundle"), exists(len(existing)), them(len(existing)))
		}
		ok := cliprompt.Confirm(in, out, fmt.Sprintf("%s already %s. Rebuild %s and build the rest? [y/N] ",
			text.Plural(len(existing), "bundle"), exists(len(existing)), them(len(existing))))
		if !ok {
			fmt.Fprintln(out, "nothing written")
			return nil
		}
	} else if !flags.Bool("yes") {
		ok := cliprompt.Confirm(in, out, "Build them? [y/N] ")
		if !ok {
			fmt.Fprintln(out, "nothing written")
			return nil
		}
	}

	// Replacing what is there was confirmed, by --overwrite or the
	// question, so a bundle built under another label prefix is rebuilt.
	opt.Relabel = len(existing) > 0
	results, err := writeBundles(r, instances, dirs, where, opt)
	rcli.ReportBundleAssets(out, results)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "wrote %s; copy one to its machine and run ./ctl install there\n", text.Plural(len(dirs), "bundle"))
	return nil
}
