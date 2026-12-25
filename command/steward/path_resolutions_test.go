//go:build unix

package main

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/temporary_links"
	"github.com/system-inc/steward-go/source/gotest"
)

// A whole tree reader's log names a line for every file its test touched, and the proof compares each line's path to
// the tree, the temporary root, go's roots, the tools, the verdict store and the repository, each by its real path
// (#stewverb: J-f6a2821's proof spent ten minutes resolving the same paths in lstat). Over a log that reads each of
// its files again, through a link to the tree and by its real path, inside and outside it, each distinct path is
// resolved once, and every read is refused or vouched exactly as it is when resolved afresh.
//
// A few files of each kind show both as well as hundreds do. Every stat here is a line of this test's own log, which go
// stats again to replay it, and resolving afresh makes thousands of them for each file: with 200 of each kind and five
// passes this test was 1.8 of the 2.1 million lines steward's tests log, and go spent 80 CPU seconds replaying them on
// every landing that touched nothing of steward's (#hym6h87).
func TestAProofResolvesEachDistinctPathOnce(test *testing.T) {
	test.Parallel()
	const names = 3
	const passes = 2
	files := maps.Clone(keyedTree)
	for index := range names {
		files[fmt.Sprintf("internal/many/file%d.go", index)] = "package many\n"
	}
	committed, _ := committedTree(test, files)
	real := worktreeOf(test, committed)
	through := filepath.Join(resolvedTemporary(test), "through")
	temporary_links.Make(test, real, through)
	listing, listError := readTreeListing(through, "HEAD")
	if listError != nil {
		test.Fatal(listError)
	}
	repository, repositoryError := readWholeTreeRepository(through, listing)
	if repositoryError != nil {
		test.Fatal(repositoryError)
	}
	// The roots outside the tree as the job names them, unresolved, so on macOS each is below /var's link.
	base := test.TempDir()
	child := &wholeTreeGo{root: filepath.Join(base, "go"), modules: filepath.Join(base, "modules"),
		cache: filepath.Join(base, "cache")}
	binary := filepath.Join(base, "binaries", "0123.test")
	reader := repositoryReader()
	reader.StartsGo = "a fixture whose test starts go"
	reader.VerdictStore = "a fixture that keeps a verdict per file"
	resolutions := map[string]int{}
	outside := wholeTreeOutside{temporary: binary + wholeTreeTemporaryName, binary: binary, child: child,
		tools: []string{filepath.Join(base, "tools", "git", "git")}, repository: repository,
		childReads: func(string) bool { return false }}
	outside.verdicts = filepath.Join(base, verdictStoreName, strings.Repeat("1", 64))
	outside.verdictsPending, outside.verdictsBinary = binary+wholeTreeVerdictsPendingName, strings.Repeat("a", 64)
	counted := outside
	counted.resolutions = newPathResolutions(func(path string) string {
		resolutions[path]++
		return resolvedPath(path)
	})
	gitDirectory := filepath.Join(committed, ".git", "worktrees", "copied")
	distinct := []string{"stat ../../.git", "open " + filepath.Join(gitDirectory, "index"),
		"open " + filepath.Join(gitDirectory, "HEAD"), "open /etc/hosts", "open " + binary}
	for index := range names {
		name := fmt.Sprintf("file%d", index)
		distinct = append(distinct,
			"open "+filepath.Join(real, "internal", "many", name+".go"),
			"open "+filepath.Join(through, "internal", "many", name+".go"),
			"open "+filepath.Join(outside.temporary, name),
			"stat "+filepath.Join(child.root, "src", name),
			"open "+filepath.Join(child.cache, name),
			"open "+filepath.Join(child.modules, "example.com", name+"@v1.0.0", "go.mod"),
			"open "+filepath.Join(outside.verdicts, outside.verdictsBinary+"-"+name+".verdicts"),
			"stat "+filepath.Join(base, "tools", "git", name))
	}
	log := []string{gotest.LogHeaderLine}
	for range passes {
		log = append(log, distinct...)
	}
	refused := wholeTreeReadsOutside(through, listing, reader, counted, log)
	for _, path := range slices.Sorted(maps.Keys(resolutions)) {
		if resolutions[path] != 1 {
			test.Errorf("%s was resolved %d times over a log of %d reads, want once", path, resolutions[path],
				len(log))
		}
	}
	if len(resolutions) == 0 {
		test.Error("no path was resolved through the proof's memo")
	}
	// Each line's answer resolved afresh, as a read asked on its own is.
	afresh := []string{}
	for range passes {
		for _, line := range distinct {
			afresh = append(afresh, wholeTreeReadsOutside(through, listing, reader, outside,
				[]string{gotest.LogHeaderLine, line})...)
		}
	}
	if !slices.Equal(refused, afresh) {
		test.Errorf("the memo's refusals differ from each read's resolved afresh:\n%q\nwant\n%q", refused, afresh)
	}
	if len(refused) == 0 {
		test.Error("the log refused nothing, so its refusals compare nothing")
	}
}
