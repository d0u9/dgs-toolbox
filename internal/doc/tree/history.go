package tree

import (
	"sort"
	"time"
)

// LogEntry is one event of one Item in the tree's log.
type LogEntry struct {
	Item  string       `json:"item"`
	Type  string       `json:"type"`
	Event HistoryEvent `json:"event"`
}

// Log is every Item's history in one list, newest first. Events whose time
// cannot be read go last. Events in the same second keep the order they were
// recorded in, reversed, so an Item's later one still comes first.
func Log(items []Item) []LogEntry {
	var out []LogEntry
	for _, item := range items {
		timeline := item.History
		for i := len(timeline) - 1; i >= 0; i-- {
			out = append(out, LogEntry{Item: item.ID, Type: item.Type, Event: timeline[i]})
		}
	}
	at := make([]time.Time, len(out))
	for i, e := range out {
		at[i], _ = time.Parse(time.RFC3339, e.Event.At)
	}
	index := make([]int, len(out))
	for i := range index {
		index[i] = i
	}
	sort.SliceStable(index, func(a, b int) bool { return at[index[a]].After(at[index[b]]) })
	sorted := make([]LogEntry, len(out))
	for i, j := range index {
		sorted[i] = out[j]
	}
	return sorted
}

// Exported is one PDF an export actually published.
type Exported struct {
	Item, Digest, Target, View string
}

// RecordExports adds an export event for each published PDF, reading and
// writing each Item's sidecar once however many of its PDFs were published,
// and no other Item's. progress, when given, hears each sidecar written.
func (st *Store) RecordExports(published []Exported, now time.Time, progress func(done, total int)) error {
	byID := map[string]*Item{}
	var changed []string
	for _, p := range published {
		item, seen := byID[p.Item]
		if !seen {
			found, err := st.loadItem(p.Item)
			if err != nil {
				return err
			}
			byID[p.Item], item = found, found
			if found != nil {
				changed = append(changed, p.Item)
			}
		}
		if item == nil {
			continue
		}
		item.History = append(item.History, HistoryEvent{
			At: now.Format(time.RFC3339), Action: "export", Digest: p.Digest, Target: p.Target, View: p.View,
		})
	}
	for n, id := range changed {
		if err := st.WriteItem(*byID[id]); err != nil {
			return err
		}
		if progress != nil {
			progress(n+1, len(changed))
		}
	}
	return nil
}
