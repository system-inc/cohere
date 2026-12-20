package nexus

import (
	"testing"

	"github.com/system-inc/cohere/internal/settings/workerd"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// noLoadTimeWorkSubject is the file each case judges unless it names another, a module of the product.
const noLoadTimeWorkSubject = "source/orders/Orders.ts"

// noLoadTimeWorkWorkerEntry is the fixture's worker's `main`, as its wrangler config names it.
const noLoadTimeWorkWorkerEntry = "workers/orders/OrdersWorker.ts"

// noLoadTimeWorkTestModule is Nexus's Test module, where the program's `paths` map `@nexus/source/test/Test`.
const noLoadTimeWorkTestModule = "libraries/nexus/source/test/Test.ts"

// noLoadTimeWorkTsconfig is a project that reaches Nexus by its alias, as every Structure project does, and holds
// `.mts` files, as node's mains and preloads are written.
const noLoadTimeWorkTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"module": "ESNext",
		"moduleResolution": "bundler",
		"moduleDetection": "force",
		"experimentalDecorators": true,
		"allowImportingTsExtensions": true,
		"noEmit": true,
		"types": [],
		"paths": { "@nexus/*": ["./libraries/nexus/*"] }
	},
	"include": ["**/*.ts", "**/*.tsx", "**/*.mts"]
}`

// noLoadTimeWorkDeclarations are the names every case's source may use, each declared ambient, which runs nothing.
const noLoadTimeWorkDeclarations = "declare function build(): string;\n" +
	"declare const ready: Promise<void>;\n" +
	"declare let counter: number | undefined;\n" +
	"declare const realm: Record<string, number | undefined>;\n" +
	"declare const key: string;\n"

// noLoadTimeWorkHeader is noLoadTimeWorkDeclarations and an export, so a case's file is a module rather than a
// script, which the rule leaves (noLoadTimeWorkIsScript).
const noLoadTimeWorkHeader = noLoadTimeWorkDeclarations + "export {};\n"

// noLoadTimeWorkWork is a statement that does work, which a case puts in a file to learn whether the rule judges it.
const noLoadTimeWorkWork = "if (counter === undefined) {\n    build();\n}\n"

// noLoadTimeWorkCase is one source, at subject or else noLoadTimeWorkSubject, below noLoadTimeWorkHeader, or below
// noLoadTimeWorkDeclarations alone where it exports nothing, beside the other files of the program, and the findings
// it gives in order, none where it is silent.
type noLoadTimeWorkCase struct {
	name           string
	subject        string
	source         string
	exportsNothing bool
	files          map[string]string
	wantIds        []string
}

// noLoadTimeWorkOptions are the options the run would hand the rule for the fixture: its one worker.
func noLoadTimeWorkOptions(directory string) WorkersOptions {
	return WorkersOptions{
		ProjectRoot: directory,
		Workers: []workerd.Worker{{
			Configuration: directory + "/workers/orders/wrangler.toml",
			Entry:         directory + "/" + noLoadTimeWorkWorkerEntry,
		}},
	}
}

// runNoLoadTimeWorkCases runs each case under the fixture's worker and expects its findings, or none.
func runNoLoadTimeWorkCases(test *testing.T, cases []noLoadTimeWorkCase) {
	test.Helper()
	for _, loadTimeWork := range cases {
		test.Run(loadTimeWork.name, func(test *testing.T) {
			test.Parallel()
			subject := loadTimeWork.subject
			if subject == "" {
				subject = noLoadTimeWorkSubject
			}
			files := map[string]string{"tsconfig.json": noLoadTimeWorkTsconfig}
			for name, contents := range loadTimeWork.files {
				files[name] = contents
			}
			files[subject] = noLoadTimeWorkHeader + loadTimeWork.source
			if loadTimeWork.exportsNothing {
				files[subject] = noLoadTimeWorkDeclarations + loadTimeWork.source
			}
			result := rule_testing.RunTypedFilesWithOptionsFor(test, CorrectnessNoLoadTimeWork, files, subject,
				noLoadTimeWorkOptions)
			if len(loadTimeWork.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, loadTimeWork.wantIds...)
		})
	}
}

// TestCorrectnessNoLoadTimeWorkRefusesStatementsThatRun: each statement that does work at a module's top level is
// refused, with a message naming its shape.
func TestCorrectnessNoLoadTimeWorkRefusesStatementsThatRun(test *testing.T) {
	test.Parallel()
	runNoLoadTimeWorkCases(test, []noLoadTimeWorkCase{
		{name: "a call as a statement", source: "build();\n", wantIds: []string{noLoadTimeWorkExpression}},
		{name: "an immediately called function", source: "(function() {\n    build();\n})();\n" +
			"(() => build())();\n", wantIds: []string{noLoadTimeWorkExpression, noLoadTimeWorkExpression}},
		{name: "void of a call", source: "void build();\n", wantIds: []string{noLoadTimeWorkExpression}},
		{name: "a collection filled by a statement", source: "export const Table = new Map<string, number>();\n" +
			"Table.set('a', 1);\n", wantIds: []string{noLoadTimeWorkExpression}},
		{name: "an assignment and compound assignments", source: "counter = 1;\ncounter += 1;\ncounter ??= 2;\n",
			wantIds: []string{noLoadTimeWorkWrite, noLoadTimeWorkWrite, noLoadTimeWorkWrite}},
		{name: "an increment and a decrement", source: "counter++;\n--counter;\n",
			wantIds: []string{noLoadTimeWorkWrite, noLoadTimeWorkWrite}},
		{name: "a member write and a delete", source: "realm[key] = 1;\nrealm.hold = 2;\ndelete realm.hold;\n",
			wantIds: []string{noLoadTimeWorkWrite, noLoadTimeWorkWrite, noLoadTimeWorkWrite}},
		{name: "loops", source: "for (const code of ['a']) {\n    build();\n}\n" +
			"for (let index = 0; index < 1; index++) {}\nfor (const name in realm) {}\n" +
			"while (counter === undefined) {}\ndo {} while (counter === undefined);\n",
			wantIds: []string{noLoadTimeWorkLoop, noLoadTimeWorkLoop, noLoadTimeWorkLoop, noLoadTimeWorkLoop,
				noLoadTimeWorkLoop}},
		{name: "an if and a switch", source: noLoadTimeWorkWork + "switch (counter) {\n    default:\n}\n",
			wantIds: []string{noLoadTimeWorkBranch, noLoadTimeWorkBranch}},
		{name: "a try", source: "try {\n    build();\n} catch {}\n", wantIds: []string{noLoadTimeWorkTry}},
		{name: "a bare block, a labeled statement and a throw", source: "{\n    build();\n}\n" +
			"outer: for (const code of ['a']) {}\nthrow new Error('never');\n",
			wantIds: []string{noLoadTimeWorkStatement, noLoadTimeWorkStatement, noLoadTimeWorkStatement}},
		{name: "a top-level await", source: "await ready;\nexport const value = await ready;\n" +
			"export const values = [build(), await ready];\n",
			wantIds: []string{noLoadTimeWorkAwait, noLoadTimeWorkAwait, noLoadTimeWorkAwait}},
		{name: "a static block", source: "export class Order {\n    static {\n        build();\n    }\n}\n" +
			"export const Defined = class {\n    static {\n        build();\n    }\n};\n",
			wantIds: []string{noLoadTimeWorkStaticBlock, noLoadTimeWorkStaticBlock}},
		{name: "a compound assignment in an initializer", source: "export const Holds = " +
			"((globalThis as Record<string, unknown>)['holds'] ??= new Set<string>());\n" +
			"export const Total = (counter += 1);\n", wantIds: []string{noLoadTimeWorkWrite, noLoadTimeWorkWrite}},
		{name: "an assignment, an increment and a delete in an initializer", source: "export const reset = " +
			"(counter = 0);\nexport const next = [counter++];\nexport const gone = delete realm.hold;\n",
			wantIds: []string{noLoadTimeWorkWrite, noLoadTimeWorkWrite, noLoadTimeWorkWrite}},
		{name: "a write in what a class or an export evaluates at load", source: "export class Order {\n" +
			"    static made = (counter = 1);\n    [(counter = 2, 'name')] = 'a';\n}\n" +
			"export const { first = (counter = 3) } = realm;\nexport default (counter = 4);\n",
			wantIds: []string{noLoadTimeWorkWrite, noLoadTimeWorkWrite, noLoadTimeWorkWrite, noLoadTimeWorkWrite}},
		{name: "a bare import of code", source: "import './registerOrders';\n",
			wantIds: []string{noLoadTimeWorkSideEffectImport}},
		{name: "a namespace's body", source: "export namespace Orders {\n    build();\n}\n",
			wantIds: []string{noLoadTimeWorkExpression}},
	})
}

// TestCorrectnessNoLoadTimeWorkAdmitsDeclarations: every declaration is admitted, whatever its initializer calls,
// while it writes nothing outside a function it defines.
func TestCorrectnessNoLoadTimeWorkAdmitsDeclarations(test *testing.T) {
	test.Parallel()
	runNoLoadTimeWorkCases(test, []noLoadTimeWorkCase{
		{name: "declarations", source: "import { readFile } from 'node:fs';\nexport function make(): number {\n" +
			"    counter = 1;\n    return 1;\n}\nexport class Order {\n    readonly created = build();\n" +
			"    static readonly table = build();\n    count(): void {\n" +
			"        counter = (counter ?? 0) + 1;\n    }\n}\n" +
			"export type OrderType = { readonly id: string };\n" +
			"export interface OrderInterface {\n    id: string;\n}\n" +
			"export enum OrderKind {\n    Open = 'Open',\n}\nexport { make as makeOrder, readFile };\n"},
		{name: "a const or let whose initializer calls", source: "export const Merged = build();\n" +
			"export let later = build();\nexport const Pattern = new RegExp('a');\n" +
			"export const Kinds = new Set(build().split(','));\n"},
		{name: "a write inside a function the initializer defines", source: "export const count = () => {\n" +
			"    counter = (counter ?? 0) + 1;\n};\nexport const reset = function() {\n    counter ??= 0;\n};\n" +
			"export const Holds = { add: (name: string) => (realm[name] = 1) };\n"},
		{name: "an await inside a function", source: "export async function load(): Promise<void> {\n" +
			"    await ready;\n}\nexport const loaded = async () => await ready;\n"},
		{name: "a directive", source: "'use client';\nexport const Kind = 'Client';\n"},
		{name: "a stylesheet import", source: "import './orders.css';\nimport './theme.scss';\n"},
		{name: "ambient declarations", source: "declare global {\n    var hold: number;\n}\n" +
			"declare namespace Ambient {\n    const value: number;\n}\nexport {};\n"},
		{name: "a namespace of declarations", source: "export namespace Orders {\n" +
			"    export const Made = build();\n}\n"},
		{name: "a block run only as the process's entry", source: "if (import.meta.main) {\n    build();\n" +
			"    counter = 1;\n}\nif ((import.meta.main)) build();\n"},
	})
}

// TestCorrectnessNoLoadTimeWorkJudgesEveryOtherGuard: only `if (import.meta.main)` alone, with no `else`, runs
// nothing when the module is imported; any other condition, or an `else`, is a branch like any other.
func TestCorrectnessNoLoadTimeWorkJudgesEveryOtherGuard(test *testing.T) {
	test.Parallel()
	refused := []string{noLoadTimeWorkBranch}
	runNoLoadTimeWorkCases(test, []noLoadTimeWorkCase{
		{name: "an entry's block with an else", source: "if (import.meta.main) {\n    build();\n} else {\n" +
			"    counter = 1;\n}\n", wantIds: refused},
		{name: "an entry's block on a compound condition", source: "if (import.meta.main && counter === undefined) " +
			"{\n    build();\n}\n", wantIds: refused},
		{name: "a block run when the module is no entry", source: "if (!import.meta.main) {\n    build();\n}\n",
			wantIds: refused},
		{name: "a block on another import.meta property", source: "if (import.meta.url) {\n    build();\n}\n",
			wantIds: refused},
		{name: "a block on a main of the module's own", source: "declare const process: { main: boolean };\n" +
			"if (process.main) {\n    build();\n}\n", wantIds: refused},
	})
}

// TestCorrectnessNoLoadTimeWorkLeavesEntries: an entry's top level is its program's start, so each file a
// framework, a runner, a worker or a package.json starts is left, and the same source anywhere else is refused.
func TestCorrectnessNoLoadTimeWorkLeavesEntries(test *testing.T) {
	test.Parallel()
	refused := []string{noLoadTimeWorkBranch}
	runNoLoadTimeWorkCases(test, []noLoadTimeWorkCase{
		{name: "a Next page", subject: "app/orders/page.ts", source: noLoadTimeWorkWork},
		{name: "a Next layout", subject: "app/layout.ts", source: noLoadTimeWorkWork},
		{name: "a Next route", subject: "app/api/orders/route.ts", source: noLoadTimeWorkWork},
		{name: "a file named page outside app", subject: "source/orders/page.ts", source: noLoadTimeWorkWork,
			wantIds: refused},
		{name: "a test file", subject: "source/orders/Orders.Test.ts", source: noLoadTimeWorkWork},
		{name: "a worker's main", subject: noLoadTimeWorkWorkerEntry, source: noLoadTimeWorkWork},
		{name: "a module beside a worker's main", subject: "workers/orders/OrdersRoutes.ts",
			source: noLoadTimeWorkWork, wantIds: refused},
		{name: "Nexus's Test module", subject: noLoadTimeWorkTestModule, source: noLoadTimeWorkWork},
		{name: "a module beside Nexus's Test module", subject: "libraries/nexus/source/test/TestReads.ts",
			source: noLoadTimeWorkWork, wantIds: refused},
	})
}

// TestCorrectnessNoLoadTimeWorkLeavesWhatAPackageStarts: a file a package.json names as its package's `bin`, `main`
// or `exports`, a script's direct target, or a module a script preloads is left, each read from its package.json's
// own folder, and a file a package.json names any other way is judged.
func TestCorrectnessNoLoadTimeWorkLeavesWhatAPackageStarts(test *testing.T) {
	test.Parallel()
	refused := []string{noLoadTimeWorkBranch}
	manifest := func(text string) map[string]string {
		return map[string]string{"package.json": text}
	}
	runNoLoadTimeWorkCases(test, []noLoadTimeWorkCase{
		{name: "a bin", subject: "bin/Orders.mts", source: noLoadTimeWorkWork,
			files: manifest(`{ "bin": "./bin/Orders.mts" }`)},
		{name: "a bin by command", subject: "bin/Seed.ts", source: noLoadTimeWorkWork,
			files: manifest(`{ "bin": { "orders": "./bin/Orders.mts", "seed": "bin/Seed.ts" } }`)},
		{name: "a main", subject: "source/Index.ts", source: noLoadTimeWorkWork,
			files: manifest(`{ "main": "source/Index.ts" }`)},
		{name: "an export under a condition", subject: "source/Server.ts", source: noLoadTimeWorkWork,
			files: manifest(`{ "exports": { ".": { "node": "./source/Server.ts" }, "./*": "./source/*.ts" } }`)},
		{name: "a script's direct target", subject: "scripts/Seed.mts", source: noLoadTimeWorkWork,
			files: manifest(`{ "scripts": { "seed": "` +
				`NODE_ENV=test node --test-name-pattern seed ./scripts/Seed.mts" } }`)},
		{name: "a script run by tsx", subject: "scripts/Migrate.ts", source: noLoadTimeWorkWork,
			files: manifest(`{ "scripts": { "migrate": "pnpm build && npx tsx scripts/Migrate.ts --dry" } }`)},
		{name: "a module preloaded with --import", subject: "source/Preload.mts", source: noLoadTimeWorkWork,
			files: manifest(`{ "scripts": { "start": "node --import ./source/Preload.mts ./bin/Orders.mts" } }`)},
		{name: "a module preloaded with --require=", subject: "source/Register.ts", source: noLoadTimeWorkWork,
			files: manifest(`{ "scripts": { "start": "node --require=./source/Register.ts ./bin/Orders.mts" } }`)},
		{name: "a postinstall's direct target", subject: "scripts/Link.mts", source: noLoadTimeWorkWork,
			files: manifest(`{ "scripts": { "postinstall": "node scripts/Link.mts && node scripts/Other.mts" } }`)},
		{name: "a module NODE_OPTIONS preloads", subject: "source/Child.mts", source: noLoadTimeWorkWork,
			files: manifest(`{ "scripts": { "test": "NODE_OPTIONS='--import ./source/Child.mts' vitest run" } }`)},
		{name: "a main read from a nested package.json's folder", subject: "tools/Tool.ts",
			source: noLoadTimeWorkWork, files: map[string]string{"tools/package.json": `{ "main": "Tool.ts" }`}},
		{name: "a script's argument after its target", subject: "source/Orders.ts", source: noLoadTimeWorkWork,
			files:   manifest(`{ "scripts": { "start": "node ./bin/Orders.mts ./source/Orders.ts" } }`),
			wantIds: refused},
		{name: "a file another program's script names", subject: "source/Orders.ts", source: noLoadTimeWorkWork,
			files: manifest(`{ "scripts": { "lint": "cohere ./source/Orders.ts" } }`), wantIds: refused},
		{name: "a file a pattern export covers", subject: "source/Orders.ts", source: noLoadTimeWorkWork,
			files: manifest(`{ "exports": { "./*": "./source/*.ts" } }`), wantIds: refused},
		{name: "a nested package.json's main read from the root", subject: "Tool.ts", source: noLoadTimeWorkWork,
			files:   map[string]string{"tools/package.json": `{ "main": "Tool.ts" }`, "tools/Tool.ts": "export {};\n"},
			wantIds: refused},
	})
}

// TestCorrectnessNoLoadTimeWorkLeavesWhatAnEntryImportsBare: a module whose every importer is a bare import from an
// entry is that entry's work, followed through such modules, and a module imported any other way, or bare from a
// module that is no entry, is judged.
func TestCorrectnessNoLoadTimeWorkLeavesWhatAnEntryImportsBare(test *testing.T) {
	test.Parallel()
	const environment = "libraries/nexus/source/environment/EnterTestEnvironment.ts"
	const tripwires = "libraries/nexus/source/environment/TestTripwires.ts"
	testModule := "import '@nexus/source/environment/EnterTestEnvironment';\nexport const Test = {};\n"
	refused := []string{noLoadTimeWorkBranch}
	runNoLoadTimeWorkCases(test, []noLoadTimeWorkCase{
		{name: "a module the Test module imports bare", subject: environment, source: noLoadTimeWorkWork,
			files: map[string]string{noLoadTimeWorkTestModule: testModule}},
		{name: "a module imported bare by one imported bare", subject: tripwires, source: noLoadTimeWorkWork,
			files: map[string]string{
				noLoadTimeWorkTestModule: testModule,
				environment:              "import './TestTripwires';\nexport {};\n",
			}},
		{name: "a module a worker's main imports bare", subject: "workers/orders/OrdersSetup.ts",
			source: noLoadTimeWorkWork,
			files:  map[string]string{noLoadTimeWorkWorkerEntry: "import './OrdersSetup';\nexport {};\n"}},
		{name: "a module an entry imports bare and another imports by name", subject: environment,
			source: noLoadTimeWorkWork + "export const Entered = true;\n", files: map[string]string{
				noLoadTimeWorkTestModule: testModule,
				"source/orders/Reader.ts": "import { Entered } from " +
					"'@nexus/source/environment/EnterTestEnvironment';\nexport const Read = Entered;\n",
			}, wantIds: refused},
		{name: "a module imported bare by an entry and by a module that is none", subject: environment,
			source: noLoadTimeWorkWork, files: map[string]string{
				noLoadTimeWorkTestModule:  testModule,
				"source/orders/Reader.ts": "import '@nexus/source/environment/EnterTestEnvironment';\nexport {};\n",
			}, wantIds: refused},
		{name: "a module imported bare by a module that is no entry", subject: tripwires,
			source: noLoadTimeWorkWork,
			files:  map[string]string{environment: "import './TestTripwires';\nexport {};\n"}, wantIds: refused},
		{name: "a module nothing imports", subject: environment, source: noLoadTimeWorkWork, wantIds: refused},
		{name: "a module an entry loads with import()", subject: environment, source: noLoadTimeWorkWork,
			files: map[string]string{noLoadTimeWorkTestModule: "await import(" +
				"'@nexus/source/environment/EnterTestEnvironment');\n" +
				"export const Test = {};\n"}},
		{name: "a module loaded with import() by a module that is no entry", subject: environment,
			source: noLoadTimeWorkWork, files: map[string]string{"source/orders/Reader.ts": "export const Read = " +
				"await import('@nexus/source/environment/EnterTestEnvironment');\n"}, wantIds: refused},
	})
}

// TestCorrectnessNoLoadTimeWorkLeavesAScript: a file that exports nothing and that no module imports statically runs
// only because something starts it on purpose, so it is left; one export, or one static import of it, makes it a
// module that is judged.
func TestCorrectnessNoLoadTimeWorkLeavesAScript(test *testing.T) {
	test.Parallel()
	const script = "scripts/Spawned.ts"
	refused := []string{noLoadTimeWorkBranch}
	runNoLoadTimeWorkCases(test, []noLoadTimeWorkCase{
		{name: "a file that exports nothing and nothing imports", subject: script, source: noLoadTimeWorkWork,
			exportsNothing: true},
		{name: "the same file loaded only by import()", subject: script, source: noLoadTimeWorkWork,
			exportsNothing: true, files: map[string]string{
				"source/orders/Runner.ts": "export const run = () => import('../../scripts/Spawned');\n",
			}},
		{name: "the same file with one export", subject: script,
			source: noLoadTimeWorkWork + "export const Started = true;\n", exportsNothing: true, wantIds: refused},
		{name: "the same file with an export default", subject: script,
			source: noLoadTimeWorkWork + "export default build;\n", exportsNothing: true, wantIds: refused},
		{name: "the same file imported bare by another module", subject: script, source: noLoadTimeWorkWork,
			exportsNothing: true, files: map[string]string{
				"source/orders/Reader.ts": "import '../../scripts/Spawned';\nexport {};\n",
			}, wantIds: refused},
		{name: "the same file re-exported with export *", subject: script, source: noLoadTimeWorkWork,
			exportsNothing: true, files: map[string]string{
				"source/orders/Reader.ts": "export * from '../../scripts/Spawned';\n",
			}, wantIds: refused},
		{name: "the same file re-exported with export {} from", subject: script, source: noLoadTimeWorkWork,
			exportsNothing: true, files: map[string]string{
				"source/orders/Reader.ts": "export {} from '../../scripts/Spawned';\n",
			}, wantIds: refused},
		{name: "the same file imported with import x = require", subject: script, source: noLoadTimeWorkWork,
			exportsNothing: true, files: map[string]string{
				"source/orders/Reader.ts": "import Spawned = require('../../scripts/Spawned');\n" +
					"export const Read = Spawned;\n",
			}, wantIds: refused},
	})
}
