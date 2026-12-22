package rule

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/system-inc/cohere/internal/go_language/cgo_translation"
)

// everyFileInherits is an Inheritance that hands on every file, with no finding on it.
type everyFileInherits struct{}

// Inherits answers that filename is inherited.
func (everyFileInherits) Inherits(string, string) bool { return true }

// Findings answers that the host found nothing.
func (everyFileInherits) Findings(string, string) []InheritedFinding { return nil }

// Took records nothing.
func (everyFileInherits) Took(string, string, int) {
	// No test of these counts what was taken.
}

// An extra build judges a file that imports "C" itself, whole, whatever the host offers: the syntax it reads is its own
// translation, which another build's tags and flags can give other types. A plain file beside it is inherited, and its
// bodies stand, as ever.
func TestATranslationIsNeverTakenFromTheHost(test *testing.T) {
	test.Parallel()
	fileSet := token.NewFileSet()
	parsed := func(name string, contents string) *ast.File {
		file, parseError := parser.ParseFile(fileSet, name, contents, parser.ParseComments)
		if parseError != nil {
			test.Fatal(parseError)
		}
		return file
	}
	const native = "package native\n\nimport \"C\"\n\nfunc Native() {}\n"
	translated := parsed("/cache/9b/9bc80f83-d", strings.Replace(native, `"C"`, `_ "unsafe"`, 1))
	if _, pairError := cgo_translation.Reposition(translated, parsed("/project/native.go", native)); pairError != nil {
		test.Fatal(pairError)
	}
	files := []*ast.File{translated, parsed("/project/plain.go", "package native\n\nfunc Plain() {}\n")}
	pass := &analysis.Pass{Fset: fileSet, Files: files, ResultOf: map[*analysis.Analyzer]any{
		Inherited: Inheritance(everyFileInherits{}),
		Standing:  StandingBodies(&everyFunctionStands{}),
	}}
	translation, plain := fileSet.File(files[0].FileStart), fileSet.File(files[1].FileStart)
	inherited, _ := InheritedFiles(pass, Namespace+"planted")
	if inherited[translation] || !inherited[plain] {
		test.Errorf("the build inherits native.go %t and plain.go %t, want plain.go alone", inherited[translation],
			inherited[plain])
	}
	spans := StandingSpans(pass)
	if len(spans[translation]) != 0 || len(spans[plain]) != 1 {
		test.Errorf("%d bodies stand in native.go and %d in plain.go, want plain.go's one", len(spans[translation]),
			len(spans[plain]))
	}
}
