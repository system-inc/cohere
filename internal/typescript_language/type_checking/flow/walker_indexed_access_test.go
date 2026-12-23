package flow

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// withTypes builds a program of declarations and a generic function holding a variable of each type in types, and hands
// visit its checker and a reader of each variable's type by name. In types, `T['value']` is an indexed access and T,
// Key and Text are type parameters.
func withTypes(
	test *testing.T,
	declarations string,
	types map[string]string,
	visit func(typeChecker *checker.Checker, named func(name string) *checker.Type),
) {
	test.Helper()
	var source strings.Builder
	source.WriteString(declarations + "\nexport function scope<\n    T extends { readonly value: number },\n" +
		"    Key extends keyof T,\n    Text extends string,\n>(): void {\n")
	for name, text := range types {
		source.WriteString("    let " + name + "!: " + text + ";\n")
	}
	source.WriteString("}\n")
	visited := false
	reader := rule.Rule[rule.NoOptions]{
		Name:             "fixture/reads-types",
		NeedsTypeChecker: true,
		Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
			variables := map[string]*ast.Node{}
			var find func(node *ast.Node) bool
			find = func(node *ast.Node) bool {
				if node.Kind == ast.KindVariableDeclaration {
					variables[node.Name().Text()] = node.Type()
				}
				return node.ForEachChild(find)
			}
			ruleContext.SourceFile.AsNode().ForEachChild(find)
			visited = true
			visit(ruleContext.TypeChecker, func(name string) *checker.Type {
				test.Helper()
				if variables[name] == nil {
					test.Fatalf("the fixture declares no %s", name)
				}
				return checker.CheckerGetTypeFromTypeNode(ruleContext.TypeChecker, variables[name])
			})
			return nil
		},
	}
	rule_testing.RunTyped(test, reader, "Case.ts", source.String())
	if !visited {
		test.Fatal("the fixture's types were never read")
	}
}

// TestATypeReachesAnIndexedAccessInTheStepsItIsAway: each row's access is exactly steps away, by the one kind of step
// the row names, so the question says yes with that many left and no with one fewer. An open type is yes with none, and
// going to a member of a union or an intersection takes none, though it takes the walk one.
func TestATypeReachesAnIndexedAccessInTheStepsItIsAway(test *testing.T) {
	test.Parallel()
	const declarations = `interface Getter<V> { get(): V }
interface Putter<V> { put(value: V): void }
interface Split<V> { get held(): V; set held(value: number) }
declare class Box<V> { constructor(); held: V }
interface Built<V> { new (): Box<V>; readonly prototype: Box<V> }`
	for name, row := range map[string]struct {
		text  string
		steps int
	}{
		"the access itself":                   {`T['value']`, 0},
		"an access by a key of T":             {`T[Key]`, 0},
		"a union's member's property":         {`{ readonly a: 1 } | { readonly b: T['value'] }`, 1},
		"a union's member":                    {`T['value'] | undefined`, 0},
		"an intersection's member":            {`T['value'] & { readonly tag: 1 }`, 0},
		"an intersection's member's element":  {`T['value'][] & { readonly tag: 1 }`, 1},
		"a member of a member":                {`(T['value'] & { readonly tag: 1 }) | undefined`, 0},
		"an intersection's property":          {`{ readonly a: 1 } & { readonly b: T['value'] }`, 1},
		"an array's element":                  {`readonly T['value'][]`, 1},
		"a tuple's element":                   {`readonly [1, T['value']]`, 1},
		"a map's value":                       {`Map<string, T['value']>`, 1},
		"a set's member":                      {`ReadonlySet<T['value']>`, 1},
		"a function's return":                 {`() => T['value']`, 1},
		"a function's parameter":              {`(first: 1, second: T['value']) => void`, 1},
		"a property":                          {`{ readonly a: 1; readonly b: T['value'] }`, 1},
		"a method's return":                   {`Getter<T['value']>`, 2},
		"a method's parameter":                {`Putter<T['value']>`, 2},
		"an accessor, by its read type":       {`Split<T['value']>`, 1},
		"a class's field":                     {`Box<T['value']>`, 1},
		"a constructor's prototype":           {`Built<T['value']>`, 2},
		"a mapped type's property":            {`{ [Each in 'a' | 'b']: T['value'] }`, 1},
		"a library method's type parameter":   {`string[]`, 2},
		"a type parameter":                    {`T`, 0},
		"a conditional type":                  {`Text extends 'a' ? 1 : 2`, 0},
		"the keys of a type parameter":        {`keyof T`, 0},
		"a template over a type parameter":    {"`a${Text}`", 0},
		"a mapped type over open keys":        {`{ [Each in keyof T]: 1 }`, 0},
		"a mapped type over some open keys":   {`{ [Each in keyof T | 'id']: 1 }`, 0},
		"a mapped type that renames its keys": {`{ [Each in 'a' as Text extends 'b' ? Each : never]: 1 }`, 0},
		"an open type under two properties":   {`{ readonly a: { readonly b: T } }`, 2},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			withTypes(test, declarations, map[string]string{"held": row.text},
				func(typeChecker *checker.Checker, named func(name string) *checker.Type) {
					if !NewWalker(typeChecker).reachesIndexedAccess(named("held"), row.steps) {
						test.Errorf("%s is said to lead to no indexed access in %d steps", row.text, row.steps)
					}
					if row.steps > 0 && NewWalker(typeChecker).reachesIndexedAccess(named("held"), row.steps-1) {
						test.Errorf("%s is said to lead to an indexed access in %d steps, one too few",
							row.text, row.steps-1)
					}
				})
		})
	}
}

// TestAReachAnswerHoldsOnlyForItsSteps: a walker remembers what it worked out of a type, so what one question left
// behind must not answer another that has more steps, or fewer. Left and Right hold each other and the access is behind
// Right, asked from each side first; Loop holds itself and nothing else.
func TestAReachAnswerHoldsOnlyForItsSteps(test *testing.T) {
	test.Parallel()
	const declarations = `interface Left<V> { readonly right: Right<V> }
interface Right<V> { readonly left: Left<V>; readonly held: V }
interface Loop { readonly self: Loop }`
	type question struct {
		name string
		left int
		want bool
	}
	for name, questions := range map[string][]question{
		"from the left first": {
			{"left", 1, false}, {"left", 2, true}, {"right", 0, false}, {"right", 1, true},
		},
		"from the right first": {
			{"right", 0, false}, {"left", 1, false}, {"right", 1, true}, {"left", 2, true},
		},
		"more steps first": {
			{"left", 3, true}, {"left", 1, false}, {"right", 3, true}, {"right", 0, false}, {"left", 2, true},
		},
		// Nothing in far leads back to it, so no question under the first has answered it for fewer steps.
		"more steps first, of a type nothing leads back to": {{"far", 3, true}, {"far", 1, false}, {"far", 2, true}},
		"a type that holds only itself": {
			{"loop", 3, false}, {"loop", maximumDepth, false}, {"loop", 1, false},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			withTypes(
				test,
				declarations,
				map[string]string{
					"left": "Left<T['value']>", "right": "Right<T['value']>", "loop": "Loop",
					"far": "{ readonly near: { readonly held: T['value'] } }",
				},
				func(typeChecker *checker.Checker, named func(name string) *checker.Type) {
					walker := NewWalker(typeChecker)
					for index, asked := range questions {
						if got := walker.reachesIndexedAccess(named(asked.name), asked.left); got != asked.want {
							test.Errorf("question %d, %s with %d steps left: %t, want %t",
								index+1, asked.name, asked.left, got, asked.want)
						}
					}
				},
			)
		})
	}
}

// TestTheReachQuestionTakesEveryStepTheWalkTakes: the walk relates two types and the reach question reads one, so
// their steps are written twice, and this fails when they differ. Each row is walked with every option on and with
// none, and each type the walk judged must be a part, by the question's own reading, of a type it judged just before
// it on the path. A row's paths say the walk took the steps the row is there for. The last row holds shapes the walk
// doesn't go into yet, whose two sides differ, so a walk that learns one fails here until the question learns it.
//
// A generic method's signature is instantiated on the way, so its parts are no part of what declares them. There the
// type parameter itself is open, which TestATypeReachesAnIndexedAccessInTheStepsItIsAway holds.
func TestTheReachQuestionTakesEveryStepTheWalkTakes(test *testing.T) {
	test.Parallel()
	const declarations = `interface Animal { readonly name: string }
interface Dog extends Animal { readonly bark: 'woof' }
interface Holds<V> {
    held: V;
    readonly kept: { kept: V };
    give(): { given: V };
    take(value: { taken: V }): void;
    each: (value: { asked: V }) => { answered: V };
}
interface Split<V> { get held(): V; set held(value: V | null) }
interface Built<V> { new (): { made: V }; readonly prototype: { made: V } }
interface Unread<V> {
    readonly indexed: { [name: string]: V };
    readonly built: new () => { made: V };
    readonly loaded: { (value: 1): V; (value: 2): V };
    readonly rest: (...all: V[]) => void;
    readonly bound: (this: { me: V }) => void;
}`
	for name, row := range map[string]struct {
		source, target string
		paths          []string
	}{
		"a union on each side": {
			`{ a: Dog } | { b: Dog[] }`, `{ a: Animal } | { b: Animal[] } | undefined`, []string{".a", ".b"},
		},
		"an intersection as the target": {`Dog[] & { tag: 1 }`, `Animal[] & { tag: number }`, []string{"[]"}},
		"an intersection as the source": {`Dog[] & { tag: 1 }`, `Animal[]`, []string{"[]"}},
		"an intersection's properties":  {`{ a: Dog } & { b: 1 }`, `{ a: Animal }`, []string{".a"}},
		"an array":                      {`{ a: 1 }[]`, `readonly { a: number }[]`, []string{"[]", "[].a"}},
		"a tuple as an array":           {`[Dog, 1]`, `(Animal | number)[]`, []string{"[]"}},
		"a tuple":                       {`[Dog, 1]`, `[Animal, number]`, []string{"[0]", "[1]"}},
		"a set":                         {`Set<Dog>`, `ReadonlySet<Animal>`, []string{"<ReadonlySet member>"}},
		"an array seen as an interface": {
			`Dog[]`, `{ readonly length: 1; at(index: 0): Animal }`, []string{".at()"},
		},
		"properties, methods and functions": {
			`Holds<Dog>`, `Holds<Animal>`,
			[]string{".held", ".kept", ".give()", ".take(value)", ".each()", ".each(value)"},
		},
		"an accessor":               {`Split<Dog>`, `Split<Animal>`, []string{".held"}},
		"a constructor's prototype": {`Built<Dog>`, `Built<Animal>`, []string{".prototype", ".prototype.made"}},
		"a type parameter's constraint": {
			`T`, `{ readonly value: number | string }`, []string{"", ".value"},
		},
		"shapes the walk does not go into": {
			`Unread<Dog>`, `Unread<Animal>`, []string{".indexed", ".built", ".loaded", ".rest", ".bound"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			withTypes(
				test,
				declarations,
				map[string]string{"source": row.source, "target": row.target},
				func(typeChecker *checker.Checker, named func(name string) *checker.Type) {
					took := map[string]bool{}
					for _, options := range []WalkOptions{
						{}, {ObjectIntersections: true, Methods: true, WriteTypes: true},
					} {
						walker := NewWalker(typeChecker)
						var judged []Pair
						walker.WalkWith(Site{Source: named("source"), Target: named("target")},
							func(pair Pair) (bool, bool) {
								pair.Path = slices.Clone(pair.Path)
								took[PathText(pair.Path)] = true
								if len(judged) > 0 {
									expectParts(test, walker, judged, pair)
								}
								judged = append(judged, pair)
								return false, true
							}, options)
					}
					for _, path := range row.paths {
						if !took[path] {
							test.Errorf("the walk never came to %q, only to %v", path, took)
						}
					}
				},
			)
		})
	}
}

// expectParts asserts that each type of pair is one the reach question goes to in one step or none from a pair judged
// earlier on the way to it: at the same path, whose member it is, or at the path one step shorter. A type that didn't
// move, as a union's source doesn't while its target's members are tried, is its own.
func expectParts(test *testing.T, walker *Walker, judged []Pair, pair Pair) {
	test.Helper()
	for _, reached := range []*checker.Type{pair.Source, pair.Target} {
		covered := slices.ContainsFunc(judged, func(before Pair) bool {
			if len(before.Path) > len(pair.Path) || len(before.Path) < len(pair.Path)-1 ||
				!slices.Equal(before.Path, pair.Path[:len(before.Path)]) {
				return false
			}
			return slices.ContainsFunc([]*checker.Type{before.Source, before.Target}, func(whole *checker.Type) bool {
				isReached := func(part *checker.Type) bool { return part == reached }
				// The members of whole, and of its members, each its own.
				within := []*checker.Type{whole}
				for index := 0; index < len(within); index++ {
					within = append(within, membersOf(within[index])...)
				}
				return slices.ContainsFunc(within, func(member *checker.Type) bool {
					return member == reached || walker.mayBecomeIndexedAccess(member) ||
						walker.anyPart(member, isReached)
				})
			})
		})
		if !covered {
			test.Errorf("the walk came to %s at %q, a step the reach question doesn't take",
				walker.typeChecker.TypeToString(reached), PathText(pair.Path))
		}
	}
}

// TestALargeWalkLeavesALatePairThatLeadsToNoIndexedAccess: a walk that asks for indexed accesses alone judges fewer
// pairs than one that doesn't, and only once it is large. Both find nothing here.
func TestALargeWalkLeavesALatePairThatLeadsToNoIndexedAccess(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		fields int
		fewer  bool
	}{"a small walk": {10, false}, "a large walk": {300, true}} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			var declarations strings.Builder
			declarations.WriteString("interface Late<N> {\n")
			for field := range row.fields {
				index := strconv.Itoa(field)
				declarations.WriteString("    readonly f" + index + ": { readonly g" + index + ": N };\n")
			}
			declarations.WriteString("    readonly a: { readonly b: { readonly c: { readonly d: Deep<N> } } };\n}\n" +
				"interface Deep<N> { readonly e: { readonly h: N } }")
			withTypes(
				test,
				declarations.String(),
				map[string]string{"source": "Late<1>", "target": "Late<number>"},
				func(typeChecker *checker.Checker, named func(name string) *checker.Type) {
					judgedWith := func(options WalkOptions) int {
						judged := 0
						NewWalker(typeChecker).WalkWith(Site{Source: named("source"), Target: named("target")},
							func(pair Pair) (bool, bool) { judged++; return false, true }, options)
						return judged
					}
					every, asking := judgedWith(WalkOptions{}), judgedWith(WalkOptions{IndexedAccessOnly: true})
					if row.fewer != (asking < every) {
						test.Errorf("the walk judged %d pairs, and %d asking for indexed accesses alone", every, asking)
					}
				},
			)
		})
	}
}
