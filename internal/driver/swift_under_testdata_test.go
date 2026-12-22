package driver

import (
	"path/filepath"
	"testing"
)

// A Swift root below its repository's root, as cohere's own swift_language is, is counted by the repository's rules
// for each file's place in the repository, and by the root's ignorePatterns for its place in the root: the
// repository's `.gitignore` leaves out one file by its whole path, the package's own leaves out another, the pattern a
// third, and the two left are counted (#v6p55fg).
func TestSwiftUnderTestdataIsCountedForARootBelowItsRepositorys(test *testing.T) {
	test.Parallel()
	repository := test.TempDir()
	writeTree(test, repository, map[string]string{
		".git/HEAD":                            "ref: refs/heads/main\n",
		".gitignore":                           "/tools/kit/testdata/Ignored.swift\n",
		"testdata/Outside.swift":               "let outside = 1\n",
		"tools/kit/.gitignore":                 "Generated.swift\n",
		"tools/kit/Sources/Kit/Kit.swift":      "let kit = 1\n",
		"tools/kit/testdata/One.swift":         "let one = 1\n",
		"tools/kit/testdata/Ignored.swift":     "let ignored = 1\n",
		"tools/kit/testdata/Generated.swift":   "let generated = 1\n",
		"tools/kit/Sources/testdata/Two.swift": "let two = 2\n",
		"tools/kit/vendored/testdata/3.swift":  "let three = 3\n",
	})
	counted, countError := countSwiftUnderTestdata(filepath.Join(repository, "tools", "kit"), []string{"vendored/**"})
	if countError != nil || counted != 2 {
		test.Errorf("counted %d Swift files under testdata (%v), want One.swift and Two.swift alone", counted,
			countError)
	}
}
