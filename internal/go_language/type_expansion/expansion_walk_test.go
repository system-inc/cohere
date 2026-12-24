package type_expansion

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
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

// writtenShapes are the ways a method can write its own type parameter B into the argument of the instance it hands
// back, each by a kind of type eachWritten enters: one it doesn't enter hides B, and the walk never ends.
var writtenShapes = map[string]string{
	"a function's result":    "func() B",
	"a function's parameter": "func(B)",
	"a map's key":            "map[Key[B]]int",
	"a map's value":          "map[string]B",
	"a channel":              "chan B",
	"an array":               "[2]B",
	"a pointer":              "*B",
	"a struct's field":       "struct{ Held B }",
	"an interface's method":  "interface{ Get() B }",
	"an embedded interface":  "interface{ Getter[B] }",
	"a type argument":        "Pair[int, B]",
	"an alias's argument":    "Many[B]",
	"an instance of its own": "List[List[B]]",
}

// A walk ends whatever kind of type a method writes its own type parameter in.
func TestAWalkEndsHoweverAMethodWritesItsOwnTypeParameter(test *testing.T) {
	test.Parallel()
	for name, shape := range writtenShapes {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			checked, instances, refused := checkedPackage(test, "shapes", "type Key[A any] struct{}\n\n"+
				"type Getter[A any] interface{ Get() A }\n\ntype Pair[A, B any] struct{}\n\n"+
				"type Many[A any] = []A\n\ntype List[A any] []A\n\n"+
				"func (List[A]) To[B any]() (to List["+shape+"]) { return }\n\nvar Held List[int]\n", nil)
			if refused != 0 {
				test.Fatalf("go/types finds %d errors in code it should take", refused)
			}
			stopped := time.AfterFunc(30*time.Second, func() { panic("the walk of " + name + " doesn't end") })
			defer stopped.Stop()
			ExpandInstances(instances, false)
			ExpandFrom(checked, map[types.Type]bool{}, StopNever)
		})
	}
}

// A walk ends on a method with type parameters of its own, from the instances a package's checker recorded and from its
// declarations alike, in code that is well typed. One that doesn't end takes all the stack or memory there is, so the
// process is stopped by its own words well before that.
func TestAWalkEndsOnAMethodWithTypeParametersOfItsOwn(test *testing.T) {
	test.Parallel()
	for name, source := range genericMethods {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			checked, instances, refused := checkedPackage(test, "methods", source, nil)
			if refused != 0 {
				test.Fatalf("go/types finds %d errors in code it should take", refused)
			}
			stopped := time.AfterFunc(30*time.Second, func() { panic("the walk of " + name + " doesn't end") })
			defer stopped.Stop()
			ExpandInstances(instances, false)
			ExpandFrom(checked, map[types.Type]bool{}, StopNever)
		})
	}
}

// growing are packages whose types hold ever larger instances of themselves, by how: through a pointer, through a
// method's result, which go/types gives an instance only once asked, through two fields, so each step holds twice as
// many, and beside another error, where go/types says nothing of the cycle.
var growing = map[string]string{
	"a pointer": "type Ref[Element any] *Ref[[]Element]\n\nvar Held Ref[int]\n",
	"a method": "type Ref[Element any] struct{}\n\nfunc (Ref[Element]) Next() (next Ref[[]Element]) { return }\n\n" +
		"var Held Ref[int]\n",
	"two fields": "type Ref[Element any] struct {\n\tleft *Ref[[]Element]\n\tright *Ref[*Element]\n}\n\n" +
		"var Held Ref[int]\n",
	"beside a method with a type parameter of its own": "type Ref[Element any] struct{ next *Ref[[]Element] }\n\n" +
		"func (Ref[Element]) Map[Other any]() (other Ref[Other]) { return }\n\nvar Held Ref[int]\n",
	"beside another error": "type Ref[Element any] *Ref[[]Element]\n\nvar Held Ref[int]\n\n" +
		"var Wrong string = 1\n",
}

// A package go/types refuses is still typed, and the load still expands its instances, so the walk of one whose
// types never stop growing ends all the same (#2xn3qbq). A walk that doesn't end takes all the memory there is, so
// the process is stopped by its own words well before that.
func TestExpandInstancesEndsOnATypeThatHoldsALargerInstanceOfItself(test *testing.T) {
	test.Parallel()
	for name, source := range growing {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			instances, refused := checkedInstances(test, source)
			if refused == 0 || len(instances) == 0 {
				test.Fatalf("want the source refused with its instances recorded, got %d errors and %d instances",
					refused, len(instances))
			}
			stopped := time.AfterFunc(30*time.Second, func() { panic("the walk of " + name + " doesn't end") })
			defer stopped.Stop()
			ExpandInstances(instances, true)
		})
	}
}

// growthRows are declarations by what their arguments do, each with the generics whose instances never end, sorted:
// those whose parameter comes back to itself inside a larger type, and none for one that only swaps its arguments,
// hands one on as it is, or is handed a larger one that never comes back.
var growthRows = map[string]struct {
	source string
	want   []string
}{
	"through its own pointer": {"type Ref[A any] *Ref[[]A]\n\nvar Held Ref[int]\n", []string{"Ref"}},
	"through a method, by the receiver's own names": {
		"type Ref[A, B any] struct{}\n\nfunc (Ref[X, Y]) Next() (next Ref[X, []Y]) { return }\n\n" +
			"var Held Ref[int, int]\n",
		[]string{"Ref"},
	},
	"through another generic": {
		"type Left[A any] struct{ right *Right[[]A] }\n\ntype Right[A any] struct{ left *Left[A] }\n\n" +
			"var Held Left[int]\n",
		[]string{"Left", "Right"},
	},
	"swapped and enlarged": {
		"type Pair[A, B any] struct{ next *Pair[[]B, A] }\n\nvar Held Pair[int, string]\n",
		[]string{"Pair"},
	},
	"held by one that grows": {
		"type Box[A any] struct{ value A }\n\ntype Ref[A any] struct{ next *Ref[Box[A]] }\n\nvar Held Ref[int]\n",
		[]string{"Ref"},
	},
	"swapped": {"type Pair[A, B any] struct{ next *Pair[B, A] }\n\nvar Held Pair[int, string]\n", nil},
	"handed on": {
		"type List[A any] struct{ next *List[A] }\n\nvar Held List[int]\n", nil,
	},
	"enlarged once, from another parameter": {
		"type Pair[A, B any] struct{ next *Pair[[]B, int] }\n\nvar Held Pair[int, string]\n", nil,
	},
	"a larger one written out": {"type List[A any] struct{ next *List[[]int] }\n\nvar Held List[int]\n", nil},
}

// The generics whose instances never end are told exactly from those that only look it, since a walk that stops short
// at any other leaves an instance unexpanded for two checkers to race on. go/types refuses each growing row as a cycle
// and takes every other, so its word is the oracle.
func TestGrowingGenericsAreThoseGoTypesRefuses(test *testing.T) {
	test.Parallel()
	for name, row := range growthRows {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			instances, refused := checkedInstances(test, row.source)
			if (refused > 0) != (len(row.want) > 0) {
				test.Fatalf("go/types finds %d errors, and the row wants %q to grow", refused, row.want)
			}
			var got []string
			for generic := range growingGenerics(instances) {
				got = append(got, generic.Obj().Name())
			}
			slices.Sort(got)
			if !slices.Equal(got, row.want) {
				test.Errorf("%q grow, want %q", got, row.want)
			}
		})
	}
}

// growingDependencies are packages by how a generic of theirs grows, which a user that holds an instance of it learns
// from the generic's declaration alone: the user's checker records the one instance the user writes.
var growingDependencies = map[string]string{
	"by its type": "type Ref[A any] *Ref[[]A]\n",
	"by a method": "type Ref[A any] struct{}\n\nfunc (Ref[X]) Next() (next Ref[[]X]) { return }\n",
	"by a constraint of a method's own": "type Ref[A any] struct{}\n\n" +
		"func (Ref[X]) Into[C interface{ ~[]Ref[[]X] }]() (into C) { return }\n",
}

// A generic of another package that grows is known by what its own declaration writes, its methods among it, since
// the package that holds an instance of it is one go/types takes, and records none of the larger ones. The walk from
// that one instance ends for knowing it.
func TestAnotherPackagesGrowingGenericIsKnownByItsDeclaration(test *testing.T) {
	test.Parallel()
	for name, source := range growingDependencies {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			dependency, _, dependencyRefused := checkedPackage(test, "dependency", source, nil)
			_, instances, refused := checkedPackage(test, "user",
				"import \"dependency\"\n\nvar Held dependency.Ref[int]\n",
				dependency)
			if dependencyRefused == 0 || refused != 0 || len(instances) != 1 {
				test.Fatalf("want the dependency refused, the user taken and one instance, got %d errors, %d and %d",
					dependencyRefused, refused, len(instances))
			}
			growing := growingGenerics(instances)
			if len(growing) != 1 {
				test.Errorf("%d generics grow, want Ref alone", len(growing))
			}
			stopped := time.AfterFunc(30*time.Second, func() { panic("the walk of " + name + " doesn't end") })
			defer stopped.Stop()
			ExpandInstances(instances, true)
		})
	}
}

// importerOf is a types.Importer of one package.
type importerOf struct{ imported *types.Package }

// Import is the one package, whatever the path.
func (importer importerOf) Import(string) (*types.Package, error) { return importer.imported, nil }

// checkedInstances are the instances go/types records checking source as a package, and how many errors it finds, let
// go since it types what it refuses.
func checkedInstances(test *testing.T, source string) (map[*ast.Ident]types.Instance, int) {
	test.Helper()

	_, instances, refused := checkedPackage(test, "grows", source, nil)
	return instances, refused
}

// checkedPackage is source type-checked as the package at path over dependency, nil for a source that imports nothing,
// with the instances go/types records and how many errors it finds (checkedInstances).
func checkedPackage(
	test *testing.T,
	path string,
	source string,
	dependency *types.Package,
) (*types.Package, map[*ast.Ident]types.Instance, int) {
	test.Helper()

	fileSet := token.NewFileSet()
	file, parseError := parser.ParseFile(fileSet, path+".go", "package "+path+"\n\n"+source,
		parser.SkipObjectResolution)
	if parseError != nil {
		test.Fatal(parseError)
	}
	typeInformation := &types.Info{Instances: map[*ast.Ident]types.Instance{}}
	refused := 0
	configuration := types.Config{Error: func(error) { refused++ }, Importer: importerOf{imported: dependency}}
	// Ignored: Error counts what the check finds, and the package is typed all the same.
	checked, _ := configuration.Check(path, fileSet, []*ast.File{file}, typeInformation)
	return checked, typeInformation.Instances, refused
}
