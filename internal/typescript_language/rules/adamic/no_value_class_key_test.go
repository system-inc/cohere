package adamic

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// valueClassCase is what a module keying collections declares: Moment, a value class holding its value in a private
// field with an `equals` taking another Moment, one of them, and a class that is no value class.
const valueClassCase = `export class Moment {
	readonly #nanoseconds: bigint;
	constructor(nanoseconds: bigint) {
		this.#nanoseconds = nanoseconds;
	}
	equals(other: Moment): boolean {
		return this.#nanoseconds === other.#nanoseconds;
	}
}
export const moment = new Moment(1n);
export class Plain {
	readonly label = 'plain';
}
`

// TestACollectionKeyedByAValueClassIsReported: a Map, Set, WeakMap or WeakSet, or a Readonly view, whose key type holds
// a class with an `equals` taking the class is reported once, where its key type is written or made: a construction
// with type arguments or inferring them from an array, an annotation, a heritage clause, a generic alias's
// instantiation, a key in a union, a subclass of a value class, and a class inheriting its `equals` (#dd4we7t).
func TestACollectionKeyedByAValueClassIsReported(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		spans  []string
		id     string
	}{
		"a Map made with the class as its key": {
			source: "export const seen = new Map<Moment, number>();\n",
			spans:  []string{"new Map<Moment, number>()"}, id: "valueClassKey",
		},
		"a Set inferring its key from an array": {
			source: "export const moments = new Set([moment]);\n",
			spans:  []string{"new Set([moment])"}, id: "valueClassKey",
		},
		"lib's Map reached through globalThis": {
			source: "export const seen = new globalThis.Map<Moment, number>();\n",
			spans:  []string{"new globalThis.Map<Moment, number>()"}, id: "valueClassKey",
		},
		"an annotation": {
			source: "export const count = (seen: Map<Moment, string>): number => seen.size;\n",
			spans:  []string{"Map<Moment, string>"}, id: "valueClassKey",
		},
		"a Readonly view": {
			source: "export const count = (seen: ReadonlySet<Moment>): number => seen.size;\n",
			spans:  []string{"ReadonlySet<Moment>"}, id: "valueClassKey",
		},
		"a key in a union": {
			source: "export const seen = new Map<Moment | undefined, number>();\n",
			spans:  []string{"new Map<Moment | undefined, number>()"}, id: "valueClassKey",
		},
		"a WeakMap": {
			source: "export const held = new WeakMap<Moment, Plain>();\n",
			spans:  []string{"new WeakMap<Moment, Plain>()"}, id: "valueClassWeakKey",
		},
		"a WeakSet annotation": {
			source: "export const has = (held: WeakSet<Moment>): boolean => held.has(moment);\n",
			spans:  []string{"WeakSet<Moment>"}, id: "valueClassWeakKey",
		},
		"a subclass of a value class": {
			source: "export class Later extends Moment {}\nexport const later = new Set<Later>();\n",
			spans:  []string{"new Set<Later>()"}, id: "valueClassKey",
		},
		"a class inheriting equals from a generic base": {
			source: "abstract class Valued<Self> {\n" +
				"\tabstract readonly text: string;\n" +
				"\tequals(other: Self & Valued<Self>): boolean {\n\t\treturn this.text === other.text;\n\t}\n}\n" +
				"export class Tag extends Valued<Tag> {\n\treadonly text = 'tag';\n}\n" +
				"export const tags = new Set<Tag>();\n",
			spans: []string{"new Set<Tag>()"}, id: "valueClassKey",
		},
		"an equals taking unknown": {
			source: "export class Loose {\n\tequals(other: unknown): boolean {\n\t\treturn other === this;\n\t}\n}\n" +
				"export const loose = new Set<Loose>();\n",
			spans: []string{"new Set<Loose>()"}, id: "valueClassKey",
		},
		"an annotation and its construction, reported once at the annotation": {
			source: "export const seen: Map<Moment, number> = new Map();\n",
			spans:  []string{"Map<Moment, number>"}, id: "valueClassKey",
		},
		"an annotation and a construction with its own type arguments": {
			source: "export const seen: ReadonlyMap<Moment, number> = new Map<Moment, number>();\n",
			spans:  []string{"ReadonlyMap<Moment, number>"}, id: "valueClassKey",
		},
		"an annotation in a union and its construction": {
			source: "export let seen: Set<Moment> | undefined = new Set();\n",
			spans:  []string{"Set<Moment>"}, id: "valueClassKey",
		},
		"a heritage clause": {
			source: "export class Seen extends Map<Moment, number> {}\nexport const seen = new Seen();\n",
			spans:  []string{"Map<Moment, number>"}, id: "valueClassKey",
		},
		"an interface's base and a construction it types": {
			source: "export interface Seen extends Map<Moment, number> {}\n" +
				"export const seen: Seen = new Map<Moment, number>();\n",
			spans: []string{"Map<Moment, number>"}, id: "valueClassKey",
		},
		"a non-generic alias, reported in its body": {
			source: "type Seen = Map<Moment, number>;\nexport const seen: Seen = new Map();\n" +
				"export const count = (other: Seen): number => other.size;\n",
			spans: []string{"Map<Moment, number>"}, id: "valueClassKey",
		},
		"a generic alias, reported where it's instantiated": {
			source: "type KeyedBy<Key> = Map<Key, number>;\nexport const seen: KeyedBy<Moment> = new Map();\n",
			spans:  []string{"KeyedBy<Moment>"}, id: "valueClassKey",
		},
		"an instantiation expression, and a construction through it": {
			source: "const Seen = Map<Moment, number>;\nexport const seen = new Seen();\n",
			spans:  []string{"Map<Moment, number>"}, id: "valueClassKey",
		},
		"a constructor typed with the collection, reported in its type": {
			source: "declare const Made: new () => Map<Moment, number>;\nexport const seen = new Made();\n",
			spans:  []string{"Map<Moment, number>"}, id: "valueClassKey",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := valueClassCase + fixture.source
			result := runAdamic(test, NoValueClassKey, source)
			rule_testing.ExpectFindings(test, result, repeated(fixture.id, len(fixture.spans))...)
			expectSpans(test, source, result, fixture.spans...)
		})
	}
}

// instantiationExpressions hands two generic functions their type arguments as values, held in an object and passed to
// a call, the shapes pinned on #hd4yar8: a function asked for as a type there fails and records TS2749.
const instantiationExpressions = `export function Field<T>(props: { name: T }): T {
	return props.name;
}
export const bound = { Field: Field<'a'> };
declare function Row<Value>(props: { value: Value }): Value;
declare const React: { memo<Component>(component: Component, same: () => boolean): Component };
export const Memo = React.memo(Row<number>, () => true);
`

// TestAnInstantiationExpressionLeavesTheTypeVerdictClean: after the rule's listeners have walked a file holding
// instantiation expressions, the program's semantic diagnostics for it hold no error, so the type check reads the same
// verdict whether the walk reached the file before it or after (#5w2j78c, #hd4yar8). The walk comes first and runs on
// the one checker the check then asks, the order the early-held check takes.
func TestAnInstantiationExpressionLeavesTheTypeVerdictClean(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeAdamicSupport(test)(directory)
	source := valueClassCase + instantiationExpressions
	if writeError := os.WriteFile(filepath.Join(directory, "Case.ts"), []byte(source), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(directory, "tsconfig.json"),
		CurrentDirectory:      directory,
		SingleThreaded:        true,
	})
	if buildError != nil {
		test.Fatalf("building: %v", buildError)
	}
	walked, walkError := graph.Walk(context.Background(), graph.ProjectFiles(),
		[]rule.Entry{rule_testing.EntryOf(test, NoValueClassKey)})
	if walkError != nil {
		test.Fatalf("walking: %v", walkError)
	}
	if len(walked.Diagnostics) != 0 {
		test.Fatalf("the rule reported %d findings on a file keying nothing by a value class", len(walked.Diagnostics))
	}
	for _, file := range graph.ProjectFiles() {
		if !strings.HasSuffix(file.FileName().AsString(), "/Case.ts") {
			continue
		}
		for _, diagnostic := range graph.Program.GetSemanticDiagnostics(context.Background(), file) {
			test.Errorf("after the walk the file has TS%d: %s", diagnostic.Code(), diagnostic.String())
		}
		return
	}
	test.Fatal("Case.ts is not among the program's files, so nothing was checked")
}

// TestACollectionKeyedByNoValueClassIsQuiet:a key that is text, a class with no `equals`, one whose `equals` takes
// another type or two arguments or is a property holding a function, an interface with `equals`, a class's
// constructor, a key the checker can't judge, a program's own class named Map, and a Map holding the value class as its
// value are all left alone.
func TestACollectionKeyedByNoValueClassIsQuiet(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a key that's text": "export const seen = new Map<string, number>();\n" +
			"export const texts = new Set([moment].map((each) => String(each)));\n",
		"a class with no equals": "export const plain = new Set<Plain>();\n" +
			"export const count = (seen: Map<Plain, number>): number => seen.size;\n",
		"an equals taking another type": "export class Named {\n" +
			"\tequals(other: string): boolean {\n\t\treturn other === 'named';\n\t}\n}\n" +
			"export const named = new Set<Named>();\n",
		"an equals taking two arguments": "export class Paired {\n" +
			"\tequals(first: Paired, second: Paired): boolean {\n\t\treturn first === second;\n\t}\n}\n" +
			"export const paired = new Set<Paired>();\n",
		"an equals held in a property": "export class Held {\n" +
			"\treadonly equals = (other: Held): boolean => other === this;\n}\n" +
			"export const held = new Set<Held>();\n",
		"an interface with equals": "export interface Comparable {\n\tequals(other: Comparable): boolean;\n}\n" +
			"declare const comparable: Comparable;\nexport const comparables = new Set([comparable]);\n" +
			"export const count = (seen: Map<Comparable, number>): number => seen.size;\n",
		"a class's constructor with a static equals": "export class Kind {\n" +
			"\tstatic equals(other: typeof Kind): boolean {\n\t\treturn other === Kind;\n\t}\n}\n" +
			"export const kinds = new Set<typeof Kind>();\n",
		"keys the checker can't judge": "export const loose = new Map<any, number>();\n" +
			"export const unknowns = new Set<unknown>();\n" +
			"export const made = new Map();\n" +
			"export function kept<Value extends Moment>(value: Value): Set<Value> {\n\treturn new Set([value]);\n}\n",
		"a class of the program's own named Map": "class Map<Key, Value> {\n" +
			"\treadonly entries: Array<[Key, Value]> = [];\n}\n" +
			"export const seen = new Map<Moment, number>();\n" +
			"export const count = (other: Map<Moment, number>): number => other.entries.length;\n" +
			"type KeyedBy<Key> = Map<Key, number>;\n" +
			"export const size = (other: KeyedBy<Moment>): number => other.entries.length;\n",
		"instantiation expressions of generic functions": instantiationExpressions,
		"a Map whose value is the value class": "export const at = new Map<string, Moment>();\n" +
			"export const count = (seen: ReadonlyMap<number, Moment>): number => seen.size;\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, NoValueClassKey, valueClassCase+source))
		})
	}
}

// ownGlobalLibrary is a program with no default library that declares the global names the checker needs itself,
// Map among them, so its Map is a global and still no collection of lib's.
var ownGlobalLibrary = map[string]string{
	"tsconfig.json": `{
	"compilerOptions": { "strict": true, "noLib": true, "noEmit": true, "module": "preserve", "types": [] },
	"include": ["**/*.ts"]
}`,
	"globals.d.ts": `interface Array<T> { readonly length: number; [index: number]: T }
interface Boolean {}
interface CallableFunction {}
interface Function {}
interface IArguments {}
interface NewableFunction {}
interface Number {}
interface Object {}
interface RegExp {}
interface String {}
declare class Map<Key, Value> {
	get(key: Key): Value | undefined;
}
`,
}

// TestAGlobalMapNoDefaultLibraryDeclaresIsNoCollection: a collection is lib's own global, read from its default-library
// declaration, so a global Map a program declares with no default library is left alone, keyed by a value class or
// not.
func TestAGlobalMapNoDefaultLibraryDeclaresIsNoCollection(test *testing.T) {
	test.Parallel()
	source := "export class Moment {\n\tequals(other: Moment): boolean {\n\t\treturn other === this;\n\t}\n}\n" +
		"export const seen = new Map<Moment, number>();\n" +
		"export const count = (other: Map<Moment, number>) => other.get(new Moment());\n"
	writeOwnGlobalLibrary := func(directory string) {
		for name, contents := range ownGlobalLibrary {
			path := filepath.Join(directory, name)
			if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
		}
	}
	files := map[string]string{"Case.ts": source}
	result := rule_testing.RunTypedFilesWithSetup(test, NoValueClassKey, files, "Case.ts", writeOwnGlobalLibrary)
	rule_testing.ExpectClean(test, result)
}

// TestAdamicsProgramsKeyNoCollectionByAValueClass:Adamic's own programs, which it must compile, key no collection by
// a value class.
func TestAdamicsProgramsKeyNoCollectionByAValueClass(test *testing.T) {
	test.Parallel()
	expectProgramsClean(test, NoValueClassKey)
}
