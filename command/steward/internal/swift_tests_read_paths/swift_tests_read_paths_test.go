package swift_tests_read_paths

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// swiftStringLiteral is a Swift string literal on one line, in double quotes, its escapes kept.
var swiftStringLiteral = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)

// The Swift tests' key holds every path outside their package they read (Files, swiftTestsReads), or a change to that
// path alone replays a pass that never read it. Every Swift test file that finds its way by `#filePath` is read from
// this module's own tree, and each string literal in it that names a path of the repository's top level, other than
// swift_language, must be one of Files or under one, or a path of policy its key holds: no Go, and in its messages
// directory the files listed there. A literal that is a top-level directory's whole name counts too, since a path can
// be built an element at a time. The TypeScript rules and their Swift verdicts are none of these, so a Swift test that
// reads either fails here: Go's TestEveryRuleThatTakesASwiftVerdictHasOne holds the verdicts to both registries, and a
// TypeScript rule never runs the Swift tests again (#ycqg4sc, #554g9kj).
func TestTheSwiftTestsKeyHoldsEveryRepositoryPathTheirTestsRead(test *testing.T) {
	test.Parallel()
	root, absolutePathError := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	// Whether a literal's first element is a path of the repository's top level is asked of that path alone, never
	// by listing the root: a test that opens the root reads the whole tree to Go's test cache, so any edit anywhere
	// would rerun every test of this package (the integrate job's whole tree readers, J-mb9apkp).
	// An empty first element, a literal opening with `/`, would name the root itself, and `.` or `..` no path of its
	// top level.
	topLevel := func(first string) bool {
		if first == "" || first == "." || first == ".." {
			return false
		}
		_, statError := os.Stat(filepath.Join(root, first))
		return statError == nil
	}
	topLevelDirectory := func(name string) bool {
		if !topLevel(name) {
			return false
		}
		information, statError := os.Stat(filepath.Join(root, name))
		return statError == nil && information.IsDir()
	}
	covered := func(literal string) bool {
		if literal == Policy || literal == Messages {
			return true
		}
		if message, inMessages := strings.CutPrefix(literal, Messages+"/"); inMessages {
			return !strings.Contains(message, "/") && strings.HasSuffix(message, ".json")
		}
		if strings.HasPrefix(literal, Policy+"/") {
			return !strings.HasSuffix(literal, ".go")
		}
		return slices.ContainsFunc(Files, func(input string) bool {
			return literal == input || strings.HasPrefix(literal, input+"/")
		})
	}
	tests := filepath.Join(root, Package, "Tests")
	read := 0
	walkError := filepath.WalkDir(tests, func(file string, entry fs.DirEntry, walkError error) error {
		if walkError != nil || entry.IsDir() || filepath.Ext(file) != ".swift" {
			return walkError
		}
		contents, readError := os.ReadFile(file)
		if readError != nil {
			return readError
		}
		if !strings.Contains(string(contents), "#filePath") {
			return nil
		}
		read++
		for number, line := range strings.Split(string(contents), "\n") {
			for _, literal := range swiftStringLiteral.FindAllStringSubmatch(line, -1) {
				named := path.Clean(literal[1])
				first, _, nested := strings.Cut(named, "/")
				if first == Package || covered(named) || (nested && !topLevel(first)) ||
					(!nested && !topLevelDirectory(named)) {
					continue
				}
				test.Errorf("%s:%d reads %q, a repository path outside %s that swift_tests_read_paths.Files "+
					"doesn't hold, so a change to it alone replays the Swift tests: add %q to it", file, number+1,
					literal[1], Package, named)
			}
		}
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	// A tree whose Swift tests find nothing by #filePath checked nothing, and the guard would pass by reading none.
	if read == 0 {
		test.Fatalf("no Swift test under %s uses #filePath, so nothing was checked", tests)
	}
}
