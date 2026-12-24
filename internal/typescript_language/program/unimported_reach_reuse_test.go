package program_test

import (
	"context"
	"crypto/sha256"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// reachRow is one way a type reaches consumer.ts from a file it doesn't import. `TYPE` in edited's text is the type,
// and every other file stays as it is when it changes.
type reachRow struct {
	files  map[string]string
	edited string

	// words are what `TYPE` turns between, "number" and "string" when empty.
	words [2]string

	// typesOnly is set for a row whose edit changes a type error and no finding of the lint rule's.
	typesOnly bool
}

// turns are a row's edits, each both ways: a stale replay hides a new finding one way and keeps a dead one the other.
func (row reachRow) turns() [][2]string {
	words := row.words
	if words[0] == "" {
		words = [2]string{"number", "string"}
	}
	return [][2]string{words, {words[1], words[0]}}
}

// kindByGlobal and kindByImport end each row's chain: `value` is of the type the row edits, negated for the lint rule
// and returned as a number for the type check.
const (
	kindByGlobal = "export function use(value: GlobalKind): number {\n  void -value;\n  return value;\n}\n"
	kindByImport = "import type { Kind } from \"FROM\";\n" +
		"export function use(value: Kind): number {\n  void -value;\n  return value;\n}\n"
	boxConsumer = "import type { Box } from \"./lib\";\n" +
		"export function use(box: Box): number {\n  void -box.value;\n  return box.value;\n}\n"
)

// nodeConfiguration is minimalConfiguration under Node's module rules, where a file's format decides what it may do.
const nodeConfiguration = `{"compilerOptions": {"target": "ES2022", "module": "node16", "moduleResolution": "node16",
	"strict": true, "noEmit": true}, "include": ["./*.ts"]}`

// keysModule exports the edited type, for the rows whose chain starts at a project file nothing else touches.
const keysModule = "export type Kind = TYPE;\n"

// reachRows are the ways, by name.
func reachRows() map[string]reachRow {
	consumerOf := func(specifier string) string { return strings.ReplaceAll(kindByImport, "FROM", specifier) }
	augmentation := func(declaration string) string {
		return "import type { Kind } from \"./keys\";\n" + declaration +
			"\n  interface Box {\n    value: Kind;\n  }\n}\n"
	}
	globalNaming := func(statements string, kind string) reachRow {
		return reachRow{edited: "keys.ts", files: map[string]string{
			"keys.ts":     keysModule + "export declare const key: Kind | undefined;\n",
			"global.ts":   statements + "declare global {\n  type GlobalKind = " + kind + ";\n}\n",
			"consumer.ts": kindByGlobal,
		}}
	}
	// handedOn has consumer.ts import Box from core.ts, and augment.ts add to it through lib.ts, under the name lib.ts
	// gives it. A declaration of a member of a namespace is written inside it.
	handedOn := func(lib string, name string) reachRow {
		declaration := "  interface Box { value: Kind }\n"
		if within, _, isNested := strings.Cut(name, "."); isNested {
			declaration = "  namespace " + within + " {\n    interface Box { value: Kind }\n  }\n"
		}
		return reachRow{edited: "keys.ts", files: map[string]string{
			"keys.ts": keysModule,
			"core.ts": "export interface Box {\n  kind: string;\n}\n",
			"lib.ts":  lib,
			"augment.ts": "import type { Kind } from \"./keys\";\ndeclare module \"./lib\" {\n" +
				declaration + "}\n",
			"consumer.ts": strings.ReplaceAll(boxConsumer, "./lib", "./core"),
		}}
	}
	// twice has augment.ts add to two modules, each a file of files or one it declares, for a consumer.ts of files.
	twice := func(first string, second string, files map[string]string) reachRow {
		row := reachRow{edited: "keys.ts", files: map[string]string{
			"keys.ts": keysModule,
			"lib.ts":  "export interface Box {\n  kind: string;\n}\n",
			"augment.ts": "import type { Kind } from \"./keys\";\n" +
				"declare module \"" + first + "\" {\n  interface Box { value: Kind }\n}\n" +
				"declare module \"" + second + "\" {\n  interface Box { value: Kind }\n}\n",
		}}
		maps.Copy(row.files, files)
		return row
	}
	// wildcardIn has wildcard.ts declare every .svg inside a block, for a consumer.ts that imports one.
	wildcardIn := func(opening string, closing string) reachRow {
		return reachRow{edited: "wildcard.ts", files: map[string]string{
			"wildcard.ts": opening + "  declare module \"*.svg\" {\n    const picture: TYPE;\n" +
				"    export default picture;\n  }\n" + closing,
			"consumer.ts": "import picture from \"./picture.svg\";\n" +
				"export function use(): number {\n  void -picture;\n  return picture;\n}\n",
		}}
	}
	// wildcardInside has wildcard.ts add to a module nobody else looks at, and declare every .svg inside that. The
	// picture has a name, since a module with a default is one that may hand on another's.
	wildcardInside := func(opening string, closing string) reachRow {
		return reachRow{edited: "keys.ts", files: map[string]string{
			"keys.ts": keysModule,
			"lib.ts":  "export interface Box {\n  kind: string;\n}\n",
			"wildcard.ts": "import type { Kind } from \"./keys\";\ndeclare module \"./lib\" {\n" + opening +
				"  module \"*.svg\" {\n    export const picture: Kind;\n  }\n" + closing + "}\n",
			"consumer.ts": "import { picture } from \"./picture.svg\";\n" +
				"export function use(): number {\n  void -picture;\n  return picture;\n}\n",
		}}
	}
	spelledGlobal := func(declaration string) reachRow {
		return reachRow{edited: "global.ts", files: map[string]string{
			"global.ts":   "export {};\n" + declaration + "\n  type GlobalKind = TYPE;\n}\n",
			"consumer.ts": kindByGlobal,
		}}
	}
	spelledModule := func(declaration string) reachRow {
		return reachRow{edited: "augment.ts", files: map[string]string{
			"lib.ts":      "export interface Box {\n  kind: string;\n}\n",
			"augment.ts":  "export {};\n" + declaration + "\n  interface Box {\n    value: TYPE;\n  }\n}\n",
			"consumer.ts": boxConsumer,
		}}
	}
	// Both declarations stay in the program whichever one the package names, so only where an import resolves moves.
	packageNaming := func(files map[string]string) reachRow {
		for name, contents := range map[string]string{
			"keep.ts":                       "import type {} from \"pkg/number\";\nimport type {} from \"pkg/string\";\n",
			"node_modules/pkg/package.json": "{\"name\": \"pkg\", \"types\": \"TYPE.d.ts\"}\n",
			"node_modules/pkg/number.d.ts":  "export type Kind = number;\n",
			"node_modules/pkg/string.d.ts":  "export type Kind = string;\n",
		} {
			files[name] = contents
		}
		return reachRow{edited: "node_modules/pkg/package.json", files: files}
	}

	formats := [2]string{"module", "commonjs"}

	// Two files declare one name, and loader.ts loads the one `TYPE` names first.
	loadedInOrder := func(first string, second string, consumer string) reachRow {
		return reachRow{edited: "loader.ts", words: [2]string{"one", "two"}, files: map[string]string{
			"loader.ts":      "import \"./types/TYPE\";\nimport \"./types/one\";\nimport \"./types/two\";\n",
			"types/one.d.ts": first,
			"types/two.d.ts": second,
			"consumer.ts":    consumer,
		}}
	}
	pickerOf := func(result string) string { return "interface Picker {\n  pick(value: number): " + result + ";\n}\n" }
	augmentedPickerOf := func(result string) string {
		return "export {};\ndeclare global {\n  " + pickerOf(result) + "}\n"
	}
	namespaceOf := func(kind string) string {
		return "export type Kind = " + kind + ";\nexport as namespace Shared;\n"
	}
	textFirst := func(name string) string {
		return "declare const " + name + ": { (input: string): number; (input: unknown): string };\n"
	}
	textLast := func(name string) string {
		return "declare const " + name + ": { (input: unknown): string; (input: string): number };\n"
	}
	const unionConsumer = "export function use(flag: boolean): number {\n  const chosen = flag ? mike : zulu;\n" +
		"  void -chosen(\"one\");\n  return chosen(\"one\");\n}\n"
	const pickerConsumer = "export function use(picker: Picker): number {\n  void -picker.pick(1);\n" +
		"  return picker.pick(1);\n}\n"

	return map[string]reachRow{
		// No text and no resolution moves, only a module format, which a package.json's `type` decides (#b10vhyg).
		"a file's own module format": {
			edited: "package.json", words: formats, typesOnly: true, files: map[string]string{
				"tsconfig.json": nodeConfiguration,
				"package.json":  "{\"type\": \"TYPE\"}\n",
				"consumer.ts":   "export const awaited = await Promise.resolve(1);\n",
			}},
		"an imported file's module format": {
			edited: "inner/package.json", words: formats, typesOnly: true, files: map[string]string{
				"tsconfig.json":      nodeConfiguration,
				"package.json":       "{\"type\": \"commonjs\"}\n",
				"inner/package.json": "{\"type\": \"TYPE\"}\n",
				"inner/keys.ts":      "export const key = 1;\n",
				"consumer.ts":        "import { key } from \"./inner/keys.js\";\nexport const used = key;\n",
			}},
		"an installed package's module format": {
			edited: "node_modules/pkg/package.json", words: formats, files: map[string]string{
				"tsconfig.json": nodeConfiguration,
				"package.json":  "{\"type\": \"module\"}\n",
				"node_modules/pkg/package.json": "{\"name\": \"pkg\", \"version\": \"1.0.0\", " +
					"\"type\": \"TYPE\", \"main\": \"index.js\", \"types\": \"index.d.ts\"}\n",
				"node_modules/pkg/index.d.ts": "declare const value: number;\nexport default value;\n",
				"consumer.ts": "import value from \"pkg\";\n" +
					"export function use(): number {\n  void -value;\n  return value;\n}\n",
			}},

		// The order files load in is the order what they declare merges in, which picks the overload tried first.
		"the load order of two scripts": loadedInOrder(pickerOf("number"), pickerOf("string"), pickerConsumer),
		"the load order of two augmentations": loadedInOrder(
			augmentedPickerOf("number"), augmentedPickerOf("string"), pickerConsumer,
		),
		"the load order of two global namespaces": loadedInOrder(namespaceOf("number"), namespaceOf("string"),
			strings.ReplaceAll(kindByGlobal, "GlobalKind", "Shared.Kind")),

		// A union's unnamed types stand in the order of the files that declare them, which picks the overload here, and
		// a_first.ts, which later.ts never reaches, moves it by importing one (#9t3vd5s).
		"the load order of two modules in a union": {
			edited: "a_first.ts", words: [2]string{"mike", "zulu"}, files: map[string]string{
				"a_first.ts": "import \"./TYPE\";\n",
				"mike.ts":    "export " + textFirst("mike"),
				"zulu.ts":    "export " + textLast("zulu"),
				"later.ts":   "import { mike } from \"./mike\";\nimport { zulu } from \"./zulu\";\n" + unionConsumer,
			}},
		"the load order of a module and a global in a union": {
			edited: "a_first.ts", words: [2]string{"mike", "other"}, files: map[string]string{
				"a_first.ts":    "import \"./TYPE\";\n",
				"b_global.d.ts": textLast("zulu"),
				"mike.ts":       "export " + textFirst("mike"),
				"other.ts":      "export const other = 1;\n",
				"later.ts":      "import { mike } from \"./mike\";\n" + unionConsumer,
			}},

		// One file, reached through a pattern that holds its `.ts` and through one that leaves it to the import.
		"the pattern an import resolved through": {
			edited: "package.json", words: [2]string{".ts", ""}, typesOnly: true, files: map[string]string{
				"tsconfig.json": nodeConfiguration,
				"package.json":  "{\"type\": \"module\", \"imports\": {\"#inner/*TYPE\": \"./inner/*TYPE\"}}\n",
				"inner/keys.ts": "export const key = 1;\n",
				"consumer.ts":   "import { key } from \"#inner/keys.ts\";\nexport const used = key;\n",
			}},

		// A file that reaches everyone, and what it imports (#jxw8act).
		"a global's type is imported": {edited: "keys.ts", files: map[string]string{
			"keys.ts":     keysModule,
			"global.ts":   "import type { Kind } from \"./keys\";\ndeclare global {\n  type GlobalKind = Kind;\n}\n",
			"consumer.ts": kindByGlobal,
		}},
		"a global's type is imported through a re-export": {edited: "keys.ts", files: map[string]string{
			"keys.ts":     keysModule,
			"barrel.ts":   "export type * from \"./keys\";\n",
			"global.ts":   "import type { Kind } from \"./barrel\";\ndeclare global {\n  type GlobalKind = Kind;\n}\n",
			"consumer.ts": kindByGlobal,
		}},
		"a module augmentation's type is imported": {edited: "keys.ts", files: map[string]string{
			"keys.ts":     keysModule,
			"lib.ts":      "export interface Box {\n  kind: string;\n}\n",
			"augment.ts":  augmentation("declare module \"./lib\" {"),
			"consumer.ts": boxConsumer,
		}},
		"a declaration file's global is of an imported type": {edited: "keys.ts", files: map[string]string{
			"keys.ts":      keysModule,
			"globals.d.ts": "import type { Kind } from \"./keys\";\ndeclare global {\n  type GlobalKind = Kind;\n}\n",
			"consumer.ts":  kindByGlobal,
		}},
		"an ambient module's type is imported": {edited: "keys.ts", files: map[string]string{
			"keys.ts":      keysModule,
			"virtual.d.ts": "declare module \"virtual\" {\n  export type Kind = import(\"./keys\").Kind;\n}\n",
			"consumer.ts":  consumerOf("virtual"),
		}},
		"a script's type is an import type": {edited: "keys.ts", files: map[string]string{
			"keys.ts":     keysModule,
			"script.ts":   "type GlobalKind = import(\"./keys\").Kind;\n",
			"consumer.ts": kindByGlobal,
		}},
		"a referenced declaration file imports the type": {edited: "keys.ts", files: map[string]string{
			"keys.ts":   keysModule,
			"loader.ts": "/// <reference types=\"extra\" />\nexport {};\n",
			"node_modules/@types/extra/index.d.ts": "import type { Kind } from \"../../../keys\";\n" +
				"declare global {\n  type GlobalKind = Kind;\n}\n",
			"consumer.ts": kindByGlobal,
		}},

		// The ways a global declaration comes to an import without writing the import's own name, by types and by
		// values. A key that took only the imports a global names would miss most of them (#whk2bgh).
		"a global names its import through the file's own types": globalNaming(
			"import type { Kind } from \"./keys\";\ntype Inner = { held: Kind };\n"+
				"type Outer = Inner[\"held\"];\n", "Outer"),
		"a global names a renamed import":   globalNaming("import type { Kind as Named } from \"./keys\";\n", "Named"),
		"a global names a namespace import": globalNaming("import type * as keys from \"./keys\";\n", "keys.Kind"),
		"a global names an import through an alias": globalNaming(
			"import * as keys from \"./keys\";\nimport Alias = keys.Kind;\n", "Alias"),
		"a global writes an import type": globalNaming("export {};\n", "import(\"./keys\").Kind"),
		"a global writes the type of a whole module": globalNaming("export {};\n",
			"NonNullable<(typeof import(\"./keys\"))[\"key\"]>"),
		"a global names a type of its file's namespace": globalNaming("import type { Kind } from \"./keys\";\n"+
			"namespace Local {\n  export type Held = Kind;\n}\n", "Local.Held"),
		"a global names a class that holds an imported type": globalNaming("import { key } from \"./keys\";\n"+
			"class Local {\n  held = key!;\n}\n", "Local[\"held\"]"),
		"a global names a value whose type a call before it decides": {
			edited: "keys.ts", words: [2]string{"never", "void"}, files: map[string]string{
				"keys.ts": "export declare function stop(): TYPE;\n",
				"global.ts": "import { stop } from \"./keys\";\ndeclare const size: number | string;\n" +
					"if (typeof size === \"string\") {\n  stop();\n}\nconst held = size;\n" +
					"declare global {\n  type GlobalKind = typeof held;\n}\n",
				"consumer.ts": kindByGlobal,
			}},
		"a global names one of two spellings of an import": globalNaming(
			"import type { Kind } from \"./keys\";\nimport \"././keys\";\n", "Kind"),
		"a global class extends a value of its file": {edited: "keys.ts", files: map[string]string{
			"keys.ts": "export declare const Made: new () => { held: TYPE };\n",
			"global.ts": "import { Made } from \"./keys\";\nconst Base = Made;\n" +
				"declare global {\n  class GlobalClass extends Base {}\n}\n",
			"consumer.ts": "export function use(value: GlobalClass): number {\n  void -value.held;\n" +
				"  return value.held;\n}\n",
		}},
		"a global constant starts as a value of its file": {edited: "keys.ts", files: map[string]string{
			"keys.ts": "export declare const made: TYPE;\n",
			"global.ts": "import { made } from \"./keys\";\nconst local = made;\n" +
				"declare global {\n  const globalHeld = local;\n}\n",
			"consumer.ts": "export function use(): number {\n  void -globalHeld;\n  return globalHeld;\n}\n",
		}},
		"a global names a value of an imported type": globalNaming(
			"import type { Kind } from \"./keys\";\n"+
				"const { held } = { held: null as unknown as Kind };\n", "typeof held"),
		"a global names what a statement assigns to": globalNaming("import type { Kind } from \"./keys\";\n"+
			"function local(): void {}\nlocal.held = null as unknown as Kind;\n", "typeof local.held"),
		"a declaration file's global namespace hands on an import": {edited: "keys.ts", files: map[string]string{
			"keys.ts":     keysModule,
			"shared.d.ts": "export type { Kind } from \"./keys\";\nexport as namespace Shared;\n",
			"consumer.ts": strings.ReplaceAll(kindByGlobal, "GlobalKind", "Shared.Kind"),
		}},
		"a global names its own file, which hands on every export of another": globalNaming(
			"export * from \"./keys\";\n", "import(\"./global\").Kind"),

		"a wildcard's module declared in a function":  wildcardIn("export function held(): void {\n", "}\n"),
		"a wildcard's module declared in a namespace": wildcardIn("export namespace Held {\n", "}\n"),
		"a wildcard's module declared in a block":     wildcardIn("export {};\n{\n", "}\n"),
		"a wildcard's module declared in a function, with a comment in its words": func() reachRow {
			row := wildcardIn("export function held(): void {\n", "}\n")
			row.files["wildcard.ts"] = strings.Replace(
				row.files["wildcard.ts"], "declare module", "declare /* */ module", 1)
			return row
		}(),
		"a wildcard's module names an import, inside an augmentation": wildcardInside("", ""),
		"a wildcard's module names an import, in a namespace inside an augmentation": wildcardInside(
			"  namespace Held {\n", "  }\n"),
		"a wildcard's module names an import, beside an augmentation": func() reachRow {
			row := wildcardIn("import type { Kind } from \"./keys\";\ndeclare module \"./lib\" {\n"+
				"  interface Box { size: number }\n}\nexport function held(): void {\n", "}\n")
			row.files["wildcard.ts"] = strings.Replace(row.files["wildcard.ts"], "picture: TYPE", "picture: Kind", 1)
			row.files["lib.ts"] = "export interface Box {\n  kind: string;\n}\n"
			row.files["keys.ts"], row.edited = keysModule, "keys.ts"
			return row
		}(),

		// What an augmentation declares is seen through the module it adds to, and wherever a type that module hands on
		// is declared, since it lands there. A module that hands one on leaves the file in every key
		// (program_facts.AugmentedModules).
		"an augmentation names an import of the module it augments": {edited: "keys.ts", files: map[string]string{
			"keys.ts": keysModule,
			"core.ts": "export interface Box {\n  kind: string;\n}\n",
			"lib.ts": "import type { Kind } from \"./keys\";\nexport * from \"./core\";\n" +
				"export type Held = Kind;\n",
			"augment.ts":  "import \"./lib\";\ndeclare module \"./lib\" {\n  interface Box { value: Held }\n}\n",
			"consumer.ts": strings.ReplaceAll(boxConsumer, "./lib", "./core"),
		}},
		"an augmentation lands on a type handed on by name":     handedOn("export { Box } from \"./core\";\n", "Box"),
		"an augmentation lands on a type handed on with others": handedOn("export * from \"./core\";\n", "Box"),
		"an augmentation lands on a type imported and exported": handedOn(
			"import type { Box } from \"./core\";\nexport type { Box };\n", "Box"),
		"an augmentation lands on a type a namespace hands on": handedOn("import * as core from \"./core\";\n"+
			"export namespace Held {\n  export import Box = core.Box;\n}\n", "Held.Box"),
		"an augmentation lands on a type handed on twice": func() reachRow {
			row := handedOn("export * from \"./between\";\n", "Box")
			row.files["between.ts"] = "export * from \"./core\";\n"
			return row
		}(),
		"an augmentation lands on a type of an ambient module": func() reachRow {
			row := handedOn("export * from \"virtual\";\n", "Box")
			row.files["virtual.d.ts"] = "declare module \"virtual\" {\n  export interface Box { kind: string }\n}\n"
			row.files["consumer.ts"] = strings.ReplaceAll(boxConsumer, "./lib", "virtual")
			return row
		}(),
		"an augmentation lands on a type of a global namespace": func() reachRow {
			row := handedOn("export import Box = Shared.Box;\n", "Box")
			row.files["shared.ts"] = "namespace Shared {\n  export interface Box { kind: string }\n}\n"
			row.files["consumer.ts"] = "export function use(box: Shared.Box): number {\n  void -box.value;\n" +
				"  return box.value;\n}\n"
			return row
		}(),
		"an augmentation lands on a type another one hands on": func() reachRow {
			row := handedOn("export {};\n", "Box")
			row.files["a_first.ts"] = "import * as core from \"./core\";\ndeclare module \"./lib\" {\n" +
				"  export import Box = core.Box;\n}\n"
			return row
		}(),
		"an augmentation lands on what a CommonJS module is": {edited: "keys.cts", files: map[string]string{
			"tsconfig.json": strings.Replace(nodeConfiguration, "\"./*.ts\"", "\"./*.ts\", \"./*.cts\"", 1),
			"keys.cts":      keysModule,
			"core.cts":      "namespace core {\n  export interface Box { kind: string }\n}\nexport = core;\n",
			"lib.cts":       "import core = require(\"./core.cjs\");\nexport = core;\n",
			"augment.cts": "import type { Kind } from \"./keys.cjs\";\n" +
				"declare module \"./lib.cjs\" {\n  interface Box { value: Kind }\n}\n",
			"consumer.cts": "import core = require(\"./core.cjs\");\n" +
				"export function use(box: core.Box): number {\n  void -box.value;\n  return box.value;\n}\n",
		}},
		"an augmentation lands on what a CommonJS module exports whole": {edited: "keys.cts", files: map[string]string{
			"tsconfig.json": strings.Replace(nodeConfiguration, "\"./*.ts\"", "\"./*.ts\", \"./*.cts\"", 1),
			"keys.cts":      keysModule,
			"core.cts":      "export interface Box { kind: string }\n",
			"lib.cts":       "import * as core from \"./core.cjs\";\nexport = core;\n",
			"augment.cts": "import type { Kind } from \"./keys.cjs\";\n" +
				"declare module \"./lib.cjs\" {\n  interface Box { value: Kind }\n}\n",
			"consumer.cts": strings.ReplaceAll(boxConsumer, "./lib", "./core.cjs"),
		}},
		"an augmentation lands on a module a declaration file names as a project file": func() reachRow {
			row := handedOn("export interface Box { kind: string }\n", "Box")
			row.files["augment.ts"] = strings.ReplaceAll(row.files["augment.ts"], "./lib", "app/lib")
			row.files["types.d.ts"] = "declare module \"virtual\" {\n  export interface Box { kind: string }\n}\n" +
				"declare module \"app/lib\" {\n  export * from \"virtual\";\n}\n"
			row.files["consumer.ts"] = strings.ReplaceAll(boxConsumer, "./lib", "virtual")
			row.files["tsconfig.json"] = strings.Replace(minimalConfiguration, "\"strict\"",
				"\"paths\": {\"app/*\": [\"./*.ts\"]}, \"strict\"", 1)
			return row
		}(),
		"an augmentation of two modules is seen through the first": twice("./lib", "./other", map[string]string{
			"other.ts": "export interface Box {\n  kind: string;\n}\n", "consumer.ts": boxConsumer,
		}),
		"an augmentation of two modules is seen through the second": twice("./lib", "./other", map[string]string{
			"other.ts":    "export interface Box {\n  kind: string;\n}\n",
			"consumer.ts": strings.ReplaceAll(boxConsumer, "./lib", "./other"),
		}),
		"an augmentation of two modules lands on what the second hands on": twice("./lib", "./other", map[string]string{
			"core.ts":     "export interface Box {\n  kind: string;\n}\n",
			"other.ts":    "export * from \"./core\";\n",
			"consumer.ts": strings.ReplaceAll(boxConsumer, "./lib", "./core"),
		}),
		"an augmentation of a module and of an ambient one": twice("./lib", "virtual", map[string]string{
			"types.d.ts":  "declare module \"virtual\" {\n  export interface Box { kind: string }\n}\n",
			"consumer.ts": strings.ReplaceAll(boxConsumer, "./lib", "virtual"),
		}),
		"two augmentations of one module": func() reachRow {
			row := handedOn("export interface Box { kind: string }\n", "Box")
			row.files["later.ts"] = "export {};\ndeclare module \"./lib\" {\n  interface Box { size: number }\n}\n"
			row.files["consumer.ts"] = boxConsumer
			return row
		}(),
		"an augmentation of a module that imports the type itself": func() reachRow {
			row := handedOn("import type { Kind } from \"./keys\";\nexport interface Box { value: Kind }\n", "Box")
			row.files["augment.ts"] = "export {};\ndeclare module \"./lib\" {\n  interface Box { size: number }\n}\n"
			row.files["consumer.ts"] = boxConsumer
			return row
		}(),
		"an augmentation lands on a module a script makes without declaring it": func() reachRow {
			row := handedOn("export interface Box { kind: string }\n", "Box")
			row.files["augment.ts"] = strings.ReplaceAll(row.files["augment.ts"], "./lib", "app/lib")
			row.files["shared.d.ts"] = "declare namespace Shared {\n  interface Box { kind: string }\n}\n"
			row.files["script.ts"] = "// @ts-expect-error: only a declared module may have a quoted name.\n" +
				"module \"app/lib\" {\n  export import Box = Shared.Box;\n}\n"
			row.files["consumer.ts"] = "export function use(box: Shared.Box): number {\n  void -box.value;\n" +
				"  return box.value;\n}\n"
			row.files["tsconfig.json"] = strings.Replace(minimalConfiguration, "\"strict\"",
				"\"paths\": {\"app/*\": [\"./*.ts\"]}, \"strict\"", 1)
			return row
		}(),
		"an augmentation lands on what a JavaScript module requires": func() reachRow {
			row := handedOn("", "Box")
			delete(row.files, "lib.ts")
			row.files["lib.js"] = "const core = require(\"./core\");\nmodule.exports = core;\n"
			row.files["tsconfig.json"] = strings.NewReplacer(
				"\"strict\"", "\"allowJs\": true, \"moduleDetection\": \"force\", \"strict\"",
				"\"./*.ts\"", "\"./*.ts\", \"./*.js\"",
			).Replace(minimalConfiguration)
			return row
		}(),
		"a declaration file adds to a module and is a global namespace": func() reachRow {
			row := handedOn("export interface Box { kind: string }\n", "Box")
			row.files["augment.ts"] = "export {};\n"
			row.files["shared.d.ts"] = "export type { Kind } from \"./keys\";\nexport as namespace Shared;\n" +
				"declare module \"./lib\" {\n  interface Box { size: number }\n}\n"
			row.files["consumer.ts"] = strings.ReplaceAll(kindByGlobal, "GlobalKind", "Shared.Kind")
			return row
		}(),
		"a script declares a module by the name of one": func() reachRow {
			row := handedOn("export interface Box { kind: string }\n", "Box")
			row.files["augment.ts"] = "export {};\n"
			row.files["script.ts"] = "type GlobalKind = import(\"./keys\").Kind;\n" +
				"type Unused = import(\"#lib\").Box;\ndeclare module \"#lib\" {\n  interface Extra { size: number }\n}\n"
			row.files["consumer.ts"] = kindByGlobal
			row.files["tsconfig.json"] = strings.Replace(minimalConfiguration, "\"strict\"",
				"\"paths\": {\"#*\": [\"./*.ts\"]}, \"strict\"", 1)
			return row
		}(),
		"a global is of an augmented type": func() reachRow {
			row := handedOn("export interface Box {\n  kind: string;\n}\n", "Box")
			row.files["global.ts"] = "import type { Box } from \"./lib\";\n" +
				"declare global {\n  type GlobalKind = Box[\"value\"];\n}\n"
			row.files["consumer.ts"] = kindByGlobal
			return row
		}(),
		"an augmentation of a declaration file everyone sees": func() reachRow {
			row := handedOn("export {};\n", "Box")
			delete(row.files, "lib.ts")
			row.files["lib.d.ts"] = "export interface Box {\n  kind: string;\n}\nexport as namespace Shared;\n"
			row.files["consumer.ts"] = "export function use(box: Shared.Box): number {\n  void -box.value;\n" +
				"  return box.value;\n}\n"
			return row
		}(),
		"an augmentation of an installed package": func() reachRow {
			row := handedOn("export {};\n", "Box")
			row.files["augment.ts"] = strings.ReplaceAll(row.files["augment.ts"], "./lib", "pkg")
			row.files["node_modules/pkg/package.json"] = "{\"name\": \"pkg\", \"types\": \"index.d.ts\"}\n"
			row.files["node_modules/pkg/index.d.ts"] = "export interface Box {\n  kind: string;\n}\n"
			row.files["consumer.ts"] = strings.ReplaceAll(boxConsumer, "./lib", "pkg")
			return row
		}(),
		"a global stands beside an augmentation": func() reachRow {
			row := handedOn("export interface Box {\n  kind: string;\n}\n", "Box")
			row.files["augment.ts"] += "declare global {\n  type GlobalKind = Kind;\n}\n"
			row.files["consumer.ts"] = kindByGlobal
			return row
		}(),
		"an augmentation lands where the module it augments points": {
			edited: "lib.ts", words: [2]string{"core", "other"}, typesOnly: true, files: map[string]string{
				"a_first.ts":  "import \"./core\";\nimport \"./other\";\n",
				"core.ts":     "export interface Box {\n  kind: string;\n}\n",
				"other.ts":    "export interface Box {\n  kind: string;\n}\n",
				"lib.ts":      "export * from \"./TYPE\";\n",
				"augment.ts":  "import \"./lib\";\ndeclare module \"./lib\" {\n  interface Box { value: number }\n}\n",
				"consumer.ts": strings.ReplaceAll(boxConsumer, "./lib", "./core"),
			}},

		// The import graph holds no edge to a module the tsconfig doesn't name that changes other files' types, so what
		// its importers see through it is everyone's.
		"an augmentation outside the tsconfig hands on an import": {edited: "keys.ts", files: map[string]string{
			"keys.ts": keysModule,
			"lib.ts":  "export interface Box {\n  kind: string;\n}\n",
			"shared/augment.ts": "export type { Kind } from \"../keys\";\n" +
				"declare module \"../lib\" {\n  interface Box { size: number }\n}\n",
			"consumer.ts": consumerOf("./shared/augment"),
		}},

		// The words that say so, however they are spaced. The one-space rows are the control. A line break between
		// them, or no `declare`, has no row: the compiler then merges nothing, so an edit there changes no verdict.
		"declare global with one space":  spelledGlobal("declare global {"),
		"declare global with two spaces": spelledGlobal("declare  global {"),
		"declare global with a comment":  spelledGlobal("declare /* why */ global {"),
		"declare module with one space":  spelledModule("declare module \"./lib\" {"),
		"declare module with two spaces": spelledModule("declare  module \"./lib\" {"),
		"declare module with a comment":  spelledModule("declare /* why */ module \"./lib\" {"),

		// A chain through a file the tsconfig doesn't name, whose include is the root's own files (#ypr5dgf).
		"through a module outside the tsconfig": {edited: "keys.ts", files: map[string]string{
			"keys.ts":          keysModule,
			"shared/middle.ts": "export type { Kind } from \"../keys\";\n",
			"consumer.ts":      consumerOf("./shared/middle"),
		}},
		"through two modules outside the tsconfig": {edited: "keys.ts", files: map[string]string{
			"keys.ts":          keysModule,
			"shared/inner.ts":  "export type { Kind } from \"../keys\";\n",
			"shared/middle.ts": "export type { Kind } from \"./inner\";\n",
			"consumer.ts":      consumerOf("./shared/middle"),
		}},
		"through an installed declaration": {edited: "keys.ts", files: map[string]string{
			"keys.ts":                         keysModule,
			"node_modules/outer/package.json": "{\"name\": \"outer\", \"types\": \"index.d.ts\"}\n",
			"node_modules/outer/index.d.ts":   "export type { Kind } from \"../../keys\";\n",
			"consumer.ts":                     consumerOf("outer"),
		}},
		"through a module outside the tsconfig and an installed declaration": {
			edited: "keys.ts", files: map[string]string{
				"keys.ts":                         keysModule,
				"node_modules/outer/package.json": "{\"name\": \"outer\", \"types\": \"index.d.ts\"}\n",
				"node_modules/outer/index.d.ts":   "export type { Kind } from \"../../keys\";\n",
				"shared/middle.ts":                "export type { Kind } from \"outer\";\n",
				"consumer.ts":                     consumerOf("./shared/middle"),
			}},
		"a global outside the tsconfig imports the type": {edited: "keys.ts", files: map[string]string{
			"keys.ts": keysModule,
			"shared/global.ts": "import type { Kind } from \"../keys\";\n" +
				"declare global {\n  type GlobalKind = Kind;\n}\n",
			"loader.ts":   "import \"./shared/global\";\n",
			"consumer.ts": kindByGlobal,
		}},

		// No text moves, only where an import of a file that isn't the consumer's own resolves.
		"a project module's import resolves elsewhere": packageNaming(map[string]string{
			"middle.ts":   "export type { Kind } from \"pkg\";\n",
			"consumer.ts": consumerOf("./middle"),
		}),
		"a global's import resolves elsewhere": packageNaming(map[string]string{
			"global.ts":   "import type { Kind } from \"pkg\";\ndeclare global {\n  type GlobalKind = Kind;\n}\n",
			"consumer.ts": kindByGlobal,
		}),
		"an outside module's import resolves elsewhere": packageNaming(map[string]string{
			"shared/middle.ts": "export type { Kind } from \"pkg\";\n",
			"consumer.ts":      consumerOf("./shared/middle"),
		}),
		"an installed declaration's import resolves elsewhere": packageNaming(map[string]string{
			"node_modules/outer/package.json": "{\"name\": \"outer\", \"types\": \"index.d.ts\"}\n",
			"node_modules/outer/index.d.ts":   "export type { Kind } from \"pkg\";\n",
			"consumer.ts":                     consumerOf("outer"),
		}),
	}
}

// writeReachRow writes a row's tree with its type as given, beside enough files nothing reaches that an edit to one
// file leaves most of the project to replay, as the type check needs before it replays at all.
func writeReachRow(test *testing.T, row reachRow, typeText string) string {
	test.Helper()
	files := map[string]string{"tsconfig.json": minimalConfiguration}
	for _, name := range []string{"a", "b", "c", "d", "e", "f"} {
		files["unreached_"+name+".ts"] = "export const " + name + " = 1;\n"
	}
	for name, contents := range row.files {
		files[name] = strings.ReplaceAll(contents, "TYPE", typeText)
	}
	// The root's real path, since the compiler holds a file it found through node_modules under its real path: from a
	// symlinked root, as macOS gives, a project file reached that way is loaded twice, and the second is hashed as an
	// installed file whatever the edges say.
	root, realPathError := filepath.EvalSymlinks(writeProject(test, files))
	if realPathError != nil {
		test.Fatal(realPathError)
	}
	return root
}

// editReachRow turns a row's type into another in the tree at root.
func editReachRow(test *testing.T, root string, row reachRow, typeText string) {
	test.Helper()
	contents := strings.ReplaceAll(row.files[row.edited], "TYPE", typeText)
	if writeError := os.WriteFile(filepath.Join(root, row.edited), []byte(contents), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
}

// A type can reach a file through one it never imports: a global or a module augmentation, whatever those import, or a
// module the tsconfig doesn't name. Its type-aware findings are judged again when that type changes, rather than
// replayed, whether the rule is keyed on contents or on shapes.
func TestATypeAwareRuleSeesATypeThatReachesItsFileUnimported(test *testing.T) {
	test.Parallel()
	for name, row := range reachRows() {
		if row.typesOnly {
			continue
		}
		for reachName, reach := range map[string]rule.TypeReach{
			"contents": rule.TypeReachContents,
			"shapes":   rule.TypeReachShapes,
		} {
			for _, turn := range row.turns() {
				test.Run(name+"/"+reachName+"/"+turn[0]+" to "+turn[1], func(test *testing.T) {
					test.Parallel()
					root := writeReachRow(test, row, turn[0])
					typeAware := typeAwareRule(test)
					typeAware.TypeReach = reach
					rules := append(findingsReuseRules(test), typeAware)

					before, recorded, shapes := shapeWalk(test, root, rules, nil, nil)
					editReachRow(test, root, row, turn[1])
					after, _, _ := shapeWalk(test, root, rules, recorded, shapes)
					cold := diagnosticKeys(plainWalk(test, root, rules).Diagnostics)

					if reflect.DeepEqual(diagnosticKeys(before.Diagnostics), cold) {
						test.Fatalf("the edit changed no finding, so a replay would prove nothing: %v", cold)
					}
					if after.FilesReplayed == 0 {
						test.Fatal("nothing was replayed, so this proves nothing about a replay")
					}
					if cached := diagnosticKeys(after.Diagnostics); !reflect.DeepEqual(cached, cold) {
						test.Errorf("a stale replay:\n cached %v\n cold   %v", cached, cold)
					}
				})
			}
		}
	}
}

// What a file that augments a module imports reaches those who see that module and nobody else. An edit to it, or to
// anything it reaches, judges those again and replays the rest, where it once judged every file again (#whk2bgh).
func TestAnEditBehindAnAugmentationReplaysTheFilesThatNeverSeeIt(test *testing.T) {
	test.Parallel()
	row := reachRow{edited: "deep.ts", files: map[string]string{
		"deep.ts": "export type Deep = TYPE;\n",
		"keys.ts": "import type { Deep } from \"./deep\";\nexport type Held = Deep;\n",
		// The comment has the words of an augmentation, as one that tells a project how to add to a module does.
		"lib.ts": "/**\n * Add to it with\n *   declare module \"./lib\" {}\n * or\n *   declare global {}\n */\n" +
			"export interface Box {\n  kind: string;\n}\n",
		"augment.ts": "import type { Held } from \"./keys\";\n" +
			"declare module \"./lib\" {\n  interface Box { value: Held }\n}\n",
		"consumer.ts": boxConsumer,
	}}
	for reachName, reach := range map[string]rule.TypeReach{
		"contents": rule.TypeReachContents,
		"shapes":   rule.TypeReachShapes,
	} {
		test.Run(reachName, func(test *testing.T) {
			test.Parallel()
			root := writeReachRow(test, row, "number")
			typeAware := typeAwareRule(test)
			typeAware.TypeReach = reach
			rules := append(findingsReuseRules(test), typeAware)
			_, recorded, shapes := shapeWalk(test, root, rules, nil, nil)
			editReachRow(test, root, row, "string")
			after, _, _ := shapeWalk(test, root, rules, recorded, shapes)
			cold := diagnosticKeys(plainWalk(test, root, rules).Diagnostics)
			if cached := diagnosticKeys(after.Diagnostics); !reflect.DeepEqual(cached, cold) || len(cold) == 0 {
				test.Errorf("a stale replay, or nothing to be stale:\n cached %v\n cold   %v", cached, cold)
			}
			rerun := after.TypeAwareRerun
			if reach == rule.TypeReachShapes {
				rerun = after.ShapeKeyedRerun
			}
			// keys.ts, augment.ts, lib.ts and consumer.ts, and none of the files that see no Box.
			if rerun != 4 {
				test.Errorf("%d replayed files were judged again by the type-aware rule, want 4", rerun)
			}
		})
	}
}

// A rule that comes to a declaration by an augmentation may go on to read the rest of its file, here the Clock that
// Clock.ts hands on, whose members decide what the finding says. So whoever sees an augmentation is keyed on all its
// file reaches, and not on what the block itself names (#whk2bgh's reviewer).
func TestARuleThatReadsOnInAnAugmentingFileSeesWhatItReaches(test *testing.T) {
	test.Parallel()
	row := reachRow{
		edited: "libraries/nexus/source/time/ClockObject.ts", words: [2]string{"now", "instant"},
		files: map[string]string{
			"tsconfig.json": `{"compilerOptions": {"target": "ES2022", "module": "esnext",
				"moduleResolution": "bundler", "strict": true, "noEmit": true, "types": [], "moduleDetection": "force",
				"paths": {"@nexus/*": ["./libraries/nexus/*"]}}, "include": ["./**/*.ts"]}`,
			"libraries/nexus/source/time/ClockObject.ts": "export const Clock = { TYPE: (): number => 0 };\n",
			"libraries/nexus/source/time/Access.ts":      "export interface Instant {\n  value: number;\n}\n",
			"libraries/nexus/source/time/Clock.ts": "export { Clock } from \"./ClockObject\";\n" +
				"export { currentClock } from \"./Access\";\n" +
				"declare module \"./Access\" {\n  export function currentClock(): { now(): number };\n}\n",
			"main.ts": "import { currentClock } from \"@nexus/source/time/Access\";\n" +
				"export const started = currentClock().now();\n",
		},
	}
	rules := []rule.Entry{registeredRule(test, "nexus/correctness-no-call-through-current-capability")}
	for _, turn := range row.turns() {
		test.Run(turn[0]+" to "+turn[1], func(test *testing.T) {
			test.Parallel()
			root := writeReachRow(test, row, turn[0])
			before, recorded, shapes := shapeWalk(test, root, rules, nil, nil)
			editReachRow(test, root, row, turn[1])
			after, _, _ := shapeWalk(test, root, rules, recorded, shapes)
			cold := diagnosticKeys(plainWalk(test, root, rules).Diagnostics)
			if reflect.DeepEqual(diagnosticKeys(before.Diagnostics), cold) {
				test.Fatalf("the edit changed no finding, so a replay would prove nothing: %v", cold)
			}
			if cached := diagnosticKeys(after.Diagnostics); !reflect.DeepEqual(cached, cold) {
				test.Errorf("a stale replay:\n cached %v\n cold   %v", cached, cold)
			}
		})
	}
}

// A package.json's `type` can make a file a module with nothing in its text saying so, and a rule that reads no types
// walks another parse then: the file is strict without its directive, and a top-level `await (x)` is an await rather
// than a call. Its findings are judged again rather than replayed on the text alone (#b10vhyg).
func TestARuleThatReadsNoTypesSeesAFileBecomeAModule(test *testing.T) {
	test.Parallel()
	configuration := strings.NewReplacer("\"strict\"", "\"moduleDetection\": \"auto\", \"allowJs\": true, \"strict\"",
		"[\"./*.ts\"]", "[\"./*.ts\", \"./*.js\"]").Replace(nodeConfiguration)
	for ruleName, script := range map[string]string{
		"strict":           "function plain() {\n  'use strict';\n  return 1;\n}\nplain();\n",
		"no-await-in-loop": "for (let index = 0; index < 2; index++) {\n  await (Promise.resolve(index));\n}\n",
	} {
		rules := slices.DeleteFunc(slices.Clone(registry.All()), func(entry rule.Entry) bool {
			return entry.Name != ruleName
		})
		if len(rules) != 1 || rules[0].NeedsTypeChecker {
			test.Fatalf("%s is not one registered rule that reads no types, so this proves nothing", ruleName)
		}
		row := reachRow{edited: "package.json", words: [2]string{"module", "commonjs"}, files: map[string]string{
			"tsconfig.json": configuration,
			"package.json":  "{\"type\": \"TYPE\"}\n",
			"script.js":     script,
		}}
		for _, turn := range row.turns() {
			test.Run(ruleName+"/"+turn[0]+" to "+turn[1], func(test *testing.T) {
				test.Parallel()
				root := writeReachRow(test, row, turn[0])
				before, recorded := walkAndRecord(test, root, rules, nil)
				editReachRow(test, root, row, turn[1])
				after, _ := walkAndRecord(test, root, rules, recorded)
				cold := diagnosticKeys(plainWalk(test, root, rules).Diagnostics)

				if reflect.DeepEqual(diagnosticKeys(before.Diagnostics), cold) {
					test.Fatalf("the edit changed no finding, so a replay would prove nothing: %v", cold)
				}
				if after.FilesReplayed != 6 {
					test.Errorf("%d files were replayed, want the 6 the edit doesn't reach", after.FilesReplayed)
				}
				if cached := diagnosticKeys(after.Diagnostics); !reflect.DeepEqual(cached, cold) {
					test.Errorf("a stale replay:\n cached %v\n cold   %v", cached, cold)
				}
			})
		}
	}
}

// The same rows for the type check, whose replay would hide a type error the edit makes.
func TestATypeCheckSeesATypeThatReachesItsFileUnimported(test *testing.T) {
	test.Parallel()
	for name, row := range reachRows() {
		for _, turn := range row.turns() {
			test.Run(name+"/"+turn[0]+" to "+turn[1], func(test *testing.T) {
				test.Parallel()
				root := writeReachRow(test, row, turn[0])
				requireTypeCheckReplaysTheTruth(test, root, func() { editReachRow(test, root, row, turn[1]) })
			})
		}
	}
}

// An import that must write its extension names the file it may have meant, which the checker finds on disk: a file
// added beside the importer changes the words of an error in a file whose key it doesn't move (#b10vhyg).
func TestATypeCheckNamesAFileAddedForAnImportThatNeedsItsExtension(test *testing.T) {
	test.Parallel()
	row := reachRow{edited: "late.ts", files: map[string]string{
		"tsconfig.json": nodeConfiguration,
		"package.json":  "{\"type\": \"module\"}\n",
		"consumer.ts":   "import { late } from \"./late\";\nexport const used: unknown = late;\n",
	}}
	root := writeReachRow(test, row, "")
	requireTypeCheckReplaysTheTruth(test, root, func() {
		late := []byte("export const late = 1;\n")
		if writeError := os.WriteFile(filepath.Join(root, "late.ts"), late, 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	})
}

// requireTypeCheckReplaysTheTruth records a check of the project at root, runs edit, and holds a check that replays
// the record to what a check of every file says. The edit has to change that, and the record has to replay whole
// before it, or neither proves anything. It answers whether the check after the edit replayed any file.
func requireTypeCheckReplaysTheTruth(test *testing.T, root string, edit func()) (replayed bool) {
	test.Helper()
	key := sha256.Sum256([]byte("compiler options"))
	backgroundContext := context.Background()
	build := func(previous map[string]program.FileShape) *program.Graph {
		test.Helper()
		graph, buildError := program.Build(program.Options{
			ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
			CurrentDirectory:      root,
		})
		if buildError != nil {
			test.Fatalf("build: %v", buildError)
		}
		graph.Shapes, _ = graph.FileShapes(previous)
		return graph
	}

	recording := build(nil)
	reuse := program.NewTypeDiagnosticsReuse(nil, key)
	before := recording.AllDiagnosticParts(backgroundContext)
	recording.RecordFull(backgroundContext, reuse, before)
	reuse.FinishGlobals(true)
	unedited := program.NewTypeDiagnosticsReuse(reuse.Recorded(), key)
	if _, reused := build(recording.Shapes).CheckReusing(backgroundContext, unedited); !reused ||
		unedited.Replayed() < len(recording.ProjectFiles())-1 {
		test.Fatal("control: the unedited tree did not replay, so this proves nothing about a replay")
	}

	edit()
	cold := renderedFully(build(recording.Shapes).AllDiagnosticParts(backgroundContext).All())
	if slices.Equal(renderedFully(before.All()), cold) {
		test.Fatalf("the edit changed no type error, so a replay would prove nothing: %v", cold)
	}
	replaying := program.NewTypeDiagnosticsReuse(reuse.Recorded(), key)
	parts, reused := build(recording.Shapes).CheckReusing(backgroundContext, replaying)
	// An edit that reaches every file replays none, and the command then checks them all.
	if !reused {
		return false
	}
	if cached := renderedFully(parts.All()); !slices.Equal(cached, cold) {
		test.Errorf("a stale replay:\n cached %v\n cold   %v", cached, cold)
	}
	return replaying.Replayed() > 0
}
