// Package treetest completes the Items tests write by hand.
package treetest

import (
	"maps"

	"dgs-toolbox/internal/doc/tree"
)

// Item is item with what a stored sidecar always has filled in where the
// test left it out: each revision's ID (its PDF digest, a name easy to
// assert on), type, paper and whole fields, and HEAD, the last revision.
func Item(item tree.Item) tree.Item {
	return complete(item, func(r tree.Revision) string { return r.Digest })
}

// Hashed is Item with each ID the snapshot's real content hash.
func Hashed(item tree.Item) tree.Item {
	return complete(item, func(r tree.Revision) string { return tree.SnapshotID(r.Type, r.Fields, r.Digest) })
}

// Items is Item for each of items.
func Items(items []tree.Item) []tree.Item {
	for i := range items {
		items[i] = Item(items[i])
	}
	return items
}

func complete(item tree.Item, id func(tree.Revision) string) tree.Item {
	for n := range item.Revisions {
		r := &item.Revisions[n]
		if r.Type == "" {
			r.Type = item.Type
		}
		fields := map[string]string{}
		maps.Copy(fields, item.Fields)
		maps.Copy(fields, r.Fields)
		r.Fields = fields
		if r.ID == "" {
			r.ID = id(*r)
		}
		if r.Paper == "" {
			r.Paper = r.ID
		}
	}
	if len(item.Revisions) > 0 && item.Head == "" {
		item.Head = item.Revisions[len(item.Revisions)-1].ID
	}
	return item
}
