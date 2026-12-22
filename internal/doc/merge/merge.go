// Package merge brings another tree's Items, Templates and Outlines into a tree:
// a sub-tree made with init, or a Target read back through its export
// manifest. There is no common state to compare against, so Items are matched
// by what they are — the same ID, the same PDF for a record, the same type
// and distinguishing fields for a document — and anything both sides changed
// differently is a Conflict the owner resolves before anything is written.
package merge

import (
	"fmt"
	"maps"
	"path/filepath"
	"sort"
	"time"

	"dgs-toolbox/internal/doc/export"
	"dgs-toolbox/internal/doc/outline"
	"dgs-toolbox/internal/doc/tree"
)

// Template is a Template with the file it was read from, so a new one is
// copied as it was written, comments included.
type Template struct {
	tree.Template
	Data []byte
}

// Source is what is merged in.
type Source struct {
	Items     []tree.Item
	Templates []Template
	Outlines  []outline.Outline
	// PDF is where a revision's PDF is read from.
	PDF func(item tree.Item, digest string) string
	// Original is where an original image of item's PDF pdf is read from.
	Original func(item tree.Item, pdf string, original tree.Original) string
}

// FromTree reads a tree to merge in.
func FromTree(st *tree.Store) (Source, error) {
	if err := st.RequireFileWrites(); err != nil {
		return Source{}, err
	}
	items, err := st.LoadItems()
	if err != nil {
		return Source{}, err
	}
	parsed, err := st.LoadAllTemplates()
	if err != nil {
		return Source{}, err
	}
	var templates []Template
	for _, t := range parsed {
		data, err := st.DefinitionBytes(tree.TemplatesDir, t.Type)
		if err != nil {
			return Source{}, err
		}
		templates = append(templates, Template{t, data})
	}
	outlines, err := outline.Load(st)
	if err != nil {
		return Source{}, err
	}
	return Source{Items: items, Templates: templates, Outlines: outlines,
		Original: st.OriginalPath,
		PDF:      st.PDF}, nil
}

// FromTarget reads a Target back through its manifest: an Item for every ID
// it records, with the revisions exported. A Target carries no Templates or
// Outlines, and revisions it did not export are not in it.
func FromTarget(target string, now time.Time) (Source, error) {
	m, err := export.ReadManifest(target)
	if err != nil {
		return Source{}, err
	}
	if len(m.Files) == 0 {
		return Source{}, fmt.Errorf("%s records no exported files", filepath.Join(target, export.ManifestName))
	}
	entries := append([]export.Entry(nil), m.Files...)
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].Item != entries[j].Item {
			return entries[i].Item < entries[j].Item
		}
		return entries[i].Revision < entries[j].Revision
	})
	paths := map[string]string{}
	var items []tree.Item
	for _, e := range entries {
		paths[e.Item+"/"+e.Digest] = filepath.Join(target, filepath.FromSlash(e.Path))
		if len(items) == 0 || items[len(items)-1].ID != e.Item {
			items = append(items, tree.Item{ID: e.Item, Type: e.Type, Kind: tree.Kind(e.Kind)})
		}
		it := &items[len(items)-1]
		if hasDigest(*it, e.RevisionID) {
			continue
		}
		it.Revisions = append(it.Revisions, tree.Revision{Type: e.RevisionType, ID: e.RevisionID, Paper: e.RevisionID, Digest: e.Digest,
			Fields: maps.Clone(e.RevisionFields), Added: now.Format(time.RFC3339), Source: e.Path})
		if e.Head {
			it.Head = e.RevisionID
		}
	}
	// A Target without the HEAD revision takes the last one it has, and the
	// Item is what that revision says.
	for i := range items {
		items[i].Head = items[i].Current()
		if err := items[i].CheckRevisions(); err != nil {
			return Source{}, fmt.Errorf("%s: Item %s: %w", export.ManifestName, items[i].ID, err)
		}
		if head, ok := items[i].Revision(items[i].Head); ok {
			items[i].Type = head.Type
		}
		items[i].Fields = items[i].CurrentFields()
	}
	return Source{Items: items, PDF: func(item tree.Item, digest string) string { return paths[item.ID+"/"+digest] }}, nil
}
