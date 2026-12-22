package tree

import "maps"

// testStoreAt preserves unchecked package-internal fixtures, including the
// tests that assert operations fail after a marker is missing.
func testStoreAt(root string) *Store { return at(root) }

// settled fills in what a stored sidecar always has, as treetest.Item does;
// that package imports this one, so its helper cannot be used here.
func settled(item Item) Item {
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
			r.ID = r.Digest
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

func settledAll(items []Item) []Item {
	for i := range items {
		items[i] = settled(items[i])
	}
	return items
}
