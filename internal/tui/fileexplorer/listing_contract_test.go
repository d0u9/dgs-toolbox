package fileexplorer

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDirectoryAndCompletionContracts(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "Zulu"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Alpha.JPG", "alpha.txt", ".hidden.jpg"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("image"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	filter := Extensions("jpg")
	result := readDirectory(1, root, filter, false)().(directoryReadMsg)
	want := []directoryEntry{{name: "Zulu", isDir: true}, {name: "Alpha.JPG", size: 5}}
	if result.err != nil || len(result.entries) != len(want) {
		t.Fatalf("listing: %+v", result)
	}
	for i, entry := range result.entries {
		if entry.name != want[i].name || entry.isDir != want[i].isDir || !entry.isDir && entry.size != want[i].size {
			t.Fatalf("entry %d: %+v", i, entry)
		}
	}
	explorer := New(root, 50, 15, WithFilter(filter))
	got, err := explorer.pathCompletions(filepath.Join(root, "a"))
	if err != nil || !reflect.DeepEqual(got, []string{filepath.Join(root, "Alpha.JPG")}) {
		t.Fatalf("completion: %v, %v", got, err)
	}
}
