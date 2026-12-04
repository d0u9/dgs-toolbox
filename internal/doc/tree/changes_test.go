package tree

import (
	"reflect"
	"testing"
	"time"
)

func TestStoreReportsOnlyPublishedChanges(t *testing.T) {
	root := t.TempDir()
	now := time.Unix(0, 0)
	if err := Init(root, now); err != nil {
		t.Fatal(err)
	}
	store, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	var changes [][]string
	store.ReportChanges(func(ids []string) { changes = append(changes, ids) })
	item := Item{ID: "ITEM-001", Type: "record", Kind: KindRecord}
	if err := store.WriteItem(item); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Trash("ITEM-002", now); err == nil {
		t.Fatal("trash succeeded for a missing item")
	}
	if _, err := store.Trash(item.ID, now); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(changes, [][]string{{item.ID}, {item.ID}}) {
		t.Fatalf("published changes: %v", changes)
	}
}
