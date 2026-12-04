package front_door

import (
	"sort"
	"strings"
)

// rulesFromFiles is the files an override's `rulesFrom` narrowed to the same house sets: linted by those sets' rules
// alone, every other rule off for them (#xm60qr6). They are among the files checked, since lint read them, and they
// are no gap, since the narrowing is a ruling with its reason; what they are not is fully linted, and this is what
// says so.
type rulesFromFiles struct {
	RulesFrom []string `json:"rulesFrom"`
	Files     int      `json:"files"`
}

// rulesFromFilesOf is the walk's count of narrowed files (program.Coverage.FilesNarrowed, keyed by the sets joined
// with ", "), one entry a narrowing, sorted by its sets so two runs print alike, nil when nothing was narrowed.
func rulesFromFilesOf(filesNarrowed map[string]int) []rulesFromFiles {
	var entries []rulesFromFiles
	for sets, files := range filesNarrowed {
		entries = append(entries, rulesFromFiles{RulesFrom: strings.Split(sets, ", "), Files: files})
	}
	sort.Slice(entries, func(first, second int) bool {
		return strings.Join(entries[first].RulesFrom, ", ") < strings.Join(entries[second].RulesFrom, ", ")
	})
	return entries
}

// rulesFromSegments is the footer's words for each narrowing, and the coverage account's:
//
//	3 files linted by cohere:adamic alone (overrides rulesFrom)
func rulesFromSegments(entries []rulesFromFiles) []string {
	segments := make([]string, 0, len(entries))
	for _, entry := range entries {
		segments = append(segments, counted(entry.Files, "file", "files")+" linted by "+
			strings.Join(entry.RulesFrom, ", ")+" alone (overrides rulesFrom)")
	}
	return segments
}
