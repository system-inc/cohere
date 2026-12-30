package guard

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// contextualTypeQuestions are the ways to ask the checker for a contextual type other than its own, or to run its
// inference, and the one method that may use each, or none.
//
// ContextFlagsIgnoreNodeInferences resolves the calls around a node again without it, and what it answers rests on
// whether the checker has type-checked the file, so a rule would pass a key on one run and refuse it on the next.
// CheckerPushContextualType holds a node to a contextual type until CheckerPopContextualType, and a type the checker
// works out in between is kept, so the two stand in one method, around one question. The inference functions say what a
// type parameter is from whatever they are handed, a literal's own type too, so they are handed only what a
// declaredPlaceReader found to be declared.
var contextualTypeQuestions = map[string]string{
	"ContextFlagsIgnoreNodeInferences": "",
	"CheckerPushContextualType":        "under",
	"CheckerPopContextualType":         "under",
	"NewInferenceInfo":                 "inferredFrom",
	"CheckerInferTypes":                "inferredFrom",
	"CheckerNewInferenceContextWorker": "inferredFrom",
	"CheckerGetInferredTypes":          "inferredFrom",
}

// Only a declaredPlaceReader, in rules/nexus/declared_place_reader.go, holds a node to a contextual type or infers, and
// nothing asks for a contextual type apart from its node.
//
// It reads every Go file of internal/typescript_language that is not a test: the rules, and each shelf they call.
func TestContextualTypesAreAskedInOnePlace(test *testing.T) {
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
			test.Errorf("%s, whose answer moves with what the checker was asked before, or moves what it answers "+
				"after: ask declaredPlaceOf (internal/typescript_language/rules/nexus)", each)
		}
	}
	// The TypeScript packages hold well over a thousand files, and each question a method may ask is asked once.
	// Anything else would mean the guard looked in the wrong place, or that a second method took a name.
	if len(files) < 500 || within != 6 {
		test.Fatalf("read %d files, with %d questions in their one place, want the whole tree and six", len(files),
			within)
	}
}

// The guard names each question passed to a call, joined to another and held as a value, wherever it isn't in its one
// method, a function of the same name among them.
func TestTheContextualTypeGuardNamesEachQuestion(test *testing.T) {
	test.Parallel()
	source := `package nexus

var held = checker.ContextFlagsIgnoreNodeInferences // want

func (reader declaredPlaceReader) under() {
	checker.CheckerPushContextualType(reader.typeChecker, argument, wanted, false)
	defer checker.CheckerPopContextualType(reader.typeChecker)
	reader.typeChecker.GetContextualType(argument, checker.ContextFlagsIgnoreNodeInferences) // want
}

func follows() {
	typeChecker.GetContextualType(literal, checker.ContextFlagsNone)
	flags := checker.ContextFlagsSignature | checker.ContextFlagsIgnoreNodeInferences // want
	checker.CheckerPushContextualType(typeChecker, argument, wanted, false) // want
}

func under() {
	checker.CheckerPopContextualType(typeChecker) // want
}

func (reader declaredPlaceReader) inferredFrom() {
	checker.CheckerInferTypes(reader.typeChecker, inferences, source, target, 0, false)
	checker.CheckerPushContextualType(reader.typeChecker, argument, wanted, false) // want
}

func infers() {
	checker.CheckerInferTypes(typeChecker, inferences, source, target, 0, false) // want
}
`
	fileSet := token.NewFileSet()
	file, parseError := parser.ParseFile(fileSet, "asks.go", source, parser.SkipObjectResolution)
	if parseError != nil {
		test.Fatal(parseError)
	}
	inside, outside := contextualTypeQuestionsIn(fileSet, file)
	want := []string{
		"asks.go:3 names ContextFlagsIgnoreNodeInferences",
		"asks.go:8 names ContextFlagsIgnoreNodeInferences",
		"asks.go:13 names ContextFlagsIgnoreNodeInferences",
		"asks.go:14 names CheckerPushContextualType",
		"asks.go:18 names CheckerPopContextualType",
		"asks.go:23 names CheckerPushContextualType",
		"asks.go:27 names CheckerInferTypes",
	}
	if inside != 3 || !slices.Equal(outside, want) {
		test.Errorf("the guard counted %d inside and named\n%s\nwant 3 and\n%s", inside, strings.Join(outside, "\n"),
			strings.Join(want, "\n"))
	}
}

// contextualTypeQuestionsIn is how often file asks one of contextualTypeQuestions inside the method that may, and each
// place it names one anywhere else, by path and line.
func contextualTypeQuestionsIn(fileSet *token.FileSet, file *ast.File) (int, []string) {
	inside := 0
	var outside []string
	for _, declaration := range file.Decls {
		method := ""
		if function, isFunction := declaration.(*ast.FuncDecl); isFunction && function.Recv != nil {
			method = function.Name.Name
		}
		ast.Inspect(declaration, func(node ast.Node) bool {
			name, isName := node.(*ast.Ident)
			if !isName {
				return true
			}
			if asker, isQuestion := contextualTypeQuestions[name.Name]; isQuestion && asker != "" && asker == method {
				inside++
			} else if isQuestion {
				position := fileSet.Position(name.Pos())
				outside = append(outside, fmt.Sprintf("%s:%d names %s", position.Filename, position.Line, name.Name))
			}
			return true
		})
	}
	return inside, outside
}
