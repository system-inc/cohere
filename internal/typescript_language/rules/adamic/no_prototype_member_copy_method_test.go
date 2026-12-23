package adamic

import (
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// methodCase is a type with a method.
const methodCase = "export interface Runs {\n\trun(): void;\n}\n"

// clockPackage is a package that hands out one of its classes behind an interface, and a value of another interface
// that no class of its is.
var clockPackage = map[string]string{
	"node_modules/clock/package.json": `{ "name": "clock", "types": "index.d.ts" }`,
	"node_modules/clock/index.d.ts": "export declare class Ticker {\n\ttick(): number;\n}\n" +
		"export interface Ticking {\n\ttick(): number;\n}\nexport declare function ticking(): Ticking;\n" +
		"export interface Clock {\n\tnext(): number;\n}\nexport declare function clock(): Clock;\n",
}

// TestACopiedMethodIsReportedWhenAClassHoldsIt: a copy of a value whose type declares a function is reported when a
// class holding a method, or an accessor, of that name can be the value, and the finding names the class. A type of the
// default library's is reported with no class, since the checker sees an interface there.
func TestACopiedMethodIsReportedWhenAClassHoldsIt(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		id     string
		says   string
	}{
		"its own method": {
			source: "class Runner {\n\trun(): void {}\n}\nconst runs: Runs = new Runner();\n" +
				"export const copy = { ...runs };\n",
			id: "prototypeMethod", says: "the prototype of 'Runner' can hold",
		},
		"one inherited from a base": {
			source: "class Base {\n\trun(): void {}\n}\nclass Child extends Base {}\n" +
				"const runs: Runs = new Child();\nexport const copy = { ...runs };\n",
			id: "prototypeMethod", says: "can hold as a method",
		},
		"one an interface merged with the class declares": {
			source: "export declare class Merged {}\nexport interface Merged {\n\trun(): void;\n}\n" +
				"const runs: Runs = new Merged();\nexport const copy = { ...runs };\n",
			id: "prototypeMethod", says: "the prototype of 'Merged' can hold",
		},
		"one the merged interface extends, as fs's Stats does": {
			source: "interface StatsBase {\n\trun(): void;\n}\nexport interface Stats extends StatsBase {}\n" +
				"export declare class Stats {}\nconst runs: Runs = new Stats();\nexport const copy = { ...runs };\n",
			id: "prototypeMethod", says: "the prototype of 'Stats' can hold",
		},
		"one the default library declares for the base": {
			source: "export interface Clears {\n\tclear(): void;\n}\nclass Cache extends Map<string, number> {}\n" +
				"const clears: Clears = new Cache();\nexport const copy = { ...clears };\n",
			id: "prototypeMethod", says: "the prototype of 'Cache' can hold",
		},
		"a getter holding a function": {
			source: "class Getting {\n\tget run(): () => void {\n\t\treturn () => undefined;\n\t}\n}\n" +
				"const runs: Runs = new Getting();\nexport const copy = { ...runs };\n",
			id: "prototypeAccessor", says: "'Getting'",
		},
		"a package's class behind the package's interface": {
			source: "import { ticking } from 'clock';\nexport const copy = { ...ticking() };\n",
			id:     "prototypeMethod", says: "the prototype of 'Ticker' can hold",
		},
		"a Map by its own type": {
			source: "const map = new Map<string, number>();\nexport const copy = { ...map };\n",
			id:     "prototypeMethod", says: "a class's prototype can hold",
		},
		"a Date by its own type": {
			source: "export const copy = { ...new Date() };\n",
			id:     "prototypeMethod", says: "a class's prototype can hold",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := withFiles(clockPackage, map[string]string{"Case.ts": methodCase + fixture.source})
			expectKeptFindings(test, NoPrototypeMemberCopy.Name, files, adamicConfiguration)
			result := rule_testing.RunTypedFilesWithSetup(test, NoPrototypeMemberCopy, files, "Case.ts",
				writeAdamicSupport(test))
			rule_testing.ExpectFindings(test, result, fixture.id)
			expectDescriptionSays(test, result, fixture.says)
		})
	}
}

// TestACopyIsJudgedAgainWhenAnotherFileMergesAMethod: a file that merges a method into a class another file declares
// brings the finding, and the finding goes when the file does, over what the last walk kept.
func TestACopyIsJudgedAgainWhenAnotherFileMergesAMethod(test *testing.T) {
	test.Parallel()
	copies := newKeptCopies(test, adamicConfiguration, map[string]string{
		"Runs.ts": methodCase,
		"Lazy.ts": "export class Lazy {\n\twait(): void {}\n}\n",
		"Site.ts": "import { Lazy } from './Lazy.ts';\nimport type { Runs } from './Runs.ts';\n" +
			"export const runs: Runs | Lazy = new Lazy();\n",
		"Copy.ts": "import type { Runs } from './Runs.ts';\n" +
			"export function copied(runs: Runs): object {\n\treturn { ...runs };\n}\n",
	})
	reported := func(step string, want []string) {
		test.Helper()
		kept, truth := walkKeptCopies(test, copies.graph, copies.cache), walkKeptCopies(test, copies.graph, nil)
		if !slices.Equal(truth.reported, want) || !slices.Equal(kept.findings, truth.findings) {
			test.Errorf("%s: with no cache %q, want one in %q, and over what was kept %q", step, truth.findings, want,
				kept.findings)
		}
	}
	reported("before", nil)
	copies.write(map[string]string{
		"Merges.ts": "import './Lazy.ts';\n" +
			"declare module './Lazy.ts' {\n\tinterface Lazy {\n\t\trun(): void;\n\t}\n}\n",
	})
	reported("a method merged in", []string{"Copy.ts"})
	copies.write(map[string]string{"Merges.ts": ""})
	reported("the merge gone", nil)
}

// TestACopiedMethodNoClassHoldsIsQuiet: a copy of a value whose type declares a function is quiet when no class is seen
// that could be it. In the rows named as missed the copy does lose the method, and nothing the index holds says so.
func TestACopiedMethodNoClassHoldsIsQuiet(test *testing.T) {
	test.Parallel()
	runner := "class Runner {\n\trun(): void {}\n}\n"
	for name, source := range map[string]string{
		"no class at all": "export function copied(runs: Runs): object {\n\treturn { ...runs };\n}\n",
		"a class that holds the function in a field": "class Arrow {\n\trun = (): void => {};\n}\n" +
			"const runs: Runs = new Arrow();\nexport const copy = { ...runs };\n",
		"a class no value of which reaches the type": "export " + runner +
			"export function copied(runs: Runs): object {\n\treturn { ...runs };\n}\n",
		"a data member a method can fill": "export interface Loose {\n\trun: unknown;\n}\n" + runner +
			"const loose: Loose = new Runner();\nexport const copy = { ...loose };\n",
		"a clone": runner + "const runs: Runs = new Runner();\nexport const copy = { ...structuredClone(runs) };\n",
		"missed, a package's interface with no class": "import { clock } from 'clock';\n" +
			"export const copy = { ...clock() };\n",
		"missed, a Map seen through another type": "export interface Clears {\n\tclear(): void;\n}\n" +
			"const clears: Clears = new Map<string, number>();\nexport const copy = { ...clears };\n",
		"missed, a class inside a tuple": runner + "const one: [Runner] = [new Runner()];\n" +
			"const taken: [Runs] = one;\nexport const copy = { ...taken[0] };\n",
		"missed, a class inside a property carried whole": runner + "export interface Holds {\n\tinner: Runner;\n}\n" +
			"export interface Shows {\n\tinner: Runs;\n}\nconst holds: Holds = { inner: new Runner() };\n" +
			"const shows: Shows = holds;\nexport const copy = { ...shows.inner };\n",
		"missed, written into a record whose type is inferred": runner +
			"const handlers = { first: { run: (): void => {} } };\n" +
			"const held: { handlers: { first: Runs } } = { handlers };\nheld.handlers.first = new Runner();\n" +
			"export const copy = { ...handlers.first };\n",
		"missed, a prototype given to Object.create": "const runs: Runs = Object.create({ run(): void {} });\n" +
			"export const copy = { ...runs };\n",
		"missed, a value typed unknown and cast": runner + "declare const loose: unknown;\n" +
			"const runs = loose as Runs;\nexport const copy = { ...runs };\n",
		"a class whose merged interface holds the function in a property": "export declare class Merged {}\n" +
			"export interface Merged {\n\trun: () => void;\n}\nconst runs: Runs = new Merged();\n" +
			"export const copy = { ...runs };\n",
		"missed, a value typed any": runner + "declare const loose: any;\nconst runs: Runs = loose;\n" +
			"export const copy = { ...runs };\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := withFiles(clockPackage, map[string]string{"Case.ts": methodCase + source})
			expectKeptFindings(test, NoPrototypeMemberCopy.Name, files, adamicConfiguration)
			rule_testing.ExpectClean(test, rule_testing.RunTypedFilesWithSetup(test, NoPrototypeMemberCopy, files,
				"Case.ts", writeAdamicSupport(test)))
		})
	}
}
