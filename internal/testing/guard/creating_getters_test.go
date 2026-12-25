// Package guard holds the checks that read cohere's own source as a whole: the rule packages' contracts
// (creating getters, TypeReach, program and option reads, leaf imports) and gofmt over the module. Its one
// piece of code is the name a runner hands its overlay in (guard_overlay.Variable). They read every rule file, so
// an edit to one reruns them, and they live apart from the code they used to share a package with so that
// the edit reruns them alone: in internal/release/dispatch, every lint edit reran dispatch's Swift and build
// tests too (#nxgt2ca).
//
// They read the whole module's tree, not only the rule files: go test's cache keys this package on every directory
// listing in it, so a landing that changes any file reruns it, about 8 seconds on the Mac. That is the point of a
// guard over every file, and why it stays a package of its own and takes no test that judges less (#0zdyk51).
package guard

import (
	"go/ast"
	"go/types"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/go_types"
)

// creatingGetters are the compiler's getters that write: each creates the symbol table it is asked for
// when it is missing, and stores it on the node or symbol it was handed. A rule runs on one worker
// while a checker on another resolves names across files through those same tables, so a rule that
// calls one writes shared state that another goroutine reads, a data race (found with -race by
// @system_cohere_cache, 2026-10-03: nine races in one cold api run, all from GetLocals in no-shadow
// and no-redeclare). A rule reads the table without creating it: node.Locals(), symbol.Members(),
// symbol.Exports(), and a nil table ranges as empty.
var creatingGetters = map[string]bool{"GetLocals": true, "GetMembers": true, "GetExports": true, "GetSymbolTable": true}

// No rule code calls a compiler getter that creates what it returns.
func TestRulesCallNoCompilerGetterThatWrites(test *testing.T) {
	test.Parallel()

	loaded := lintPackages(test, rulesTree, guardOverlay(test))
	requireEveryRulePackage(test, loaded)
	for _, call := range creatingGetterCalls(test, loaded) {
		test.Errorf("%s, which creates the table when it is missing and so writes to a node or symbol other "+
			"workers read; read it without creating it (node.Locals(), symbol.Members(), symbol.Exports())", call)
	}
}

// creatingGetterCalls lists every call to a creating getter in loaded, packages lintPackages read with an overlay
// in place of the files it names. The loader reads files itself, so `go test -overlay` never reaches this scan;
// the guard loads with the overlay `GOFLAGS` names (guardOverlay), and a probe loads with its own.
func creatingGetterCalls(test *testing.T, loaded []*go_types.Package) []string {
	test.Helper()

	found := map[string]bool{}
	calls := []string{}
	for _, loadedPackage := range loaded {
		if len(loadedPackage.Errors) > 0 {
			test.Fatalf("loading %s: %v", loadedPackage.ImportPath, loadedPackage.Errors[0])
		}
		for _, file := range loadedPackage.Syntax {
			path := loadedPackage.FileSet.Position(file.Pos()).Filename
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			ast.Inspect(file, func(node ast.Node) bool {
				selector, ok := node.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				function := loadedPackage.TypeInformation.Uses[selector.Sel]
				if _, isFunction := calledFunction(function); !isFunction || function.Pkg() == nil ||
					!strings.Contains(function.Pkg().Path(), "TypeScript/tsc") {
					return true
				}
				if creatingGetters[function.Name()] {
					position := loadedPackage.FileSet.Position(selector.Pos())
					calls = append(
						calls,
						filepath.Base(filepath.Dir(position.Filename))+"/"+filepath.Base(position.Filename)+
							":"+strconv.Itoa(position.Line)+" calls "+function.Name(),
					)
				}
				found[function.Pkg().Path()] = true
				return true
			})
		}
	}
	if len(found) == 0 {
		test.Fatal("the scan saw no compiler function at all, so it proved nothing")
	}
	sort.Strings(calls)
	return calls
}

// calledFunction is the signature of what object names when it is a function a call reaches by name: a declared
// function or method, or a package-level variable bound to one, which is how the TypeScript shim re-exports
// upstream's exported functions (`var GetLocals = ast.GetLocals`). The variable carries the function's name and
// package, so a scan that judges a callee by those reads the two alike, and one that took only a declared
// function went blind to every shim call.
func calledFunction(object types.Object) (*types.Signature, bool) {
	switch typed := object.(type) {
	case *types.Func:
		signature, isSignature := typed.Type().(*types.Signature)
		return signature, isSignature
	case *types.Var:
		if typed.Pkg() == nil || typed.Pkg().Scope().Lookup(typed.Name()) != typed {
			return nil, false
		}
		signature, isSignature := typed.Type().Underlying().(*types.Signature)
		return signature, isSignature
	}
	return nil, false
}

// The scan sees a creating getter where one is called: planted into overlayFixtureTree, it is named. The
// plant is the creating-getter overlay probe's, handed in directly rather than through `GOFLAGS`, so the two
// share one load of a few files, and a red overlay probe beside a green one here says the overlay was missed.
func TestTheCreatingGetterScanSeesAPlantedCall(test *testing.T) {
	test.Parallel()

	path := overlayFixturePath(test, "locals.go")
	original, readError := os.ReadFile(path)
	if readError != nil {
		test.Fatal(readError)
	}
	planted := strings.Replace(string(original), "range node.Locals()", "range ast.GetLocals(node)", 1)
	if planted == string(original) {
		test.Fatal("the fixture no longer ranges over node.Locals(), so the plant missed; update the probe")
	}
	calls := creatingGetterCalls(test, lintPackages(test, overlayFixtureTree, map[string][]byte{path: []byte(planted)}))
	if len(calls) != 1 || !strings.Contains(calls[0], "locals.go") || !strings.HasSuffix(calls[0], "GetLocals") {
		test.Fatalf("a GetLocals call planted in the fixture was not seen: %v", calls)
	}
}
