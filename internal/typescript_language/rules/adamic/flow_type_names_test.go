package adamic

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// comparedCase declares the types comparedNames compares, each named by Compared's fields.
const comparedCase = "import type { Shape as Other, Level as OtherLevel } from './Other.ts';\n" +
	"export interface Shape {\n\tsize: number;\n}\nexport declare enum Level {\n\tLow,\n\tHigh,\n}\n" +
	"export interface Box<Value> {\n\theld?: Value;\n}\n"

// comparedNames is what keysOf gives two types written in Case.ts, in the scope of two type parameters, List and Item.
func comparedNames(test *testing.T, one string, other string) ([]flowKey, []flowKey) {
	test.Helper()
	graph := indexGraph(test, map[string]string{
		"Other.ts": "export interface Shape {\n\tsize: number;\n}\nexport declare enum Level {\n\tLow,\n\tHigh,\n}\n",
		"Case.ts": comparedCase + "export interface Compared<List extends unknown[], Item> {\n\tone: " + one +
			";\n\tother: " + other + ";\n\tused?: [Other, OtherLevel, List, Item];\n}\n",
	}, indexBuild{checkers: 1})
	found := map[string][]flowKey{}
	walkProbe(test, graph, func(ruleContext rule.Context) {
		names := newFlowTypeNames(ruleContext.TypeChecker, ruleContext.Program)
		for _, sourceFile := range graph.ProjectFiles() {
			if !strings.HasSuffix(sourceFile.FileName().AsString(), "/Case.ts") {
				continue
			}
			compared := sourceFile.AsNode().Symbol().Exports().Get("Compared")
			for name, member := range compared.Members().All() {
				found[name] = names.keysOf(ruleContext.TypeChecker.GetTypeOfSymbol(member))
			}
		}
	})
	if len(found["one"]) == 0 || len(found["other"]) == 0 {
		test.Fatalf("%s and %s are named %+v, so nothing is compared", one, other, found)
	}
	return found["one"], found["other"]
}

// TestATupleIsNamedByItsElements: two tuples share a name exactly when a value of one is a value of the other by what
// they are written with: their elements in order, each one's own modifier, and `readonly`. A label tells none apart.
func TestATupleIsNamedByItsElements(test *testing.T) {
	test.Parallel()
	long := func(middle string) string {
		return "[" + strings.Repeat("'a', 'b', ", 40) + middle + strings.Repeat(", 'c', 'd'", 40) + "]"
	}
	for name, row := range map[string]struct {
		one   string
		other string
		same  bool
	}{
		"two of the same elements":                  {one: "[number, Shape]", other: "[number, Shape]", same: true},
		"the elements the other way round":          {one: "[number, string]", other: "[string, number]"},
		"readonly":                                  {one: "readonly [number]", other: "[number]"},
		"an optional element":                       {one: "[number?]", other: "[number | undefined]"},
		"an optional element that may be undefined": {one: "[number?]", other: "[(number | undefined)?]"},
		"a rest":                                     {one: "[string, ...number[]]", other: "[string, number]"},
		"a rest, and an array":                       {one: "[string, ...number[]]", other: "[string, number[]]"},
		"a variadic element":                         {one: "[string, ...List]", other: "[string, List]"},
		"a variadic element, and a rest":             {one: "[string, ...List]", other: "[string, ...Item[]]"},
		"a label":                                    {one: "[first: number]", other: "[number]", same: true},
		"two types of one name":                      {one: "[Shape]", other: "[Other]"},
		"a member of two enums of one name":          {one: "[Level.Low]", other: "[OtherLevel.Low]"},
		"two members of an enum":                     {one: "[Level.Low]", other: "[Level.High]"},
		"two literals":                               {one: "['one']", other: "['two']"},
		"an element in the middle of a long one":     {one: long("'middle'"), other: long("'other'")},
		"a union written in two orders":              {one: "[Shape | Other]", other: "[Other | Shape]", same: true},
		"two type parameters, each a value unknown":  {one: "[Item]", other: "[List]", same: true},
		"a type parameter, and a type it may be":     {one: "[Item]", other: "[number]"},
		"a tuple in a tuple, one of them readonly":   {one: "[[number]]", other: "[readonly [number]]"},
		"a tuple in a generic type, one is readonly": {one: "Box<[number]>", other: "Box<readonly [number]>"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			one, other := comparedNames(test, row.one, row.other)
			if slices.Equal(one, other) != row.same {
				test.Errorf("%s is named %+v and %s %+v, want them the same: %v", row.one, one, row.other, other,
					row.same)
			}
		})
	}
}

// TestAGenericOfATupleOfATypeParameterIsOpen: a type parameter in a tuple leaves the generic type the tuple is an
// argument of open, as one written there itself does, so a `Box<[Item]>` joins every Box.
func TestAGenericOfATupleOfATypeParameterIsOpen(test *testing.T) {
	test.Parallel()
	inTuple, alone := comparedNames(test, "Box<[number, Item]>", "Box<Item>")
	if !slices.Equal(inTuple, alone) || !inTuple[0].open {
		test.Errorf("Box<[number, Item]> is named %+v and Box<Item> %+v, want one open Box", inTuple, alone)
	}
	settled, _ := comparedNames(test, "Box<[number]>", "Box<Item>")
	if settled[0].open {
		test.Errorf("Box<[number]> is named %+v, an open Box, and nothing in it is free", settled)
	}
}
