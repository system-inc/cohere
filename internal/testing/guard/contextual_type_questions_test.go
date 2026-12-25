package guard

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

const (
	// contextualTypeFlag is the checker's flag that asks what a node's surroundings give it with nothing taken from the
	// node itself.
	contextualTypeFlag = "ContextFlagsIgnoreNodeInferences"

	// contextualTypeAsker is the one function that may ask with it.
	contextualTypeAsker = "contextualTypeApartFrom"
)

// Only contextualTypeApartFrom, in rules/nexus/declared_name_repeats.go, asks the checker for a type with
// contextualTypeFlag (#je1wa22). Asked before the call around the node is resolved, that question leaves a function in
// the call with parameters of type unknown, and a rule reading them later misses its finding, in a run with no type
// check before it. The function asks the ordinary question first, which resolves the call whole.
//
// It reads every Go file of internal/typescript_language that is not a test: the rules, and each shelf they call.
func TestOnlyOneFunctionAsksForATypeApartFromItsNode(test *testing.T) {
	test.Parallel()
	files := goSourceFilesUnder(test, filepath.Join("..", "..", "typescript_language"))
	within := 0
	for _, path := range files {
		fileSet := token.NewFileSet()
		file, parseError := parser.ParseFile(fileSet, path, nil, parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatal(parseError)
		}
		inside, outside := contextualTypeQuestionsIn(fileSet, file)
		within += inside
		for _, each := range outside {
			test.Errorf("%s names %s outside %s, and asked first that question leaves a function in the same call "+
				"with parameters of type unknown: ask through %s (internal/typescript_language/rules/nexus)", each,
				contextualTypeFlag, contextualTypeAsker, contextualTypeAsker)
		}
	}
	// The TypeScript packages hold well over a thousand files, and the function asks once. Anything else would mean the
	// guard looked in the wrong place, or that a second function took the name.
	if len(files) < 500 || within != 1 {
		test.Fatalf("read %d files, with %d questions in %s, want the whole tree and one", len(files), within,
			contextualTypeAsker)
	}
}

// The guard names the flag passed to a call, joined to another and held as a value, wherever it isn't in the one
// function, a method of the same name among them.
func TestTheContextualTypeGuardNamesEachQuestion(test *testing.T) {
	test.Parallel()
	source := `package nexus

var held = checker.ContextFlagsIgnoreNodeInferences // want

func contextualTypeApartFrom() {
	typeChecker.GetContextualType(literal, checker.ContextFlagsNone)
	typeChecker.GetContextualType(literal, checker.ContextFlagsIgnoreNodeInferences)
}

func follows() {
	typeChecker.GetContextualType(literal, checker.ContextFlagsNone)
	typeChecker.GetContextualType(literal, checker.ContextFlagsIgnoreNodeInferences) // want
	flags := checker.ContextFlagsSignature | checker.ContextFlagsIgnoreNodeInferences // want
}

func (search search) contextualTypeApartFrom() {
	typeChecker.GetContextualType(literal, checker.ContextFlagsIgnoreNodeInferences) // want
}
`
	fileSet := token.NewFileSet()
	file, parseError := parser.ParseFile(fileSet, "asks.go", source, parser.SkipObjectResolution)
	if parseError != nil {
		test.Fatal(parseError)
	}
	inside, outside := contextualTypeQuestionsIn(fileSet, file)
	if want := "asks.go:3 asks.go:12 asks.go:13 asks.go:17"; inside != 1 || strings.Join(outside, " ") != want {
		test.Errorf("the guard counted %d inside and named %q, want 1 and %q", inside, outside, want)
	}
}

// contextualTypeQuestionsIn is how often file names contextualTypeFlag inside the function contextualTypeAsker, and
// each place it names it anywhere else, by path and line.
func contextualTypeQuestionsIn(fileSet *token.FileSet, file *ast.File) (int, []string) {
	inside := 0
	var outside []string
	for _, declaration := range file.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		isAsker := isFunction && function.Recv == nil && function.Name.Name == contextualTypeAsker
		ast.Inspect(declaration, func(node ast.Node) bool {
			if name, isName := node.(*ast.Ident); isName && name.Name == contextualTypeFlag {
				if isAsker {
					inside++
				} else {
					position := fileSet.Position(name.Pos())
					outside = append(outside, fmt.Sprintf("%s:%d", position.Filename, position.Line))
				}
			}
			return true
		})
	}
	return inside, outside
}
