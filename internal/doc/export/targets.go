package export

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"dgs-toolbox/internal/doc/outline"
	"dgs-toolbox/internal/doc/snapshot"
	"dgs-toolbox/internal/doc/tree"
	"dgs-toolbox/internal/doc/view"
	"dgs-toolbox/internal/homepath"
)

// Job is one folder to export an Outline into, or, without one, the files
// Combined planned already, which Owner owns in the manifest.
type Job struct {
	Outline  *outline.Outline
	Fixed    []snapshot.Snapshot
	Owner    string
	Combined view.Combined
	Path     string
}

// Name is the Outline's name, or empty for a job without one.
func (j Job) Name() string {
	if j.Outline == nil {
		return ""
	}
	return j.Outline.Name
}

// JobPlan is what exporting a Job would do, and what stops it.
type JobPlan struct {
	Name  string   `json:"name"`
	Path  string   `json:"path"`
	Views []string `json:"views"`
	// Combined is what was planned together: each part's missing keys and
	// clashes, and the clashes between them.
	Combined view.Combined `json:"combined"`
	Plan     Plan          `json:"plan"`
	// Problems are what stops the Job besides missing keys, clashes and
	// blocked files: a Target that overlaps the tree or another Target, or a
	// manifest that cannot be read.
	Problems []string `json:"problems"`
}

// Ready reports whether the Job may be written: nothing missing, no clash,
// no blocked file and no other problem.
func (j JobPlan) Ready() bool {
	return j.Combined.Complete() && len(j.Plan.Blocked) == 0 && len(j.Problems) == 0
}

// Jobs is one Job per Outline named, or, when none is, per one with
// something to export and a folder. Each goes to the folder chosen for it
// this time, else its own folder with ~ made home. A name the tree lacks,
// an Outline that mounts nothing, or no folder, is a problem.
func Jobs(outlines []outline.Outline, snapshots []snapshot.Snapshot, chosen map[string]string, home string, names []string) ([]Job, []string) {
	var problems []string
	folder := func(o outline.Outline) string {
		if f := chosen[o.Name]; f != "" {
			return filepath.Clean(f)
		}
		if o.Folder != "" {
			return filepath.Clean(homepath.Expand(o.Folder, home))
		}
		return ""
	}
	byName := map[string]outline.Outline{}
	for _, o := range outlines {
		byName[o.Name] = o
	}
	if len(names) == 0 {
		for _, o := range outlines {
			if len(o.Mount) > 0 && folder(o) != "" {
				names = append(names, o.Name)
			}
		}
		sort.Strings(names)
	}
	var jobs []Job
	for _, name := range names {
		o, ok := byName[name]
		switch {
		case !ok:
			problems = append(problems, "no Outline named "+name)
		case len(o.Mount) == 0:
			problems = append(problems, "the Outline "+name+" has no rule and no Snapshot")
		case folder(o) == "":
			problems = append(problems, "choose a folder for "+name+": it has none of its own")
		default:
			jobs = append(jobs, Job{Outline: &o, Fixed: snapshots, Path: folder(o)})
		}
	}
	return jobs, problems
}

// PlanJobs plans every Job against the same Items, so a run of several is
// checked as a whole before anything is written: each Target against the
// tree, the Targets against each other, and every wanted path against what
// is on disk.
func PlanJobs(ctx context.Context, st *tree.Store, jobs []Job, items []tree.Item, at ...time.Time) ([]JobPlan, error) {
	now := time.Now()
	if len(at) > 0 {
		now = at[0]
	}
	templates, err := st.LoadTemplates()
	if err != nil {
		return nil, err
	}
	names := view.TypesOf(templates)
	out := make([]JobPlan, len(jobs))
	for i, j := range jobs {
		p := JobPlan{Name: j.Name(), Path: j.Path, Views: []string{j.Owner}, Combined: j.Combined, Problems: []string{}}
		if err := CheckTarget(st, j.Path); err != nil {
			p.Problems = append(p.Problems, err.Error())
		}
		for k, other := range jobs {
			if k != i && (within(j.Path, other.Path) || within(other.Path, j.Path)) {
				p.Problems = append(p.Problems, fmt.Sprintf("the folder %s overlaps %s's, %s", j.Path, label(other), other.Path))
			}
		}
		var directories []string
		if j.Outline != nil {
			g, err := outline.Group(*j.Outline, j.Fixed, items, names, now)
			if err != nil {
				return nil, err
			}
			p.Views, p.Combined = []string{j.Outline.Name}, g.Combined
			for _, l := range g.Lost {
				p.Problems = append(p.Problems, l.Path+": "+l.Why)
			}
			directories = folders(g.Root)
			p.Problems = append(p.Problems, notDirectories(j.Path, directories)...)
		}
		for n, f := range p.Combined.Files {
			p.Combined.Files[n].View = p.Views[0]
			if _, err := st.ReadFile(f.Item, f.Digest); err != nil {
				p.Problems = append(p.Problems, err.Error())
			}
		}
		p.Plan = Plan{Add: []Action{}, Replace: []Action{}, Remove: []Action{}, Keep: []Action{}, Left: []Action{}, Blocked: []Action{}}
		if len(p.Problems) == 0 {
			plan, err := Compute(ctx, j.Path, p.Views, p.Combined.Files)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if err != nil {
				p.Problems = append(p.Problems, err.Error())
			}
			plan.Directories = directories
			p.Plan = plan
		}
		out[i] = p
	}
	return out, nil
}

// folders is the path of every folder under n.
func folders(n *outline.Node) []string {
	var out []string
	if n.Path != "" {
		out = append(out, n.Path)
	}
	for _, c := range n.Children {
		out = append(out, folders(c)...)
	}
	return out
}

// notDirectories is a problem for each of directories that target holds as
// something else. A target not there yet has none.
func notDirectories(target string, directories []string) []string {
	root, err := os.OpenRoot(target)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return []string{err.Error()}
	}
	defer root.Close()
	var problems []string
	for _, dir := range directories {
		info, err := root.Stat(filepath.FromSlash(dir))
		if err != nil && !os.IsNotExist(err) {
			problems = append(problems, err.Error())
		}
		if err == nil && !info.IsDir() {
			problems = append(problems, dir+" is not a directory")
		}
	}
	return problems
}

func label(j Job) string {
	if j.Outline != nil {
		return "the Outline " + j.Outline.Name
	}
	return filepath.Base(j.Path)
}

// Other is another tree kept on the same machine.
type Other struct {
	Name string
	Root string
}

// AgainstOthers adds to each plan a folder inside another tree, or holding
// one: an export there would write into that tree.
func AgainstOthers(plans []JobPlan, others []Other) {
	for i := range plans {
		p := &plans[i]
		for _, o := range others {
			if within(o.Root, p.Path) || within(p.Path, o.Root) {
				p.Problems = append(p.Problems, fmt.Sprintf("the folder %s overlaps the tree %s, %s", p.Path, o.Name, o.Root))
			}
		}
	}
}
