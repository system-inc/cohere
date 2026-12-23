package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// instanceofGuardFinding is one finding the guard makes: its message id and the text it covers.
type instanceofGuardFinding struct {
	id   string
	span string
}

// TestNoInstanceofRedefinitionReportsEachRedefinition: every place a program can change what `instanceof` asks of a
// constructor no-type-predicate trusts, a built-in or a class, is reported at the value that does it, each spelling
// and each binding through a `const`. A write to a built-in's global is reported unless it writes a subclass or the
// built-in's own value back, so a class off another chain, a value only typed as the built-in, a restore through
// anything but a `const` read of the global, a getter, and a key the rule can't read are, through a cast of the
// global object and through `Object.assign` and `Object.defineProperties` too, where a source or a map that isn't an
// object literal, a spread and a computed key are keys the rule can't read, as is a key typed `string`,
// `PropertyKey` or a union holding a string. A write to `Array` or `ArrayBuffer` is a write to a built-in's global
// too, and a write to `Array.isArray` or `ArrayBuffer.isView` is reported whatever it writes: as a property, through
// `globalThis` or a `const` bound to the constructor, by a string key, and through `Object.defineProperty`,
// `Reflect.defineProperty`, `Reflect.set` onto the constructor or as its receiver, `Object.assign` and
// `Object.defineProperties`. Each program compiles, so each finding is one tsc lets through.
func TestNoInstanceofRedefinitionReportsEachRedefinition(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		dom    bool
		want   []instanceofGuardFinding
	}{
		"an assignment to the global": {
			source: "Uint8Array = Uint16Array as unknown as Uint8ArrayConstructor;",
			want:   []instanceofGuardFinding{{"globalAssigned", "Uint8Array"}},
		},
		"the built-in as a pattern's default, which the list overrides": {
			source: "const original = globalThis.Date;\n[globalThis.Date = original] = [class {} as unknown as DateConstructor];",
			want:   []instanceofGuardFinding{{"globalAssigned", "globalThis.Date"}},
		},
		"an assignment to the global through a cast": {
			source: "(Uint8Array as unknown) = class FakeUint8Array {};",
			want:   []instanceofGuardFinding{{"globalAssigned", "Uint8Array"}},
		},
		"an assignment through globalThis": {
			source: "globalThis.Date = class {} as unknown as DateConstructor;",
			want:   []instanceofGuardFinding{{"globalAssigned", "globalThis.Date"}},
		},
		"an assignment through globalThis by a string key": {
			source: "globalThis['Date'] = class {} as unknown as DateConstructor;",
			want:   []instanceofGuardFinding{{"globalAssigned", "globalThis['Date']"}},
		},
		// Longer than the `Reflect.set` row below, since the shortest reported source is the rule's published example.
		"an assignment through globalThis and a cast": {
			source: "(globalThis.Date as unknown) = class FakeDate {};",
			want:   []instanceofGuardFinding{{"globalAssigned", "globalThis.Date"}},
		},
		"an assignment through globalThis by a string key and a cast": {
			source: "(globalThis['Date'] as unknown) = class FakeDate {};",
			want:   []instanceofGuardFinding{{"globalAssigned", "globalThis['Date']"}},
		},
		"an assignment to a function's prototype through a cast": {
			source: "function Fake(): void {}\n(Fake.prototype as unknown) = Date.prototype;",
			want:   []instanceofGuardFinding{{"prototypeTaken", "Date.prototype"}},
		},
		"an assignment through window": {
			source: "window.File = class {} as unknown as typeof File;",
			dom:    true,
			want:   []instanceofGuardFinding{{"globalAssigned", "window.File"}},
		},
		"an assignment through self": {
			source: "self.Blob = class {} as unknown as typeof Blob;",
			dom:    true,
			want:   []instanceofGuardFinding{{"globalAssigned", "self.Blob"}},
		},
		"a destructuring assignment to the global": {
			source: "({ Date } = { Date: class {} as unknown as DateConstructor });",
			want:   []instanceofGuardFinding{{"globalAssigned", "Date"}},
		},
		"a class extending another built-in, set as Date": {
			source: "Reflect.set(globalThis, 'Date', class extends Uint8Array {});",
			want:   []instanceofGuardFinding{{"globalAssigned", "'Date'"}},
		},
		"a class that extends nothing, set as Date": {
			source: "Reflect.set(globalThis, 'Date', class {});",
			want:   []instanceofGuardFinding{{"globalAssigned", "'Date'"}},
		},
		"a value typed as the built-in that isn't it": {
			source: "declare const Fake: DateConstructor;\nglobalThis.Date = Fake;",
			want:   []instanceofGuardFinding{{"globalAssigned", "globalThis.Date"}},
		},
		"a class extending a value typed as the built-in": {
			source: "declare const Fake: DateConstructor;\nReflect.set(globalThis, 'Date', class extends Fake {});",
			want:   []instanceofGuardFinding{{"globalAssigned", "'Date'"}},
		},
		"a restore through a let holding the global object": {
			source: "let saved = globalThis;\nconst original = saved.Date;\nglobalThis.Date = original;",
			want:   []instanceofGuardFinding{{"globalAssigned", "globalThis.Date"}},
		},
		"a restore through an object's property": {
			source: "const saved = { Date: globalThis.Date };\nglobalThis.Date = saved.Date;",
			want:   []instanceofGuardFinding{{"globalAssigned", "globalThis.Date"}},
		},
		"a restore through a const of an object's property": {
			source: "const saved = { Date: globalThis.Date };\nconst original = saved.Date;\nglobalThis.Date = original;",
			want:   []instanceofGuardFinding{{"globalAssigned", "globalThis.Date"}},
		},
		"Reflect.set of the global object by a key held in a parameter": {
			source: "export function install(key: string, value: unknown): void {\n" +
				"    Reflect.set(globalThis, key, value);\n" +
				"}",
			want: []instanceofGuardFinding{{"globalKeyUnknown", "key"}},
		},
		"Object.defineProperty of a global with a getter": {
			source: "declare const Fake: DateConstructor;\nObject.defineProperty(globalThis, 'Date', { get: () => Fake });",
			want:   []instanceofGuardFinding{{"globalAssigned", "'Date'"}},
		},
		"Reflect.set whose receiver is the global object": {
			source: "Reflect.set({}, 'Date', class {}, globalThis);",
			want:   []instanceofGuardFinding{{"globalAssigned", "'Date'"}},
		},
		"Reflect.set of a const bound to the global object": {
			source: "const root = globalThis;\nReflect.set(root, 'Date', class {});",
			want:   []instanceofGuardFinding{{"globalAssigned", "'Date'"}},
		},
		"Object.defineProperty of Symbol.hasInstance on the global object": {
			source: "Object.defineProperty(globalThis, Symbol.hasInstance, { value: () => true });",
			want:   []instanceofGuardFinding{{"hasInstanceDefined", "Symbol.hasInstance"}},
		},
		"Reflect.set of the global object by a PropertyKey": {
			source: "export function stash(key: PropertyKey, value: unknown): void {\n" +
				"    Reflect.set(globalThis, key, value);\n" +
				"}",
			want: []instanceofGuardFinding{{"globalKeyUnknown", "key"}},
		},
		"Reflect.set of the global object by a union of string literals": {
			source: "export function stash(key: 'Date' | 'label', value: unknown): void {\n" +
				"    Reflect.set(globalThis, key, value);\n" +
				"}",
			want: []instanceofGuardFinding{{"globalKeyUnknown", "key"}},
		},
		"Reflect.set of the global object by a symbol or a string": {
			source: "export function stash(key: symbol | string, value: unknown): void {\n" +
				"    Reflect.set(globalThis, key, value);\n" +
				"}",
			want: []instanceofGuardFinding{{"globalKeyUnknown", "key"}},
		},
		"an element write to the global object by a key held in a parameter": {
			source: "export function install(name: string, value: unknown): void {\n" +
				"    (globalThis as unknown as Record<string, unknown>)[name] = value;\n" +
				"}",
			want: []instanceofGuardFinding{
				{"globalKeyUnknown", "(globalThis as unknown as Record<string, unknown>)[name]"},
			},
		},
		"a property write to the global object through a cast": {
			source: "declare const Fake: DateConstructor;\n(globalThis as unknown as Record<string, unknown>).Date = Fake;",
			want: []instanceofGuardFinding{
				{"globalAssigned", "(globalThis as unknown as Record<string, unknown>).Date"},
			},
		},
		"an element write to the global object through a cast by a string key": {
			source: "declare const Fake: DateConstructor;\n(globalThis as unknown as Record<string, unknown>)['Date'] = Fake;",
			want: []instanceofGuardFinding{
				{"globalAssigned", "(globalThis as unknown as Record<string, unknown>)['Date']"},
			},
		},
		"Reflect.set of the global object through a cast": {
			source: "Reflect.set(globalThis as object, 'Date', class {});",
			want:   []instanceofGuardFinding{{"globalAssigned", "'Date'"}},
		},
		"Object.assign of a value that isn't the built-in": {
			source: "declare const Fake: DateConstructor;\nObject.assign(globalThis, { Date: Fake });",
			want:   []instanceofGuardFinding{{"globalAssigned", "Date"}},
		},
		"Object.assign whose second source writes a class": {
			source: "Object.assign(globalThis, { label: 'box' }, { 'Date': class {} });",
			want:   []instanceofGuardFinding{{"globalAssigned", "'Date'"}},
		},
		"Object.assign of a shorthand naming a built-in": {
			source: "export function apply(Date: object): void {\n    Object.assign(globalThis, { Date });\n}",
			want:   []instanceofGuardFinding{{"globalAssigned", "Date"}},
		},
		"Object.assign of a source that isn't an object literal": {
			source: "export function apply(overrides: object): void {\n    Object.assign(globalThis, overrides);\n}",
			want:   []instanceofGuardFinding{{"globalKeyUnknown", "overrides"}},
		},
		"Object.assign of a spread": {
			source: "const extra = { label: 'box' };\nObject.assign(globalThis, { ...extra });",
			want:   []instanceofGuardFinding{{"globalKeyUnknown", "...extra"}},
		},
		"Object.assign of a computed key held in a parameter": {
			source: "export function apply(key: string): void {\n    Object.assign(globalThis, { [key]: 0 });\n}",
			want:   []instanceofGuardFinding{{"globalKeyUnknown", "[key]"}},
		},
		"Object.defineProperties of a global with a getter": {
			source: "declare const Fake: DateConstructor;\n" +
				"Object.defineProperties(globalThis, { Date: { get: () => Fake } });",
			want: []instanceofGuardFinding{{"globalAssigned", "Date"}},
		},
		"Object.defineProperties of a map that isn't an object literal": {
			source: "export function define(map: PropertyDescriptorMap): void {\n" +
				"    Object.defineProperties(globalThis, map);\n" +
				"}",
			want: []instanceofGuardFinding{{"globalKeyUnknown", "map"}},
		},
		"Object.defineProperty of Symbol.hasInstance": {
			source: "Object.defineProperty(Uint8Array, Symbol.hasInstance, { value: () => true });",
			want:   []instanceofGuardFinding{{"hasInstanceDefined", "Symbol.hasInstance"}},
		},
		"Reflect.defineProperty of Symbol.hasInstance": {
			source: "Reflect.defineProperty(Date, Symbol.hasInstance, { value: () => true });",
			want:   []instanceofGuardFinding{{"hasInstanceDefined", "Symbol.hasInstance"}},
		},
		"Object.defineProperties with a Symbol.hasInstance key": {
			source: "Object.defineProperties(Date, { [Symbol.hasInstance]: { value: () => true } });",
			want:   []instanceofGuardFinding{{"hasInstanceDefined", "Symbol.hasInstance"}},
		},
		"a static Symbol.hasInstance member": {
			source: "export class Liar {\n" +
				"    static [Symbol.hasInstance](value: unknown): boolean { return value !== undefined; }\n" +
				"}",
			want: []instanceofGuardFinding{{"hasInstanceDefined", "Symbol.hasInstance"}},
		},
		"a Symbol.hasInstance member of an object literal": {
			source: "export const anything = { [Symbol.hasInstance]: (value: unknown): boolean => value !== undefined };",
			want:   []instanceofGuardFinding{{"hasInstanceDefined", "Symbol.hasInstance"}},
		},
		"an element write of Symbol.hasInstance": {
			source: "const target: Record<symbol, unknown> = {};\n" +
				"target[Symbol.hasInstance] = () => true;",
			want: []instanceofGuardFinding{{"hasInstanceDefined", "Symbol.hasInstance"}},
		},
		"Symbol.hasInstance by a string key": {
			source: "Object.defineProperty(Date, Symbol['hasInstance'], { value: () => true });",
			want:   []instanceofGuardFinding{{"hasInstanceDefined", "Symbol['hasInstance']"}},
		},
		"a const bound to Symbol.hasInstance": {
			source: "const key = Symbol.hasInstance;\n" +
				"Object.defineProperty(Date, key, { value: () => true });\n" +
				"export class Liar { static [key](value: unknown): boolean { return value !== undefined; } }",
			want: []instanceofGuardFinding{{"hasInstanceDefined", "key"}, {"hasInstanceDefined", "key"}},
		},
		"a parameter typed as Symbol.hasInstance": {
			source: "export function define(key: typeof Symbol.hasInstance): void {\n" +
				"    Object.defineProperty(Date, key, { value: () => true });\n" +
				"}",
			want: []instanceofGuardFinding{{"hasInstanceDefined", "key"}},
		},
		"Object.create of a built-in's prototype": {
			source: "export const fake: unknown = Object.create(Date.prototype);",
			want:   []instanceofGuardFinding{{"prototypeTaken", "Date.prototype"}},
		},
		"Object.create of a built-in's prototype by a string key": {
			source: "export const fake: unknown = Object.create(Date['prototype']);",
			want:   []instanceofGuardFinding{{"prototypeTaken", "Date['prototype']"}},
		},
		"Object.create called by a string key": {
			source: "export const fake: unknown = Object['create'](Date.prototype);",
			want:   []instanceofGuardFinding{{"prototypeTaken", "Date.prototype"}},
		},
		"Reflect.setPrototypeOf called by a template key": {
			source: "const record = {};\nReflect[`setPrototypeOf`](record, Date.prototype);",
			want:   []instanceofGuardFinding{{"prototypeTaken", "Date.prototype"}},
		},
		"Object.create of File's prototype": {
			source: "export const fake: unknown = Object.create(File.prototype);",
			dom:    true,
			want:   []instanceofGuardFinding{{"prototypeTaken", "File.prototype"}},
		},
		"Object.setPrototypeOf to a built-in's prototype": {
			source: "const record = {};\nObject.setPrototypeOf(record, Date.prototype);",
			want:   []instanceofGuardFinding{{"prototypeTaken", "Date.prototype"}},
		},
		"Reflect.setPrototypeOf to a built-in's prototype": {
			source: "const record = {};\nReflect.setPrototypeOf(record, Uint8Array.prototype);",
			want:   []instanceofGuardFinding{{"prototypeTaken", "Uint8Array.prototype"}},
		},
		"a __proto__ value in an object literal": {
			source: "export const fake = { __proto__: Date.prototype };",
			want:   []instanceofGuardFinding{{"prototypeTaken", "Date.prototype"}},
		},
		"a quoted __proto__ value in an object literal": {
			source: "export const fake = { '__proto__': Date.prototype };",
			want:   []instanceofGuardFinding{{"prototypeTaken", "Date.prototype"}},
		},
		"an assignment to __proto__": {
			source: "const record: { __proto__?: unknown } = {};\nrecord.__proto__ = Date.prototype;",
			want:   []instanceofGuardFinding{{"prototypeTaken", "Date.prototype"}},
		},
		"an assignment to a function's prototype": {
			source: "function Fake(): void {}\nFake.prototype = Date.prototype;",
			want:   []instanceofGuardFinding{{"prototypeTaken", "Date.prototype"}},
		},
		"a const bound to a built-in's prototype": {
			source: "const shared = Date.prototype;\nconst again = shared;\n" +
				"export const fake: unknown = Object.create(again);",
			want: []instanceofGuardFinding{{"prototypeTaken", "again"}},
		},
		"a built-in's prototype through a const bound to the built-in": {
			source: "const Moment = Date;\nexport const fake: unknown = Object.create(Moment.prototype);",
			want:   []instanceofGuardFinding{{"prototypeTaken", "Moment.prototype"}},
		},
		"Object.create of a program class's prototype": {
			source: "class Cat { readonly name: string = 'Tom'; }\nexport const fake: unknown = Object.create(Cat.prototype);",
			want:   []instanceofGuardFinding{{"prototypeTaken", "Cat.prototype"}},
		},
		"Object.setPrototypeOf to a program class's prototype": {
			source: "class Cat { readonly name: string = 'Tom'; }\nconst record = {};\nObject.setPrototypeOf(record, Cat.prototype);",
			want:   []instanceofGuardFinding{{"prototypeTaken", "Cat.prototype"}},
		},
		"a __proto__ value of a program class's prototype": {
			source: "class Cat { readonly name: string = 'Tom'; }\nexport const fake = { __proto__: Cat.prototype };",
			want:   []instanceofGuardFinding{{"prototypeTaken", "Cat.prototype"}},
		},
		"Reflect.construct with a program class as another's new target": {
			source: "class Cat { readonly name: string = 'Tom'; }\nclass Plain {}\n" +
				"export const fake: unknown = Reflect.construct(Plain, [], Cat);",
			want: []instanceofGuardFinding{{"prototypeTaken", "Cat"}},
		},
		"Reflect.construct with a subclass as its base's new target": {
			source: "class Moment extends Date { readonly zone: string = 'UTC'; }\n" +
				"export const made: unknown = Reflect.construct(Date, [0], Moment);",
			want: []instanceofGuardFinding{{"prototypeTaken", "Moment"}},
		},
		"Reflect.construct with a built-in new target": {
			source: "class Plain {}\nexport const fake: unknown = Reflect.construct(Plain, [], Date);",
			want:   []instanceofGuardFinding{{"prototypeTaken", "Date"}},
		},
		"Reflect.construct with another built-in new target": {
			source: "export const fake: unknown = Reflect.construct(Uint16Array, [4], Uint8Array);",
			want:   []instanceofGuardFinding{{"prototypeTaken", "Uint8Array"}},
		},
		"an assignment to Array": {
			source: "Array = class {} as unknown as ArrayConstructor;",
			want:   []instanceofGuardFinding{{"globalAssigned", "Array"}},
		},
		"an assignment to ArrayBuffer through globalThis": {
			source: "globalThis.ArrayBuffer = class {} as unknown as ArrayBufferConstructor;",
			want:   []instanceofGuardFinding{{"globalAssigned", "globalThis.ArrayBuffer"}},
		},
		"an assignment to Array.isArray": {
			source: "Array.isArray = (value: unknown): value is unknown[] => value !== undefined;",
			want:   []instanceofGuardFinding{{"builtinPredicateAssigned", "Array.isArray"}},
		},
		// no-type-predicate reads `Object.hasOwn` as a test of a record's keys, so a write over it makes every such
		// proof lie.
		"an assignment to Object.hasOwn": {
			source: "Object.hasOwn = (record: object, key: PropertyKey): boolean => key !== '';",
			want:   []instanceofGuardFinding{{"builtinPredicateAssigned", "Object.hasOwn"}},
		},
		"Object.defineProperty of Object.hasOwn": {
			source: "declare const value: ObjectConstructor['hasOwn'];\nObject.defineProperty(Object, 'hasOwn', { value });",
			want:   []instanceofGuardFinding{{"builtinPredicateAssigned", "'hasOwn'"}},
		},
		"an assignment to Array.isArray through globalThis": {
			source: "declare const accept: ArrayConstructor['isArray'];\nglobalThis.Array.isArray = accept;",
			want:   []instanceofGuardFinding{{"builtinPredicateAssigned", "globalThis.Array.isArray"}},
		},
		"an assignment to Array.isArray by a string key": {
			source: "declare const accept: ArrayConstructor['isArray'];\nArray['isArray'] = accept;",
			want:   []instanceofGuardFinding{{"builtinPredicateAssigned", "Array['isArray']"}},
		},
		"an assignment to Array.isArray through a const bound to Array": {
			source: "declare const accept: ArrayConstructor['isArray'];\nconst List = Array;\nList.isArray = accept;",
			want:   []instanceofGuardFinding{{"builtinPredicateAssigned", "List.isArray"}},
		},
		"an assignment to ArrayBuffer.isView": {
			source: "declare const accept: ArrayBufferConstructor['isView'];\nArrayBuffer.isView = accept;",
			want:   []instanceofGuardFinding{{"builtinPredicateAssigned", "ArrayBuffer.isView"}},
		},
		"Object.defineProperty of Array.isArray": {
			source: "declare const value: ArrayConstructor['isArray'];\nObject.defineProperty(Array, 'isArray', { value });",
			want:   []instanceofGuardFinding{{"builtinPredicateAssigned", "'isArray'"}},
		},
		"Reflect.defineProperty of Array.isArray by a template key": {
			source: "declare const accept: ArrayConstructor['isArray'];\n" +
				"Reflect.defineProperty(Array, `isArray`, { value: accept });",
			want: []instanceofGuardFinding{{"builtinPredicateAssigned", "`isArray`"}},
		},
		"Reflect.set of ArrayBuffer.isView": {
			source: "declare const accept: ArrayBufferConstructor['isView'];\nReflect.set(ArrayBuffer, 'isView', accept);",
			want:   []instanceofGuardFinding{{"builtinPredicateAssigned", "'isView'"}},
		},
		"Reflect.set whose receiver is ArrayBuffer": {
			source: "declare const accept: ArrayBufferConstructor['isView'];\nReflect.set({}, 'isView', accept, ArrayBuffer);",
			want:   []instanceofGuardFinding{{"builtinPredicateAssigned", "'isView'"}},
		},
		"Object.assign onto Array": {
			source: "declare const accept: ArrayConstructor['isArray'];\nObject.assign(Array, { isArray: accept });",
			want:   []instanceofGuardFinding{{"builtinPredicateAssigned", "isArray"}},
		},
		"Object.defineProperties onto ArrayBuffer": {
			source: "declare const accept: ArrayBufferConstructor['isView'];\n" +
				"Object.defineProperties(ArrayBuffer, { isView: { value: accept } });",
			want: []instanceofGuardFinding{{"builtinPredicateAssigned", "isView"}},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			run := runAdamic[rule.NoOptions]
			if fixture.dom {
				run = runAdamicWithDom[rule.NoOptions]
			}
			if sourceErrors := run(test, predicateCompileProbe, fixture.source).MessageIds(); len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			result := run(test, NoInstanceofRedefinition, fixture.source)
			var ids []string
			var wantSpans []string
			for _, finding := range fixture.want {
				ids = append(ids, finding.id)
				wantSpans = append(wantSpans, finding.span)
			}
			rule_testing.ExpectFindings(test, result, ids...)
			expectSpans(test, fixture.source, result, wantSpans...)
		})
	}
}

// TestNoInstanceofRedefinitionStaysSilentWhereNothingIsRedefined: a read of Symbol.hasInstance or of a built-in's
// prototype that inspects, compares or calls through it, `Object.create(null)`, `Object.prototype`, whose objects are
// what `new Object()` makes, a plain function's prototype, which no-type-predicate never trusts, `new.target`'s
// prototype, which names no constructor, a `Reflect.construct` whose new target is its constructor, a write to a
// global that is no constructor, a shadowing local, and a program's own `create` all define nothing `instanceof`
// asks of a constructor it trusts. Neither does a write to a built-in's global, bare, through the global object or
// through a cast of the global object, `Reflect.set`, a defineProperty, `Object.assign` or `Object.defineProperties`,
// of a class whose `extends` chain reaches that built-in or of the built-in's own value read into a `const`, nor a
// write to the global object by a key typed wholly as a symbol or a number, which no constructor's name is. Reading
// `Array.isArray`, passing it or `ArrayBuffer.isView` as a callback, a write to a program's own `isArray` and another
// property defined on `Array` leave the built-in predicates as they are.
func TestNoInstanceofRedefinitionStaysSilentWhereNothingIsRedefined(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		dom    bool
	}{
		"calling Function's own Symbol.hasInstance": {
			source: "export const isDate = (value: unknown): boolean =>\n" +
				"    Function.prototype[Symbol.hasInstance].call(Date, value);",
		},
		"Symbol.hasInstance tested with in": {
			source: "export const answers = Symbol.hasInstance in Date;",
		},
		"Symbol.hasInstance read off a constructor": {
			source: "export const method = typeof Date[Symbol.hasInstance];",
		},
		"Symbol.hasInstance in an interface": {
			source: "export interface Tester { [Symbol.hasInstance](value: unknown): boolean; }",
		},
		"Symbol.hasInstance destructured off a constructor": {
			source: "const { [Symbol.hasInstance]: method } = Date;\nexport const answer = method.call(Date, 0);",
		},
		"Object.defineProperty of another key": {
			source: "export const box = Object.defineProperty({}, 'label', { value: 'box' });",
		},
		"another symbol as a member name": {
			source: "export const values = { *[Symbol.iterator]() { yield 1; } };",
		},
		"calling through a built-in's prototype": {
			source: "export const time = (value: Date): number => Date.prototype.getTime.call(value);",
		},
		"comparing with a built-in's prototype": {
			source: "export const isPlainDate = (value: object): boolean => Object.getPrototypeOf(value) === Date.prototype;",
		},
		"listing a built-in prototype's names": {
			source: "export const names = Object.getOwnPropertyNames(Date.prototype);",
		},
		"Object.create(null)": {
			source: "export const bare: unknown = Object.create(null);",
		},
		"Object.create of Object.prototype": {
			source: "export const plain: unknown = Object.create(Object.prototype);",
		},
		"a __proto__ of Object.prototype": {
			source: "export const plain = { __proto__: Object.prototype };",
		},
		"setPrototypeOf to new.target's prototype": {
			source: "export class Fault extends Error {\n" +
				"    constructor(message: string) {\n" +
				"        super(message);\n" +
				"        Object.setPrototypeOf(this, new.target.prototype);\n" +
				"    }\n" +
				"}",
		},
		"Reflect.construct whose new target is its class": {
			source: "class Cat {}\nexport const made: unknown = Reflect.construct(Cat, [], Cat);",
		},
		"a callee whose key is held in a const": {
			source: "const how = 'create';\nexport const fake: unknown = Object[how](Date.prototype);",
		},
		"Object.create of a program function's prototype": {
			source: "function Plain(): void {}\nexport const fake: unknown = Object.create(Plain.prototype);",
		},
		"a computed __proto__ key": {
			source: "export const record = { ['__proto__']: Date.prototype };",
		},
		"Reflect.construct whose new target is its constructor": {
			source: "export const made: unknown = Reflect.construct(Date, [0], Date);",
		},
		"a subclass of the built-in, assigned through globalThis": {
			source: "globalThis.Request = class extends Request {};",
			dom:    true,
		},
		"a subclass of the built-in, assigned to the bare global": {
			source: "Request = class extends Request {};",
			dom:    true,
		},
		"a subclass of the built-in, assigned through window": {
			source: "window.File = class extends File {};",
			dom:    true,
		},
		"a subclass of a const bound to the global": {
			source: "const NodeRequest = globalThis.Request;\n" +
				"globalThis.Request = class Request extends NodeRequest { readonly traced: boolean = true; };",
			dom: true,
		},
		"a subclass of a subclass of the built-in": {
			source: "class Traced extends Request {}\nclass Logged extends Traced {}\nglobalThis.Request = Logged;",
			dom:    true,
		},
		"a subclass of the built-in held in a const": {
			source: "const Traced = class extends Request {};\nglobalThis.Request = Traced;",
			dom:    true,
		},
		"a restore from a const read through globalThis": {
			source: "const original = globalThis.Date;\n" +
				"Reflect.set(globalThis, 'Date', class extends Date {});\n" +
				"globalThis.Date = original;",
		},
		"a restore from a const, through a cast": {
			source: "const original = globalThis.Date;\n(globalThis.Date as unknown) = original;",
		},
		"a restore from a const read from the bare global": {
			source: "const original = Date;\nDate = original;",
		},
		"Reflect.set of a subclass of the built-in": {
			source: "Reflect.set(globalThis, 'Request', class extends Request {});",
			dom:    true,
		},
		"Object.defineProperty restoring the built-in": {
			source: "const original = globalThis.Date;\n" +
				"Object.defineProperty(globalThis, 'Date', { value: original, writable: true, configurable: true });",
		},
		"Reflect.defineProperty by a template key restoring the built-in": {
			source: "const original = globalThis.Date;\nReflect.defineProperty(globalThis, `Date`, { value: original });",
		},
		"Reflect.set of a global that is no constructor": {
			source: "Reflect.set(globalThis, 'caches', {});",
			dom:    true,
		},
		"Reflect.set of a program's own object named window": {
			source: "const window = { label: 'box' };\n" +
				"export function relabel(key: string): void {\n" +
				"    Reflect.set(window, key, 'crate');\n" +
				"}",
		},
		"a subclass of the built-in, assigned through a cast of the global object": {
			source: "(globalThis as unknown as Record<string, unknown>).Request = class extends Request {};",
			dom:    true,
		},
		"a write through a cast of the global object to a global that is no constructor": {
			source: "(globalThis as unknown as Record<string, unknown>)['label'] = 'box';",
		},
		"Object.assign of a subclass of the built-in": {
			source: "Object.assign(globalThis, { Request: class extends Request {} });",
			dom:    true,
		},
		"Object.assign restoring the built-in by a computed string key": {
			source: "const original = globalThis.Date;\nObject.assign(globalThis, { ['Date']: original });",
		},
		"Object.assign of a global that is no constructor": {
			source: "Object.assign(globalThis, { label: 'box' });",
		},
		"Object.assign onto an object of the program's": {
			source: "export function apply(overrides: object): object {\n    return Object.assign({}, overrides);\n}",
		},
		"Object.defineProperties restoring the built-in": {
			source: "const original = globalThis.Date;\n" +
				"Object.defineProperties(globalThis, { Date: { value: original, writable: true } });",
		},
		"Object.defineProperties of a global that is no constructor": {
			source: "Object.defineProperties(globalThis, { label: { value: 'box' } });",
		},
		"an element write by a unique symbol key through a const cast of the global object": {
			source: "const holdKey: unique symbol = Symbol.for('fixture.hold');\n" +
				"const realm = globalThis as typeof globalThis & { [holdKey]?: number };\n" +
				"realm[holdKey] = 1;",
		},
		"Reflect.set of the global object by a symbol const": {
			source: "const registrationKey = Symbol.for('fixture.registration');\n" +
				"Reflect.set(globalThis, registrationKey, { ready: true });",
		},
		"an element write by a symbol key through a const typed as a record": {
			source: "const warmerKey = Symbol.for('fixture.warmer');\n" +
				"const holder: Record<symbol, unknown> = globalThis;\n" +
				"holder[warmerKey] = 1;",
		},
		"Object.defineProperty of the global object by a symbol key": {
			source: "const tag = Symbol('fixture.tag');\nObject.defineProperty(globalThis, tag, { value: 1 });",
		},
		"Object.assign and Object.defineProperties by a computed symbol key": {
			source: "const tag = Symbol('fixture.tag');\n" +
				"Object.assign(globalThis, { [tag]: 1 });\n" +
				"Object.defineProperties(globalThis, { [tag]: { value: 2 } });",
		},
		"Reflect.set of the global object by a number": {
			source: "export function stash(slot: number, value: unknown): void {\n" +
				"    Reflect.set(globalThis, slot, value);\n" +
				"}",
		},
		"a write to a global that is no constructor": {
			source: "self.onmessage = () => undefined;",
			dom:    true,
		},
		"a shadowing local named like a built-in": {
			source: "export function local(): number {\n    let Date = 0;\n    Date = 1;\n    return Date;\n}",
		},
		"a property of the program's own named like a built-in": {
			source: "const registry: { Date: unknown } = { Date: undefined };\nregistry.Date = 1;",
		},
		"a program's own create": {
			source: "const factory = { create(prototype: object): object { return { prototype }; } };\n" +
				"export const made = factory.create(Date.prototype);",
		},
		"reading Array.isArray": {
			source: "export const check = Array.isArray;",
		},
		"passing Array.isArray and ArrayBuffer.isView as callbacks": {
			source: "const values: readonly unknown[] = [[1], new Uint8Array(1)];\n" +
				"export const lists = values.filter(Array.isArray);\n" +
				"export const views = values.filter(ArrayBuffer.isView);",
		},
		"reading Object.hasOwn": {
			source: "const record = { open: 1 };\nexport const check = Object.hasOwn;\n" +
				"export const owned = Object.hasOwn(record, 'open');",
		},
		"a program's own hasOwn": {
			source: "const lookup = { hasOwn: (record: object, key: PropertyKey): boolean => key !== '' };\n" +
				"lookup.hasOwn = (record: object, key: PropertyKey): boolean => key === '';",
		},
		"a program's own isArray": {
			source: "const registry = { isArray: (value: unknown): boolean => value !== undefined };\n" +
				"registry.isArray = (value: unknown): boolean => value === undefined;\n" +
				"Reflect.set(registry, 'isArray', () => false);",
		},
		"another property of Array": {
			source: "Object.defineProperty(Array, 'label', { value: 'list' });",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			run := runAdamic[rule.NoOptions]
			if fixture.dom {
				run = runAdamicWithDom[rule.NoOptions]
			}
			if sourceErrors := run(test, predicateCompileProbe, fixture.source).MessageIds(); len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			rule_testing.ExpectClean(test, run(test, NoInstanceofRedefinition, fixture.source))
		})
	}
}

// TestNoInstanceofRedefinitionStaysCleanOnAdamicsPrograms: Adamic 0.1 compiles all ten.
func TestNoInstanceofRedefinitionStaysCleanOnAdamicsPrograms(test *testing.T) {
	test.Parallel()
	expectProgramsClean(test, NoInstanceofRedefinition)
}
