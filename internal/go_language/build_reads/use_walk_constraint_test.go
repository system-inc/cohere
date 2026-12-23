package build_reads

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"
)

// A constraint of the package's own that holds a larger instance of itself, Grows[int] a Grows[[]int] and that a
// Grows[[][]int], is entered once, as its generic declares it, so the walk of it ends (useWalk.deep). go/types refuses
// it as an instantiation cycle and still types it, and a load walks broken code as it walks any other.
func TestAConstraintThatHoldsALargerInstanceOfItselfIsEnteredOnce(test *testing.T) {
	test.Parallel()

	const source = "package grows\n\ntype Grows[Element any] interface{ Next() Grows[[]Element] }\n\n" +
		"func use[Value Grows[int]](value Value) {}\n"
	fileSet := token.NewFileSet()
	file, parseError := parser.ParseFile(fileSet, "grows.go", source, parser.SkipObjectResolution)
	if parseError != nil {
		test.Fatal(parseError)
	}
	typeInformation := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{},
		Defs: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{},
		Instances: map[*ast.Ident]types.Instance{}}
	refused := 0
	configuration := types.Config{Error: func(error) { refused++ }}
	// Ignored: the cycle is the error, which Error counts, and the package is typed all the same.
	checked, _ := configuration.Check("grows", fileSet, []*ast.File{file}, typeInformation)
	if refused == 0 || checked == nil {
		test.Fatalf("want the source refused and still typed, got %d errors and the package %v", refused, checked)
	}
	collected := typeReads{uses: map[ObjectUse]bool{}, selections: map[selectionIdentity]Selection{}}
	walk := walkUsesKeeping(&collected, checked, typeInformation, []*ast.File{file}, false, false)
	if len(walk.constrained) != 1 {
		test.Errorf("the walk entered %d constraints, want Grows alone", len(walk.constrained))
	}
}
