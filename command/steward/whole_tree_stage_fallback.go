package main

import (
	"strings"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
)

// wholeTreeFallback is a run of a keyed whole tree reader that wholeTreeStage.plan left to the module's go test, which
// runs it as it runs an unkeyed reader, and why, as the line plan says of it puts it: the reader's plain run when token
// is empty, and otherwise the -race run of token, a race token (racePatterns). A caller whose run tests the module
// beside the readers lets each run there, as the integrate job does. A caller with no such run behind it holds each as
// red, since the run would happen nowhere.
type wholeTreeFallback struct {
	directory string
	token     string
	why       string
}

// wholeTreeFallbacks is a fallback for why of each of readers' plain runs, and of the -race run of each token of races
// whose directory is that reader's, in readers' order, each reader's tokens in races' order.
func wholeTreeFallbacks(readers []whole_tree_readers.Reader, races []string, why string) []wholeTreeFallback {
	fallbacks := []wholeTreeFallback{}
	for _, reader := range readers {
		fallbacks = append(fallbacks, wholeTreeFallback{directory: reader.Directory, why: why})
		for _, token := range races {
			// A token is `./<directory>` or `./<directory>@<run>`, its directory from the tree's root.
			directory, _, _ := strings.Cut(token, raceRunSeparator)
			if strings.TrimPrefix(directory, "./") == reader.Directory {
				fallbacks = append(fallbacks, wholeTreeFallback{directory: reader.Directory, token: token, why: why})
			}
		}
	}
	return fallbacks
}
