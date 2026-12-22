package rule

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"

	"golang.org/x/tools/go/analysis"
)

// everyFileInherits is an Inheritance that hands on every file, with no finding on it, as the host's entry reads when
// it is asked by a name its findings do not say.
type everyFileInherits struct{}

// Inherits answers that filename is inherited.
func (everyFileInherits) Inherits(string, string) bool { return true }

// Findings answers that the host found nothing.
func (everyFileInherits) Findings(string, string) []InheritedFinding { return nil }

// Took records nothing.
func (everyFileInherits) Took(string, string, int) {
	// No test of these counts what was taken.
}

// An extra build judges the cgo tool's translation of a file itself, whole, whatever the host offers: the host names
// its findings there by the file as its author wrote it, so what it answers of the translation's own name is nothing,
// which would read as nothing found. A plain file beside it is inherited, and its bodies stand, as ever.
func TestATranslationIsNeverTakenFromTheHost(test *testing.T) {
	test.Parallel()
	fileSet := token.NewFileSet()
	files := []*ast.File{}
	for _, source := range []struct{ name, contents string }{
		{"/cache/9b/9bc80f83-d", "\n\n//line /project/native.go:1:1\npackage native\n\nfunc Native() {}\n"},
		{"/project/plain.go", "package native\n\nfunc Plain() {}\n"},
	} {
		file, parseError := parser.ParseFile(fileSet, source.name, source.contents, parser.ParseComments)
		if parseError != nil {
			test.Fatal(parseError)
		}
		files = append(files, file)
	}
	pass := &analysis.Pass{Fset: fileSet, Files: files, ResultOf: map[*analysis.Analyzer]any{
		Inherited: Inheritance(everyFileInherits{}),
		Standing:  StandingBodies(&everyFunctionStands{}),
	}}
	translation, plain := fileSet.File(files[0].FileStart), fileSet.File(files[1].FileStart)
	inherited, _ := InheritedFiles(pass, Namespace+"planted")
	if inherited[translation] || !inherited[plain] {
		test.Errorf("the build inherits the translation %t and plain.go %t, want plain.go alone",
			inherited[translation], inherited[plain])
	}
	spans := StandingSpans(pass)
	if len(spans[translation]) != 0 || len(spans[plain]) != 1 {
		test.Errorf("%d bodies stand in the translation and %d in plain.go, want plain.go's one",
			len(spans[translation]), len(spans[plain]))
	}
}
