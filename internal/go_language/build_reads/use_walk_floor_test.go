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
	"func Each[Values ~[]Element, Element any](values Values) {}\n\n" +
	"type Small interface{ ~int }\n\ntype Bound interface{ Small }\n\n" +
	"type Limited[Element Small] struct{}\n\ntype Few[Element Small] = []Element\n\n" +
	"type Handler func()\n\ntype Handlers []Handler\n\nfunc Queue() chan<- Handler { return nil }\n"

// floorUsers are users of floorDependency by what each does, each with every use of dependency it must record and no
// other. One of several results is taken as going where the walk can't see, so its use is whole too. A call that infers
// a type argument from what a named slice holds has it nowhere in an expression's type, only in the instance's own
// record (useWalk.instance), and neither a generic's constraint nor where a nil goes is any expression's type.
// A type asserted is asked no more than what it declares, and a part of it what the part's own role asks.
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
	"a generic's constraint": {"var _ *dependency.Limited[int]", []string{"Limited Declared", "Limited Name",
		"Small Whole"}},
	"a generic alias's constraint": {"var _ *dependency.Few[int]", []string{"Few Name", "Small Whole"}},
	"a nil put in a slice": {"_ = len(dependency.Handlers{nil})", []string{"Handler Declared", "Handlers Declared",
		"Handlers Name"}},
	"an unnamed type asserted": {"switch any(0).(type) {\n\tcase []dependency.Part:\n\t}",
		[]string{"Part Declared", "Part Name"}},
	"an embedding interface asserted": {"switch any(0).(type) {\n\tcase interface{ dependency.Shape }:\n\t}",
		[]string{"Shape Declared", "Shape Name", "Shape Whole"}},
	"an inferred type": {"dependency.Each(dependency.Parts(nil))", []string{"Each Member", "Part Whole",
		"Parts Declared", "Parts Name", "Parts Whole"}},
}

// rangeDependency is the range fixture's dependency: a function for each kind of type a range goes over, named, so what
// it hands a variable is named in that type's declaration alone.
const rangeDependency = "package dependency\n\n" +
	"type Part struct{ Count int }\n\ntype Size int\n\n" +
	"type Parts []Part\n\ntype Pair [2]Part\n\ntype PairLink *Pair\n\n" +
	"type ByPart map[Part]int\n\ntype BySize map[int]Part\n\ntype Stream chan Part\n\n" +
	"type First func(yield Take)\n\ntype Take func(part Part, count int) bool\n\n" +
	"type Second func(yield func(count int, part Part) bool)\n\n" +
	"func Integer() Size { return 0 }\n\n" +
	"func Slice() Parts { return nil }\n\n" +
	"func Array() Pair { return Pair{} }\n\n" +
	"func Pointer() PairLink { return nil }\n\n" +
	"func Key() ByPart { return nil }\n\n" +
	"func Value() BySize { return nil }\n\n" +
	"func Channel() Stream { return nil }\n\n" +
	"func Yielded() First { return nil }\n\n" +
	"func YieldedSecond() Second { return nil }\n"

// rangeUsers are the clauses of a range over what each function of rangeDependency returns, by what it goes over, each
// with every use of dependency it must record and no other.
var rangeUsers = map[string]struct {
	clause string
	want   []string
}{
	"an integer": {"held = range dependency.Integer()", []string{"Integer Member", "Size Declared", "Size Whole"}},
	"a slice": {"_, held = range dependency.Slice()", []string{"Part Declared", "Part Whole", "Parts Declared",
		"Slice Member"}},
	"an array": {"_, held = range dependency.Array()", []string{"Array Member", "Pair Declared", "Part Declared",
		"Part Whole"}},
	"a pointer to an array": {"_, held = range dependency.Pointer()", []string{"Pair Declared", "PairLink Declared",
		"Part Declared", "Part Whole", "Pointer Member"}},
	"a map's keys": {"held = range dependency.Key()", []string{"ByPart Declared", "Key Member", "Part Declared",
		"Part Whole"}},
	"a map's values": {"_, held = range dependency.Value()", []string{"BySize Declared", "Part Declared",
		"Part Whole", "Value Member"}},
	"a channel": {"held = range dependency.Channel()", []string{"Channel Member", "Part Declared", "Part Whole",
		"Stream Declared"}},
	"a function's first value": {"held = range dependency.Yielded()", []string{"First Declared", "Part Declared",
		"Part Whole", "Take Declared", "Yielded Member"}},
	"a function's second value": {"_, held = range dependency.YieldedSecond()", []string{"Part Declared",
		"Part Whole", "Second Declared", "YieldedSecond Member"}},
	"nothing it keeps": {"range dependency.Slice()", []string{"Parts Declared", "Slice Member"}},
}

// What a range hands its variables is no expression's type, so a range over a named type of another package records it
// from that type's declaration: what its type declares, and, moved here to an empty interface, the type whole.
func TestARangeRecordsWhatItHandsItsVariables(test *testing.T) {
	test.Parallel()

	for over, ranged := range rangeUsers {
		test.Run(over, func(test *testing.T) {
			test.Parallel()

			requireUses(test, readsOver(test, rangeDependency, "package user\n\nimport \""+unplacedDependency+
				"\"\n\nvar held any\n\nfunc use() {\n\tfor "+ranged.clause+" {\n\t}\n}\n"), ranged.want)
		})
	}
}

// A constraint of the package's own is entered where a type parameter names it, so what it holds of another package is
// read whole, as a constraint written in place is: Own is declared as a Bound, so it holds the Small that Bound's
// declaration names and nothing of the package's does.
func TestAConstraintOfThePackagesOwnIsReadWhole(test *testing.T) {
	test.Parallel()

	requireUses(test, readsOver(test, floorDependency, "package user\n\nimport \""+unplacedDependency+"\"\n\n"+
		"type Own dependency.Bound\n\nfunc use[Value Own](Value) {}\n"),
		[]string{"Bound Declared", "Bound Name", "Small Whole"})
}

// requireUses fails the test unless collected holds the uses want names, each an object and its kind, and no other.
func requireUses(test *testing.T, collected typeReads, want []string) {
	test.Helper()

	var got []string
	for use := range collected.uses {
		got = append(got, use.Object.Name()+" "+string(use.Kind))
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		test.Errorf("recorded %q, want %q", got, want)
	}
}

// The floor under every role enters each kind of type an expression can have, so what a call hands back is read
// whatever holds it and whether or not anything takes it: each user records exactly the uses its row names, and the
// one of Part or Shape turns on the kind of type the row is named for and nothing else.
func TestTheFloorEntersEachKindOfType(test *testing.T) {
	test.Parallel()

	for user, floor := range floorUsers {
		test.Run(user, func(test *testing.T) {
			test.Parallel()

			requireUses(test, readsOver(test, floorDependency, "package user\n\nimport \""+unplacedDependency+
				"\"\n\nfunc use() { "+floor.body+" }\n"), floor.want)
		})
	}
}
