package driver

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/system-inc/cohere/internal/cache_directory"
	"github.com/system-inc/cohere/internal/format/format_files"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// sharedInvocationName is the package variable every serial test shares, whose streams hold one buffered writer.
const sharedInvocationName = "testInvocation"

// invocationReaders are the functions that read what testInvocation holds and no test changes, to make an invocation
// of a test's own, with streams of its own, or to name the test binary, so a path to testInvocation through one of
// them ends there.
var invocationReaders = []string{"isolatedInvocation", "isolatedInvocationOver", "testExecutable"}

// parallelRoot is a function body that calls Parallel itself: a Test function, or a subtest's literal inside one.
type parallelRoot struct {
	// name is the Test function, with the line of the subtest's literal when it is one.
	name string
	body *ast.BlockStmt
}

// parallelRootsOf is every body in function that calls Parallel, not counting the bodies nested inside it, each of
// which is its own root when it calls Parallel too.
func parallelRootsOf(fileSet *token.FileSet, function *ast.FuncDecl) []parallelRoot {
	var roots []parallelRoot
	var visit func(name string, body *ast.BlockStmt)
	visit = func(name string, body *ast.BlockStmt) {
		callsParallel := false
		ast.Inspect(body, func(node ast.Node) bool {
			switch typed := node.(type) {
			case *ast.FuncLit:
				visit(fmt.Sprintf("%s (subtest at line %d)", function.Name.Name, fileSet.Position(typed.Pos()).Line),
					typed.Body)
				return false
			case *ast.CallExpr:
				selector, isSelector := typed.Fun.(*ast.SelectorExpr)
				if isSelector && selector.Sel.Name == "Parallel" {
					callsParallel = true
				}
			}
			return true
		})
		if callsParallel {
			roots = append(roots, parallelRoot{name: name, body: body})
		}
	}
	visit(function.Name.Name, function.Body)
	return roots
}

// invocationWalk follows calls from a body to the functions the test files declare.
type invocationWalk struct {
	declarations map[types.Object]*ast.FuncDecl
	information  *types.Info
	// visited is the functions already followed, so a recursion does not loop.
	visited map[*ast.FuncDecl]bool
}

// parallelSharedInvocationPaths is, for each body in the package's test files that calls Parallel, the chain of
// functions from it to the first reference to testInvocation, following calls to functions and methods the test
// files declare, transitively. A body with no such chain is absent.
func parallelSharedInvocationPaths(
	fileSet *token.FileSet,
	files []*ast.File,
	information *types.Info,
) map[string][]string {
	declarations := map[types.Object]*ast.FuncDecl{}
	var tests []*ast.FuncDecl
	for _, file := range files {
		if !isTestFile(fileSet, file.Pos()) {
			continue
		}
		for _, declaration := range file.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			if !isFunction || function.Body == nil {
				continue
			}
			declarations[information.Defs[function.Name]] = function
			isTest := strings.HasPrefix(function.Name.Name, "Test") && function.Recv == nil
			if isTest && function.Name.Name != "TestMain" {
				tests = append(tests, function)
			}
		}
	}

	paths := map[string][]string{}
	for _, test := range tests {
		for _, root := range parallelRootsOf(fileSet, test) {
			walk := &invocationWalk{
				declarations: declarations,
				information:  information,
				visited:      map[*ast.FuncDecl]bool{},
			}
			if path := walk.pathFrom(root.name, root.body); path != nil {
				paths[root.name] = path
			}
		}
	}
	return paths
}

// pathFrom is the names of the functions from the one called name, whose body is given, down to one whose body names
// testInvocation, the last of them ending in that name, or nil when it reaches none.
func (walk *invocationWalk) pathFrom(name string, body *ast.BlockStmt) []string {
	var path []string
	ast.Inspect(body, func(node ast.Node) bool {
		if path != nil {
			return false
		}
		identifier, isIdentifier := node.(*ast.Ident)
		if !isIdentifier {
			return true
		}
		used := walk.information.Uses[identifier]
		if used == nil {
			return true
		}
		if identifier.Name == sharedInvocationName && used.Parent() == used.Pkg().Scope() {
			path = []string{name, sharedInvocationName}
			return false
		}
		called, isDeclared := walk.declarations[used]
		if !isDeclared || walk.visited[called] || slices.Contains(invocationReaders, called.Name.Name) {
			return true
		}
		walk.visited[called] = true
		if rest := walk.pathFrom(called.Name.Name, called.Body); rest != nil {
			path = append([]string{name}, rest...)
			return false
		}
		return true
	})
	return path
}

// A parallel test that drives a run through testInvocation prints through its streams, one buffered writer the
// parallel tests would write at once, which -race reads as a data race. So no parallel test, and no function a
// parallel test calls, names testInvocation: each makes an invocation of its own (isolatedInvocation), with streams
// of its own. A test that swaps testInvocation's fields is serial.
func TestNoParallelTestReachesTheSharedInvocation(test *testing.T) {
	test.Parallel()

	fileSet := token.NewFileSet()
	files := parsedPackage(test, fileSet)
	_, information := checkedPackage(fileSet, files)
	paths := parallelSharedInvocationPaths(fileSet, files, information)
	names := make([]string, 0, len(paths))
	for name := range paths {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		test.Errorf("%s is parallel and reaches %s: %s", name, sharedInvocationName, strings.Join(paths[name], " -> "))
	}
}

// runWarningShapesTogether runs the two ways a check says a warning in process at once, each in a goroutine of its
// own, over the invocations invocationFor hands out, and waits for both: a closure wider than its limit falling back to
// the whole tree (narrowToClosure), and a nested repository's check saving its record in a repository whose
// `.gitignore` leaves its cache out (checkNestedRepositories). Each says its warning through its invocation's streams.
func runWarningShapesTogether(test *testing.T, invocationFor func() *cohereInvocation) {
	test.Helper()
	files := map[string]string{"Producer.ts": "export function value(): number {\n  return 1;\n}\n"}
	for index := 0; index <= program.DependentClosureLimit; index++ {
		name := filepath.Join("consumers", "Consumer"+itoaForTest(index)+".ts")
		files[name] = "import { value } from '../Producer';\nexport const used" + itoaForTest(index) + " = value();\n"
	}
	graph, directory := buildNarrowFixtureGraph(test, files)
	producer := filepath.Join(directory, "Producer.ts")
	scope := formatScope{
		FileNames:          []string{producer},
		index:              map[string]struct{}{producer: {}},
		RequestDescription: "Producer.ts",
	}
	formatter := prettierLike()
	formatter.enumerate = func(walkRoot string) (format_files.Enumeration, error) {
		return format_files.Enumerate(walkRoot, formatter.Handles)
	}
	const repetitions = 8
	roots := make([]string, repetitions)
	for index := range roots {
		roots[index] = nestedTree(test)
		for _, repository := range []string{"library", filepath.Join("library", "inner")} {
			if createError := os.MkdirAll(
				cache_directory.For(filepath.Join(roots[index], repository), "."),
				0o755,
			); createError != nil {
				test.Fatal(createError)
			}
		}
	}

	var group sync.WaitGroup
	group.Add(2)
	go func() {
		defer group.Done()
		for range repetitions {
			narrowToClosure(invocationFor(), graph, scope, graph.ProjectFiles())
		}
	}()
	go func() {
		defer group.Done()
		for _, root := range roots {
			// Ignored: the check's answer is not what runs here, only that two of them say a warning at once.
			_, _ = checkNestedRepositories(invocationFor(), formatter, root, false, nil)
		}
	}()
	group.Wait()
}

// Two parallel tests that each say a warning, the narrow fallback and the nested check, write through streams of
// their own, so under -race neither reads the other's buffered writer (isolatedInvocation).
func TestTwoRunsSayingWarningsAtOnceShareNoStream(test *testing.T) {
	test.Parallel()
	runWarningShapesTogether(test, isolatedInvocation)
}
