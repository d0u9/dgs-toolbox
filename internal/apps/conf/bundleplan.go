// This file plans and builds deploy bundles. The command line and the inspect
// page only ask and show: which bundles there are, where each one goes, which
// are rebuilt and how they are written is decided here.
package conf

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"dgs-toolbox/internal/text"
	"github.com/d0u9/rhumb/bundle"
	rcli "github.com/d0u9/rhumb/cli"
	"github.com/d0u9/rhumb/deploy"
	"github.com/d0u9/rhumb/engine"
)

// plannedBundle is one bundle: where its export is rendered, where it goes
// under the destination, and what will run it.
type plannedBundle struct{ source, dir, summary string }

// bundlePlan is every bundle of one export, ready to confirm and build.
type bundlePlan struct {
	rcli.Plan
	renderer  engine.Renderer
	instances []string
	where     string
	opt       deploy.Options
	bundles   []plannedBundle
}

// PlanBundles checks every bundle and its destination without writing. files
// are the instances' rendered files.
func PlanBundles(r engine.Renderer, instances []string, files []engine.File, target rcli.Destination, where string, opt deploy.Options) (bundlePlan, error) {
	sources := bundleDirs(files)
	if len(sources) == 0 {
		return bundlePlan{}, fmt.Errorf("no instance here has a manifest to build a bundle from")
	}
	described, err := describeBundles(files, opt)
	if err != nil {
		return bundlePlan{}, err
	}
	p := bundlePlan{renderer: r, instances: instances, where: where, opt: opt}
	for i, dir := range engine.BundleExport.Destinations(r.Data, sources) {
		p.bundles = append(p.bundles, plannedBundle{sources[i], dir, described[sources[i]]})
	}
	p.Plan, err = target.Plan(p.dirs(), deploy.IdentityFile, deploy.HostManagedFile)
	return p, err
}

func (p bundlePlan) dirs() []string {
	dirs := make([]string, len(p.bundles))
	for i, b := range p.bundles {
		dirs[i] = b.dir
	}
	return dirs
}

// replaces says whether building rebuilds a bundle already there.
func (p bundlePlan) replaces() bool { return len(p.Existing) > 0 }

func (p bundlePlan) existingNote() string {
	n := len(p.Existing)
	return fmt.Sprintf("%s already %s", text.Plural(n, "bundle"), exists(n))
}

// label is the bundle's directory as a confirmation lists it.
func (p bundlePlan) label(b plannedBundle) string {
	label := filepath.Clean(b.dir) + "/"
	if slices.Contains(p.Existing, b.dir) {
		label += "  (rebuilds)"
	}
	return label
}

// build writes the bundles. The caller has confirmed replacing any already
// there, so one built under another label prefix is rebuilt too.
func (p bundlePlan) build(ctx context.Context) ([]deploy.BuildResult, error) {
	opt := p.opt
	opt.Relabel = p.replaces()
	return p.PublishBundles(ctx, p.where, p.dirs(), func(root string) ([]deploy.BuildResult, error) {
		return p.write(ctx, root, opt)
	})
}

// write exports the instances into a private temporary directory and
// builds each bundle from there. The temporary export holds every credential
// in plaintext, so it is removed whatever happens.
func (p bundlePlan) write(ctx context.Context, root string, opt deploy.Options) ([]deploy.BuildResult, error) {
	tmp, err := os.MkdirTemp("", "dgs-conf-bundle-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	files, err := p.renderer.RenderAll(p.instances)
	if err != nil {
		return nil, err
	}
	if err := rcli.LocalTarget(tmp).WriteFiles(ctx, files, false); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var targets []deploy.BuildTarget
	for _, b := range p.bundles {
		targets = append(targets, deploy.BuildTarget{Source: filepath.Join(tmp, b.source), Destination: filepath.Join(root, b.dir)})
	}
	return deploy.BuildAll(targets, opt)
}

// bundleDirs is the export directory of every instance the files hold a
// manifest for.
func bundleDirs(files []engine.File) []string {
	var dirs []string
	for _, f := range files {
		if path.Base(f.Path) == bundle.ManifestFile {
			dirs = append(dirs, path.Dir(f.Path))
		}
	}
	sort.Strings(dirs)
	return dirs
}

// describeBundles says, per bundle directory, how its instance will run and
// where its program comes from, or refuses naming every bundle that cannot
// be built.
func describeBundles(files []engine.File, opt deploy.Options) (map[string]string, error) {
	out := map[string]string{}
	var bad []string
	for _, f := range files {
		if path.Base(f.Path) != bundle.ManifestFile {
			continue
		}
		dir := path.Dir(f.Path)
		m, err := bundle.Parse(f.Bytes)
		if err != nil {
			bad = append(bad, fmt.Sprintf("%s: %v", dir, err))
			continue
		}
		d := deploy.Describe(m, opt)
		if d.Err != nil {
			bad = append(bad, fmt.Sprintf("%s: %v", dir, d.Err))
			continue
		}
		parts := []string{d.Manager}
		if d.Platform != "" {
			parts = append(parts, d.Platform)
		}
		if d.Binary != "" {
			parts = append(parts, d.Binary)
		}
		parts = append(parts, d.Plan...)
		out[dir] = strings.Join(parts, " · ")
	}
	if len(bad) > 0 {
		return nil, fmt.Errorf("%s cannot be built: %s", text.Plural(len(bad), "bundle"), strings.Join(bad, "; "))
	}
	return out, nil
}
