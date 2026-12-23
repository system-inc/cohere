package build_reads

import (
	"slices"
	"testing"
)

// floorDependency is the floor fixture's dependency: a function for each kind of type a walk of the floor enters
// (useWalk.reaches), whose result holds Part, or for an interface's embedded type Shape, one step in, by that kind
// alone, so the user, who calls the function and drops its result, names neither.
const floorDependency = "package dependency\n\n" +
	"type Part struct{ Count int }\n\ntype Shape interface{ Area() int }\n\n" +
	"type Box[Element any] struct{}\n\ntype Renamed[Element any] = map[string]int\n\n" +
	"type Tied = *Part\n\ntype Link *Part\n\n" +
	"func Named() Part { return Part{} }\n\n" +
	"func NamedArgument() Box[Part] { return Box[Part]{} }\n\n" +
	"func NamedPointer() Link { return nil }\n\n" +
	"func Alias() Tied { return nil }\n\n" +
	"func AliasArgument() Renamed[Part] { return nil }\n\n" +
	"func Pointer() *Part { return nil }\n\n" +
	"func Slice() []Part { return nil }\n\n" +
	"func Array() [2]Part { return [2]Part{} }\n\n" +
	"func Channel() chan Part { return nil }\n\n" +
	"func MapKey() map[Part]int { return nil }\n\n" +
	"func MapValue() map[int]Part { return nil }\n\n" +
	"func Results() (int, Part) { return 0, Part{} }\n\n" +
	"func Parameter() func(Part) { return nil }\n\n" +
	"func Result() func() Part { return nil }\n\n" +
	"func Field() struct{ Held Part } { return struct{ Held Part }{} }\n\n" +
	"func InterfaceMethod() interface{ Take(Part) } { return nil }\n\n" +
	"func InterfaceEmbedded() interface {\n\tShape\n\tClose()\n} {\n\treturn nil\n}\n\n" +
	"type Parts []Part\n\ntype Pointers []*Part\n\ntype Shapes []Shape\n\n" +
	"func Each[Values ~[]Element, Element any](values Values) {}\n"

// floorUsers are users of floorDependency by what each does, each with every use of dependency it must record and no
// other. One of several results is taken as going where the walk can't see, so its use is whole too. A call that infers
// a type argument from what a named slice holds has it nowhere in an expression's type, only in the instance's own
// record (useWalk.instance).
var floorUsers = map[string]struct {
	body string
	want []string
}{
	"a named type": {"dependency.Named()", []string{"Named Member", "Part Declared"}},
	"a type argument": {
		"dependency.NamedArgument()",
		[]string{"Box Declared", "NamedArgument Member", "Part Declared"},
	},
	"a named pointer": {
		"dependency.NamedPointer()",
		[]string{"Link Declared", "NamedPointer Member", "Part Declared"},
	},
	"an alias":              {"dependency.Alias()", []string{"Alias Member", "Part Declared"}},
	"an alias's argument":   {"dependency.AliasArgument()", []string{"AliasArgument Member", "Part Declared"}},
	"a pointer":             {"dependency.Pointer()", []string{"Part Declared", "Pointer Member"}},
	"a slice":               {"dependency.Slice()", []string{"Part Declared", "Slice Member"}},
	"an array":              {"dependency.Array()", []string{"Array Member", "Part Declared"}},
	"a channel":             {"dependency.Channel()", []string{"Channel Member", "Part Declared"}},
	"a map's key":           {"dependency.MapKey()", []string{"MapKey Member", "Part Declared"}},
	"a map's value":         {"dependency.MapValue()", []string{"MapValue Member", "Part Declared"}},
	"one of two results":    {"dependency.Results()", []string{"Part Declared", "Part Whole", "Results Member"}},
	"a function parameter":  {"dependency.Parameter()", []string{"Parameter Member", "Part Declared"}},
	"a function result":     {"dependency.Result()", []string{"Part Declared", "Result Member"}},
	"a struct's field":      {"dependency.Field()", []string{"Field Member", "Part Declared"}},
	"an interface's method": {"dependency.InterfaceMethod()", []string{"InterfaceMethod Member", "Part Declared"}},
	"an interface's embedded type": {"dependency.InterfaceEmbedded()", []string{"InterfaceEmbedded Member",
		"Shape Declared"}},
	"an inferred interface": {"dependency.Each(dependency.Shapes(nil))", []string{"Each Member", "Shape Declared",
		"Shapes Declared", "Shapes Name", "Shapes Whole"}},
	"an inferred pointer": {"dependency.Each(dependency.Pointers(nil))", []string{"Each Member", "Part Declared",
		"Pointers Declared", "Pointers Name", "Pointers Whole"}},
	"an inferred type": {"dependency.Each(dependency.Parts(nil))", []string{"Each Member", "Part Whole",
		"Parts Declared", "Parts Name", "Parts Whole"}},
}

// The floor under every role enters each kind of type an expression can have, so what a call hands back is read
// whatever holds it and whether or not anything takes it: each user records exactly the uses its row names, and the
// one of Part or Shape turns on the kind of type the row is named for and nothing else.
func TestTheFloorEntersEachKindOfType(test *testing.T) {
	test.Parallel()

	for user, floor := range floorUsers {
		test.Run(user, func(test *testing.T) {
			test.Parallel()

			collected := readsOver(test, floorDependency, "package user\n\nimport \""+unplacedDependency+"\"\n\n"+
				"func use() { "+floor.body+" }\n")
			var got []string
			for use := range collected.uses {
				got = append(got, use.Object.Name()+" "+string(use.Kind))
			}
			slices.Sort(got)
			if !slices.Equal(got, floor.want) {
				test.Errorf("recorded %q, want %q", got, floor.want)
			}
		})
	}
}
