package organizer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"dgs-toolbox/internal/apps/capture/indexschema"
)

type ScannedCapture struct {
	Capture
	Files  []string
	Record Record
}

type InvalidCapture struct{ Name, Reason string }

// ScanCaptures reads one directory of Captures. It is the whole of what makes a
// folder a Capture — an index file that validates — and it is shared rather
// than repeated, because Archive reads the folders it files into with the same
// rule the Capture root is read by: a Capture is a Capture wherever it sits.
//
// A folder that is not a Capture — no index file, or one that does not
// validate — is returned as invalid, with why, rather than left out unsaid: a
// Capture that vanishes from the list is one nobody knows to fix.
func ScanCaptures(root, indexFile string) ([]ScannedCapture, []InvalidCapture, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, nil, err
	}
	captures := make([]ScannedCapture, 0)
	var invalid []InvalidCapture
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		// A hidden folder is the system's or a sync client's, not a Capture
		// someone lost, so it is never reported.
		report := func(reason string) {
			if !strings.HasPrefix(entry.Name(), ".") {
				invalid = append(invalid, InvalidCapture{Name: entry.Name(), Reason: reason})
			}
		}
		manifest := filepath.Join(root, entry.Name(), indexFile)
		info, err := os.Lstat(manifest)
		if errors.Is(err, os.ErrNotExist) {
			report("no " + indexFile)
			continue
		}
		if err != nil {
			report(err.Error())
			continue
		}
		if !info.Mode().IsRegular() {
			report(indexFile + " is not a regular file")
			continue
		}
		index, err := indexschema.ReadFile(manifest)
		if err != nil {
			report(strings.TrimPrefix(err.Error(), "validate index: "))
			continue
		}
		capturePath := filepath.Join(root, entry.Name())
		record, _, err := ReadRecord(capturePath)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", entry.Name(), err)
		}
		captures = append(captures, ScannedCapture{
			Capture: Capture{Path: capturePath, Name: entry.Name(), Index: index},
			Files:   captureFiles(capturePath, indexFile, index.Attachments), Record: record,
		})
	}
	sort.Slice(captures, func(i, j int) bool { return strings.ToLower(captures[i].Name) < strings.ToLower(captures[j].Name) })
	return captures, invalid, nil
}

func captureFiles(capturePath, indexFile string, attachments []indexschema.Attachment) []string {
	files := []string{indexFile}
	seen := map[string]struct{}{filepath.Clean(indexFile): struct{}{}}
	// The organizer's own record is a real file in the directory and belongs in
	// the tree beside the index, even though no attachment refers to it.
	if info, err := os.Lstat(filepath.Join(capturePath, RecordFilename)); err == nil && info.Mode().IsRegular() {
		files = append(files, RecordFilename)
		seen[RecordFilename] = struct{}{}
	}
	for _, attachment := range attachments {
		if attachment.Kind == "null" || attachment.Name == "" {
			continue
		}
		name := filepath.Clean(attachment.Name)
		if filepath.IsAbs(name) || filepath.Base(name) != name || name == "." || name == ".." {
			continue
		}
		if _, duplicate := seen[name]; duplicate {
			continue
		}
		info, err := os.Lstat(filepath.Join(capturePath, name))
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		seen[name] = struct{}{}
		files = append(files, name)
	}
	return files
}
