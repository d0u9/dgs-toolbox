package tree

import "dgs-toolbox/internal/atomicfile"

// ReportChanges registers an observer before the Store is used. A successful
// publication reports its affected item IDs, or an empty list for a change
// outside the items. It reports each publication even if a later write fails.
func (st *Store) ReportChanges(observer func(ids []string)) {
	st.changes = observer
}

func (st *Store) reportChange(err error, ids ...string) error {
	if st.changes != nil && (err == nil || atomicfile.WasPublished(err)) {
		st.changes(ids)
	}
	return err
}
