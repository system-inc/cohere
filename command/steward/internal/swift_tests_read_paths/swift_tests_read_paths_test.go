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
// swift_language, must be one of Files or under one, or a path of policy its key holds: one of PolicyFiles, and in its
// messages directory the files listed there. A literal that is a top-level directory's whole name counts too, since a
// path can be built an element at a time; TestEveryPolicyFileASwiftTestReadsIsListed asks that of policy's. The
// TypeScript rules and their Swift verdicts are none of these, so a Swift test that reads either fails here: Go's
// TestEveryRuleThatTakesASwiftVerdictHasOne holds the verdicts to both registries, and a TypeScript rule never runs
// the Swift tests again (#ycqg4sc, #554g9kj).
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
			return slices.Contains(PolicyFiles, policyPathOf(literal))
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

// policyPathOf is the path at the start of literal, which begins with one of policy: a message can name a file and go
// on, as `policy/KeywordTerms.json: \(error)` does.
func policyPathOf(literal string) string {
	if end := strings.IndexAny(literal, ": "); end >= 0 {
		return literal[:end]
	}
	return literal
}

// policyFolderPassed is the policy folder handed on by itself, from which a path is built or the folder listed.
var policyFolderPassed = regexp.MustCompile(`\(\s*(?:\w+:\s*)?"` + Policy + `/?"\s*[,)]`)

// policyGenerator is how a Swift test tells its reader to write the compiled-in copies again, which reads nothing.
const policyGenerator = "go run ./" + Policy + "/tools/generate"

// policyReadUnlisted is why a line of a Swift test reads a policy file its key doesn't hold, empty when it doesn't:
// it names a path of policy outside PolicyFiles and its messages, a file of unlisted, the names in policy's folder
// that aren't in PolicyFiles, by its name alone, or the folder handed on by itself.
func policyReadUnlisted(line string, unlisted []string) string {
	code := strings.ReplaceAll(line, policyGenerator+`"`, `"`)
	if policyFolderPassed.MatchString(code) {
		return "hands the policy folder on by itself, so what it reads there can't be told: name each file"
	}
	for _, literal := range swiftStringLiteral.FindAllStringSubmatch(code, -1) {
		named := path.Clean(literal[1])
		if slices.Contains(unlisted, named) {
			return "names " + Policy + "/" + named
		}
		at := strings.Index(named, Policy+"/")
		if at != 0 && (at < 0 || named[at-1] != '/') {
			continue
		}
		read := policyPathOf(named[at:])
		if read != Messages && !strings.HasPrefix(read, Messages+"/") && !slices.Contains(PolicyFiles, read) {
			return "names " + read
		}
	}
	return ""
}

// The Swift tests' key holds each policy file a Swift test reads and no other, so every Swift test's source, whether or
// not it finds its way by `#filePath` itself, reaches policy only by the whole path of a file in PolicyFiles or its
// messages. Each of PolicyFiles is there and is read by some test, so the list holds no file for nothing.
func TestEveryPolicyFileASwiftTestReadsIsListed(test *testing.T) {
	test.Parallel()
	root := filepath.Join("..", "..", "..", "..")
	entries, listError := os.ReadDir(filepath.Join(root, Policy))
	if listError != nil {
		test.Fatal(listError)
	}
	unlisted := []string{}
	for _, entry := range entries {
		if !entry.IsDir() && !slices.Contains(PolicyFiles, Policy+"/"+entry.Name()) {
			unlisted = append(unlisted, entry.Name())
		}
	}
	sources := strings.Builder{}
	walkError := filepath.WalkDir(filepath.Join(root, Package, "Tests"), func(
		file string, entry fs.DirEntry, walkError error,
	) error {
		if walkError != nil || entry.IsDir() || filepath.Ext(file) != ".swift" {
			return walkError
		}
		contents, readError := os.ReadFile(file)
		if readError != nil {
			return readError
		}
		sources.Write(contents)
		for number, line := range strings.Split(string(contents), "\n") {
			if why := policyReadUnlisted(line, unlisted); why != "" {
				test.Errorf("%s:%d %s, which PolicyFiles doesn't hold, so a change to it alone replays the Swift "+
					"tests", file, number+1, why)
			}
		}
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	for _, file := range PolicyFiles {
		if _, statError := os.Stat(filepath.Join(root, filepath.FromSlash(file))); statError != nil {
			test.Errorf("PolicyFiles holds %s, which isn't there: %v", file, statError)
		}
		if !strings.Contains(sources.String(), `"`+file+`"`) {
			test.Errorf("PolicyFiles holds %s, which no Swift test names", file)
		}
	}
	if !slices.IsSorted(PolicyFiles) {
		test.Errorf("PolicyFiles isn't sorted: %q", PolicyFiles)
	}
}

// Each way a Swift test's line can reach a policy file outside the list is refused, and what only looks like one isn't.
func TestAPolicyFileReadOutsideTheListIsRefused(test *testing.T) {
	test.Parallel()
	unlisted := []string{"Verbs.txt", "generate.go"}
	for line, isRefused := range map[string]bool{
		`#expect(copy == onDisk, "run go run ./policy/tools/generate")`: false,
		`"go run ./policy/tools/generate/main.go"`:                      true,
		`.appendingPathComponent("policy/Words.txt")`:                   false,
		`"reading policy/Words.txt: \(error)"`:                          false,
		`"policy/KeywordTerms.json: \(error)"`:                          false,
		`.appendingPathComponent("policy/messages")`:                    false,
		`.appendingPathComponent("policy/messages/nexus.json")`:         false,
		`"policy", "pos",`: false,
		`let vocabulary = vocabularyName == "policy" ? listed : other`: false,
		`"a policy of ours"`:                                             false,
		`"foreignpolicy/Verbs"`:                                          false,
		`.appendingPathComponent("policy/Verbs.txt")`:                    true,
		`.appendingPathComponent("../../../policy/Verbs.txt")`:           true,
		`.appendingPathComponent("policy/words.go")`:                     true,
		`.appendingPathComponent("policy/\(name).txt")`:                  true,
		`.appendingPathComponent("policy").appendingPathComponent(name)`: true,
		`.appending(path: "policy/")`:                                    true,
		`.appendingPathComponent("policy", isDirectory: true)`:           true,
		`folder.appendingPathComponent("Verbs.txt")`:                     true,
	} {
		if why := policyReadUnlisted(line, unlisted); (why != "") != isRefused {
			test.Errorf("%s: refused %t (%s), want %t", line, why != "", why, isRefused)
		}
	}
}
