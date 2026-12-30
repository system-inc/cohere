package gitignore

import "github.com/system-inc/cohere/internal/disk_reads"

// LookedFor is a file git's rules were read from, a `.gitignore`, an exclude file or an index, or one a matcher looked
// for and didn't find: its path, absolute, and whether it was there at that very look. A run cache names it as an input
// by that answer, since the disk may have another by the time the run is recorded (#159a8za).
type LookedFor struct {
	Path     string
	WasThere bool

	// NeverAsked is set for a file of the repository's own that nothing asked about (Matcher.RepositoryFiles), so how
	// it was found can't be said, and a run that read it can't be recorded.
	NeverAsked bool
}

// AppendLookedFor is lookedFor with path as a matcher over reads found it (NewThrough), or lookedFor itself when the
// matcher never asked: git reads no `.gitignore` in a folder a rule already excludes, so one there decides nothing.
func AppendLookedFor(lookedFor []LookedFor, reads *disk_reads.Reads, path string) []LookedFor {
	wasThere, wasAsked := reads.Answer(path)
	if !wasAsked {
		return lookedFor
	}
	return append(lookedFor, LookedFor{Path: path, WasThere: wasThere})
}
