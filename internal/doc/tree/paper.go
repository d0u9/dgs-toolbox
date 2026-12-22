package tree

import (
	"fmt"
	"slices"
	"time"
)

// A revision is one paper: a card issued, a renewal of it. Each snapshot
// names its revision by the ref of that revision's first snapshot, its
// Paper; every other snapshot of a revision is a correction of it. Only the
// owner begins a revision. See docs/apps/doc/index.md, "Revisions and their
// snapshots".

// paper is the revision a snapshot saved with m corrects: none when the
// owner confirmed a new one, else HEAD's.
func (m RevisionMetadata) paper(item Item) string {
	if m.NewRevision && item.Kind != KindRecord {
		return ""
	}
	return item.PaperOf(item.Current())
}

// correcting is the revision a snapshot made from ref corrects: none when
// the owner confirmed a new one.
func correcting(item Item, ref string, newRevision bool) string {
	if newRevision && item.Kind != KindRecord {
		return ""
	}
	return item.PaperOf(ref)
}

// settlePapers puts every snapshot of a record in its one revision.
func (i *Item) settlePapers() {
	if i.Kind != KindRecord {
		return
	}
	for n := range i.Revisions {
		i.Revisions[n].Paper = i.Revisions[0].ID
	}
}

// PaperOf is the Paper of the snapshot ref.
func (i Item) PaperOf(ref string) string {
	r, _ := i.Revision(ref)
	return r.Paper
}

// Papers are the Item's revisions, by Paper, in the order they began.
func (i Item) Papers() []string {
	var out []string
	for _, r := range i.Revisions {
		if !slices.Contains(out, r.Paper) {
			out = append(out, r.Paper)
		}
	}
	return out
}

// RevisionNumber is the number of the revision the snapshot ref belongs
// to, counting from 1 in the order revisions began; 0 for none.
func (i Item) RevisionNumber(ref string) int {
	return slices.Index(i.Papers(), i.PaperOf(ref)) + 1
}

// Latest is the current snapshot of each revision: HEAD for its own, the
// newest for every other.
func (i Item) Latest() map[string]bool {
	newest := map[string]string{}
	for _, r := range i.Revisions {
		newest[r.Paper] = r.ID
	}
	if head, ok := i.Revision(i.Current()); ok {
		newest[head.Paper] = head.ID
	}
	out := map[string]bool{}
	for _, ref := range newest {
		out[ref] = true
	}
	return out
}

// MakeRevision begins a revision with the correction ref: it and the
// snapshots of its revision after it in the list move to the new one.
func (st *Store) MakeRevision(id string, ref string, now time.Time) (Item, error) {
	return st.changePaper(id, ref, now, "make_revision", func(item *Item, from string) error {
		if item.Kind == KindRecord {
			return fmt.Errorf("a record has one revision")
		}
		if from == ref {
			return fmt.Errorf("snapshot %s already begins a revision", ref)
		}
		after := false
		for n, r := range item.Revisions {
			if r.Ref() == ref {
				after = true
			}
			if after && r.Paper == from {
				item.Revisions[n].Paper = ref
			}
		}
		return nil
	})
}

// MakeCorrection makes the revision ref begins part of the one before it.
func (st *Store) MakeCorrection(id string, ref string, now time.Time) (Item, error) {
	return st.changePaper(id, ref, now, "make_correction", func(item *Item, from string) error {
		if from != ref {
			return fmt.Errorf("snapshot %s is already a correction", ref)
		}
		papers := item.Papers()
		before := ""
		for n, p := range papers {
			if p == ref && n > 0 {
				before = papers[n-1]
			}
		}
		if before == "" {
			return fmt.Errorf("the first revision has none before it")
		}
		for n, r := range item.Revisions {
			if r.Paper == ref {
				item.Revisions[n].Paper = before
			}
		}
		return nil
	})
}

func (st *Store) changePaper(id string, ref string, now time.Time, action string, change func(*Item, string) error) (Item, error) {
	if err := st.Require(); err != nil {
		return Item{}, err
	}
	item, _, err := st.FindItem(id)
	if err != nil {
		return Item{}, err
	}
	if _, ok := item.Revision(ref); !ok {
		return Item{}, fmt.Errorf("unknown revision %s", ref)
	}
	if err := change(&item, item.PaperOf(ref)); err != nil {
		return Item{}, err
	}
	item.History = append(item.History, HistoryEvent{At: now.Format(time.RFC3339), Action: action, Digest: ref})
	return item, st.WriteItem(item)
}
