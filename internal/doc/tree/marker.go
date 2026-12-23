// Package tree is a dgs doc tree on disk: its marker, its Templates, and the
// Items kept in it as sidecars beside their PDFs. The layout is in
// docs/apps/doc/index.md.
package tree

import (
	"dgs-toolbox/internal/atomicfile"
	"dgs-toolbox/internal/doc/layout"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// MarkerName is the file that proves a folder is a by-Item doc tree.
const MarkerName = "dgs-doctree.yaml"

// MetaDir holds everything an in-place tree keeps — its marker (MetaMarker),
// change mark, sidecars, definitions and trash — so the root holds only the
// owner's files. A by-Item tree keeps them at the root.
const (
	MetaDir    = "_dgs"
	MetaMarker = "tree.yaml"
)

// metaOf is where root's tree keeps its metadata: MetaDir when its marker is
// there, else the root. Both markers present is an error.
func metaOf(root string) (string, error) {
	_, errMeta := os.Stat(filepath.Join(root, MetaDir, MetaMarker))
	_, errRoot := os.Stat(filepath.Join(root, MarkerName))
	switch {
	case errMeta == nil && errRoot == nil:
		return "", fmt.Errorf("%s: both %s and %s exist; keep one", root, MarkerName, filepath.Join(MetaDir, MetaMarker))
	case errMeta == nil:
		return filepath.Join(root, MetaDir), nil
	}
	return root, nil
}

func markerPath(meta, root string) string {
	if meta != root {
		return filepath.Join(meta, MetaMarker)
	}
	return filepath.Join(root, MarkerName)
}

// MarkerVersion is the one tree format this build reads and creates.
const MarkerVersion = 1

// TemplatesDir and ItemsDir are the two folders a tree keeps.
const (
	TemplatesDir = "templates"
	ItemsDir     = "items"
)

// Marker is the content of the marker file.
type Marker struct {
	Version   int     `yaml:"version"`
	CreatedAt string  `yaml:"created_at"`
	Layout    *string `yaml:"layout,omitempty"`
}

// ErrNotATree is returned when the marker is missing. Nothing writes into a
// folder without one, and only Init creates it: a NAS that failed to mount must
// not quietly become a second, empty tree on the local disk.
var ErrNotATree = errors.New("not a doc tree: no marker file")

// ReadMarker reads root's marker.
func readMarker(root string) (Marker, error) {
	meta, err := metaOf(root)
	if err != nil {
		return Marker{}, err
	}
	path := markerPath(meta, root)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Marker{}, fmt.Errorf("%w: %s", ErrNotATree, path)
		}
		return Marker{}, err
	}
	// A yaml.Node distinguishes an omitted layout from an explicitly empty or
	// null one. Only the scalar in-place name is supported.
	var raw struct {
		Version   int       `yaml:"version"`
		CreatedAt string    `yaml:"created_at"`
		Layout    yaml.Node `yaml:"layout"`
	}
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return Marker{}, fmt.Errorf("%s: %w", path, err)
	}
	marker := Marker{Version: raw.Version, CreatedAt: raw.CreatedAt}
	if raw.Layout.Kind != 0 {
		name := ""
		marker.Layout = &name
		if raw.Layout.Kind == yaml.ScalarNode && raw.Layout.Tag == "!!str" {
			*marker.Layout = raw.Layout.Value
		}
	}
	if marker.Version != MarkerVersion {
		return Marker{}, fmt.Errorf("%s: version %d, not %d", path, marker.Version, MarkerVersion)
	}
	return marker, nil
}

// Require returns an error unless root is a doc tree.
func (st *Store) Require() error {
	if st == nil {
		return ErrNotATree
	}
	marker, err := readMarker(st.root)
	if err == nil {
		var selected layout.Selection
		selected, err = selectLayout(marker)
		if err == nil {
			if st.layout.Name != selected.Name {
				return fmt.Errorf("tree layout changed after opening; reopen the tree")
			}
		}
	}
	return err
}

// Init creates a by-Item tree. Report observers receive paths after success.
func Init(root string, now time.Time, report ...func(string)) error {
	return InitWithLayout(root, now, "", report...)
}

// InitWithLayout creates a tree with a layout selected once at initialization.
// Empty selects by-Item; in-place is the only other supported layout.
func InitWithLayout(root string, now time.Time, name string, report ...func(string)) error {
	marker := Marker{Version: MarkerVersion, CreatedAt: now.Format(time.RFC3339)}
	if name != "" {
		marker.Layout = &name
	}
	selected, err := selectLayout(marker)
	if err != nil {
		return err
	}
	var before []Template
	if len(report) > 0 {
		before, _ = at(root).LoadTemplates()
	}
	if _, err := metaOf(root); err != nil {
		return err
	}
	meta := root
	if selected.SeparateMeta {
		meta = filepath.Join(root, MetaDir)
		if _, err := os.Stat(filepath.Join(root, MarkerName)); err == nil {
			return fmt.Errorf("%s: already a doc tree", root)
		}
	} else if _, err := os.Stat(filepath.Join(root, MetaDir, MetaMarker)); err == nil {
		return fmt.Errorf("%s: already a doc tree", root)
	}
	if err := os.MkdirAll(meta, 0o755); err != nil {
		return err
	}
	data, err := yaml.Marshal(marker)
	if err != nil {
		return err
	}
	path := markerPath(meta, root)
	// Staged and then named: a failed write leaves no marker that would read
	// as a tree.
	if err := atomicfile.Create(path, data, 0, atomicfile.Options{Mode: 0o644, Durability: atomicfile.Truth}); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("%s: already a doc tree", root)
		}
		return err
	}
	if selected.CreateItemsDir {
		if err := os.MkdirAll(filepath.Join(meta, ItemsDir), 0755); err != nil {
			return err
		}
	}
	templates := filepath.Join(meta, TemplatesDir)
	if err := os.MkdirAll(templates, 0o755); err != nil {
		return err
	}
	existing, err := filepath.Glob(filepath.Join(templates, "*.yaml"))
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		for _, notify := range report {
			notify(path)
			if len(before) == 0 {
				notify(filepath.Join(templates, "id_card.yaml"))
			}
		}
		return nil
	}
	example := ExampleTemplate
	if selected.LockExample {
		example = strings.Replace(example, "type: id_card\n", "type: id_card\nlocked: true              # changed identity papers must be restored, not revised\n", 1)
	}
	if err := atomicfile.Create(filepath.Join(templates, "id_card.yaml"), []byte(example), 0, atomicfile.Options{Mode: 0o644, Durability: atomicfile.Truth}); err != nil {
		return err
	}
	for _, notify := range report {
		notify(path)
		if len(before) == 0 {
			notify(filepath.Join(templates, "id_card.yaml"))
		}
	}
	return nil
}

// ExampleTemplate is what Init writes into an empty templates folder, so a new
// tree has something to import with and a file to copy for the next type.
const ExampleTemplate = `# A Template: the fields asked for when a PDF of this type is imported.
# Copy this file to add a type; the file name is the type.
type: id_card
description: Identity cards and household registers
kind: document            # document: revisions and HEAD; record: one PDF
fields:
  - key: owner
    required: true
    distinguishing: true  # type + the distinguishing fields are unique
  - key: country
    type: country         # cn, CHN, China, 中国 are all kept as one
    format: zh            # zh 中国, en China, alpha2 CN, alpha3 CHN
    required: true
    distinguishing: true
  - key: number
    per_revision: true    # a renewed card has its own; adding it asks again
    pattern: '(\d{17}[\dXx])'   # suggested from the recognised text
  - key: expires
    per_revision: true
    patterns:             # tried in order; the first date found is suggested
      - '[-－—–一~～至]\s*(\d{4}[.\-/]\d{2}[.\-/]\d{2}|长期)'   # 2016.01.01-2036.01.01; 一 — － as recognised
      - '(?i)(?:expiry|expires|date of expiry|valid until)\W*(\d{1,2}[./-]\d{1,2}[./-]\d{4})'   # Expiry: 03/04/2031
defaults: {}
`
