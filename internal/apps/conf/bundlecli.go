// This file is the command line's two ways to a deploy bundle:
// `dgs conf bundle`, which is `rhumb deploy build` over an export already on
// disk, and `dgs conf export --bundle`, the inspect page's Bundle format,
// where a selector chooses the instances and each one whose export has a
// manifest becomes a bundle.
package conf

import (
	"context"
	confsettings "dgs-toolbox/internal/apps/conf/settings"
	"dgs-toolbox/internal/text"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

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
	target, err := s.Target(where, flags.String("to") != "")
	if err != nil {
		return err
	}
	defer target.Close()
	plan, err := PlanBundles(r, instances, files, target, where, opt)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "%s in %s:\n", text.Plural(len(plan.bundles), "bundle"), where)
	for _, b := range plan.bundles {
		fmt.Fprintf(out, "  %s\n    %s\n", plan.label(b), b.summary)
	}
	fmt.Fprintln(out, "\nEach holds ctl and the rendered files, plaintext, with every credential in them.")

	// As for any export, --yes answers the question but does not decide
	// that replacing a bundle already on disk is what was meant.
	ok, err := confirmBundles(in, out, flags, plan)
	if err != nil {
		return err
	}
	if !ok {
		if flags.Bool("yes") {
			return fmt.Errorf("%s; pass --overwrite to rebuild %s", plan.existingNote(), them(len(plan.Existing)))
		}
		fmt.Fprintln(out, "nothing written")
		return nil
	}
	// An interrupt ends in an error, so the plaintext staging is removed.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	results, err := plan.build(ctx)
	rcli.ReportBundleAssets(out, results)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "wrote %s; run ./ctl install on the target machine\n", text.Plural(len(plan.bundles), "bundle"))
	return nil
}

func confirmBundles(in io.Reader, out io.Writer, flags dgsapp.Flags, plan bundlePlan) (bool, error) {
	replaces := plan.replaces() && !flags.Bool("overwrite")
	if flags.Bool("yes") {
		return !replaces, nil
	}
	prompt, approve := "Build them? [y/N] ", "--yes"
	if replaces {
		prompt = fmt.Sprintf("%s. Rebuild %s and build the rest? [y/N] ", plan.existingNote(), them(len(plan.Existing)))
		approve = "--overwrite --yes"
	}
	return rcli.Confirm(in, out, prompt, approve)
}
