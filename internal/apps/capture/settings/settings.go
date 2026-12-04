package settings

import (
	"dgs-toolbox/internal/config"
	"fmt"
	"path/filepath"
)

// Capture configures the Capture command. Route organizes a Capture through
// the Recipes and Actions of the organizer model rather than through configured
// destinations, so it has no settings of its own.
type Capture struct {
	Scan     CaptureScan     `json:"scan"`
	Archive  CaptureArchive  `json:"archive"`
	Obsidian CaptureObsidian `json:"obsidian"`
	Apple    CaptureApple    `json:"apple"`
	GPX      CaptureGPX      `json:"gpx"`
}

// CaptureGPX names the directory for daily Capture waypoint files.
type CaptureGPX struct {
	Root string `json:"root"`
}

// CaptureApple configures the Actions that write into Apple's apps.
type CaptureApple struct {
	Reminders CaptureReminders `json:"reminders"`
}

// CaptureReminders is how the reminder Actions write when a run does not say
// otherwise. List is a Reminders list's title; empty is Reminders' own default
// list. Radius is how close counts as arriving for a reminder at a place, in
// metres; zero is the organizer's default.
type CaptureReminders struct {
	List   string  `json:"list"`
	Radius float64 `json:"radius"`
}

// CaptureObsidian tells the Obsidian Actions where to write. Vault is an
// absolute path; the notes and folders are relative to it, so what an Action
// plans and records stays vault-relative and survives the vault moving. Each
// note an Action writes has an object of its own.
type CaptureObsidian struct {
	Vault string               `json:"vault"`
	Daily CaptureObsidianDaily `json:"daily"`
	// Timelines is the file defining every timeline, relative to the vault.
	// It is in the vault because the Obsidian plugin reads the same file.
	Timelines string `json:"timelines"`
	// Templates is the folder of entry templates, relative to the vault. It is
	// in the vault for the same reason: the plugin renders its entries with the
	// same files, so an entry reads the same whoever wrote it.
	Templates string `json:"templates"`
}

// DefaultCaptureObsidianTemplates is where the entry templates are looked for
// when obsidian.templates is not set.
const DefaultCaptureObsidianTemplates = "99 Toolkit/03 Entry Templates"

// CaptureObsidianDaily is the day's note. Note is where it lives, relative to
// the vault, written as a template over the date: "00 Daily Log/{{.Year}}/
// {{.Date}}.md". It is configured rather than read from the vault, because a
// vault says where the plugin in use puts notes, which is not the same
// question. Section is the heading a Capture is written under, and Images how
// its pictures are written beside the note.
type CaptureObsidianDaily struct {
	Note    string                `json:"note"`
	Section string                `json:"section"`
	Images  CaptureObsidianImages `json:"images"`
}

// CaptureObsidianImages says where a daily note's pictures go and how they are
// re-encoded. Folder is relative to the note's folder, as a template over the
// note; MaxSide is the longest side in pixels and Quality the JPEG quality,
// 1 to 100. Empty or zero is the organizer's default.
type CaptureObsidianImages struct {
	Folder  string `json:"folder"`
	MaxSide int    `json:"max_side"`
	Quality int    `json:"quality"`
}

// CaptureArchive is where an organized Capture is put away. It is a directory
// rather than a rule: what to keep and where to keep it is the reader's
// filing, not something this tool derives from the Capture.
type CaptureArchive struct {
	Root string `json:"root"`
	// Reject is where a Capture that is not worth keeping is set aside. A
	// second folder rather than a deletion: what a rejected Capture was is
	// still a question its own directory answers, and this tool does not
	// destroy what it did not produce.
	Reject string `json:"reject"`
}

type CaptureScan struct {
	Root      string `json:"root"`
	IndexFile string `json:"index_file"`
}

// CaptureArchiveFolders are the two directories Archive files into: where
// organized Captures are kept, and where the rest are set aside. Empty means
// the session opens without that folder: Archive browses to one rather than
// refusing, because where things are filed is decided once and then rarely
// again.
func (c View) CaptureArchiveFolders() (archive, reject string) {
	return c.Capture.Archive.Root, c.Capture.Archive.Reject
}

func (c View) CaptureScanSettings() (root, indexFile string) {
	indexFile = c.Capture.Scan.IndexFile
	if indexFile == "" {
		indexFile = "index.json"
	}
	return c.Capture.Scan.Root, indexFile
}

// CaptureWorkflowsDir is where Capture reads what a workflow keeps where, and
// CaptureRecipesDir where it reads the Recipes. The entry templates are not
// here: they are in the vault, at obsidian.templates, where the Obsidian
// plugin reads them too.
//
// Neither is configurable. The layout is the answer to "where does this
// installation keep its Capture configuration?", and a path for each would make
// that answer several paths to go and look up. --config moves the whole thing.
func (c View) CaptureWorkflowsDir() string { return c.captureDir("workflows") }

func (c View) CaptureRecipesDir() string { return c.captureDir("recipes") }

// CaptureMappingsDir is where Capture reads the mapping tables: one file per
// table, named after it.
func (c View) CaptureMappingsDir() string { return c.captureDir("mappings") }

func (c View) captureDir(name string) string {
	app := c.AppDir("capture")
	if app == "" {
		return ""
	}
	return filepath.Join(app, name)
}

// CaptureObsidian returns the Obsidian settings as configured. Defaults are
// applied by the organizer, which owns what they are; an unset vault is left
// empty rather than guessed, because writing into a directory nobody named is
// worse than refusing to write.
func (c View) CaptureObsidian() CaptureObsidian { return c.Capture.Obsidian }

// CaptureReminders returns the reminder settings as configured; the organizer
// applies the defaults, as it does for Obsidian's.
func (c View) CaptureReminders() CaptureReminders { return c.Capture.Apple.Reminders }

func checkCapture(c *Capture) error {
	_, indexFile := View{Capture: *c}.CaptureScanSettings()
	if filepath.Base(indexFile) != indexFile || indexFile == "." || indexFile == ".." {
		return fmt.Errorf("scan.index_file must be a filename, got %q", indexFile)
	}
	return nil
}

// Part is the configuration descriptor declared by this app.
var Part = config.NewPart("capture", func() Capture {
	return Capture{Scan: CaptureScan{IndexFile: "index.json"}, Obsidian: CaptureObsidian{Templates: DefaultCaptureObsidianTemplates}}
}, checkCapture)

type View struct {
	config.Config
	Capture
}

func Of(global config.Config) View { return View{Config: global, Capture: Part.Get(global)} }
