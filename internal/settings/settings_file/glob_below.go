package settings_file

import "strings"

// GlobBelow is pattern, a glob relative to some directory, read from prefix, a slash path below that directory: a
// glob relative to prefix that matches a path exactly when pattern matches prefix/path. False when pattern matches
// nothing below prefix, as `src/**` matches nothing below `web`. A reader that walks a directory below the settings
// file that wrote the pattern matches its own relative paths through this, so `web/generated/**` read from `web`
// is `generated/**` (#r1wsj43).
//
// Each brace alternative is read on its own, and the alternatives that reach below prefix are joined as one brace,
// as `**/a/**` read from `a` is `{**,**/a/**}`: `**` may take prefix's segment or leave it to what follows.
func GlobBelow(pattern string, prefix string) (string, bool) {
	prefixSegments := SplitPath(prefix)
	if len(prefixSegments) == 0 {
		return pattern, true
	}
	seen := map[string]bool{}
	var below []string
	for _, alternative := range expandBraces(pattern) {
		for _, remaining := range segmentsBelow(SplitPath(alternative), prefixSegments) {
			// A pattern spent on prefix itself matches prefix and nothing below it.
			if len(remaining) == 0 {
				continue
			}
			joined := strings.Join(remaining, "/")
			if !seen[joined] {
				seen[joined] = true
				below = append(below, joined)
			}
		}
	}
	switch len(below) {
	case 0:
		return "", false
	case 1:
		return below[0], true
	}
	return "{" + strings.Join(below, ",") + "}", true
}

// segmentsBelow is what is left of pattern once it has matched every segment of prefix, one list for each way it
// can: `**` takes none of prefix's segments or one more, as matchSegments lets it take any number of a path's.
func segmentsBelow(pattern []string, prefix []string) [][]string {
	if len(prefix) == 0 {
		return [][]string{pattern}
	}
	if len(pattern) == 0 {
		return nil
	}
	if pattern[0] == "**" {
		return append(segmentsBelow(pattern[1:], prefix), segmentsBelow(pattern, prefix[1:])...)
	}
	if !matchSegment(pattern[0], prefix[0]) {
		return nil
	}
	return segmentsBelow(pattern[1:], prefix[1:])
}
