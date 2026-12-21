package nexus

import (
	"crypto/sha256"
	"maps"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// enterModuleOutsideEntrySubject is the file each case judges unless it names another, a module of the product.
const enterModuleOutsideEntrySubject = "source/orders/Orders.ts"

// The fixture's Nexus: Environment.ts and its entering function, and the Enter modules a case imports.
const (
	enterEnvironmentFile     = "libraries/nexus/source/environment/Environment.ts"
	enterNodeEnvironmentFile = "libraries/nexus/source/environment/EnterNodeEnvironment.ts"
	enterTestEnvironmentFile = "libraries/nexus/source/environment/EnterTestEnvironment.ts"
	enterProjectNodeFile     = "libraries/structure/source/environment/EnterProjectNodeEnvironment.ts"
)

// The imports a case's source is written from.
const (
	enterNodeImport        = "import '@nexus/source/environment/EnterNodeEnvironment';\n"
	enterProjectNodeImport = "import '@structure/source/environment/EnterProjectNodeEnvironment';\n"
)

// enterModuleOutsideEntryEnters is an Enter module's text, as Nexus writes one: it enters what it names unless an
// environment is entered already.
func enterModuleOutsideEntryEnters(name string) string {
	return "import { enteredEnvironment, enterEnvironment } from '@nexus/source/environment/Environment';\n" +
		"if(enteredEnvironment() === undefined) {\n    enterEnvironment({ name: '" + name + "' });\n}\n"
}

// enterModuleOutsideEntryFiles are the program's files every case holds beside its own: Nexus's Environment.ts, its
// Node, Cloudflare Worker, test and build Enter modules, Structure's Enter module, which builds on Nexus's, and Nexus's
// Test module, which imports the test one first.
func enterModuleOutsideEntryFiles() map[string]string {
	return map[string]string{
		"tsconfig.json": environmentEnteredFirstTsconfig,
		enterEnvironmentFile: "export interface EnvironmentInterface {\n    readonly name: string;\n}\n" +
			"let entered: EnvironmentInterface | undefined;\n" +
			"export function enterEnvironment(environment: EnvironmentInterface): void {\n" +
			"    entered = environment;\n}\n" +
			"export function enteredEnvironment(): EnvironmentInterface | undefined {\n    return entered;\n}\n",
		enterNodeEnvironmentFile:       enterModuleOutsideEntryEnters("Node"),
		entryEnterCloudflareWorkerFile: enterModuleOutsideEntryEnters("CloudflareWorker"),
		enterTestEnvironmentFile:       enterModuleOutsideEntryEnters("Test"),
		entryEnterBuildFile:            "export {};\n",
		enterProjectNodeFile:           enterNodeImport + enterModuleOutsideEntryEnters("ProjectNode"),
		noLoadTimeWorkTestModule: "import '@nexus/source/environment/EnterTestEnvironment';\n" +
			"export const Test = {};\n",
	}
}

// enterModuleOutsideEntryExporting is Nexus's Node Enter module with an export of its own, so a case can import a
// name from it: it still enters as it loads.
var enterModuleOutsideEntryExporting = map[string]string{
	enterNodeEnvironmentFile: enterModuleOutsideEntryEnters("Node") + "export const Entered = true;\n",
}

// enterModuleOutsideEntryCase is one source at subject, or else enterModuleOutsideEntrySubject, beside the program's
// other files, less the ones without names, and the findings it gives, none where it is silent.
type enterModuleOutsideEntryCase struct {
	name    string
	subject string
	source  string
	files   map[string]string
	without []string
	wantIds []string
}

// enterModuleOutsideEntryProgramFiles are a case's program and its subject.
func enterModuleOutsideEntryProgramFiles(enterCase enterModuleOutsideEntryCase) (map[string]string, string) {
	subject := enterCase.subject
	if subject == "" {
		subject = enterModuleOutsideEntrySubject
	}
	files := enterModuleOutsideEntryFiles()
	maps.Copy(files, enterCase.files)
	for _, name := range enterCase.without {
		delete(files, name)
	}
	files[subject] = enterCase.source
	return files, subject
}

// runEnterModuleOutsideEntryCases runs each case under the fixture's Worker and expects its findings, or none.
func runEnterModuleOutsideEntryCases(test *testing.T, cases []enterModuleOutsideEntryCase) {
	test.Helper()
	for _, enterCase := range cases {
		test.Run(enterCase.name, func(test *testing.T) {
			test.Parallel()
			files, subject := enterModuleOutsideEntryProgramFiles(enterCase)
			result := rule_testing.RunTypedFilesWithOptionsFor(test, CorrectnessNoEnterModuleOutsideEntry, files,
				subject, environmentEnteredFirstOptions)
			if len(enterCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, enterCase.wantIds...)
		})
	}
}

// TestCorrectnessNoEnterModuleOutsideEntryRefusesAnEnterModuleImportedFromAModule: a module of the product that imports
// an Enter module bare is refused, whichever library's Enter module it is and however the module names it, and an Enter
// module is told by its top level calling the entering function, however that call is written.
func TestCorrectnessNoEnterModuleOutsideEntryRefusesAnEnterModuleImportedFromAModule(test *testing.T) {
	test.Parallel()
	refused := []string{enterModuleOutsideEntryText.Id}
	const custom = "source/environment/EnterOrders.ts"
	const customImport = "import '../environment/EnterOrders';\n"
	runEnterModuleOutsideEntryCases(test, []enterModuleOutsideEntryCase{
		{name: "Nexus's Node Enter module", source: enterNodeImport + "export const Orders = 1;\n",
			wantIds: refused},
		{name: "Structure's Enter module", source: enterProjectNodeImport + "export const Orders = 1;\n",
			wantIds: refused},
		{name: "an Enter module by a relative path", source: "import " +
			"'../../libraries/nexus/source/environment/EnterNodeEnvironment';\nexport const Orders = 1;\n",
			wantIds: refused},
		{name: "EnterBuildEnvironment, by the identity the paths give it",
			source:  "import '@nexus/source/environment/EnterBuildEnvironment';\nexport const Orders = 1;\n",
			wantIds: refused},
		{name: "an import binding a name from an Enter module",
			source: "import { Entered } from '@nexus/source/environment/EnterNodeEnvironment';\n" +
				"export const Orders = Entered;\n", files: enterModuleOutsideEntryExporting, wantIds: refused},
		{name: "a value re-export of an Enter module", source: "export { Entered } from " +
			"'@nexus/source/environment/EnterNodeEnvironment';\n", files: enterModuleOutsideEntryExporting,
			wantIds: refused},
		{name: "an import x = require of an Enter module", source: "import Entering = require(" +
			"'@nexus/source/environment/EnterNodeEnvironment');\nexport const Orders = Entering;\n",
			wantIds: refused},
		{name: "an import() of an Enter module", source: "export const enter = () => " +
			"import('@nexus/source/environment/EnterNodeEnvironment');\n", wantIds: refused},
		{name: "two Enter modules", source: enterNodeImport + enterProjectNodeImport + "export const Orders = 1;\n",
			wantIds: []string{enterModuleOutsideEntryText.Id, enterModuleOutsideEntryText.Id}},
		{name: "a module entering through a namespace import", source: customImport + "export const Orders = 1;\n",
			files: map[string]string{custom: "import * as Environment from '@nexus/source/environment/Environment';\n" +
				"Environment.enterEnvironment({ name: 'Orders' });\nexport {};\n"}, wantIds: refused},
		{name: "a module entering in a declaration's value", source: customImport + "export const Orders = 1;\n",
			files: map[string]string{custom: "import { enterEnvironment as enter } from " +
				"'@nexus/source/environment/Environment';\nexport const Entered = enter({ name: 'Orders' });\n"},
			wantIds: refused},
	})
}

// TestCorrectnessNoEnterModuleOutsideEntryLeavesAModuleThatEntersNothing: a bare import of a module whose load never
// calls Nexus's entering function is left alone, however like an Enter module it looks.
func TestCorrectnessNoEnterModuleOutsideEntryLeavesAModuleThatEntersNothing(test *testing.T) {
	test.Parallel()
	const custom = "source/environment/EnterOrders.ts"
	const customImport = "import '../environment/EnterOrders';\n"
	runEnterModuleOutsideEntryCases(test, []enterModuleOutsideEntryCase{
		{name: "a module named like EnterBuildEnvironment that the paths don't map",
			source: "import '../environment/EnterBuildEnvironment';\nexport const Orders = 1;\n",
			files:  map[string]string{"source/environment/EnterBuildEnvironment.ts": "export {};\n"}},
		{name: "a module calling a function of its own by the same name", source: customImport +
			"export const Orders = 1;\n", files: map[string]string{custom: "function enterEnvironment(): void {}\n" +
			"enterEnvironment();\nexport {};\n"}},
		{name: "a module entering only in a function it defines", source: customImport + "export const Orders = 1;\n",
			files: map[string]string{custom: "import { enterEnvironment } from " +
				"'@nexus/source/environment/Environment';\n" +
				"export function enter(): void {\n    enterEnvironment({ name: 'Orders' });\n}\n"}},
		{name: "a module entering only in a class it defines", source: customImport + "export const Orders = 1;\n",
			files: map[string]string{custom: "import { enterEnvironment } from " +
				"'@nexus/source/environment/Environment';\n" +
				"export class Enter {\n    static {\n        enterEnvironment({ name: 'Orders' });\n    }\n}\n"}},
		{name: "a stylesheet", source: "import './orders.css';\nexport const Orders = 1;\n"},
		{name: "a type-only import from an Enter module", source: "import type { Entered } from " +
			"'@nexus/source/environment/EnterNodeEnvironment';\nexport type Orders = typeof Entered;\n",
			files: enterModuleOutsideEntryExporting},
		{name: "a type-only re-export of an Enter module", source: "export type { Entered } from " +
			"'@nexus/source/environment/EnterNodeEnvironment';\n", files: enterModuleOutsideEntryExporting},
		{name: "Environment.ts imported by name", source: "import { enterEnvironment } from " +
			"'@nexus/source/environment/Environment';\nexport const Orders = enterEnvironment;\n"},
		{name: "a program whose Nexus has no entering function", source: enterNodeImport + "export const Orders = 1;\n",
			without: []string{enterEnvironmentFile}},
		// The callee of a call on a call's result resolves to no symbol, which is never the entering function, even
		// where the program has none to compare it with.
		{name: "a call with no symbol, where Nexus has no entering function", source: customImport +
			"export const Orders = 1;\n", without: []string{enterEnvironmentFile},
			files: map[string]string{custom: "declare function make(): () => void;\nmake()();\nexport {};\n"}},
	})
}

// TestCorrectnessNoEnterModuleOutsideEntryLeavesAnEntry: an entry, as nexus/correctness-no-load-time-work tells one,
// one of Next's project entries, and another Enter module may each import an Enter module.
func TestCorrectnessNoEnterModuleOutsideEntryLeavesAnEntry(test *testing.T) {
	test.Parallel()
	const worker = "import '@nexus/source/environment/EnterCloudflareWorkerEnvironment';\n"
	runEnterModuleOutsideEntryCases(test, []enterModuleOutsideEntryCase{
		{name: "a Worker's main", subject: entryWorkerMainFile, source: worker + "export default {};\n"},
		{name: "a root layout", subject: "app/layout.tsx", source: enterProjectNodeImport + "export default 1;\n"},
		{name: "a root layout importing EnterBuildEnvironment", subject: "app/layout.tsx",
			source: "import '@nexus/source/environment/EnterBuildEnvironment';\nexport default 1;\n"},
		{name: "a route binding a name from an Enter module", subject: "app/api/orders/route.ts",
			source: "import { Entered } from '@nexus/source/environment/EnterNodeEnvironment';\n" +
				"export const GET = Entered;\n", files: enterModuleOutsideEntryExporting},
		{name: "a route", subject: "app/api/orders/route.ts", source: enterNodeImport + "export const GET = 1;\n"},
		{name: "middleware", subject: "middleware.ts", source: worker + "export const middleware = 1;\n"},
		{name: "proxy in src", subject: "src/proxy.ts", source: worker + "export const proxy = 1;\n"},
		{name: "instrumentation", subject: "instrumentation.ts", source: enterNodeImport +
			"export function register(): void {}\n"},
		{name: "a fixture in a tests folder", subject: "source/graphs/tests/fixtures/EntersTheWorld.ts",
			source: "import '@nexus/source/environment/EnterBuildEnvironment';\nexport default 1;\n"},
		{name: "the same fixture outside a tests folder", subject: "source/graphs/fixtures/EntersTheWorld.ts",
			source:  "import '@nexus/source/environment/EnterBuildEnvironment';\nexport default 1;\n",
			wantIds: []string{enterModuleOutsideEntryText.Id}},
		{name: "a test file", subject: "source/orders/Orders.Test.ts", source: enterNodeImport + "export {};\n"},
		{name: "Nexus's Test module", subject: noLoadTimeWorkTestModule,
			source: "import '@nexus/source/environment/EnterTestEnvironment';\nexport const Test = {};\n"},
		{name: "a module a script preloads", subject: "source/Preload.ts", source: enterNodeImport + "export {};\n",
			files: map[string]string{"package.json": `{ "scripts": { "start": "node --import ` +
				`./source/Preload.ts ./source/Main.ts" } }`}},
		{name: "a script", subject: "scripts/Seed.ts", source: enterNodeImport + "console.log('seeded');\n"},
		// A module imports it, so it is no script, and that module is no entry, so it is none by being started.
		{name: "another Enter module", subject: "libraries/structure/source/environment/EnterProjectWorker.ts",
			source: worker + enterModuleOutsideEntryEnters("ProjectWorker"), files: map[string]string{
				"source/orders/Reader.ts": "import " +
					"'../../libraries/structure/source/environment/EnterProjectWorker';\nexport {};\n",
			}},
		{name: "a build configuration a tool loads by name", subject: "LintConfiguration.ts",
			source: enterNodeImport + "export default [];\n"},
		{name: "a route's name outside an app directory", subject: "source/orders/route.ts",
			source: enterNodeImport + "export const GET = 1;\n", wantIds: []string{enterModuleOutsideEntryText.Id}},
		{name: "a program's main that is imported for its functions", subject: "source/orders/OrdersProgram.ts",
			source: enterNodeImport + "export function run(): void {}\n", files: map[string]string{
				"source/orders/Runner.ts": "import { run } from './OrdersProgram';\nexport const Run = run;\n",
			}, wantIds: []string{enterModuleOutsideEntryText.Id}},
	})
}

// enterModuleOutsideEntryFingerprintOf is the rule's program fingerprint over a fixture under its Worker.
func enterModuleOutsideEntryFingerprintOf(test *testing.T, files map[string]string) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := CorrectnessNoEnterModuleOutsideEntry
	probe.Run = func(ruleContext rule.Context, options rule.Given[WorkersOptions]) rule.Listeners {
		fingerprint = CorrectnessNoEnterModuleOutsideEntry.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFilesWithOptionsFor(test, probe, files, enterModuleOutsideEntrySubject,
		environmentEnteredFirstOptions)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// The fingerprint is the program's entries and Environment.ts's text, proven both ways: a file made an entry, or the
// entering function's module edited, moves it; an edit to a module that changes no entry leaves it.
func TestCorrectnessNoEnterModuleOutsideEntryFingerprintsTheEntriesAndTheEnvironment(test *testing.T) {
	test.Parallel()
	base := enterModuleOutsideEntryFiles()
	base[enterModuleOutsideEntrySubject] = enterNodeImport + "export const Orders = 1;\n"
	with := func(path string, text string) map[string]string {
		files := maps.Clone(base)
		files[path] = text
		return files
	}
	original := enterModuleOutsideEntryFingerprintOf(test, base)
	moves := map[string]map[string]string{
		"a package.json starting the module": with("package.json", `{ "main": "source/orders/Orders.ts" }`),
		"Environment.ts edited": with(enterEnvironmentFile,
			"export function enterEnvironment(): void {}\n"),
	}
	for name, files := range moves {
		if enterModuleOutsideEntryFingerprintOf(test, files) == original {
			test.Errorf("%s left the fingerprint unchanged, so a stale finding would replay", name)
		}
	}
	holds := map[string]map[string]string{
		"the module's own text edited": with(enterModuleOutsideEntrySubject,
			enterNodeImport+"export const Orders = 2;\n"),
	}
	for name, files := range holds {
		if enterModuleOutsideEntryFingerprintOf(test, files) != original {
			test.Errorf("%s moved the fingerprint, so files whose verdict cannot change would not replay", name)
		}
	}
}
