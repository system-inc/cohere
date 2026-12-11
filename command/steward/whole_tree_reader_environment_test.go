package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
)

// A keyed whole tree reader whose tests make a temporary directory with TempDir declares `GOTMPDIR` and `TMPDIR`
// (#731's red, J-j4bw021): testing's TempDir reads `GOTMPDIR` (Go 1.27's testing.go, the directory it makes its
// own under), and when that is empty os.MkdirTemp reads `TMPDIR` through os.TempDir, so the read proof refuses a run
// that reads either while its reader doesn't declare it. Shackler's jobs set `GOTMPDIR`, so a job there reads only it,
// and a run without it, on a Mac, reads `TMPDIR` as well. #731 gave two readers a guard that plants its files under
// t.TempDir, and the queue, not the author, found the reads. This is read from the reader's own test files, every call
// of a method named TempDir in them, so a test that comes to make one names the variables before any job runs it.
func TestAKeyedReaderWhoseTestsMakeATemporaryDirectoryDeclaresItsVariables(test *testing.T) {
	test.Parallel()
	for _, reader := range whole_tree_readers.Readers {
		if !reader.Keyed {
			continue
		}
		files, globError := filepath.Glob(filepath.Join("..", "..", filepath.FromSlash(reader.Directory), "*_test.go"))
		if globError != nil {
			test.Fatal(globError)
		}
		calls := false
		for _, file := range files {
			parsed, parseError := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
			if parseError != nil {
				test.Fatalf("%s: %v", file, parseError)
			}
			ast.Inspect(parsed, func(node ast.Node) bool {
				if call, isCall := node.(*ast.CallExpr); isCall {
					if selector, isSelector := call.Fun.(*ast.SelectorExpr); isSelector &&
						selector.Sel.Name == "TempDir" {
						calls = true
					}
				}
				return !calls
			})
		}
		if !calls {
			continue
		}
		for _, variable := range []string{"GOTMPDIR", "TMPDIR"} {
			if !slices.Contains(reader.Environment, variable) {
				test.Errorf("%s: its tests call TempDir, which reads %s, and its environment doesn't declare it",
					reader.Directory, variable)
			}
		}
	}
}
