package type_expansion

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"
	"time"
)

// genericMethods are packages go/types takes whose methods have type parameters of their own, by what a method hands
// back: each instance's method has fresh ones, so an instance made of one leads to another without end.
var genericMethods = map[string]string{
	"its own type": "type List[A any] []A\n\nfunc (List[A]) Map[B any](func(A) B) (list List[B]) { return }\n\n" +
		"var Held List[int]\n",
	"a larger one": "type List[A any] []A\n\nfunc (List[A]) Group[B any](func(A) B) (list List[[]B]) { return }\n\n" +
		"var Held List[int]\n",
	"another type that hands one back": "type Left[A any] []A\n\ntype Right[A any] []A\n\n" +
		"func (Left[A]) Turn[B any]() (right Right[B]) { return }\n\n" +
		"func (Right[A]) Turn[B any]() (left Left[B]) { return }\n\nvar Held Left[int]\n",
	"one its constraint names": "type List[A any] []A\n\ntype Of[A any] interface{ ~[]A }\n\n" +
		"func (List[A]) Into[B any, C Of[List[B]]]() (into C) { return }\n\nvar Held List[int]\n",
}

// A walk ends on a method with type parameters of its own, from the instances a package's checker recorded and from its
// declarations alike, in code that is well typed. One that doesn't end takes all the stack or memory there is, so the
// process is stopped by its own words well before that.
func TestAWalkEndsOnAMethodWithTypeParametersOfItsOwn(test *testing.T) {
	test.Parallel()
	for name, source := range genericMethods {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			fileSet := token.NewFileSet()
			file, parseError := parser.ParseFile(fileSet, "methods.go", "package methods\n\n"+source,
				parser.SkipObjectResolution)
			if parseError != nil {
				test.Fatal(parseError)
			}
			typeInformation := &types.Info{Instances: map[*ast.Ident]types.Instance{}}
			checked, checkError := (&types.Config{}).Check("methods", fileSet, []*ast.File{file}, typeInformation)
			if checkError != nil {
				test.Fatal(checkError)
			}
			stopped := time.AfterFunc(10*time.Second, func() { panic("the walk of " + name + " doesn't end") })
			defer stopped.Stop()
			ExpandInstances(typeInformation.Instances)
			ExpandFrom(checked, map[types.Type]bool{}, StopNever)
		})
	}
}
