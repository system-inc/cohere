package gitignore

import (
	"os"
	"path/filepath"
	"testing"
)

// A listing lacks a name only when it listed the folder and holds the name in no case: a disk that ignores case reads
// `cohere.ts` for `Cohere.ts`, so a caller told it is missing would never ask.
func TestAListingLacksOnlyWhatItsFolderHoldsInNoCase(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	if writeError := os.WriteFile(filepath.Join(root, "cohere.ts"), nil, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	listing := Listing(func(directory string) ([]os.DirEntry, bool) {
		if directory != root {
			return nil, false
		}
		entries, readDirectoryError := os.ReadDir(directory)
		return entries, readDirectoryError == nil
	})
	for _, row := range []struct {
		name      string
		listing   Listing
		directory string
		asked     string
		want      bool
	}{
		{"a name it holds", listing, root, "cohere.ts", false},
		{"a name it holds in another case", listing, root, "Cohere.ts", false},
		{"a name it doesn't hold", listing, root, ".gitignore", true},
		{"a folder nobody listed", listing, filepath.Join(root, "elsewhere"), ".gitignore", false},
		{"no listing", nil, root, ".gitignore", false},
	} {
		if got := row.listing.Lacks(row.directory, row.asked); got != row.want {
			test.Errorf("%s: lacks is %t, want %t", row.name, got, row.want)
		}
	}
}
