package intermediate_representation_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/intermediate_representation"
)

// parenthesizedBlanks is a function that assigns to a blank in parentheses in each place Go takes one.
const parenthesizedBlanks = `package blanks

func assign(values map[string]int, channel <-chan int, each func(func(int, string) bool)) (last int) {
	var key string
	for (_) = range values {
	}
	for key, (_) = range values {
	}
	for (_), (_) = range each {
	}
	(_) = <-channel
	last, (_) = values[key]
	(_), (_) = <-channel
	return last
}
`

// A function that assigns to a blank in parentheses is built, as one that assigns to a bare blank is: go/types records
// no type for either, so a builder that asked for one panicked, and every rule that reads the representation was lost
// on the package (#qca0fjc).
func TestABlankInParenthesesIsABlank(test *testing.T) {
	test.Parallel()
	fileSet := token.NewFileSet()
	file, parseError := parser.ParseFile(fileSet, "blanks.go", parenthesizedBlanks, parser.SkipObjectResolution)
	if parseError != nil {
		test.Fatal(parseError)
	}
	information := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{},
		Uses: map[*ast.Ident]types.Object{}, Implicits: map[ast.Node]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{}, Scopes: map[ast.Node]*types.Scope{},
		Instances: map[*ast.Ident]types.Instance{}, FileVersions: map[*ast.File]string{}}
	checked, checkError := (&types.Config{GoVersion: "go1.27"}).Check("blanks", fileSet, []*ast.File{file},
		information)
	if checkError != nil {
		test.Fatal(checkError)
	}
	program := intermediate_representation.NewProgram(fileSet)
	built := program.CreatePackage(checked, []*ast.File{file}, information, false)
	assign := built.Function("assign")
	assign.Build()
	if len(assign.Blocks) == 0 {
		test.Error("assign has no blocks after Build")
	}
}
