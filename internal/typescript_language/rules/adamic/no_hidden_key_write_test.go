package adamic

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestNoHiddenKeyWriteReportsAKeyTheTargetsTypeDoesNotName: each of lib's five key-writing calls, onto a target
// that isn't fresh, reports at the call a key the target's type doesn't name: a literal key, a key typed `string`,
// a source typed `any`, `unknown` or with an index signature, a spread inside a literal source, a later source, a
// union key with one member undeclared, `Reflect.set`'s receiver, and a cast around the target, which changes its
// type and not which object is written. A target spread into the arguments is reported whatever its keys, since the
// rule can't read which object it is. Each program compiles, so each finding is one tsc lets through.
func TestNoHiddenKeyWriteReportsAKeyTheTargetsTypeDoesNotName(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		id     string
		span   string
	}{
		"Object.assign onto an exact const": {
			source: "const First = { a: 1 };\nObject.assign(First, { b: 2 });",
			id:     "hiddenKey",
			span:   "Object.assign(First, { b: 2 })",
		},
		"Reflect.set of a key the type doesn't name": {
			source: "const First = { a: 1 };\nReflect.set(First, 'b', 2);",
			id:     "hiddenKey",
			span:   "Reflect.set(First, 'b', 2)",
		},
		"Object.defineProperty by a key typed string": {
			source: "const First = { a: 1 };\n" +
				"export function define(key: string): void {\n" +
				"    Object.defineProperty(First, key, { value: 2 });\n" +
				"}",
			id:   "unknownKey",
			span: "Object.defineProperty(First, key, { value: 2 })",
		},
		"Object.assign of a source typed any": {
			source: "declare const anySource: any;\nconst target = { a: 1 };\nObject.assign(target, anySource);",
			id:     "unknownKey",
			span:   "Object.assign(target, anySource)",
		},
		"Object.defineProperties of a key the type doesn't name": {
			source: "const First = { a: 1 };\nObject.defineProperties(First, { b: { value: 2 } });",
			id:     "hiddenKey",
			span:   "Object.defineProperties(First, { b: { value: 2 } })",
		},
		"Reflect.defineProperty of a key the type doesn't name": {
			source: "const First = { a: 1 };\nReflect.defineProperty(First, 'b', { value: 2 });",
			id:     "hiddenKey",
			span:   "Reflect.defineProperty(First, 'b', { value: 2 })",
		},
		"Reflect.set onto a receiver": {
			source: "const First = { a: 1 };\nReflect.set({}, 'b', 2, First);",
			id:     "hiddenKey",
			span:   "Reflect.set({}, 'b', 2, First)",
		},
		"Object.assign of a source with an index signature": {
			source: "const First = { a: 1 };\n" +
				"export function apply(overrides: Record<string, number>): void {\n" +
				"    Object.assign(First, overrides);\n" +
				"}",
			id:   "unknownKey",
			span: "Object.assign(First, overrides)",
		},
		"Object.assign of a source typed unknown": {
			source: "const First = { a: 1 };\n" +
				"export function apply(source: unknown): void {\n" +
				"    Object.assign(First, source);\n" +
				"}",
			id:   "unknownKey",
			span: "Object.assign(First, source)",
		},
		"Object.assign of a spread inside a literal source": {
			source: "const First = { a: 1 };\nconst extra = { b: 2 };\nObject.assign(First, { ...extra });",
			id:     "hiddenKey",
			span:   "Object.assign(First, { ...extra })",
		},
		"Object.assign of a source read by its type": {
			source: "const First = { a: 1 };\nconst extra = { a: 2, b: 3 };\nObject.assign(First, extra);",
			id:     "hiddenKey",
			span:   "Object.assign(First, extra)",
		},
		"Object.assign of a later source": {
			source: "const First = { a: 1 };\nObject.assign(First, { a: 2 }, { c: 3 });",
			id:     "hiddenKey",
			span:   "Object.assign(First, { a: 2 }, { c: 3 })",
		},
		"Reflect.set by a union key with one member undeclared": {
			source: "const First = { a: 1 };\n" +
				"export function set(key: 'a' | 'b'): void {\n" +
				"    Reflect.set(First, key, 2);\n" +
				"}",
			id:   "hiddenKey",
			span: "Reflect.set(First, key, 2)",
		},
		"Object.assign onto a cast of the target": {
			source: "const First = { a: 1 };\nObject.assign(First as { a: number }, { b: 2 });",
			id:     "hiddenKey",
			span:   "Object.assign(First as { a: number }, { b: 2 })",
		},
		"Object.assign onto a parameter typed object": {
			source: "export function tag(value: object): void {\n    Object.assign(value, { tagged: true });\n}",
			id:     "hiddenKey",
			span:   "Object.assign(value, { tagged: true })",
		},
		"Reflect.set onto a target with a string index signature by a key that can be a symbol": {
			source: "const registry: Record<string, number> = {};\n" +
				"export function set(key: PropertyKey): void {\n" +
				"    Reflect.set(registry, key, 1);\n" +
				"}",
			id:   "unknownKey",
			span: "Reflect.set(registry, key, 1)",
		},
		"Reflect.set by a key of another type's keyof": {
			source: "const First = { a: 1 };\n" +
				"export function set<Target extends object, Name extends keyof Target>(name: Name): void {\n" +
				"    Reflect.set(First, name, 2);\n" +
				"}",
			id:   "unknownKey",
			span: "Reflect.set(First, name, 2)",
		},
		"Object.assign onto a function declared by name": {
			source: "function Root(): number {\n    return 1;\n}\n" +
				"export const Compound = Object.assign(Root, { Header: 2 });",
			id:   "hiddenKeyOnFunction",
			span: "Object.assign(Root, { Header: 2 })",
		},
		"Object.assign onto a parameter typed as a function": {
			source: "export function tag(handler: () => void): void {\n" +
				"    Object.assign(handler, { tagged: true });\n" +
				"}",
			id:   "hiddenKeyOnFunction",
			span: "Object.assign(handler, { tagged: true })",
		},
		"Reflect.set onto a class": {
			source: "class Box {}\nReflect.set(Box, 'label', 'box');",
			id:     "hiddenKeyOnFunction",
			span:   "Reflect.set(Box, 'label', 'box')",
		},
		"Object.assign onto a target spread into the arguments": {
			source: "declare const parts: [{ a: number }, { b: number }];\nObject.assign(...parts);",
			id:     "unknownKey",
			span:   "Object.assign(...parts)",
		},
		"Reflect.set onto a target spread into the arguments, by a key its type names": {
			source: "declare const args: [{ a: number }, 'a', number];\nReflect.set(...args);",
			id:     "unknownKey",
			span:   "Reflect.set(...args)",
		},
		"Reflect.set onto a receiver spread into the arguments": {
			source: "const First = { a: 1 };\ndeclare const rest: [number, object];\nReflect.set(First, 'a', ...rest);",
			id:     "unknownKey",
			span:   "Reflect.set(First, 'a', ...rest)",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			sourceErrors := runAdamic(test, predicateCompileProbe, fixture.source).MessageIds()
			if len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			result := runAdamic(test, NoHiddenKeyWrite, fixture.source)
			rule_testing.ExpectFindings(test, result, fixture.id)
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}
}

// TestNoHiddenKeyWriteNamesTheKeyAndTheTarget: the message says which key the call writes and onto what, a key it
// can name by its name and one it can't by the expression it comes from.
func TestNoHiddenKeyWriteNamesTheKeyAndTheTarget(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		want   string
	}{
		"a key it can name": {
			source: "const First = { a: 1 };\nObject.assign(First, { b: 2 });",
			want:   "This writes `b` onto `First`, whose type does not name it",
		},
		"a key it can't name": {
			source: "const First = { a: 1 };\n" +
				"export function define(key: string): void {\n" +
				"    Object.defineProperty(First, key, { value: 2 });\n" +
				"}",
			want: "This writes a key from `key` onto `First`",
		},
		"a key onto a function, with a direct assignment for advice": {
			source: "function Root(): number {\n    return 1;\n}\n" +
				"export const Compound = Object.assign(Root, { Header: 2 });",
			want: "assign the key directly (Root.Header = value)",
		},
		"a target spread into the arguments": {
			source: "declare const parts: [{ a: number }, { b: number }];\nObject.assign(...parts);",
			want:   "This writes a key from `...parts` onto `...parts`",
		},
		"a receiver spread into the arguments, by the key named before it": {
			source: "const First = { a: 1 };\ndeclare const rest: [number, object];\nReflect.set(First, 'a', ...rest);",
			want:   "This writes a key from `'a'` onto `...rest`",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, NoHiddenKeyWrite, fixture.source)
			if len(result.Diagnostics) != 1 {
				test.Fatalf("got %d findings, want 1", len(result.Diagnostics))
			}
			if description := result.Diagnostics[0].Message.Description; !strings.Contains(description, fixture.want) {
				test.Errorf("message %q, want it to hold %q", description, fixture.want)
			}
		})
	}
}

// TestNoHiddenKeyWriteStaysSilentWhereEveryKeyIsDeclared: a call whose every key the target's type declares, by a
// property, through a class's `this` and a type parameter's constraint, by an index signature, or as a key
// constrained to the target type's `keyof`, writes no hidden key; neither does one onto a fresh target, an object or
// array literal, a function, arrow function or class expression, `new` or `Object.create`, which nothing else
// holds. A class instance's methods live on its prototype, which `Object.assign` never copies, and a program's
// own `Object.assign` is none of lib's. Sources spread after a named target leave the target known.
func TestNoHiddenKeyWriteStaysSilentWhereEveryKeyIsDeclared(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"Object.assign onto this whose class declares every key": "interface Props {\n" +
			"    readonly label: string;\n" +
			"    readonly size: number;\n" +
			"}\n" +
			"export class Box {\n" +
			"    label = '';\n" +
			"    size = 0;\n" +
			"    constructor(props: Props) {\n" +
			"        Object.assign(this, props);\n" +
			"    }\n" +
			"}",
		"defaults merged into options whose types declare the same keys": "interface Options {\n" +
			"    label?: string;\n" +
			"    size?: number;\n" +
			"}\n" +
			"export function withDefaults(options: Options, defaults: Required<Options>): Options {\n" +
			"    return Object.assign(options, defaults);\n" +
			"}",
		"Object.assign onto an object literal": "type X = { x: number };\n" +
			"export function merge(a: X, b: { y: number }): object {\n" +
			"    return Object.assign({}, a, b);\n" +
			"}",
		"Object.defineProperty of a key the target's type names": "const record = { a: 1 };\n" +
			"Object.defineProperty(record, 'a', { value: 2 });",
		"a target typed with a string index signature": "const registry: Record<string, number> = {};\n" +
			"Object.assign(registry, { b: 2 });\n" +
			"export function set(key: string, extra: Record<string, number>): void {\n" +
			"    Reflect.set(registry, key, 3);\n" +
			"    Object.assign(registry, extra);\n" +
			"}",
		"a program's own Object with an assign": "const Object = {\n" +
			"    assign(target: object, source: object): object {\n" +
			"        return { target, source };\n" +
			"    },\n" +
			"};\n" +
			"const First = { a: 1 };\n" +
			"export const made = Object.assign(First, { b: 2 });",
		"Object.assign onto Object.create":                     "export const made: unknown = Object.assign(Object.create(null), { b: 2 });",
		"Object.assign onto a new object":                      "class Box {}\nexport const made = Object.assign(new Box(), { b: 2 });",
		"Object.assign onto an array literal by a named key":   "export const made = Object.assign([1], { b: 2 });",
		"Object.assign onto a parenthesized cast of a literal": "export const made = Object.assign(({} as object), { b: 2 });",
		"Object.assign of a numeric key onto an array":         "const list = [1];\nObject.assign(list, { 0: 2 });",
		"Object.assign of a class instance whose methods live on its prototype": "class Point {\n" +
			"    x = 0;\n" +
			"    length(): number {\n" +
			"        return this.x;\n" +
			"    }\n" +
			"}\n" +
			"const target = { x: 1 };\n" +
			"Object.assign(target, new Point());",
		"Reflect.set by a union of declared literal keys": "const First = { a: 1, b: 2 };\n" +
			"export function set(key: 'a' | 'b'): void {\n" +
			"    Reflect.set(First, key, 3);\n" +
			"}",
		"Object.assign onto a type parameter's constraint": "interface Named {\n" +
			"    name: string;\n" +
			"}\n" +
			"export function rename<T extends Named>(value: T): T {\n" +
			"    return Object.assign(value, { name: 'renamed' });\n" +
			"}",
		"a unique symbol key the type names": "const tag: unique symbol = Symbol('tag');\n" +
			"const tagged = { [tag]: 1 };\n" +
			"Reflect.set(tagged, tag, 2);",
		"a target typed any": "declare const loose: any;\nObject.assign(loose, { b: 2 });",
		"Object.assign onto an arrow function": "export const Verify = Object.assign(\n" +
			"    (value: string) => value.length,\n" +
			"    { check: (value: string): boolean => value.length > 0 },\n" +
			");",
		"Object.assign onto a function expression": "export const thenable = Object.assign(\n" +
			"    function(): undefined {\n" +
			"        return undefined;\n" +
			"    },\n" +
			"    { then: 1 },\n" +
			");",
		"Object.assign onto a class expression": "export const Tagged = Object.assign(class {}, { tag: 'box' });",
		"sources spread after a target that declares their keys": "const registry: Record<string, number> = {};\n" +
			"export function merge(sources: Array<Record<string, number>>): void {\n" +
			"    Object.assign(registry, ...sources);\n" +
			"}",
		"Reflect.defineProperty by a key constrained to the target's keyof": "export function standIn<\n" +
			"    Target extends object,\n" +
			"    Name extends keyof Target,\n" +
			">(object: Target, name: Name, value: Target[Name]): boolean {\n" +
			"    return Reflect.defineProperty(object, name, { value, writable: true });\n" +
			"}",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if sourceErrors := runAdamic(test, predicateCompileProbe, source).MessageIds(); len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			rule_testing.ExpectClean(test, runAdamic(test, NoHiddenKeyWrite, source))
		})
	}
}

// TestNoHiddenKeyWriteFunctionAdviceCompiles: what hiddenKeyOnFunction advises holds under tsc. A direct assignment
// onto a function declared in the same file compiles, and tsc adds the key to the function's type with the type of
// what was assigned: read back as a number it compiles, read as a string it is refused. The rule is silent on it. A
// class takes no key by a direct assignment, so for one the key is declared as a `static` field.
func TestNoHiddenKeyWriteFunctionAdviceCompiles(test *testing.T) {
	test.Parallel()
	root := "function Root(): number {\n    return 1;\n}\nRoot.Header = 2;\n"
	typed := root + "export const header: number = Root.Header;"
	if sourceErrors := runAdamic(test, predicateCompileProbe, typed).MessageIds(); len(sourceErrors) != 0 {
		test.Fatalf("the advised assignment carries %v, want one that compiles", sourceErrors)
	}
	rule_testing.ExpectClean(test, runAdamic(test, NoHiddenKeyWrite, typed))
	mistyped := root + "export const header: string = Root.Header;"
	rule_testing.ExpectFindings(test, runAdamic(test, predicateCompileProbe, mistyped), "TS2322")
	// A class's type is its declaration's, so the advice for one is a `static` field.
	class := "class Box {}\nBox.label = 'box';"
	rule_testing.ExpectFindings(test, runAdamic(test, predicateCompileProbe, class), "TS2339")
	declared := "class Box {\n    static label = '';\n}\nBox.label = 'box';"
	if sourceErrors := runAdamic(test, predicateCompileProbe, declared).MessageIds(); len(sourceErrors) != 0 {
		test.Fatalf("the static field carries %v, want one that compiles", sourceErrors)
	}
}

// TestNoHiddenKeyWriteLeavesAGlobalSymbolSlotAlone: a process-wide slot defined on the global object is not reported
// when the call is lib's `Object.defineProperty` or `Reflect.defineProperty`, the target is `globalThis` itself, the
// key is a `Symbol.for(...)` call or a module-level `const` typed as a symbol, and the descriptor is an object literal
// whose `enumerable` is absent or `false`. Each near miss, one condition short, stays reported. Each program compiles.
func TestNoHiddenKeyWriteLeavesAGlobalSymbolSlotAlone(test *testing.T) {
	test.Parallel()
	silent := map[string]string{
		"Object.defineProperty onto globalThis by a Symbol.for key": "Object.defineProperty(globalThis, " +
			"Symbol.for('app.registry'), { value: new Map<string, number>() });",
		"Reflect.defineProperty onto globalThis by a Symbol.for key": "Reflect.defineProperty(globalThis, " +
			"Symbol.for('app.registry'), { value: new Map<string, number>(), configurable: true });",
		"a module-level const bound to Symbol.for": "const registryKey = Symbol.for('app.registry');\n" +
			"Object.defineProperty(globalThis, registryKey, { value: 1, writable: true, configurable: true });",
		"a module-level const bound to Symbol": "const slotKey = Symbol('app.slot');\n" +
			"Reflect.defineProperty(globalThis, slotKey, { value: 1 });",
		"a module-level const declared as a unique symbol": "declare const slotKey: unique symbol;\n" +
			"Object.defineProperty(globalThis, slotKey, { value: 1 });",
		"a module-level const read inside a function": "const registryKey = Symbol.for('app.registry');\n" +
			"export function install(registry: Map<string, number>): void {\n" +
			"    Object.defineProperty(globalThis, registryKey, { value: registry, writable: true });\n" +
			"}",
		// #ekwx5e4's repro: a const holds the registry symbol it was bound to in any scope, and can't be rebound.
		"a const a function declares, bound to Symbol.for": "export function hold(name: string): void {\n" +
			"    const key = Symbol.for(`x:${name}`);\n" +
			"    Object.defineProperty(globalThis, key, { value: 1 });\n" +
			"}",
		"a descriptor with enumerable written false": "Object.defineProperty(globalThis, " +
			"Symbol.for('app.registry'), { value: 1, enumerable: false });",
		"parentheses around the target, the key and the descriptor": "Object.defineProperty((globalThis), " +
			"(Symbol.for('app.registry')), ({ value: 1 }));",
	}
	for name, source := range silent {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if sourceErrors := runAdamic(test, predicateCompileProbe, source).MessageIds(); len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			rule_testing.ExpectClean(test, runAdamic(test, NoHiddenKeyWrite, source))
		})
	}

	reported := map[string]struct {
		source string
		id     string
	}{
		"Reflect.set onto globalThis by a Symbol.for key, which is enumerable": {
			source: "Reflect.set(globalThis, Symbol.for('app.registry'), 1);",
			id:     "unknownKey",
		},
		"Reflect.set onto globalThis by a Symbol.for key, its value an object literal": {
			source: "Reflect.set(globalThis, Symbol.for('app.registry'), { channel: 'tests' });",
			id:     "unknownKey",
		},
		"Reflect.set onto globalThis by a module-level const bound to Symbol.for": {
			source: "const registryKey = Symbol.for('app.registry');\nReflect.set(globalThis, registryKey, 1);",
			id:     "hiddenKey",
		},
		"a string key": {
			source: "Object.defineProperty(globalThis, 'appRegistry', { value: 1 });",
			id:     "hiddenKey",
		},
		"a module-level const bound to a string": {
			source: "const registryKey = 'appRegistry';\nObject.defineProperty(globalThis, registryKey, { value: 1 });",
			id:     "hiddenKey",
		},
		"a module-level let bound to Symbol.for": {
			source: "let registryKey = Symbol.for('app.registry');\n" +
				"export function rename(name: string): void {\n" +
				"    registryKey = Symbol.for(name);\n" +
				"}\n" +
				"Object.defineProperty(globalThis, registryKey, { value: 1 });",
			id: "unknownKey",
		},
		// Only module level admits a symbol that isn't the registry's: a function's own const holds a new one per call.
		"a const a function declares, bound to Symbol()": {
			source: "export function install(): void {\n" +
				"    const slotKey = Symbol('app.slot');\n" +
				"    Object.defineProperty(globalThis, slotKey, { value: 1 });\n" +
				"}",
			id: "hiddenKey",
		},
		"a let a function declares, bound to Symbol.for": {
			source: "export function install(name: string): void {\n" +
				"    let registryKey = Symbol.for('app.registry');\n" +
				"    if(name) registryKey = Symbol.for(name);\n" +
				"    Object.defineProperty(globalThis, registryKey, { value: 1 });\n" +
				"}",
			id: "unknownKey",
		},
		"a const bound to a local look-alike of Symbol.for": {
			source: "const Slots = { for(name: string): symbol { return Symbol(name); } };\n" +
				"export function install(): void {\n" +
				"    const registryKey = Slots.for('app.registry');\n" +
				"    Object.defineProperty(globalThis, registryKey, { value: 1 });\n" +
				"}",
			id: "unknownKey",
		},
		// Following a call into its function is another proof; the const bound to Symbol.for is the spelling.
		"a const bound to a function that returns Symbol.for": {
			source: "function registryKeyFor(name: string): symbol { return Symbol.for(name); }\n" +
				"export function install(): void {\n" +
				"    const registryKey = registryKeyFor('app.registry');\n" +
				"    Object.defineProperty(globalThis, registryKey, { value: 1 });\n" +
				"}",
			id: "unknownKey",
		},
		"a key from a local look-alike of Symbol.for": {
			source: "const Slots = { for(name: string): symbol { return Symbol(name); } };\n" +
				"Object.defineProperty(globalThis, Slots.for('app.registry'), { value: 1 });",
			id: "unknownKey",
		},
		"enumerable written true": {
			source: "Object.defineProperty(globalThis, Symbol.for('app.registry'), { value: 1, enumerable: true });",
			id:     "unknownKey",
		},
		"enumerable read from a variable": {
			source: "declare const listed: boolean;\n" +
				"Object.defineProperty(globalThis, Symbol.for('app.registry'), { value: 1, enumerable: listed });",
			id: "unknownKey",
		},
		"a descriptor spread from another object": {
			source: "declare const base: PropertyDescriptor;\n" +
				"Object.defineProperty(globalThis, Symbol.for('app.registry'), { ...base, value: 1 });",
			id: "unknownKey",
		},
		"a descriptor held in a variable": {
			source: "const descriptor = { value: 1 };\n" +
				"Object.defineProperty(globalThis, Symbol.for('app.registry'), descriptor);",
			id: "unknownKey",
		},
		"a target other than globalThis": {
			source: "declare const holder: { name: string };\n" +
				"Object.defineProperty(holder, Symbol.for('app.registry'), { value: 1 });",
			id: "unknownKey",
		},
		"a value that may hold globalThis": {
			source: "declare const given: { name: string } | undefined;\n" +
				"Object.defineProperty(given ?? globalThis, Symbol.for('app.registry'), { value: 1 });",
			id: "unknownKey",
		},
		"a local binding named globalThis": {
			source: "export function install(): void {\n" +
				"    const globalThis = { name: 'local' };\n" +
				"    Object.defineProperty(globalThis, Symbol.for('app.registry'), { value: 1 });\n" +
				"}",
			id: "unknownKey",
		},
	}
	for name, fixture := range reported {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			sourceErrors := runAdamic(test, predicateCompileProbe, fixture.source).MessageIds()
			if len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			rule_testing.ExpectFindings(test, runAdamic(test, NoHiddenKeyWrite, fixture.source), fixture.id)
		})
	}

	// A program's own defineProperty is no write of lib's, so the rule doesn't judge it at all, slot or no slot: the
	// condition that the call is lib's is what keeps a look-alike from reaching the exemption, and with it no
	// look-alike can be reported or excused.
	lookAlike := "const Registry = { defineProperty(target: object, key: string, descriptor: object): void {} };\n" +
		"Registry.defineProperty(globalThis, 'appRegistry', { value: 1, enumerable: true });"
	if sourceErrors := runAdamic(test, predicateCompileProbe, lookAlike).MessageIds(); len(sourceErrors) != 0 {
		test.Fatalf("the look-alike carries %v, want one that compiles", sourceErrors)
	}
	rule_testing.ExpectClean(test, runAdamic(test, NoHiddenKeyWrite, lookAlike))
}

// TestNoHiddenKeyWriteStaysCleanOnAdamicsPrograms: Adamic 0.1 compiles all ten.
func TestNoHiddenKeyWriteStaysCleanOnAdamicsPrograms(test *testing.T) {
	test.Parallel()
	expectProgramsClean(test, NoHiddenKeyWrite)
}
