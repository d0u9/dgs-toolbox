package filebrowse

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"dgs-toolbox/internal/homepath"
	"unicode/utf8"
)

// Complete returns matching folder paths and their common prefix. Relative
// paths start at base; ~ names the current user's home. No shell is executed.
func Complete(path, base string) ([]string, string, error) {
	dir, prefix := filepath.Split(path)
	if path == "~" {
		dir, prefix = "~/", ""
	}
	dir, err := ResolvePath(dir, base)
	if err != nil {
		return nil, "", err
	}
	options := Options{IncludeFile: func(string) bool { return false }}
	entries, err := CompletionEntries(dir, prefix, options, ExactPrefix)
	if err != nil {
		return nil, "", err
	}
	matches := make([]string, 0, len(entries))
	for _, entry := range entries {
		matches = append(matches, entry.Path+string(os.PathSeparator))
	}
	common := ""
	if len(matches) > 0 {
		common = matches[0]
		for _, match := range matches[1:] {
			for !strings.HasPrefix(match, common) {
				_, n := utf8.DecodeLastRuneInString(common)
				common = common[:len(common)-n]
			}
		}
	}
	return matches, common, nil
}

// CompletionMode chooses exact prefixes or case-folded prefixes with a
// fuzzy fallback. The prefix always controls hidden entries.
type CompletionMode int

const (
	ExactPrefix CompletionMode = iota
	FoldedPrefixWithFuzzyFallback
)

// Completion is one path candidate and whether to append a separator.
type Completion struct {
	Entry
	Directory bool
}

// CompletionEntries finds candidates in dir. Within each matching tier
// directories come before files; equal scores keep the listing order.
func CompletionEntries(dir, prefix string, options Options, mode CompletionMode) ([]Completion, error) {
	options.Hidden = strings.HasPrefix(prefix, ".")
	listing, err := List(dir, options)
	if err != nil {
		return nil, err
	}
	if mode == FoldedPrefixWithFuzzyFallback {
		prefix = strings.ToLower(prefix)
	}
	var direct []Completion
	type scored struct {
		Completion
		score int
	}
	var fuzzy []scored
	for _, group := range []struct {
		entries   []Entry
		directory bool
	}{{listing.Dirs, true}, {listing.Files, false}} {
		for _, entry := range group.entries {
			candidate := Completion{Entry: entry, Directory: group.directory}
			name := entry.Name
			if mode == FoldedPrefixWithFuzzyFallback {
				name = strings.ToLower(name)
			}
			if strings.HasPrefix(name, prefix) {
				direct = append(direct, candidate)
			} else if mode == FoldedPrefixWithFuzzyFallback {
				if score, ok := completionScore(prefix, name); ok {
					fuzzy = append(fuzzy, scored{Completion: candidate, score: score})
				}
			}
		}
	}
	if len(direct) > 0 {
		return direct, nil
	}
	sort.SliceStable(fuzzy, func(i, j int) bool {
		if fuzzy[i].Directory != fuzzy[j].Directory {
			return fuzzy[i].Directory
		}
		return fuzzy[i].score > fuzzy[j].score
	})
	for _, candidate := range fuzzy {
		direct = append(direct, candidate.Completion)
	}
	return direct, nil
}

func completionScore(query, candidate string) (int, bool) {
	queryRunes := []rune(strings.ToLower(query))
	candidateRunes := []rune(strings.ToLower(candidate))
	if len(queryRunes) == 0 {
		return 0, true
	}
	score, queryIndex, previous := 0, 0, -2
	for index, character := range candidateRunes {
		if queryIndex >= len(queryRunes) || character != queryRunes[queryIndex] {
			continue
		}
		score += 10
		if index == previous+1 {
			score += 6
		}
		if index == 0 || strings.ContainsRune("_- .", candidateRunes[index-1]) {
			score += 8
		}
		previous = index
		queryIndex++
	}
	return score - len(candidateRunes), queryIndex == len(queryRunes)
}

// ResolvePath expands ~ and resolves a relative path against base.
func ResolvePath(path, base string) (string, error) {
	trailing := strings.HasSuffix(path, string(os.PathSeparator)) || path == ""
	home, err := os.UserHomeDir()
	path, expandedHome := homepath.ExpandWith(path, home, func(home, suffix string) string {
		return home + string(os.PathSeparator) + strings.TrimLeft(suffix, `/\`)
	})
	if expandedHome && err != nil {
		return "", err
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(base, path)
	}
	if trailing && !strings.HasSuffix(path, string(os.PathSeparator)) {
		path += string(os.PathSeparator)
	}
	return path, nil
}
