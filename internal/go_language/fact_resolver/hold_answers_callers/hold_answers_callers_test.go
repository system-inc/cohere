package hold_answers_callers_test

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/dot_directories"
	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// Only a test puts a hand on a run's answers: no file of the module but a test's calls HoldAnswers, so no cohere-go run
// ever answers from anything but its own packages.
func TestOnlyATestHoldsTheAnswers(test *testing.T) {
	test.Parallel()
	// The module root, four directories up from internal/go_language/fact_resolver/hold_answers_callers.
	root, rootError := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if rootError != nil {
		test.Fatal(rootError)
	}
	if callers := answerHolders(test, root); len(callers) > 0 {
		test.Errorf("want HoldAnswers called only from tests, got calls in %q", callers)
	}
}

// The walk enters no directory whose name starts with a dot, at the root or below, which this reader's whole tree key
// leaves out on its word (whole_tree_readers' SkipsDotDirectories, #wk51swm): a call planted in each is never found,
// and each is sealed, so a walk that lists one fails, while the call beside them is.
func TestItsWalkEntersNoDotDirectory(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	kept := dot_directories.Plant(test, root, "planted.go",
		"package planted\n\nfunc f() { resolver.HoldAnswers(nil) }\n")
	if callers := answerHolders(test, root); len(callers) != 1 || callers[0] != filepath.Join(root,
		filepath.FromSlash(kept)) {
		test.Errorf("the walk found calls in %q, want %s alone", callers, kept)
	}
}

// answerHolders is every file below root, outside dotted directories, testdata, node_modules and the compiler
// submodule at typescript_submodule.Path, that is no test and calls HoldAnswers on a line that is no comment, each
// once a call.
func answerHolders(test *testing.T, root string) []string {
	test.Helper()
	var callers []string
	compiler := filepath.Join(root, filepath.FromSlash(typescript_submodule.Path))
	walkError := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkError error) error {
		if walkError != nil {
			return walkError
		}
		if entry.IsDir() {
			// The compiler is a submodule of upstream's tree, which can't reach an internal package of cohere's, and no
			// whole tree key vouches for a read beneath a gitlink (J-d6qajb1); node_modules is npm's.
			if name := entry.Name(); path != root && (strings.HasPrefix(name, ".") || name == "testdata" ||
				path == compiler || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		contents, readError := os.ReadFile(path)
		if readError != nil {
			return readError
		}
		for _, line := range bytes.Split(contents, []byte("\n")) {
			if bytes.Contains(line, []byte("HoldAnswers(")) &&
				!bytes.HasPrefix(line, []byte("func (resolver *Resolver) HoldAnswers(")) &&
				!bytes.HasPrefix(bytes.TrimSpace(line), []byte("//")) {
				callers = append(callers, path)
			}
		}
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	return callers
}
