package hold_answers_callers_test

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	if len(callers) > 0 {
		test.Errorf("want HoldAnswers called only from tests, got calls in %q", callers)
	}
}
