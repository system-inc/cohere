package adamic

import (
	"crypto/sha256"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// prototypeCopyCase is what a module copying values declares: Adamic's probe on #bhn8acw, a Moment seen through an
// interface declaring its prototype method `next`, and the shapes of Adamic's ruling: Data's plain `x`, which Getter's
// accessor holds with no implements clause, and FunctionProperty's function-typed `f`, which Method's prototype method
// holds. Each is accepted by tsc and loses the member on Node.
const prototypeCopyCase = `export interface MomentLikeInterface {
	next(): number;
}
export class Moment implements MomentLikeInterface {
	#at: number;
	constructor(at: number) {
		this.#at = at;
	}
	next(): number {
		return this.#at + 1;
	}
}
export const seen: MomentLikeInterface = new Moment(1);
export interface Data {
	x: number;
}
export class Getter {
	get x(): number {
		return 7;
	}
}
export const data: Data = new Getter();
export interface FunctionProperty {
	f: () => number;
}
export class Method {
	f(): number {
		return 3;
	}
}
export const held: FunctionProperty = new Method();
`

// TestACopyOfAPrototypeMemberIsReported: a spread, an `Object.assign` and a rest copy of a value whose type claims a
// member a class's prototype could supply are reported, at the copy, naming the member (Adamic's rows on #bhn8acw).
func TestACopyOfAPrototypeMemberIsReported(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		spans  []string
		id     string
		says   string
	}{
		"Adamic's probe, a method seen through an interface": {
			source: "export const copy = { ...seen };\ncopy.next();\n",
			spans:  []string{"...seen"}, id: "prototypeMethod", says: "'next'",
		},
		"a data member a class's getter holds, with no implements clause": {
			source: "export const copy = { ...data };\n",
			spans:  []string{"...data"}, id: "prototypeAccessor", says: "'Getter'",
		},
		"an accessor inherited from a base class": {
			source: "export interface Labeled {\n\tx: number;\n\tlabel: string;\n}\n" +
				"class Base {\n\tget x(): number {\n\t\treturn 7;\n\t}\n}\n" +
				"export class Child extends Base {\n\treadonly label = 'child';\n}\n" +
				"export const labeled: Labeled = new Child();\nexport const copy = { ...labeled };\n",
			spans: []string{"...labeled"}, id: "prototypeAccessor", says: "'Child'",
		},
		"a function-typed property a prototype method holds": {
			source: "export const copy = { ...held };\n",
			spans:  []string{"...held"}, id: "prototypeMethod", says: "'f'",
		},
		"Object.assign": {
			source: "export const copy = Object.assign({}, seen);\n",
			spans:  []string{"seen"}, id: "prototypeMethod", says: "`Object.assign`",
		},
		"a rest copy": {
			source: "const { ...rest } = seen;\nexport const copy = rest;\n",
			spans:  []string{"...rest"}, id: "prototypeMethod", says: "rest copy",
		},
		"a destructuring assignment's rest": {
			source: "let rest: object = {};\n({ ...rest } = seen);\nexport const copy = rest;\n",
			spans:  []string{"...rest"}, id: "prototypeMethod", says: "rest copy",
		},
		"a union with a reporting member": {
			source: "export interface Quiet {\n\treadonly label: string;\n}\n" +
				"export interface Runs {\n\trun(): void;\n}\n" +
				"declare const either: Quiet | Runs;\nexport const copy = { ...either };\n",
			spans: []string{"...either"}, id: "prototypeMethod", says: "'run'",
		},
		"a generic class at its constraint": {
			source: "export interface Measured {\n\tsize: number;\n" +
				"\tholder: { accept: (value: number) => void };\n}\n" +
				"export class Box<Value extends number> {\n\treadonly #value: Value;\n" +
				"\treadonly holder: { accept: (value: Value) => void } = { accept: () => undefined };\n" +
				"\tconstructor(value: Value) {\n\t\tthis.#value = value;\n\t}\n" +
				"\tget size(): Value {\n\t\treturn this.#value;\n\t}\n}\n" +
				"export const measured: Measured = new Box(1);\nexport const copy = { ...measured };\n",
			spans: []string{"...measured"}, id: "prototypeAccessor", says: "'Box'",
		},
		"a literal setting its prototype with __proto__": {
			source: "export const borrowed = { __proto__: seen } as unknown as MomentLikeInterface;\n" +
				"export const copy = { ...borrowed };\n",
			spans: []string{"...borrowed"}, id: "prototypeMethod", says: "'next'",
		},
		"a call to an async function, whose result is a promise": {
			source: "async function made(): Promise<Data> {\n\treturn { x: 1 };\n}\n" +
				"export const copy = { ...made() };\n",
			spans: []string{"...made()"}, id: "prototypeMethod", says: "'then'",
		},
		"a method's result, which a subclass can override": {
			source: "export class Maker {\n\tmake(): MomentLikeInterface {\n\t\treturn { next: () => 1 };\n\t}\n}\n" +
				"export const copy = { ...new Maker().make() };\n",
			spans: []string{"...new Maker().make()"}, id: "prototypeMethod", says: "'next'",
		},
		"a conditional with one branch unproven": {
			source: "declare const flag: boolean;\nexport const copy = { ...(flag ? { next: () => 1 } : seen) };\n",
			spans:  []string{"...(flag ? { next: () => 1 } : seen)"}, id: "prototypeMethod", says: "'next'",
		},
		"a function with one return unproven": {
			source: "function made(flag: boolean): MomentLikeInterface {\n" +
				"\tif(flag) {\n\t\treturn { next: () => 1 };\n\t}\n\treturn seen;\n}\n" +
				"export const copy = { ...made(true) };\n",
			spans: []string{"...made(true)"}, id: "prototypeMethod", says: "'next'",
		},
		"a parameter, whose origin is its caller's": {
			source: "export function copied(value: MomentLikeInterface): object {\n\treturn { ...value };\n}\n",
			spans:  []string{"...value"}, id: "prototypeMethod", says: "'next'",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := prototypeCopyCase + fixture.source
			result := runAdamic(test, NoPrototypeMemberCopy, source)
			rule_testing.ExpectFindings(test, result, repeated(fixture.id, len(fixture.spans))...)
			expectSpans(test, source, result, fixture.spans...)
			expectDescriptionSays(test, result, fixture.says)
		})
	}
}

// TestAnAccessorADeclarationFileDeclaresIsSeen: a class a declaration file of the program declares is a class the
// checker can see, so its accessor holds a data member a site carries one of its values to, though no file imports it.
func TestAnAccessorADeclarationFileDeclaresIsSeen(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"Getters.d.ts": "declare class AmbientGetter {\n\tget label(): string;\n}\n",
		"Case.ts": "export interface Named {\n\tlabel: string;\n}\n" +
			"export const carried: Named = new AmbientGetter();\n" +
			"export function copied(named: Named): object {\n\treturn { ...named };\n}\n",
	}
	result := runAdamicIn(test, NoPrototypeMemberCopy, files, "Case.ts")
	rule_testing.ExpectFindings(test, result, "prototypeAccessor")
	expectDescriptionSays(test, result, "'AmbientGetter'")
}

// TestTheClassNamedIsTheFirstByItsFilesPath: of two classes a copy admits, the finding names the one whose file's path
// comes first, whichever the program loaded first, since the order files load in is in no key of the rule's. Apple.ts
// imports Zebra.ts, so Zebra.ts loads first.
func TestTheClassNamedIsTheFirstByItsFilesPath(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"Apple.ts": "import './Zebra.ts';\nexport class Apple {\n\tget x(): number {\n\t\treturn 1;\n\t}\n}\n",
		"Zebra.ts": "export class Zebra {\n\tget x(): number {\n\t\treturn 2;\n\t}\n}\n",
		"Case.ts": "import { Zebra } from './Zebra.ts';\nimport { Apple } from './Apple.ts';\n" +
			"export interface Data {\n\tx: number;\n}\nexport const values: Data[] = [new Zebra(), new Apple()];\n" +
			"export function copied(data: Data): object {\n\treturn { ...data };\n}\n",
	}
	result := runAdamicIn(test, NoPrototypeMemberCopy, files, "Case.ts")
	rule_testing.ExpectFindings(test, result, "prototypeAccessor")
	expectDescriptionSays(test, result, "'Apple'")
}

// TestACopyOfAPlainOrUntypedValueIsQuiet: a source proven plain, through a literal, a spread, a rest binding,
// `Object.fromEntries`, a const, a conditional and a function's returns, a type no accessor class satisfies, a class's
// own instance type, which tsc types truthfully, a value of `any` or `unknown`, and a copy that takes no prototype
// member are left alone.
func TestACopyOfAPlainOrUntypedValueIsQuiet(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a literal origin": "export const literal: Data = { x: 1 };\nexport const copy = { ...literal };\n" +
			"export const method: MomentLikeInterface = { next() {\n\treturn 1;\n} };\n" +
			"export const methodCopy = { ...method };\n",
		"a spread-of-a-spread origin": "export const literal: Data = { x: 1 };\n" +
			"export const once: Data = { ...literal };\nexport const twice = { ...once };\n",
		"a rest binding's origin": "export const literal: MomentLikeInterface = { next: () => 1 };\n" +
			"const { ...rest } = literal;\nexport const copy = { ...rest };\n",
		"an Object.fromEntries origin": "export const entries = Object.fromEntries([['x', 1]]) as Data;\n" +
			"export const copy = { ...entries };\n",
		"a conditional of literals": "declare const flag: boolean;\n" +
			"export const either: Data = flag ? { x: 1 } : { x: 2 };\nexport const copy = { ...either };\n",
		"a function's literal returns": "function made(flag: boolean): MomentLikeInterface {\n" +
			"\tif(flag) {\n\t\treturn { next: () => 1 };\n\t}\n\treturn { next: () => 2 };\n}\n" +
			"const arrow = (): Data => ({ x: 1 });\n" +
			"export const copy = { ...made(true) };\nexport const arrowCopy = { ...arrow() };\n",
		"a computed __proto__ key, which writes an own key": "export const keyed: Data = " +
			"{ ['__proto__']: 1, x: 1 };\n" +
			"export const copy = { ...keyed };\n",
		"a data-only interface no accessor class satisfies": "export interface Labeled {\n\tlabel: string;\n}\n" +
			"export class Partial {\n\tget label(): string {\n\t\treturn 'partial';\n\t}\n\treadonly #kind = 1;\n" +
			"\tkind(): number {\n\t\treturn this.#kind;\n\t}\n}\n" +
			"export class StaticOnly {\n\tstatic get label(): string {\n\t\treturn 'static';\n\t}\n}\n" +
			"export interface Sized {\n\tlabel: string;\n\tsize: number;\n}\n" +
			"declare const sized: Sized;\nexport const copy = { ...sized };\n",
		"a generic class whose unconstrained value fits nothing": "export interface Measured {\n\tsize: number;\n}\n" +
			"export class Bag<Value> {\n\treadonly #value: Value;\n\tconstructor(value: Value) {\n" +
			"\t\tthis.#value = value;\n\t}\n\tget size(): Value {\n\t\treturn this.#value;\n\t}\n}\n" +
			"declare const measured: Measured;\nexport const copy = { ...measured };\n",
		"a class instance type, left to no-misused-spread": "export class Keyed {\n\tx = 1;\n}\n" +
			"export const moment = new Moment(1);\nexport const keyed = new Keyed();\n" +
			"export const copy = { ...moment, ...keyed };\n",
		"an intersection with a class, whose methods tsc drops": "declare const tagged: Moment & { label: string };\n" +
			"export const copy = { ...tagged };\n",
		"any and unknown": "declare const loose: any;\ndeclare const opaque: unknown;\n" +
			"export const copy = { ...loose };\nexport const assigned = Object.assign({}, opaque);\n",
		"a rest that takes the method by name first": "const { next, ...others } = seen;\n" +
			"export const copy = { others, next };\n",
		"Object.assign's target": "export const target = Object.assign(seen, { label: 'seen' });\n",
		"a program's own assign": "const Copier = { assign(target: object, source: object): object {\n" +
			"\treturn source === target ? source : target;\n} };\nexport const copy = Copier.assign({}, seen);\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, NoPrototypeMemberCopy, prototypeCopyCase+source))
		})
	}
}

// TestAStructuredCloneOriginIsPlain: a structured clone keeps only own data properties, so a copy of its result is
// quiet. Lib declares structuredClone in the DOM library, which Adamic's own options leave out.
func TestAStructuredCloneOriginIsPlain(test *testing.T) {
	test.Parallel()
	source := prototypeCopyCase + "export const cloned: Data = structuredClone(data);\n" +
		"export const copy = { ...cloned };\n"
	rule_testing.ExpectClean(test, runAdamicWithDom(test, NoPrototypeMemberCopy, source))
}

// TestAStructuredCloneOriginIsJudgedByItsOwnType: the clone of a Map is a Map, whose copy loses what Map's prototype
// holds, and so is the clone of a program's class that extends Map. A clone is never an instance of the program's own
// class, whose members are lost at the clone and not at its copy.
func TestAStructuredCloneOriginIsJudgedByItsOwnType(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		span   string
	}{
		"a ReadonlyMap": {
			source: "export const sized: ReadonlyMap<string, number> = new Map([['a', 1]]);\n" +
				"export const { size } = { ...structuredClone(sized) };\n",
			span: "...structuredClone(sized)",
		},
		"a Date, through a const": {
			source: "const cloned = structuredClone(new Date());\nexport const copy = { ...cloned };\n",
			span:   "...cloned",
		},
		"a type parameter constrained to a Map": {
			source: "export function copied<Held extends Map<string, number>>(held: Held): object {\n" +
				"\treturn { ...structuredClone(held) };\n}\n",
			span: "...structuredClone(held)",
		},
		// Named by Data alone, this would blame Getter, which no clone is.
		"a union of a ReadonlyMap and a type a class of the program's reaches": {
			source: "declare const either: Data | ReadonlyMap<string, number>;\n" +
				"export const copy = { ...structuredClone(either) };\n",
			span: "...structuredClone(either)",
		},
		"a program's class that extends Map, whose clone is a Map": {
			source: "export class SizedMap extends Map<string, number> {}\n" +
				"export const cloned: Map<string, number> = structuredClone(new SizedMap());\n" +
				"export const copy = { ...cloned };\n",
			span: "...cloned",
		},
		"a literal, annotated with a type a class of the program's reaches": {
			source: "export const cloned: Data = structuredClone({ x: 1 });\nexport const copy = { ...cloned };\n",
		},
		"a value whose interface declares a method of the program's": {
			source: "export const cloned = structuredClone(seen);\nexport const copy = { ...cloned };\n",
		},
		"a literal": {
			source: "export const cloned = structuredClone({ x: 1 });\nexport const copy = { ...cloned };\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := prototypeCopyCase + fixture.source
			result := runAdamicWithDom(test, NoPrototypeMemberCopy, source)
			if fixture.span == "" {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "prototypeMethod")
			expectSpans(test, source, result, fixture.span)
		})
	}
}

// TestTheFingerprintMovesWithEachAccessorClass: the findings cache keys the rule on its fingerprint beside the file's
// import closure, and an accessor class, a site carrying one of its values, or a package's manifest in a file the copy
// never imports is in no closure, so the fingerprint is what walks the copy again when one is added or changed. The
// same program twice holds it, so an unchanged tree replays.
func TestTheFingerprintMovesWithEachAccessorClass(test *testing.T) {
	test.Parallel()
	fingerprintOf := func(files map[string]string) [sha256.Size]byte {
		test.Helper()
		var fingerprint [sha256.Size]byte
		probe := NoPrototypeMemberCopy
		probe.Run = func(ruleContext rule.Context, given rule.Given[rule.NoOptions]) rule.Listeners {
			fingerprint = NoPrototypeMemberCopy.ProgramFingerprint(ruleContext.Program, given)
			return nil
		}
		runAdamicIn(test, probe, files, "Case.ts")
		if fingerprint == ([sha256.Size]byte{}) {
			test.Fatal("the probe never ran, so no fingerprint was read")
		}
		return fingerprint
	}
	copying := "export interface Data {\n\tx: number;\n}\ndeclare const data: Data;\nexport const copy = { ...data };\n"
	alone := fingerprintOf(map[string]string{"Case.ts": copying})
	if again := fingerprintOf(map[string]string{"Case.ts": copying}); again != alone {
		test.Error("the same program twice moved the fingerprint, so an unchanged tree never replays")
	}
	added := fingerprintOf(map[string]string{
		"Case.ts":   copying,
		"Getter.ts": "export class Getter {\n\tget x(): number {\n\t\treturn 7;\n\t}\n}\n",
	})
	if added == alone {
		test.Error("an accessor class added in a file the copy never imports held the fingerprint, so the quiet " +
			"copy would replay")
	}
	inherited := fingerprintOf(map[string]string{
		"Case.ts":   copying,
		"Getter.ts": "export class Getter {\n\tget x(): number {\n\t\treturn 7;\n\t}\n}\n",
		"Child.ts":  "import { Getter } from './Getter.ts';\nexport class Child extends Getter {}\n",
	})
	if inherited == added {
		test.Error("a class inheriting an accessor, added in another file, held the fingerprint")
	}
	carried := fingerprintOf(map[string]string{
		"Case.ts":   copying,
		"Getter.ts": "export class Getter {\n\tget x(): number {\n\t\treturn 7;\n\t}\n}\n",
		"Site.ts": "import { Getter } from './Getter.ts';\nimport type { Data } from './Case.ts';\n" +
			"export const carried: Data = new Getter();\n",
	})
	if carried == added {
		test.Error("a site carrying a Getter to Data, added in a file the copy never imports, held the fingerprint")
	}
	held := "import type { Lazy } from 'lazy-lib';\nexport type Held = Lazy;\n"
	manifest := map[string]string{
		"Case.ts":                            copying + held,
		"node_modules/lazy-lib/package.json": `{ "name": "lazy-lib", "types": "index.d.ts" }`,
		"node_modules/lazy-lib/index.d.ts":   "export declare class Lazy {\n\tget x(): number;\n}\n",
	}
	before := fingerprintOf(manifest)
	manifest["node_modules/lazy-lib/package.json"] = `{ "name": "lazy-lib", "types": "index.d.ts", ` +
		`"dependencies": { "other": "1.0.0" } }`
	if fingerprintOf(manifest) == before {
		test.Error("a package's manifest naming a new dependency held the fingerprint")
	}
}

// TestAdamicsProgramsCopyNoPrototypeMember: Adamic's own programs, which it must compile, copy no value whose type
// claims a member a prototype could supply.
func TestAdamicsProgramsCopyNoPrototypeMember(test *testing.T) {
	test.Parallel()
	expectProgramsClean(test, NoPrototypeMemberCopy)
}
