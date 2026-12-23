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

// checkerVerdictReads are the compiler's methods that answer with the errors its checkers hold, on a program or on one
// checker, and the shim's call for one file on a checker of the caller's choosing.
var checkerVerdictReads = map[string]bool{
	"GetDeclarationDiagnostics": true, "GetDiagnostics": true, "GetGlobalDiagnostics": true,
	"GetSemanticDiagnostics": true, "GetSuggestionDiagnostics": true,
	"ProgramGetSemanticDiagnosticsWithChecker": true,
}

// checkerVerdictPackage is the one package that may read them.
const checkerVerdictPackage = "program"

// Only internal/typescript_language/program reads the errors the compiler's checkers hold (#cwa99jn). A checker keeps
// every error raised in it, a rule's question's among them, so a read after the rules have walked puts a rule's
// question in the project's verdict. That package's checks read each checker before its rules ask it anything, and
// refuse to be made after (Graph.requireUnaskedCheckers), which a read straight from the compiler goes round.
//
// It reads every Go file that is not a test in the run (internal/driver), the edit engine, and each package of
// internal/typescript_language that is handed a graph. A rule is handed one checker and no graph, and what it asks of
// that checker reaches no verdict, so the rules are not read.
func TestOnlyTheProgramPackageReadsTheCheckersErrors(test *testing.T) {
	test.Parallel()
	typescript := filepath.Join("..", "..", "typescript_language")
	files := append(goFilesBelow(test, filepath.Join("..", "..", "driver"), 0),
		goFilesBelow(test, filepath.Join("..", "..", "edit"), 0)...)
	files = append(files, goFilesBelow(test, typescript, 1)...)
	read, within := 0, 0
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		fileSet := token.NewFileSet()
		file, parseError := parser.ParseFile(fileSet, path, nil, parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatal(parseError)
		}
		read++
		reads := checkerVerdictReadsIn(fileSet, file)
		if filepath.Dir(path) == filepath.Join(typescript, checkerVerdictPackage) {
			within += len(reads)
			continue
		}
		for _, each := range reads {
			test.Errorf("%s reads the checkers' errors outside internal/typescript_language/program, where a rule's "+
				"question may already have raised one: take them from the check (program.TypeDiagnosticParts)", each)
		}
	}
	// The run, the edit engine and the TypeScript packages hold a few hundred files, and the program package several
	// reads. Finding few of either would mean the guard looked in the wrong place.
	if read < 200 || within < 5 {
		test.Fatalf("read %d files, with %d reads in the program package, too few to be the tree", read, within)
	}
}

// The guard names a call and a method held as a value, and leaves other names alone.
func TestTheCheckerVerdictGuardNamesEachRead(test *testing.T) {
	test.Parallel()
	source := `package driver

func late() {
	graph.Program.GetGlobalDiagnostics(context) // want
	held := fileChecker.GetDiagnostics // want
	graph.AllDiagnosticParts(context)
	graph.Program.GetProgramDiagnostics()
}
`
	fileSet := token.NewFileSet()
	file, parseError := parser.ParseFile(fileSet, "late.go", source, parser.SkipObjectResolution)
	if parseError != nil {
		test.Fatal(parseError)
	}
	reads := strings.Join(checkerVerdictReadsIn(fileSet, file), "\n")
	if want := "late.go:4 GetGlobalDiagnostics\nlate.go:5 GetDiagnostics"; reads != want {
		test.Errorf("the guard named\n%s\nwant\n%s", reads, want)
	}
}

// checkerVerdictReadsIn is each use in file of a name in checkerVerdictReads, called or held, by path, line and name.
func checkerVerdictReadsIn(fileSet *token.FileSet, file *ast.File) []string {
	var reads []string
	ast.Inspect(file, func(node ast.Node) bool {
		if selector, isSelector := node.(*ast.SelectorExpr); isSelector && checkerVerdictReads[selector.Sel.Name] {
			position := fileSet.Position(selector.Sel.Pos())
			reads = append(reads, fmt.Sprintf("%s:%d %s", position.Filename, position.Line, selector.Sel.Name))
		}
		return true
	})
	return reads
}
