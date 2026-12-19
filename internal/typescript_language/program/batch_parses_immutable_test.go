package program_test

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// treeDigest is a deep digest of one parsed and bound file: every node's kind, flags, range, parent and symbol, each
// symbol's flags, name, declaration count, parent and table sizes, the file's locals, diagnostics and module indicator.
// A write to anything a shared file holds changes it.
func treeDigest(file *ast.SourceFile) string {
	var out strings.Builder
	indexes := map[*ast.Node]int{}
	symbolLine := func(symbol *ast.Symbol) string {
		if symbol == nil {
			return "-"
		}
		parent := "-"
		if symbol.Parent() != nil {
			parent = symbol.Parent().Name()
		}
		members, exports := 0, 0
		if symbol.Members() != nil {
			members = symbol.Members().Len()
		}
		if symbol.Exports() != nil {
			exports = symbol.Exports().Len()
		}
		return fmt.Sprintf("%s/%d/%d/%t/%s/%d/%d/%d", symbol.Name(), symbol.Flags(), len(symbol.Declarations()),
			symbol.ValueDeclaration() != nil, parent, members, exports, symbol.CheckFlags())
	}
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		indexes[node] = len(indexes)
		parent := -1
		if node.Parent != nil {
			parent = indexes[node.Parent]
		}
		fmt.Fprintf(&out, "%d %d %d %d %d p%d %s\n", indexes[node], node.Kind, node.Flags, node.Pos(), node.End(),
			parent, symbolLine(node.Symbol()))
		if locals := node.Locals(); locals != nil {
			for index := range locals.Len() {
				fmt.Fprintf(&out, "  local %s %s\n", locals.KeyAt(index), symbolLine(locals.SymbolAt(index)))
			}
		}
		return node.ForEachChild(visit)
	}
	visit(file.AsNode())
	fmt.Fprintf(&out, "bound %t module %t diagnostics %d bind %d symbols %d globals %d\n", file.IsBound(),
		file.ExternalModuleIndicator != nil, len(file.Diagnostics()), len(file.BindDiagnostics()), file.SymbolCount,
		func() int {
			if file.GlobalExports == nil {
				return 0
			}
			return file.GlobalExports.Len()
		}())
	sum := sha256.Sum256([]byte(out.String()))
	return fmt.Sprintf("%x", sum[:8])
}

func digestsOf(files []*ast.SourceFile) map[string]string {
	digests := map[string]string{}
	for _, file := range files {
		digests[file.FileName().AsString()+"|"+string(file.ParseOptions().PathKey)] = treeDigest(file)
	}
	return digests
}

// checkEveryProgram runs each program's full type check, all at once.
func checkEveryProgram(test *testing.T, graphs map[string]*program.Graph) {
	test.Helper()
	var group sync.WaitGroup
	for _, graph := range graphs {
		group.Go(func() { graph.AllDiagnostics(context.Background()) })
	}
	group.Wait()
}

// Checking every program of a batch, concurrently, leaves every tree a program holds as the first program's
// binding left it. With the cache the trees are shared across programs, and this is the test that the checkers of
// all of them wrote none; without it each program's trees are its own, the control that the digest and the run are
// not what is shared.
func TestCheckingProgramsNeverChangesATreeTheyHold(test *testing.T) {
	test.Parallel()
	for _, shared := range []bool{true, false} {
		test.Run(fmt.Sprintf("shared=%t", shared), func(test *testing.T) {
			test.Parallel()
			records := batchRecords()
			batch := program.NewBatchFiles(program.NewMemoryFileSystem(inMemory(batchRoot, batchFixture)))
			var parses *program.BatchParses
			if shared {
				parses = program.NewBatchParses()
			}
			first := buildBatch(test, records[:1], batch, parses)
			checkEveryProgram(test, first)
			held := first[records[0].name].SourceFiles()
			files := held
			if shared {
				files = parses.Files()
			}
			if len(files) < 10 {
				test.Fatalf("digesting %d files", len(files))
			}
			before := digestsOf(files)

			graphs := buildBatch(test, records, batch, parses)
			checkEveryProgram(test, graphs)
			after := digestsOf(files)
			if !slices.Equal(sortedKeys(before), sortedKeys(after)) {
				test.Fatal("the digested files changed")
			}
			for name, digest := range before {
				if after[name] != digest {
					test.Errorf("%s changed under the programs that held it", name)
				}
			}
		})
	}
}

func sortedKeys(digests map[string]string) []string {
	keys := make([]string, 0, len(digests))
	for key := range digests {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

// The digest sees a write to a binder symbol, to a node and to a file's diagnostics, so a checker that skipped its
// clone would fail the test above.
func TestTheTreeDigestSeesWhatAProgramWouldWrite(test *testing.T) {
	test.Parallel()
	batch := program.NewBatchFiles(program.NewMemoryFileSystem(inMemory(batchRoot, batchFixture)))
	parses := program.NewBatchParses()
	graphs := buildBatch(test, batchRecords()[:1], batch, parses)
	checkEveryProgram(test, graphs)

	var target *ast.SourceFile
	for _, file := range parses.Files() {
		if strings.HasSuffix(file.FileName().AsString(), "/src/mutual_a.ts") {
			target = file
		}
	}
	if target == nil {
		test.Fatal("no mutual_a.ts in the cache")
	}
	unchanged := treeDigest(target)
	if again := treeDigest(target); again != unchanged {
		test.Fatalf("the digest is not stable: %s then %s", unchanged, again)
	}

	var symbol *ast.Symbol
	var find func(node *ast.Node) bool
	find = func(node *ast.Node) bool {
		if symbol == nil && node.Symbol() != nil && len(node.Symbol().Declarations()) > 0 {
			symbol = node.Symbol()
		}
		return symbol != nil || node.ForEachChild(find)
	}
	target.AsNode().ForEachChild(find)
	if symbol == nil {
		test.Fatal("no bound symbol in the file")
	}
	symbol.SetDeclarations(append(symbol.Declarations(), symbol.Declarations()[0]))
	if treeDigest(target) == unchanged {
		test.Error("a write to a binder symbol's declarations left the digest alone")
	}
	symbol.SetDeclarations(symbol.Declarations()[:len(symbol.Declarations())-1])
	if treeDigest(target) != unchanged {
		test.Error("restoring the symbol did not restore the digest")
	}
	target.Statements.Nodes[0].Flags |= ast.NodeFlagsSynthesized
	if treeDigest(target) == unchanged {
		test.Error("a write to a node's flags left the digest alone")
	}
}
