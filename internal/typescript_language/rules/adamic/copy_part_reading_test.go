package adamic

import (
	"bytes"
	"maps"
	"math/rand"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// outsideName is the name fixtureParts gives the outside part, which no file has.
const outsideName = "outside"

// fixtureParts is each of a program's own files' part, by the file's path, with the outside part beside them, all read
// by one checker, in the order of their paths, last to first when build is reversed.
func fixtureParts(test *testing.T, files map[string]string, build indexBuild) map[string]copyPart {
	test.Helper()
	build.checkers = 1
	parts := map[string]copyPart{}
	walkProbe(test, indexGraph(test, files, build), func(ruleContext rule.Context) {
		reading := newFlowReading(ruleContext.TypeChecker, ruleContext.Program)
		// By path, since a program lists its files as they loaded, and one built last to first is reversed already.
		sources := slices.SortedFunc(slices.Values(ruleContext.Program.SourceFiles()),
			func(one *ast.SourceFile, other *ast.SourceFile) int {
				return strings.Compare(one.FileName().AsString(), other.FileName().AsString())
			})
		if build.reversed {
			slices.Reverse(sources)
		}
		var outside []copyClass
		for _, sourceFile := range sources {
			if isOutsideProject(ruleContext.Program, sourceFile) {
				outside = append(outside, reading.accessorClassesIn(sourceFile)...)
				continue
			}
			parts[reading.names.declarations.of(ruleContext.Program, sourceFile.AsNode())] = reading.partOf(sourceFile)
			expectPackageNamesAsked(test, reading, sourceFile)
			expectLiteralsNamedAsTyped(test, reading, sourceFile)
		}
		parts[outsideName] = outsidePart(outside)
	})
	return parts
}

// expectSteadyParts holds a part to what keeps it between runs: the bytes of each file's part, and the outside's, are
// the same once a comment is written above every declaration, with the files loaded and read last to first in another
// folder. A part that moved with any of those would be one its key doesn't determine. It asks this of the copy rule's
// fixtures alone, those run under ruleName.
func expectSteadyParts(test *testing.T, ruleName string, files map[string]string, configuration string) {
	test.Helper()
	if ruleName != NoPrototypeMemberCopy.Name {
		return
	}
	commented := map[string]string{}
	for name, source := range files {
		commented[name] = source
		if extension := path.Ext(name); extension == ".ts" || extension == ".tsx" {
			commented[name] = commentedAbove(name, source)
		}
	}
	parts := fixtureParts(test, files, indexBuild{directory: "one", configuration: configuration})
	again := fixtureParts(test, commented, indexBuild{
		directory: "another/deeper", reversed: true, configuration: configuration,
	})
	for _, name := range slices.Sorted(maps.Keys(parts)) {
		part, other := parts[name], again[name]
		if !bytes.Equal(part.encode(), other.encode()) {
			test.Errorf("%s's part moved with a comment, a folder or the order the files were read in:\n%+v\n"+
				"first:\n%+v", name, other, part)
		}
	}
	if len(again) != len(parts) {
		test.Errorf("the second reading has %d parts and the first %d", len(again), len(parts))
	}
}

// commentedAbove is a source with a comment above every declaration and statement, on a line of its own where one
// starts a line, and before it on its line where one doesn't.
func commentedAbove(name string, source string) string {
	fileName := tspath.RootedFilePath("/repository/" + name)
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: fileName, PathKey: tspath.PathKey(fileName),
	}, source, core.GetScriptKindFromFileName(fileName))
	starts := map[int]bool{}
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if ast.IsDeclaration(node) || ast.IsStatement(node) {
			starts[scanner.SkipTrivia(source, node.Pos())] = true
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
	var commented strings.Builder
	written := 0
	for _, start := range slices.Sorted(maps.Keys(starts)) {
		commented.WriteString(source[written:start])
		written = start
		if line := source[strings.LastIndex(source[:start], "\n")+1 : start]; strings.Trim(line, " \t") == "" {
			commented.WriteString("// A comment.\n" + line)
		} else {
			commented.WriteString("/* A comment. */ ")
		}
	}
	commented.WriteString(source[written:])
	return commented.String()
}

// TestAdamicsProgramsGiveSteadyParts: Adamic's own programs, the longest sources here, give the same parts whatever
// comments they hold and whichever is read first.
func TestAdamicsProgramsGiveSteadyParts(test *testing.T) {
	test.Parallel()
	expectSteadyParts(test, NoPrototypeMemberCopy.Name, adamicPrograms(test), adamicConfiguration)
	expectKeptFindings(test, NoPrototypeMemberCopy.Name, adamicPrograms(test), adamicConfiguration)
}

// namelessFiles are two files that each declare an object with a type that has no name.
var namelessFiles = map[string]string{
	"Apple.ts": "export const apple = { apple: 1 };\n",
	"Zebra.ts": "export const zebra = { zebra: 1 };\n",
}

// namelessCase imports both of namelessFiles' objects, for a union of their types.
const namelessCase = "import { apple } from './Apple.ts';\nimport { zebra } from './Zebra.ts';\n" +
	"export interface Box<Value> {\n\theld?: Value;\n}\n"

// TestAPartFollowsNoOrderItsFilesLoadIn: the compiler lists the members of a type two files declare, and of a
// union of types with no name, by the order the files loaded in, which any other file's import can change. A part says
// the same in each, of a union of two files' named types too.
func TestAPartFollowsNoOrderItsFilesLoadIn(test *testing.T) {
	test.Parallel()
	for name, files := range map[string]map[string]string{
		"two declaration files' classes, one inheriting the other's accessor": {
			"Apple.d.ts": "declare class Apple {\n\tget apple(): string;\n}\n",
			"Zebra.d.ts": "declare class Zebra extends Apple {\n\tget zebra(): string;\n}\n",
		},
		"a class one file declares and another declares more of": {
			"Apple.d.ts": "declare class Shared {\n\tget apple(): string;\n}\n",
			"Zebra.d.ts": "interface Shared {\n\tget zebra(): string;\n}\n",
		},
		"a tuple of a union of two files' types with no name": withFiles(namelessFiles, map[string]string{
			"Case.ts": namelessCase + "declare const held: [typeof apple | typeof zebra];\n" +
				"export const pair: readonly [typeof apple | typeof zebra] = held;\n",
		}),
		"a tuple of a union of two files' types with no name, as a type argument": withFiles(namelessFiles,
			map[string]string{
				"Case.ts": namelessCase + "export interface Seen {\n\theld?: unknown;\n}\n" +
					"declare const held: Box<[typeof apple | typeof zebra]>;\nexport const seen: Seen = held;\n",
			}),
		"an object inferred from a mapped type, with a union of two files' types with no name": withFiles(namelessFiles,
			map[string]string{
				"Case.ts": namelessCase + "declare const either: Box<typeof apple | typeof zebra>;\n" +
					"declare function opened<Held>(boxes: { [Key in keyof Held]: Box<Held[Key]> }): Held;\n" +
					"const made = opened({ first: either });\nexport const seen: { first?: unknown } = made;\n",
			}),
		"a tuple of a union of two files' types": {
			"Apple.d.ts": "interface Apple {\n\tapple: string;\n}\n",
			"Zebra.d.ts": "interface Zebra {\n\tzebra: string;\n}\n",
			"Case.ts": "declare const held: [Apple | Zebra];\n" +
				"export const pair: readonly [Apple | Zebra] = held;\n",
		},
		"a union of two files' types as a type argument": {
			"Apple.d.ts": "interface Apple {\n\tapple: string;\n}\n",
			"Zebra.d.ts": "interface Zebra {\n\tzebra: string;\n}\n",
			"Case.ts": "export interface Box<Value> {\n\theld?: Value;\n}\ndeclare const held: Box<Apple | Zebra>;\n" +
				"export const boxed: { held?: Apple | Zebra } = held;\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectSteadyParts(test, NoPrototypeMemberCopy.Name, files, adamicConfiguration)
		})
	}
}

// carriedCase carries a Held into a Style in one file, declares Held in another and leaves a third to itself. member is
// how Held writes `content`.
func carriedCase(member string) map[string]string {
	return map[string]string{
		"Case.ts": "import { Held } from './Held.ts';\nexport interface Style {\n\tcontent?: string;\n}\n" +
			"export const styled: Style = new Held();\n",
		"Held.ts":  "export class Held {\n\t" + member + "\n}\n",
		"Other.ts": "export const other: { content?: string } = { content: 'other' };\n",
	}
}

// TestAnAccessorAddedToAClassMovesItsOwnFilesPartAlone: a class that starts to hold an accessor moves the part of the
// file declaring it and no other, though another file carries its value. So the carrying file names the class while it
// holds none, which is the only way a part kept from before is right after.
func TestAnAccessorAddedToAClassMovesItsOwnFilesPartAlone(test *testing.T) {
	test.Parallel()
	before := fixtureParts(test, carriedCase("content: string = 'held';"), indexBuild{})
	after := fixtureParts(test, carriedCase("get content(): string {\n\t\treturn 'held';\n\t}"), indexBuild{})
	var moved []string
	for _, name := range slices.Sorted(maps.Keys(before)) {
		if !reflect.DeepEqual(before[name], after[name]) {
			moved = append(moved, name)
		}
	}
	if !slices.Equal(moved, []string{"Held.ts"}) {
		test.Errorf("the parts of %q moved, want Held.ts's alone", moved)
	}
	seed := copySeed{class: "Held.ts#264:Held", to: flowKey{declaration: "Case.ts#265:Style"}}
	if !slices.Contains(before["Case.ts"].seeds, seed) {
		test.Errorf("a class with no accessor is carried to Style, and the part holds no %+v: %+v", seed,
			before["Case.ts"])
	}
}

// TestAPartHoldsWhatAPackageHandsItsOwnFile: each file that takes a value from a package holds it in its own part,
// though no class of a package holds an accessor, and though a file read before it took the same value.
func TestAPartHoldsWhatAPackageHandsItsOwnFile(test *testing.T) {
	test.Parallel()
	taking := "import { defaults } from 'plain';\nexport const taken = defaults();\n"
	parts := fixtureParts(test, map[string]string{
		"node_modules/plain/package.json": `{ "name": "plain", "types": "index.d.ts" }`,
		"node_modules/plain/index.d.ts":   "export declare function defaults(): ErrorOptions;\n",
		"First.ts":                        taking,
		"Second.ts":                       taking,
		"Third.ts":                        "export const third = 3;\n",
	}, indexBuild{})
	if handed := parts["Third.ts"].handed; len(handed) != 0 {
		test.Errorf("Third.ts takes nothing from a package, and its part says %+v", handed)
	}
	if len(parts[outsideName].classes) != 0 {
		test.Fatalf("a class outside the project holds an accessor, so this proves less than it says: %+v",
			parts[outsideName].classes)
	}
	for _, name := range []string{"First.ts", "Second.ts"} {
		handed := parts[name].handed
		if len(handed) != 1 || handed[0].from != (flowPackage{name: "plain", directory: "node_modules/plain"}) ||
			!strings.HasSuffix(handed[0].key.declaration, ":ErrorOptions") {
			test.Errorf("%s takes one ErrorOptions from plain, and its part says %+v", name, handed)
		}
	}
}

// TestTheClassesOfAnIndexAreInTheirFilesOrder: classes joined from parts in any order stand by their files' paths, and
// those of one file as they are written, which decides the one a finding names.
func TestTheClassesOfAnIndexAreInTheirFilesOrder(test *testing.T) {
	test.Parallel()
	class := func(file string, name string) copyClass {
		return copyClass{file: file, name: file + "#264:" + name, accessors: []string{"content"}}
	}
	parts := []copyPart{
		{classes: []copyClass{class("source/Zebra.ts", "Zebra")}},
		{classes: []copyClass{class("source/Apple.ts", "Pip"), class("source/Apple.ts", "Core")}},
		{classes: []copyClass{class("node_modules/pack/index.d.ts", "Carrier"), class("types/Pear.d.ts", "Pear")}},
	}
	for range parts {
		parts = append(parts[1:], parts[0])
		var names []string
		for _, holding := range joinCopyParts(parts).classes["content"] {
			names = append(names, holding.name)
		}
		if want := []string{
			"node_modules/pack/index.d.ts#264:Carrier", "source/Apple.ts#264:Pip", "source/Apple.ts#264:Core",
			"source/Zebra.ts#264:Zebra", "types/Pear.d.ts#264:Pear",
		}; !slices.Equal(names, want) {
			test.Errorf("the classes stand as %q, want %q", names, want)
		}
	}
}

// TestAnInstantiationWhoseOnlyRoadWasToItselfIsAnsweredTheSame: a settled type's road to itself is left out of a part,
// so an instantiation with no other road is none the index follows an open type to. Whether a class is admitted to it
// is the same with that road and without, whether a class reaches the open type, every class does by a narrowing, or
// none.
func TestAnInstantiationWhoseOnlyRoadWasToItselfIsAnsweredTheSame(test *testing.T) {
	test.Parallel()
	number := flowKey{declaration: "Case.ts#265:Box", text: "number"}
	open := flowKey{declaration: number.declaration, open: true}
	class := accessorClass{name: "Case.ts#264:Held", file: "Case.ts"}
	for name, row := range map[string]struct {
		part   copyPart
		admits bool
	}{
		"a class reaches the open type": {
			part: copyPart{seeds: []copySeed{{class: class.name, to: open}}}, admits: true,
		},
		"a narrowing carries every class to the open type": {
			part: copyPart{narrowedFromAnything: []flowKey{open}}, admits: true,
		},
		"nothing reaches the open type": {},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			row.part.roads = []copyRoad{{from: number, to: number}}
			whole := joinCopyParts([]copyPart{row.part})
			row.part.settle()
			settled := joinCopyParts([]copyPart{row.part})
			if len(whole.instantiations.members) != 1 || len(settled.instantiations.members) != 0 {
				test.Fatalf("the road is in the index whole as %v and settled as %v, so this compares nothing",
					whole.instantiations.members, settled.instantiations.members)
			}
			for kind, index := range map[string]*flowAdmissions{"whole": whole, "settled": settled} {
				index.declarations = &classDeclarations{}
				packages := &packageReach{}
				if admits := index.admits(class, []flowKey{number}, packages); admits != row.admits {
					test.Errorf("the index of the part %s admits the class to Box<number>: %v, want %v", kind, admits,
						row.admits)
				}
			}
		})
	}
}

// drawnSite is one site of a drawn program: the types its value may hold and those of the slot it goes into, and
// whether the value may be an instance of the one class.
type drawnSite struct {
	sources []flowKey
	targets []flowKey
	seeded  bool
}

// drawnKeys are the types a drawn program is made of: two plain ones, and two generics, each open and two ways settled.
var drawnKeys = []flowKey{
	{declaration: "Plain"}, {declaration: "Other"},
	{declaration: "Box", text: "one"}, {declaration: "Box", text: "two"}, {declaration: "Box", open: true},
	{declaration: "Seen", text: "one"}, {declaration: "Seen", text: "two"}, {declaration: "Seen", open: true},
}

/*
 * drawnReach is what a value of the class reaches by the sites themselves, each kept whole, worked out from what the
 * index says a road is and in no way it does it: a type reached is gone on from, with the open type of the same
 * declaration where it is an instantiation and with every instantiation where it is open, and each site whose value may
 * be a type gone on from reaches its slot's. narrowed is what a narrowing from anything gives, which every class
 * reaches.
 */
func drawnReach(sites []drawnSite, narrowed []flowKey) map[flowKey]bool {
	reached, goneOnFrom := map[flowKey]bool{}, map[flowKey]bool{}
	for _, key := range narrowed {
		reached[key] = true
	}
	for _, site := range sites {
		for _, key := range site.targets {
			reached[key] = reached[key] || site.seeded
		}
	}
	for moved := true; moved; {
		moved = false
		mark := func(marked map[flowKey]bool, key flowKey) {
			moved = moved || !marked[key]
			marked[key] = true
		}
		for _, key := range drawnKeys {
			for _, other := range drawnKeys {
				sameGeneric := key.generic() && other.declaration == key.declaration
				if reached[key] && (other == key || sameGeneric && (key.open || other.open)) {
					mark(goneOnFrom, other)
				}
			}
		}
		for _, site := range sites {
			if slices.ContainsFunc(site.sources, func(key flowKey) bool { return goneOnFrom[key] }) {
				for _, key := range site.targets {
					mark(reached, key)
				}
			}
		}
	}
	return reached
}

// drawnAdmits is whether what was reached answers for a type asked: itself, the open type of its declaration, or, for
// an open one, any instantiation.
func drawnAdmits(reached map[flowKey]bool, asked flowKey) bool {
	return slices.ContainsFunc(drawnKeys, func(key flowKey) bool {
		return reached[key] && (key == asked ||
			key.generic() && key.declaration == asked.declaration && (key.open || asked.open))
	})
}

// TestRoadsSayWhatTheirSitesDo: a part holds pairs of types where a site takes a value of several types to a slot of
// several, and leaves out a settled type's road to itself. Over drawn programs, two files each, the index joined from
// the parts as their bytes give them back admits a class to exactly the types the sites themselves do.
func TestRoadsSayWhatTheirSitesDo(test *testing.T) {
	test.Parallel()
	drawing := rand.New(rand.NewSource(20261223))
	draw := func(most int) []flowKey {
		var keys []flowKey
		for range 1 + drawing.Intn(most) {
			keys = append(keys, drawnKeys[drawing.Intn(len(drawnKeys))])
		}
		return keys
	}
	class := accessorClass{name: "Case.ts#264:Held", file: "Case.ts"}
	admitted, refused := 0, 0
	for range 5_000 {
		var sites []drawnSite
		var narrowed []flowKey
		parts := make([]copyPart, 2)
		for index := range parts {
			part := &parts[index]
			for range 1 + drawing.Intn(3) {
				site := drawnSite{sources: draw(2), targets: draw(2), seeded: drawing.Intn(3) == 0}
				sites = append(sites, site)
				for _, target := range site.targets {
					for _, source := range site.sources {
						part.roads = append(part.roads, copyRoad{from: source, to: target})
					}
					if site.seeded {
						part.seeds = append(part.seeds, copySeed{class: class.name, to: target})
					}
				}
			}
			if drawing.Intn(4) == 0 {
				part.narrowedFromAnything = draw(1)
				narrowed = append(narrowed, part.narrowedFromAnything...)
			}
			part.settle()
			kept, whole := decodeCopyPart(part.encode())
			if !whole {
				test.Fatalf("a part's bytes gave no part back: %+v", *part)
			}
			parts[index] = kept
		}
		index := joinCopyParts(parts)
		index.declarations = &classDeclarations{}
		packages := &packageReach{}
		reached := drawnReach(sites, narrowed)
		for _, key := range drawnKeys {
			admits, want := index.admits(class, []flowKey{key}, packages), drawnAdmits(reached, key)
			if admits != want {
				test.Fatalf("the index admits the class to %+v: %v, want %v, by the sites %+v, narrowed to %+v",
					key, admits, want, sites, narrowed)
			}
			if want {
				admitted++
			} else {
				refused++
			}
		}
	}
	if admitted == 0 || refused == 0 {
		test.Errorf("%d types were admitted and %d refused, so the programs drawn prove nothing", admitted, refused)
	}
}
