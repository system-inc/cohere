package adamic

import "testing"

// unknownCase is styleCase with a check that narrows an `unknown` to a Style and copies it.
const unknownCase = styleCase + `function isStyle(value: unknown): value is Style {
	return typeof value === 'object';
}
export function read(value: unknown): object {
	if(isStyle(value)) {
		return { ...value };
	}
	return {};
}
`

// packUnknown is an installed package with a Carrier of `content`, which it makes, and functions that take anything.
var packUnknown = map[string]string{
	"node_modules/pack/package.json": `{ "name": "pack", "types": "index.d.ts" }`,
	"node_modules/pack/index.d.ts": "export declare class Carrier {\n\tget content(): string;\n}\n" +
		"export declare function made(): Carrier;\nexport declare function show(value: unknown): void;\n" +
		"export declare function log(...values: any[]): void;\n" +
		"export declare function watched(options: { context: unknown }): void;\n",
}

// TestAClassReachesANarrowedTypeOnlyWhereItIsCarriedIn: a type narrowed from `unknown`, `object` or `{}` admits a class
// only when the program carries one of its values into such a type, by any site that carries a value anywhere
// (#wkgtm6e).
func TestAClassReachesANarrowedTypeOnlyWhereItIsCarriedIn(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		source string
		class  string
	}{
		"passed to the check's function": {source: "read(new Lazy());\n", class: "Lazy"},
		"held as unknown first":          {source: "const held: unknown = new Lazy();\nread(held);\n", class: "Lazy"},
		"a subclass": {
			source: "export class Lazier extends Lazy {}\nread(new Lazier());\n", class: "Lazy",
		},
		"seen through an interface first": {
			source: "const styled: Painted = new Lazy();\nread(styled);\n", class: "Lazy",
		},
		"in an array of unknown": {
			source: "const held: unknown[] = [new Lazy()];\nfor(const each of held) {\n\tread(each);\n}\n",
			class:  "Lazy",
		},
		"an array of it": {source: "const held: Lazy[] = [new Lazy()];\nread(held);\n", class: "Lazy"},
		"pushed to an array of unknown": {
			source: "const held: unknown[] = [];\nheld.push(new Lazy());\n", class: "Lazy",
		},
		"set in a map of unknown": {
			source: "const held = new Map<string, unknown>();\nheld.set('a', new Lazy());\n", class: "Lazy",
		},
		"a field of a record of unknown": {
			source: "export const held: Record<string, unknown> = { a: new Lazy() };\n", class: "Lazy",
		},
		"a computed field of a record of unknown": {
			source: "declare const key: string;\nexport const held: Record<string, unknown> = { [key]: new Lazy() };\n",
			class:  "Lazy",
		},
		"written to a key of a record of unknown": {
			source: "const held: Record<string, unknown> = {};\nheld['a'] = new Lazy();\n", class: "Lazy",
		},
		"cast to unknown": {source: "const held = new Lazy() as unknown;\nread(held);\n", class: "Lazy"},
		"held as an object, then passed on": {
			source: "const held: object = new Lazy();\nread(held);\n", class: "Lazy",
		},
		"held as {}, then passed on": {source: "const held: {} = new Lazy();\nread(held);\n", class: "Lazy"},
		"in an any of the project's, then passed on": {
			source: "const held: any = new Lazy();\nread(held);\n", class: "Lazy",
		},
		"through a generic function that passes it on": {
			source: "function passed<Value>(value: Value): object {\n\treturn read(value);\n}\npassed(new Lazy());\n",
			class:  "Lazy",
		},
		"through a generic class that passes it on": {
			source: "export class Holder<Value extends object> {\n\treadonly #value: Value;\n" +
				"\tconstructor(value: Value) {\n\t\tthis.#value = value;\n\t}\n\tcopied(): object {\n" +
				"\t\treturn read(this.#value);\n\t}\n}\nexport const holder = new Holder(new Lazy());\n",
			class: "Lazy",
		},
		// The one name every `unknown` has is wider than the program is. The class goes into one, and the Style comes
		// out of another.
		"into another function's unknown": {
			source: "function logged(value: unknown): boolean {\n\treturn value === undefined;\n}\n" +
				"logged(new Lazy());\n",
			class: "Lazy",
		},
		"nobody carries it": {source: "export const lazy = new Lazy();\nread({ content: 'plain' });\n"},
		"passed to the default library's own unknown, object, {} and any": {
			source: "Object.keys(new Lazy());\nJSON.stringify(new Lazy());\nReflect.ownKeys(new Lazy());\n" +
				"String(new Lazy());\nObject.assign(new Lazy(), {});\nread(1);\n",
		},
		"passed to a generic function that keeps it": {
			source: "function kept<Value>(value: Value): Value {\n\treturn value;\n}\nkept(new Lazy());\n",
		},
		"cast twice":                          {source: "export const held = new Lazy() as unknown as Painted;\n"},
		"thrown, and never caught as a Style": {source: "export function fail(): never {\n\tthrow new Lazy();\n}\n"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectCarried(test, map[string]string{"Case.ts": unknownCase + row.source}, row.class)
		})
	}
}

// TestAnAnyIsReadAsNoTypeWithoutACheck: a class held in an `any` reaches no type another `any` is read as, since every
// `any` would then be one, `JSON.parse`'s among them.
func TestAnAnyIsReadAsNoTypeWithoutACheck(test *testing.T) {
	test.Parallel()
	expectCarried(test, map[string]string{"Case.ts": styleCase + "export const held: any = new Lazy();\n" +
		"export const styled: Style = JSON.parse('{}');\nexport const copy = { ...styled };\n"}, "")
}

// TestAnObjectAndAnEmptyTypeAreNarrowedAlike: a check that takes an `object` or a `{}` admits a class carried into one,
// and none that is only carried into an `unknown`.
func TestAnObjectAndAnEmptyTypeAreNarrowedAlike(test *testing.T) {
	test.Parallel()
	for _, declared := range []string{"object", "{}"} {
		read := styleCase + "declare function isStyle(value: " + declared + "): value is Style;\n" +
			"export function read(value: " + declared + "): object {\n\tif(isStyle(value)) {\n" +
			"\t\treturn { ...value };\n\t}\n\treturn {};\n}\n"
		for name, row := range map[string]struct {
			source string
			class  string
		}{
			"carried in":           {source: "read(new Lazy());\n", class: "Lazy"},
			"carried in elsewhere": {source: "export const held: unknown = new Lazy();\n"},
			"never carried":        {source: "read({ content: 'plain' });\n"},
		} {
			test.Run(declared+", "+name, func(test *testing.T) {
				test.Parallel()
				expectCarried(test, map[string]string{"Case.ts": read + row.source}, row.class)
			})
		}
	}
}

// TestWhatIsThrownReachesOnlyACatch: a class thrown reaches a type narrowed from a catch clause's variable, and one
// carried into some other `unknown` doesn't.
func TestWhatIsThrownReachesOnlyACatch(test *testing.T) {
	test.Parallel()
	heading := styleCase +
		"function isStyle(value: unknown): value is Style {\n\treturn typeof value === 'object';\n}\n"
	caught := "export function attempt(): object {\n\ttry {\n\t\tthrow new Lazy();\n\t}\n\tcatch(error) {\n"
	for name, row := range map[string]struct {
		source string
		class  string
	}{
		"narrowed where it is caught": {
			source: caught + "\t\treturn isStyle(error) ? {} : copied(error);\n\t}\n}\n" +
				"function copied(error: unknown): object {\n\tif(isStyle(error)) {\n\t\treturn { ...error };\n\t}\n" +
				"\treturn {};\n}\n",
			class: "Lazy",
		},
		"copied where it is caught": {
			source: caught + "\t\tif(isStyle(error)) {\n\t\t\treturn { ...error };\n\t\t}\n\t\treturn {};\n\t}\n}\n",
			class:  "Lazy",
		},
		"held in a const first": {
			source: caught + "\t\tconst reason = error;\n\t\tif(isStyle(reason)) {\n\t\t\treturn { ...reason };\n" +
				"\t\t}\n\t\treturn {};\n\t}\n}\n",
			class: "Lazy",
		},
		"another function's catch": {
			source: "export function fail(): never {\n\tthrow new Lazy();\n}\nexport function attempt(): object {\n" +
				"\ttry {\n\t\tfail();\n\t}\n\tcatch(error) {\n\t\tif(isStyle(error)) {\n\t\t\treturn { ...error };\n" +
				"\t\t}\n\t}\n\treturn {};\n}\n",
			class: "Lazy",
		},
		"carried into another unknown and not thrown": {
			source: "export const held: unknown = new Lazy();\nexport function attempt(): object {\n\ttry {\n" +
				"\t\tthrow new Error('failed');\n\t}\n\tcatch(error) {\n\t\tif(isStyle(error)) {\n" +
				"\t\t\treturn { ...error };\n\t\t}\n\t\treturn {};\n\t}\n}\n",
		},
		"caught and only shown by the library": {
			source: caught + "\t\treturn [String(error)];\n\t}\n}\nexport function read(value: unknown): object {\n" +
				"\tif(isStyle(value)) {\n\t\treturn { ...value };\n\t}\n\treturn {};\n}\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectCarried(test, map[string]string{"Case.ts": heading + row.source}, row.class)
		})
	}
}

// TestAPackagesClassReachesANarrowedTypeOnlyWhereTheProgramTakesIt: an installed package's class is let into no
// `unknown` by being installed, and none by what the program passes the package.
func TestAPackagesClassReachesANarrowedTypeOnlyWhereTheProgramTakesIt(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		source string
		class  string
	}{
		"made by the package and passed on": {
			source: "import { made } from 'pack';\nread(made());\n", class: "Carrier",
		},
		"only installed": {source: "import type { Carrier } from 'pack';\nexport type Kept = Carrier;\n"},
		"a class of the program's, passed to the package's own unknown and any": {
			source: "import { log, show, watched } from 'pack';\nconst lazy = new Lazy();\nshow(lazy);\nlog(lazy);\n" +
				"watched({ context: lazy });\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := withFiles(packUnknown, map[string]string{"Case.ts": unknownCase + row.source})
			expectCarried(test, files, row.class)
		})
	}
}
