package adamic

import (
	"maps"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestAMessagePrintsANamelessTypeInWords: typescript-go names a type, a class or a field that has no name of its own
// with a byte that is not UTF-8 (#axxqedq), and a message says each as TypeScript would. rule_testing refuses the byte
// in every fixture's message; this says what is there instead.
func TestAMessagePrintsANamelessTypeInWords(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		says   string
	}{
		"a mapped type past the depth limit": {
			source: `type Flat<T> = { [K in keyof T]: T[K] } & {};
declare const from: { a: { b: { c: { d: { e: { f: { [K in 'x' | 'y']: string } } } } } } }[];
export const to: ({ a: { b: { c: { d: { e: { f: { [K in 'x' | 'y']: string } } } } } } } | Flat<{ z: 1 }>)[] = from;`,
			says: "{ e: { f: ...; }; }",
		},
		"a nameless generic class": {
			source: `const Made = class<T> { held!: T; };
const list = [new Made<string>()];
export const to: (InstanceType<typeof Made<string>> | string)[] = list;`,
			says: "'(Anonymous class)<string>[]'",
		},
		"a class with a private static member": {
			source: `const Made = class {
	static #hidden = 1;
	static shown = 2;
	static read() { return this.#hidden; }
};
const list = [Made];
export const to: (typeof Made | string)[] = list;`,
			says: "{ new (): (Anonymous class); #hidden: number; shown: number; read(): number;",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, InvariantMutable, fixture.source)
			rule_testing.ExpectFindings(test, result, "mutableWidening")
			if description := result.Diagnostics[0].Message.Description; !strings.Contains(description, fixture.says) {
				test.Errorf("the message does not say %s: %q", fixture.says, description)
			}
		})
	}
}

// TestAnExactPropertyKeyedByASymbolIsNamedByIt: the property's own name holds the symbol's creation id, which moves
// from run to run, so the message says the symbol's name in its brackets.
func TestAnExactPropertyKeyedByASymbolIsNamedByIt(test *testing.T) {
	test.Parallel()
	keyed := `const key: unique symbol = Symbol();
interface Keyed { readonly [key]: ExactType<NameShape>; }
`
	for name, fixture := range map[string]struct{ source, id string }{
		"a literal": {`const made: Keyed = { [key]: { name: isString } };`, "inexactProperty"},
		"an assertion": {`const wide: { readonly [key]: NameShape } = { [key]: { name: isString } };
const made = wide as Keyed;`, "castIntoExactProperty"},
		"a type argument": {`declare function make<Kept extends Keyed>(): Kept;
make<{ readonly [key]: NameShape }>();`, "unmarkedTypeArgument"},
		"a class": {`declare const wide: NameShape;
class Held implements Keyed { readonly [key]: NameShape = wide; }`, "inexactImplementation"},
		"a method seen without its marker": {`class Held {
	[key](shape: ExactType<NameShape>): object { return { ...base, ...shape }; }
}
declare const held: Held;
const view: { [key](shape: NameShape): object } = held;`, "seenAsUnmarked"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			program := map[string]string{"Case.ts": propertyPrelude + keyed + fixture.source}
			maps.Copy(program, exactMarkerFiles)
			result := runGuarded(test, program, heldGuardsOn)
			rule_testing.ExpectFindings(test, result, fixture.id)
			if description := result.Diagnostics[0].Message.Description; !strings.Contains(description, "`[key]`") {
				test.Errorf("the message does not name `[key]`: %q", description)
			}
		})
	}
}

// TestADeclaredFieldIsNamedAsWritten: a field keyed by a symbol has no name but the one in its brackets.
func TestADeclaredFieldIsNamedAsWritten(test *testing.T) {
	test.Parallel()
	result := runAdamic(test, NoAmbientDeclarations, `const mark: unique symbol = Symbol('mark');
export class Held {
	declare readonly [mark]: string;
	declare readonly plain: string;
}`)
	rule_testing.ExpectFindings(test, result, "ambientField", "ambientField")
	for index, want := range []string{"The declared field [mark] promises", "The declared field plain promises"} {
		if description := result.Diagnostics[index].Message.Description; !strings.HasPrefix(description, want) {
			test.Errorf("the message does not start %q: %q", want, description)
		}
	}
}
