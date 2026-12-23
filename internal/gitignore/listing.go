package gitignore

import (
	"os"
	"slices"
	"strings"
)

// Listing is a directory's entries as os.ReadDir returned them, and whether the directory was listed, for an
// absolute path. A directory not listed is not empty: it is read from the disk.
type Listing func(directory string) ([]os.DirEntry, bool)

// Lacks reports whether directory was listed and holds nothing called name, so a caller about to stat that name knows
// it isn't there. A nil listing lacks nothing. A name the listing holds in another case isn't lacking: a disk that
// ignores case reads `cohere.ts` where a caller asks for `Cohere.ts`, so that one is the disk's to answer.
func (listing Listing) Lacks(directory string, name string) bool {
	if listing == nil {
		return false
	}
	entries, listed := listing(directory)
	return listed && !slices.ContainsFunc(entries, func(entry os.DirEntry) bool {
		return strings.EqualFold(entry.Name(), name)
	})
}
