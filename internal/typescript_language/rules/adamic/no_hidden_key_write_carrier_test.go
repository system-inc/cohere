package adamic

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestNoHiddenKeyWriteReportsAMemberWrittenOntoAnArrayOrAFunction: each of lib's key-writing calls reports a key
// written onto an array or a function that its type doesn't name, whatever the target's freshness (#83cdhyj): an
// array literal, a named array, a function made in place and a named function, for each call, and a `new` of an
// array or a typed array. A cast around an array is seen through, an object type intersected with one declares
// nothing, and an array subclass's instance, a type parameter constrained to an array and a value typed `Function`
// are carriers too. Each program compiles.
func TestNoHiddenKeyWriteReportsAMemberWrittenOntoAnArrayOrAFunction(test *testing.T) {
	test.Parallel()
	named := "const list = ['a'];\nfunction Root(): number {\n    return 1;\n}\n"
	for name, fixture := range map[string]struct {
		source string
		id     string
		span   string
	}{
		"Object.assign onto an array literal": {
			source: "export const made = Object.assign(['a'], { timeout: 1 });",
			id:     "hiddenKeyOnArray",
			span:   "Object.assign(['a'], { timeout: 1 })",
		},
		"Object.assign onto a named array": {
			source: named + "Object.assign(list, { timeout: 1 });",
			id:     "hiddenKeyOnArray",
			span:   "Object.assign(list, { timeout: 1 })",
		},
		"Object.assign onto an arrow function": {
			source: "export const Verify = Object.assign(\n" +
				"    (value: string) => value.length,\n" +
				"    { check: (value: string): boolean => value.length > 0 },\n" +
				");",
			id: "hiddenKeyOnFunctionExpression",
			span: "Object.assign(\n" +
				"    (value: string) => value.length,\n" +
				"    { check: (value: string): boolean => value.length > 0 },\n" +
				")",
		},
		"Object.assign onto a function expression": {
			source: "export const thenable = Object.assign(function(): undefined {\n    return undefined;\n}, { then: 1 });",
			id:     "hiddenKeyOnFunctionExpression",
			span:   "Object.assign(function(): undefined {\n    return undefined;\n}, { then: 1 })",
		},
		"Object.assign onto a class expression": {
			source: "export const Tagged = Object.assign(class {}, { tag: 'box' });",
			id:     "hiddenKeyOnFunctionExpression",
			span:   "Object.assign(class {}, { tag: 'box' })",
		},
		"Object.assign onto a named function": {
			source: named + "Object.assign(Root, { check: 1 });",
			id:     "hiddenKeyOnFunction",
			span:   "Object.assign(Root, { check: 1 })",
		},
		"Object.defineProperty onto an array literal": {
			source: "export const made = Object.defineProperty(['a'], 'timeout', { value: 1 });",
			id:     "hiddenKeyOnArray",
			span:   "Object.defineProperty(['a'], 'timeout', { value: 1 })",
		},
		"Object.defineProperty onto a named array": {
			source: named + "Object.defineProperty(list, 'timeout', { value: 1 });",
			id:     "hiddenKeyOnArray",
			span:   "Object.defineProperty(list, 'timeout', { value: 1 })",
		},
		"Object.defineProperty onto an arrow function": {
			source: "export const made = Object.defineProperty(() => 1, 'check', { value: 1 });",
			id:     "hiddenKeyOnFunctionExpression",
			span:   "Object.defineProperty(() => 1, 'check', { value: 1 })",
		},
		"Object.defineProperty onto a named function": {
			source: named + "Object.defineProperty(Root, 'check', { value: 1 });",
			id:     "hiddenKeyOnFunction",
			span:   "Object.defineProperty(Root, 'check', { value: 1 })",
		},
		"Object.defineProperties onto an array literal": {
			source: "export const made = Object.defineProperties(['a'], { timeout: { value: 1 } });",
			id:     "hiddenKeyOnArray",
			span:   "Object.defineProperties(['a'], { timeout: { value: 1 } })",
		},
		"Object.defineProperties onto a function expression": {
			source: "export const made = Object.defineProperties(function(): number {\n    return 1;\n}, " +
				"{ check: { value: 1 } });",
			id: "hiddenKeyOnFunctionExpression",
			span: "Object.defineProperties(function(): number {\n    return 1;\n}, " +
				"{ check: { value: 1 } })",
		},
		"Reflect.set onto an array literal": {
			source: "export const made = Reflect.set(['a'], 'timeout', 1);",
			id:     "hiddenKeyOnArray",
			span:   "Reflect.set(['a'], 'timeout', 1)",
		},
		"Reflect.set onto a named array": {
			source: named + "Reflect.set(list, 'timeout', 1);",
			id:     "hiddenKeyOnArray",
			span:   "Reflect.set(list, 'timeout', 1)",
		},
		"Reflect.set onto an arrow function": {
			source: "export const made = Reflect.set(() => 1, 'check', 1);",
			id:     "hiddenKeyOnFunctionExpression",
			span:   "Reflect.set(() => 1, 'check', 1)",
		},
		"Reflect.set onto a named function": {
			source: named + "Reflect.set(Root, 'check', 1);",
			id:     "hiddenKeyOnFunction",
			span:   "Reflect.set(Root, 'check', 1)",
		},
		"Reflect.set onto an array receiver": {
			source: named + "Reflect.set({}, 'timeout', 1, list);",
			id:     "hiddenKeyOnArray",
			span:   "Reflect.set({}, 'timeout', 1, list)",
		},
		"Reflect.defineProperty onto an array literal": {
			source: "export const made = Reflect.defineProperty(['a'], 'timeout', { value: 1 });",
			id:     "hiddenKeyOnArray",
			span:   "Reflect.defineProperty(['a'], 'timeout', { value: 1 })",
		},
		"Reflect.defineProperty onto a named array": {
			source: named + "Reflect.defineProperty(list, 'timeout', { value: 1 });",
			id:     "hiddenKeyOnArray",
			span:   "Reflect.defineProperty(list, 'timeout', { value: 1 })",
		},
		"Reflect.defineProperty onto an arrow function": {
			source: "export const made = Reflect.defineProperty(() => 1, 'check', { value: 1 });",
			id:     "hiddenKeyOnFunctionExpression",
			span:   "Reflect.defineProperty(() => 1, 'check', { value: 1 })",
		},
		"Reflect.defineProperty onto a named function": {
			source: named + "Reflect.defineProperty(Root, 'check', { value: 1 });",
			id:     "hiddenKeyOnFunction",
			span:   "Reflect.defineProperty(Root, 'check', { value: 1 })",
		},
		"Object.assign onto a new array": {
			source: "export const made = Object.assign(new Array<number>(3), { timeout: 1 });",
			id:     "hiddenKeyOnArray",
			span:   "Object.assign(new Array<number>(3), { timeout: 1 })",
		},
		"Object.assign onto a new typed array": {
			source: "export const made = Object.assign(new Uint8Array(4), { tag: 1 });",
			id:     "hiddenKeyOnArray",
			span:   "Object.assign(new Uint8Array(4), { tag: 1 })",
		},
		"Object.assign onto a named typed array": {
			source: "const samples = new Float64Array(2);\nReflect.set(samples, 'rate', 48000);",
			id:     "hiddenKeyOnArray",
			span:   "Reflect.set(samples, 'rate', 48000)",
		},
		"Object.assign onto an array cast to a record": {
			source: "export const made = Object.assign(['a'] as unknown as Record<string, number>, { timeout: 1 });",
			id:     "hiddenKeyOnArray",
			span:   "Object.assign(['a'] as unknown as Record<string, number>, { timeout: 1 })",
		},
		"Object.assign onto a named array cast to any": {
			source: named + "Object.assign(list as any, { timeout: 1 });",
			id:     "hiddenKeyOnArray",
			span:   "Object.assign(list as any, { timeout: 1 })",
		},
		"Object.assign onto an array intersected with the key": {
			source: "const list: string[] & { timeout?: number } = [];\nObject.assign(list, { timeout: 1 });",
			id:     "hiddenKeyOnArray",
			span:   "Object.assign(list, { timeout: 1 })",
		},
		"Object.assign onto an array subclass's new instance": {
			source: "class Rows extends Array<number> {}\nexport const made = Object.assign(new Rows(), { total: 1 });",
			id:     "hiddenKeyOnArray",
			span:   "Object.assign(new Rows(), { total: 1 })",
		},
		"Object.assign onto a type parameter constrained to an array": {
			source: "export function tag<List extends readonly unknown[]>(list: List): void {\n" +
				"    Object.assign(list, { tag: 1 });\n" +
				"}",
			id:   "hiddenKeyOnArray",
			span: "Object.assign(list, { tag: 1 })",
		},
		"Object.assign onto a tuple": {
			source: "const pair: [number, number] = [1, 2];\nObject.assign(pair, { sum: 3 });",
			id:     "hiddenKeyOnArray",
			span:   "Object.assign(pair, { sum: 3 })",
		},
		"Object.assign onto a value typed Function": {
			source: "export function tag(handler: Function): void {\n    Object.assign(handler, { tagged: true });\n}",
			id:     "hiddenKeyOnFunction",
			span:   "Object.assign(handler, { tagged: true })",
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

// TestNoHiddenKeyWriteLetsAnArrayOrAFunctionTakeItsOwnMembers: a key an array's or a function's own type names is
// no member beyond its own: an index or `length` onto an array literal or a named one, lib's `name` onto a
// function, and a class's `prototype` or static field, by a call or an assignment. An assignment onto a value that
// is no function, an object literal and a `new` of a class that is no carrier stay unjudged or fresh, and a
// program's own `Array` is no carrier. Each program compiles.
func TestNoHiddenKeyWriteLetsAnArrayOrAFunctionTakeItsOwnMembers(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"an index onto an array literal":  "export const made = Object.assign(['a'], { 0: 'b' });",
		"length onto a named array":       "const list = ['a'];\nObject.defineProperty(list, 'length', { value: 0 });",
		"an index onto a typed array":     "const bytes = new Uint8Array(4);\nReflect.set(bytes, 0, 1);",
		"a static field a class declares": "class Box {\n    static label = '';\n}\nObject.assign(Box, { label: 'box' });",
		"a static field assigned": "class Box {\n    static label = '';\n}\n" +
			"Box.label = 'box';\nBox['label'] = 'crate';",
		"a class's prototype": "class Box {}\nReflect.set(Box, 'prototype', {});",
		"a static #private field written through the class name": "export class Cell<Value> {\n" +
			"    static #made = 0;\n" +
			"    readonly value: Value;\n" +
			"    constructor(value: Value) {\n" +
			"        this.value = value;\n" +
			"        Cell.#made = Cell.#made + 1;\n" +
			"    }\n" +
			"}",
		"a static #private field written through the class name by +=": "export class Cell {\n" +
			"    static #made = 0;\n" +
			"    constructor() {\n        Cell.#made += 1;\n    }\n" +
			"}",
		"a static #private field written through this": "export class Box {\n" +
			"    static #value: typeof Box | undefined = undefined;\n" +
			"    static set(): void {\n        this.#value = this;\n    }\n" +
			"    static held(): boolean {\n        return this.#value === this;\n    }\n" +
			"}",
		"an assignment onto an object":       "const record = { a: 1 };\nrecord.a = 2;\nrecord['a'] = 3;",
		"name onto an arrow function":        "export const made = Object.defineProperty(() => 1, 'name', { value: 'one' });",
		"an object literal stays fresh":      "export const made = Object.assign({}, { timeout: 1 });",
		"a new of a plain class stays fresh": "class Box {}\nexport const made = Object.assign(new Box(), { timeout: 1 });",
		"a program's own Array": "class Array<Item> {\n    items: Item[] = [];\n}\n" +
			"export const made = Object.assign(new Array<number>(), { timeout: 1 });",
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

// TestNoHiddenKeyWriteReportsAMemberAClassAddsToAnArrayOrAFunction: a class that extends lib's `Array`, a typed
// array or `Function`, directly, through another class or as a class expression, reports at its name each instance
// member it declares beyond its base: a field, a `declare` field, a method, an accessor and a constructor's
// parameter property. Each program compiles.
func TestNoHiddenKeyWriteReportsAMemberAClassAddsToAnArrayOrAFunction(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		spans  []string
	}{
		"a field on an Array subclass": {
			source: "export class Rows extends Array<number> {\n    total = 0;\n}",
			spans:  []string{"total"},
		},
		"a declare field on an Array subclass": {
			source: "export class Rows extends Array<number> {\n    declare total: number;\n}",
			spans:  []string{"total"},
		},
		"a method on an Array subclass": {
			source: "export class Rows extends Array<number> {\n" +
				"    sum(): number {\n        return 0;\n    }\n" +
				"}",
			spans: []string{"sum"},
		},
		"an accessor on an Array subclass": {
			source: "export class Rows extends Array<number> {\n" +
				"    get first(): number | undefined {\n        return this[0];\n    }\n" +
				"}",
			spans: []string{"first"},
		},
		"a field on a typed array subclass": {
			source: "export class Bytes extends Uint8Array {\n    tag = '';\n}",
			spans:  []string{"tag"},
		},
		"a field on another typed array subclass": {
			source: "export class Samples extends Float32Array {\n    rate = 0;\n}",
			spans:  []string{"rate"},
		},
		"a field on a Function subclass": {
			source: "export class Callable extends Function {\n    tag = '';\n}",
			spans:  []string{"tag"},
		},
		"a field on a subclass of an Array subclass": {
			source: "class Rows extends Array<number> {}\nexport class Totals extends Rows {\n    total = 0;\n}",
			spans:  []string{"total"},
		},
		"a field on a class expression extending Array": {
			source: "export const Rows = class extends Array<number> {\n    total = 0;\n};",
			spans:  []string{"total"},
		},
		"two members, each reported": {
			source: "export class Rows extends Array<number> {\n" +
				"    total = 0;\n" +
				"    sum(): number {\n        return this.total;\n    }\n" +
				"}",
			spans: []string{"total", "sum"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			sourceErrors := runAdamic(test, predicateCompileProbe, fixture.source).MessageIds()
			if len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			result := runAdamic(test, NoHiddenKeyWrite, fixture.source)
			rule_testing.ExpectFindings(test, result, repeated("memberBeyondBase", len(fixture.spans))...)
			expectSpans(test, fixture.source, result, fixture.spans...)
		})
	}

	// A constructor's parameter property is a member too. Adamic's erasableSyntaxOnly refuses one (TS1294), and
	// nothing else in the program does, but a consumer whose options allow it writes one.
	parameterProperty := "export class Rows extends Array<number> {\n" +
		"    constructor(readonly label: string) {\n        super();\n    }\n" +
		"}"
	rule_testing.ExpectFindings(test, runAdamic(test, predicateCompileProbe, parameterProperty), "TS1294")
	result := runAdamic(test, NoHiddenKeyWrite, parameterProperty)
	rule_testing.ExpectFindings(test, result, "memberBeyondBase")
	expectSpans(test, parameterProperty, result, "label")
}

// TestNoHiddenKeyWriteLeavesAClassThatAddsNothingAlone: a subclass of an array or a function with no member of its
// own, one that overrides a member its base names, one with only static members or a `#private` field, and a class
// with a member over a base that is no carrier, a program's own `Array` among them, declare nothing beyond an
// array's or a function's own. Each program compiles.
func TestNoHiddenKeyWriteLeavesAClassThatAddsNothingAlone(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"an Array subclass with no member":      "export class Rows extends Array<number> {}",
		"a typed array subclass with no member": "export class Bytes extends Uint8Array {}",
		"a Function subclass with no member":    "export class Callable extends Function {}",
		"an override of a member Array names": "export class Rows extends Array<number> {\n" +
			"    override push(...items: number[]): number {\n        return super.push(...items);\n    }\n" +
			"}",
		"a static member": "export class Rows extends Array<number> {\n" +
			"    static empty(): Rows {\n        return new Rows();\n    }\n" +
			"}",
		"a private field":            "export class Rows extends Array<number> {\n    #total = 0;\n}",
		"a member over a plain base": "class Base {}\nexport class Box extends Base {\n    size = 0;\n}",
		"a member over a program's own Array": "class Array<Item> {\n    items: Item[] = [];\n}\n" +
			"export class Rows extends Array<number> {\n    total = 0;\n}",
		// es2024's lib declares no Float16Array, so this one is a global the program declares, not lib's.
		"a member over a global Float16Array the program declares": "declare global {\n" +
			"    class Float16Array {}\n" +
			"}\n" +
			"export class Samples extends Float16Array {\n    rate = 0;\n}",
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

// TestNoHiddenKeyWriteNamesTheArrayOrFunctionItGuards: each new message names what it guards: the array and the key
// with an object to hold both, the function made in place with its declaration by name for advice, and the class,
// its base and the member, saying what each instance is.
func TestNoHiddenKeyWriteNamesTheArrayOrFunctionItGuards(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		want   []string
	}{
		"a key onto an array": {
			source: "const list = ['a'];\nObject.assign(list, { timeout: 1 });",
			want: []string{
				"This writes `timeout` onto the array `list`",
				"({ items: list, timeout: value })",
			},
		},
		"a key onto a function made in place": {
			source: "export const made = Reflect.set(() => 1, 'check', 1);",
			want: []string{
				"This writes `check` onto a function made in place",
				"({ run(...) { ... }, check: value })",
			},
		},
		"a member an Array subclass adds": {
			source: "export class Rows extends Array<number> {\n    total = 0;\n}",
			want: []string{
				"`Rows` extends `Array`, so each of its instances is an array, and it declares `total`",
				"since an array never carries a member beyond its own",
			},
		},
		"a member a Function subclass adds": {
			source: "export class Callable extends Function {\n    tag = '';\n}",
			want:   []string{"each of its instances is a function", "since a function never carries"},
		},
		"a member a class expression adds": {
			source: "export const Rows = class extends Array<number> {\n    total = 0;\n};",
			want:   []string{"`this class` extends `Array`"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, NoHiddenKeyWrite, fixture.source)
			if len(result.Diagnostics) != 1 {
				test.Fatalf("got %d findings, want 1", len(result.Diagnostics))
			}
			description := result.Diagnostics[0].Message.Description
			for _, want := range fixture.want {
				if !strings.Contains(description, want) {
					test.Errorf("message %q, want it to hold %q", description, want)
				}
			}
		})
	}
}

// TestNoHiddenKeyWriteReportsAMemberAFunctionsTypeDeclares: Adamic.md#shapes.expandos refuses a member on a
// function's published shape even where its type declares it, so a key the function's type names beside its call
// signature, by an interface or an intersection, is reported as one it doesn't, and so is the expando tsc adds to a
// function declared in the same file, `F.check = ...` by name or `F['check'] = ...`, onto a function declaration or
// a const bound to an arrow function, and an assignment to a member an interface declares. An expando reported once
// stays one finding when a compound assignment, which adds no member, follows it. Each program compiles.
func TestNoHiddenKeyWriteReportsAMemberAFunctionsTypeDeclares(test *testing.T) {
	test.Parallel()
	verify := "interface Verify {\n" +
		"    (value: string): boolean;\n" +
		"    check: (value: unknown) => boolean;\n" +
		"}\n"
	for name, fixture := range map[string]struct {
		source string
		span   string
	}{
		"Object.assign of a member an interface declares": {
			source: verify + "export function tag(verifier: Verify): void {\n" +
				"    Object.assign(verifier, { check: (value: unknown): boolean => value !== null });\n" +
				"}",
			span: "Object.assign(verifier, { check: (value: unknown): boolean => value !== null })",
		},
		"Object.assign typed into the function's type": {
			source: verify + "function verifyText(value: string): boolean {\n    return value.length > 0;\n}\n" +
				"export const Verified: Verify = Object.assign(verifyText, {\n" +
				"    check: (value: unknown): boolean => typeof value === 'string',\n" +
				"});",
			span: "Object.assign(verifyText, {\n" +
				"    check: (value: unknown): boolean => typeof value === 'string',\n" +
				"})",
		},
		"Reflect.set of a member an intersection declares": {
			source: "export function tag(verifier: ((value: string) => boolean) & { check: number }): void {\n" +
				"    Reflect.set(verifier, 'check', 2);\n" +
				"}",
			span: "Reflect.set(verifier, 'check', 2)",
		},
		"an expando onto a function declaration": {
			source: "function Root(): number {\n    return 1;\n}\nRoot.Header = 2;",
			span:   "Root.Header = 2",
		},
		"an expando by an element access": {
			source: "function Root(): number {\n    return 1;\n}\nRoot['Header'] = 2;",
			span:   "Root['Header'] = 2",
		},
		"an expando onto a const arrow function": {
			source: "const handler = (): number => 1;\nhandler.label = 'handler';",
			span:   "handler.label = 'handler'",
		},
		"an assignment of a member an interface declares": {
			source: verify + "export function tag(verifier: Verify): void {\n" +
				"    verifier.check = (value: unknown): boolean => value !== null;\n" +
				"}",
			span: "verifier.check = (value: unknown): boolean => value !== null",
		},
		"an expando and then a compound assignment": {
			source: "function Root(): number {\n    return 1;\n}\nRoot.count = 0;\nRoot.count += 1;",
			span:   "Root.count = 0",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			sourceErrors := runAdamic(test, predicateCompileProbe, fixture.source).MessageIds()
			if len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			result := runAdamic(test, NoHiddenKeyWrite, fixture.source)
			rule_testing.ExpectFindings(test, result, "hiddenKeyOnFunction")
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}

	// A namespace merged with the function is the other fix the ruling names, so its member is the function's own.
	// Adamic's erasableSyntaxOnly refuses a namespace with values (TS1294), and nothing else in the program does.
	namespace := "function Root(): number {\n    return 1;\n}\n" +
		"namespace Root {\n    export let Header = 2;\n}\n" +
		"Reflect.set(Root, 'Header', 3);\nRoot.Header = 4;"
	rule_testing.ExpectFindings(test, runAdamic(test, predicateCompileProbe, namespace), "TS1294")
	rule_testing.ExpectClean(test, runAdamic(test, NoHiddenKeyWrite, namespace))
}

// TestNoHiddenKeyWriteLetsAFunctionTakeAMemberAPackageDeclares: a member an installed package declares on a
// function's type, a component's `displayName`, is a shape the package publishes and the program only writes, as
// lib's own are, so an assignment and a call that write it are silent. The same interface declared in the program's
// own file is the program's published shape, and both writes are reported. Each program compiles.
func TestNoHiddenKeyWriteLetsAFunctionTakeAMemberAPackageDeclares(test *testing.T) {
	test.Parallel()
	component := "export interface Component {\n    (): number;\n    displayName?: string;\n}\n"
	writes := "export function name(view: Component): void {\n" +
		"    view.displayName = 'View';\n" +
		"    Reflect.set(view, 'displayName', 'Shown');\n" +
		"}"
	for name, fixture := range map[string]struct {
		files map[string]string
		ids   []string
	}{
		"declared by an installed package": {
			files: map[string]string{
				"node_modules/widgets/package.json": `{ "name": "widgets", "version": "1.0.0", "type": "module", ` +
					`"types": "index.d.ts" }`,
				"node_modules/widgets/index.d.ts": component,
				"Case.ts":                         "import type { Component } from 'widgets';\n" + writes,
			},
		},
		"declared by the program": {
			files: map[string]string{"Case.ts": component + writes},
			ids:   []string{"hiddenKeyOnFunction", "hiddenKeyOnFunction"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			probe := rule_testing.RunTypedFilesWithSetup(test, predicateCompileProbe, fixture.files, "Case.ts",
				writeAdamicSupport(test))
			if sourceErrors := probe.MessageIds(); len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			result := rule_testing.RunTypedFilesWithSetup(test, NoHiddenKeyWrite, fixture.files, "Case.ts",
				writeAdamicSupport(test))
			if len(fixture.ids) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, fixture.ids...)
		})
	}
}
