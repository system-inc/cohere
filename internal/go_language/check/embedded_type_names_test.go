package check

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"
	"time"
)

// What a type embeds is read as its generic declares it, so a type that embeds an ever larger instance of itself,
// which go/types refuses and still types, is read once and the walk ends (#2xn3qbq).
func TestEmbeddedTypeNamesEndOnATypeThatEmbedsALargerInstanceOfItself(test *testing.T) {
	test.Parallel()

	fileSet := token.NewFileSet()
	file, parseError := parser.ParseFile(fileSet, "grows.go", "package grows\n\n"+
		"type Grows[Element any] struct{ *Grows[[]Element] }\n\nvar Held Grows[int]\n", parser.SkipObjectResolution)
	if parseError != nil {
		test.Fatal(parseError)
	}
	refused := 0
	configuration := types.Config{Error: func(error) { refused++ }}
	// Ignored: Error counts what the check finds, and the package is typed all the same.
	checked, _ := configuration.Check("grows", fileSet, []*ast.File{file}, nil)
	if refused == 0 {
		test.Fatal("go/types takes a type that embeds a larger instance of itself, so the fixture tells nothing")
	}
	stopped := time.AfterFunc(10*time.Second, func() { panic("the walk of what Grows embeds doesn't end") })
	defer stopped.Stop()
	embedded := embeddedTypeNames(checked.Scope().Lookup("Held").Type())
	if len(embedded) != 1 || embedded[0].Name() != "Grows" {
		test.Errorf("Held embeds %v, want Grows alone", embedded)
	}
}
