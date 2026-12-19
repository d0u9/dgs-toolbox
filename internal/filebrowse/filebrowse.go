// Package filebrowse lists a folder the way a file manager lists one, and
// names the places a file dialog offers down its side. It is the computation
// behind every open and save dialog dgs serves: plain values in, plain values
// out, so a web handler, a TUI and a test all call the same code.
//
// It does not read file contents or depend on HTTP or a user interface.
package filebrowse

import (
	"dgs-toolbox/internal/atomicfile"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// Entry is one row of a listing: a folder, or a file that passed the filter.
// Size is zero for a folder, and Modified is when it was last written.
type Entry struct {
	Name     string    `json:"name"`
	Path     string    `json:"path"`
	Size     int64     `json:"size,omitempty"`
	Modified time.Time `json:"modified,omitzero"`
	// Preview is how a dialog can show the file beside its listing, one
	// of the Preview kinds, or empty when it cannot.
	Preview string `json:"preview,omitempty"`
}

// Listing is one folder as a dialog draws it. Parent is empty at the root of
// the filesystem, so a dialog knows there is no folder above.
type Listing struct {
	Path   string  `json:"path"`
	Parent string  `json:"parent"`
	Dirs   []Entry `json:"dirs"`
	Files  []Entry `json:"files"`
}

// Options is what a caller may vary: which files are listed, and whether the
// entries a file manager keeps out of sight are shown.
type Options struct {
	// Extensions keeps only files with one of these suffixes, compared
	// without case and with or without the leading dot. Empty lists every
	// file, as a dialog's "All files" filter does.
	Extensions []string
	// Hidden lists entries whose name starts with a dot as well.
	Hidden bool
	// IncludeFile adds a caller's selection constraint to the extension filter.
	IncludeFile func(string) bool
	// LinkMetadata keeps metadata for the link itself, including dangling links.
	// A link that points to a directory is still navigable.
	LinkMetadata bool
}

// List reads one folder. A symlinked folder counts as a folder, and an entry
// that cannot be stat'ed is left out rather than failing the whole listing.
// Folders are always listed, whatever the filter: a dialog browses through
// them to reach the files it wants.
func List(dir string, options Options) (Listing, error) {
	path, err := filepath.Abs(dir)
	if err != nil {
		return Listing{}, err
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return Listing{}, err
	}
	wanted := suffixes(options.Extensions)
	listing := Listing{Path: path, Dirs: []Entry{}, Files: []Entry{}}
	for _, entry := range entries {
		name := entry.Name()
		if !options.Hidden && strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join(path, name)
		row, directory, ok := inspectEntry(full, entry, options.LinkMetadata)
		if !ok {
			continue
		}
		switch {
		case directory:
			listing.Dirs = append(listing.Dirs, row)
		case matches(name, wanted) && (options.IncludeFile == nil || options.IncludeFile(name)):
			row.Preview = PreviewKind(name)
			listing.Files = append(listing.Files, row)
		}
	}
	byName(listing.Dirs)
	byName(listing.Files)
	if parent := filepath.Dir(path); parent != path {
		listing.Parent = parent
	}
	return listing, nil
}

// inspectEntry classifies symlinks by their target and gives each dialog its
// choice of metadata when displaying the link itself.
func inspectEntry(full string, entry os.DirEntry, linkMetadata bool) (Entry, bool, bool) {
	row := Entry{Name: entry.Name(), Path: full}
	target, err := os.Stat(full)
	directory := entry.IsDir() || err == nil && target.IsDir()
	if linkMetadata {
		target, err = entry.Info()
	}
	if err == nil {
		row.Modified = target.ModTime()
		if !directory || linkMetadata {
			row.Size = target.Size()
		}
	}
	return row, directory, linkMetadata || err == nil
}

// suffixes normalises a filter to lower-case suffixes that start with a dot,
// so ".GPX", "gpx" and ".gpx" all mean the same filter.
func suffixes(extensions []string) []string {
	wanted := make([]string, 0, len(extensions))
	for _, ext := range extensions {
		ext = strings.ToLower(strings.TrimSpace(ext))
		if ext == "" {
			continue
		}
		if !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		wanted = append(wanted, ext)
	}
	return wanted
}

func matches(name string, wanted []string) bool {
	if len(wanted) == 0 {
		return true
	}
	lower := strings.ToLower(name)
	for _, ext := range wanted {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

// byName orders entries the way a reader reads them: case is ignored, so f
// sits beside F.
func byName(entries []Entry) {
	sort.Slice(entries, func(i, j int) bool {
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
}

// Place is one entry of the list down a dialog's side: what it is called and
// where it is.
type Place struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// homeFolders are the folders under the home directory worth offering, in the
// order they are listed.
var homeFolders = []string{"Desktop", "Documents", "Downloads", "Pictures", "Movies"}

// Places lists the folders to offer, the caller's root first when it is not
// the home directory: Home, the folders under it a document is likely to be
// in, and, on macOS, the mounted volumes an external disk shows up as. Only
// folders that are there are offered, and a folder listed twice is listed
// once.
func Places(root string) []Place {
	list := []Place{}
	seen := map[string]bool{}
	add := func(name, path string) {
		if path == "" {
			return
		}
		full, err := filepath.Abs(path)
		if err != nil || seen[full] {
			return
		}
		if info, err := os.Stat(full); err != nil || !info.IsDir() {
			return
		}
		seen[full] = true
		list = append(list, Place{Name: name, Path: full})
	}
	home, _ := os.UserHomeDir()
	if root != "" && home != "" && filepath.Clean(root) != filepath.Clean(home) {
		add(filepath.Base(root), root)
	}
	add("Home", home)
	for _, name := range homeFolders {
		if home != "" {
			add(name, filepath.Join(home, name))
		}
	}
	for _, volume := range volumes() {
		add(filepath.Base(volume), volume)
	}
	return list
}

// volumes are the mounted disks, so an external drive can be reached without
// typing its path. Only macOS lists them; elsewhere the list is empty, and
// the home folders are all that is offered.
func volumes() []string {
	if runtime.GOOS != "darwin" {
		return nil
	}
	entries, err := os.ReadDir("/Volumes")
	if err != nil {
		return nil
	}
	names := []string{}
	for _, entry := range entries {
		if name := entry.Name(); name[0] != '.' {
			names = append(names, filepath.Join("/Volumes", name))
		}
	}
	sort.Strings(names)
	return names
}

// A name typed into a dialog is one entry of the folder being browsed, never
// a path: a separator, an empty name, or a name that means somewhere else is
// refused rather than followed.
var (
	ErrEmptyName = errors.New("the name is empty")
	ErrPathName  = errors.New("a name cannot hold a path")
	ErrExists    = fmt.Errorf("something of that name is already there: %w", fs.ErrExist)
)

// CheckName says whether a typed name may be used inside a folder.
func CheckName(name string) error {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return ErrEmptyName
	case strings.ContainsAny(name, `/\`), name == "." || name == "..":
		return ErrPathName
	default:
		return nil
	}
}

// CreateFolder makes one folder inside parent and answers its path. A name
// already taken is refused: nothing on disk is replaced or merged.
func CreateFolder(parent, name string) (string, error) {
	dir, err := filepath.Abs(parent)
	if err != nil {
		return "", err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	created, err := CreateFolderIn(root, name)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, created), nil
}

// CreateFolderIn creates a single folder in an opened directory and returns
// its normalized name. The directory handle keeps the operation scoped there.
func CreateFolderIn(parent *os.Root, name string) (string, error) {
	if err := CheckName(name); err != nil {
		return "", err
	}
	name = strings.TrimSpace(name)
	if err := parent.Mkdir(name, 0o755); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return "", ErrExists
		}
		return "", err
	}
	return name, nil
}

// Rename gives a file or folder another name in the folder it is already in,
// and answers its new path. A name already taken is refused, so renaming
// never replaces anything.
func Rename(path, name string) (string, error) {
	if err := CheckName(name); err != nil {
		return "", err
	}
	full, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(full); err != nil {
		return "", err
	}
	target := filepath.Join(filepath.Dir(full), strings.TrimSpace(name))
	if target == full {
		return full, nil
	}
	err = atomicfile.Move(full, target)
	if errors.Is(err, os.ErrExist) {
		return "", ErrExists
	}
	if err != nil {
		return "", err
	}
	return target, nil
}

// Taken says whether a folder already holds this name, so a save dialog can
// say so before the server is asked to write.
func Taken(dir, name string) (bool, error) {
	if err := CheckName(name); err != nil {
		return false, err
	}
	full := filepath.Join(dir, strings.TrimSpace(name))
	_, err := os.Lstat(full)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	default:
		return false, err
	}
}

// Preview kinds: what a file dialog can show of a file beside its listing.
const (
	PreviewPDF   = "pdf"
	PreviewImage = "image"
	PreviewText  = "text"
)

// PreviewTextLimit is how much of a text file a preview reads: enough to
// recognise the file, never the whole of a large log.
const PreviewTextLimit = 64 << 10

var previewKinds = map[string]string{
	".pdf": PreviewPDF,
	".png": PreviewImage, ".jpg": PreviewImage, ".jpeg": PreviewImage, ".gif": PreviewImage, ".webp": PreviewImage,
	".txt": PreviewText, ".md": PreviewText, ".yaml": PreviewText, ".yml": PreviewText, ".json": PreviewText,
	".csv": PreviewText, ".gpx": PreviewText, ".xml": PreviewText, ".log": PreviewText,
}

// PreviewKind says how a file of this name can be previewed, by its
// extension without case, or "" when it cannot.
func PreviewKind(name string) string {
	return previewKinds[strings.ToLower(filepath.Ext(name))]
}
