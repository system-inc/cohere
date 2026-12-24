package build_reads

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"testing"
	"time"
)

// growingDependency declares types that hold ever larger instances of themselves, which go/types refuses as an
// instantiation cycle and still types: a named pointer to one, and a function that returns it.
const growingDependency = "package dependency\n\ntype Ref[Element any] *Ref[[]Element]\n\n" +
	"func Get() Ref[int] { return nil }\n"

// growingUsers are users of growingDependency by what of theirs holds an ever larger instance of itself, each with
// the uses of dependency its walk records.
var growingUsers = map[string]struct {
	source string
	want   []string
}{
	"a constraint of its own": {
		source: "type Grows[Element any] interface{ Next() Grows[[]Element] }\n\n" +
			"func use[Value Grows[int]](value Value) {}\n",
	},
	"a type of its own given to any": {
		source: "type Grows[Element any] struct{ next *Grows[[]Element] }\n\nvar held any = Grows[int]{}\n",
	},
	"another package's pointer": {
		source: "func use() { dependency.Get() }\n",
		want:   []string{"Get Member", "Ref Declared"},
	},
}

// A type that holds a larger instance of itself, Grows[int] a Grows[[]int] and that a Grows[[][]int], is entered once,
// as its generic declares it, so every walk of it ends (useWalk.deep, reaches and lookThrough). go/types refuses it as
// an instantiation cycle and still types it, and a load walks broken code as it walks any other. A walk that doesn't
// end takes all the memory there is, so the process is stopped by its own words well before that.
func TestATypeThatHoldsALargerInstanceOfItselfIsEnteredOnce(test *testing.T) {
	test.Parallel()

	for name, user := range growingUsers {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			dependency, _, _ := refusedPackage(test, unplacedDependency, growingDependency, nil)
			source := "package user\n\nimport _ \"" + unplacedDependency + "\"\n\n" + user.source
			if len(user.want) > 0 {
				source = "package user\n\nimport \"" + unplacedDependency + "\"\n\n" + user.source
			}
			checked, typeInformation, file := refusedPackage(test, unplacedUser, source, dependency)
			stopped := time.AfterFunc(30*time.Second, func() { panic("the walk of " + name + " doesn't end") })
			defer stopped.Stop()
			var got []string
			for use := range collectTypeReads(checked, typeInformation, []*ast.File{file}, false).uses {
				got = append(got, use.Object.Name()+" "+string(use.Kind))
			}
			slices.Sort(got)
			if !slices.Equal(got, user.want) {
				test.Errorf("recorded %q, want %q", got, user.want)
			}
		})
	}
}

// refusedPackage is source type-checked at path over dependency, its errors let go since go/types types what it
// refuses, with its type information and syntax.
func refusedPackage(
	test *testing.T,
	path string,
	source string,
	dependency *types.Package,
) (*types.Package, *types.Info, *ast.File) {
	test.Helper()

	fileSet := token.NewFileSet()
	file, parseError := parser.ParseFile(fileSet, "grows.go", source, parser.SkipObjectResolution)
	if parseError != nil {
		test.Fatal(parseError)
	}
	typeInformation := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{},
		Defs: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{},
		Implicits: map[ast.Node]types.Object{}, Instances: map[*ast.Ident]types.Instance{}}
	configuration := types.Config{
		Error: func(error) {
			// Set so the check goes on past its first error, which is the cycle the fixture is about.
		},
		Importer: importerOf(func(string) (*types.Package, error) {
			if dependency == nil {
				return nil, errors.New("no package to import")
			}
			return dependency, nil
		}),
	}
	// Ignored: the cycle is the error, and the package is typed all the same.
	checked, _ := configuration.Check(path, fileSet, []*ast.File{file}, typeInformation)
	return checked, typeInformation, file
}
