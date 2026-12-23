//go:build unix

package whole_tree_readers

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/check/recorded_reads/tree_tests"
	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/typescript_submodule"
	"github.com/system-inc/cohere/modules/go_listing"
)

// recordedReadsDirectory is the reader that hears what every rule reads (#qca0fjc).
const recordedReadsDirectory = "internal/go_language/check/recorded_reads"

// unjudgedWhole is each of files, slash-separated paths from the repository's root, that reader's key doesn't hold by
// its whole content: one no judge matches, and one it holds by its go/build header alone. A file of the TypeScript
// submodule is held by the commit its gitlink pins, when the reader judges that.
func unjudgedWhole(reader Reader, files []string) []string {
	var unjudged []string
	for _, file := range files {
		if strings.HasPrefix(file, typescript_submodule.Path+"/") {
			file = typescript_submodule.Path
		}
		_, isJudged := reader.JudgedBy(file)
		_, isByHeader := reader.GoHeaderJudgedBy(file)
		if !isJudged || isByHeader {
			unjudged = append(unjudged, file)
		}
	}
	return unjudged
}

// The reader that hears what every rule reads holds, by its whole content, every file of the tree its go child
// compiles (#qca0fjc), and every file of the engine's packages that child runs the rules over: the engine, the rules
// and each package of ours they import, by what go list says a build reads, so a package added later can't slip out of
// the key. A key that missed a body would replay a pass over a
// rule that has come to read more, which is the one thing the reader is for. So a directory the reader judges by its
// files' headers is one the child compiles nothing of, and this fails the day it compiles a file there. The key of a
// reader that starts go holds each Go file whatever its judges say, so a header is how it could come to miss a body,
// and the judges are held to name what the child compiles so the declaration says it. The check is shown to find both.
func TestTheRecordedReadsReaderJudgesWhatItsChildCompiles(test *testing.T) {
	test.Parallel()
	root, absolutePathError := filepath.Abs(filepath.FromSlash(moduleRoot))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	var compiled []string
	arguments := append([]string{"-test", "./" + recordedReadsDirectory}, tree_tests.EnginePatterns...)
	for _, listed := range build_inputs.Listing(test, root, readerListedFields, arguments...) {
		if listed.Standard {
			continue
		}
		for _, file := range listed.SourceFiles(go_listing.BuildFileLists()) {
			// A test main go generates is named by its path in the build cache: go's own, not ours.
			if filepath.IsAbs(file) {
				continue
			}
			relative, relativeError := filepath.Rel(root, listed.Path(file))
			// A module of the module cache is held by the go.sum that pins it.
			if relativeError == nil && filepath.IsLocal(relative) {
				compiled = append(compiled, filepath.ToSlash(relative))
			}
		}
	}
	isOutside := func(file string) bool { return !strings.HasPrefix(file, "internal/go_language/") }
	isRule := func(file string) bool { return strings.HasPrefix(file, "internal/go_language/rules/") }
	if !slices.ContainsFunc(compiled, isRule) || !slices.ContainsFunc(compiled, isOutside) {
		test.Fatalf("the child compiles %d files of the tree, and none of a rule or none outside go_language: the "+
			"listing isn't its build's", len(compiled))
	}
	index := slices.IndexFunc(Readers, func(reader Reader) bool { return reader.Directory == recordedReadsDirectory })
	if index < 0 {
		test.Fatalf("%s is no reader", recordedReadsDirectory)
	}
	reader := Readers[index]
	if unjudged := unjudgedWhole(reader, compiled); len(unjudged) > 0 {
		test.Errorf("the child compiles %d files its key doesn't hold whole, %q first", len(unjudged), unjudged[0])
	}
	byHeader := reader
	byHeader.JudgesGoHeaders = []string{"**/*.go"}
	if len(unjudgedWhole(byHeader, compiled)) == 0 {
		test.Error("a reader that judges Go files by their headers was found to judge each whole")
	}
	engineAlone := reader
	engineAlone.Judges = []string{"internal/go_language/**"}
	engineAlone.JudgesBuildLineKinds = false
	if len(unjudgedWhole(engineAlone, compiled)) == 0 {
		test.Error("a reader that judges the go_language directory alone was found to judge every file compiled")
	}
}
