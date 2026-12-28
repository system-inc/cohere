package nexus

import (
	"crypto/sha256"
	"maps"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/format/javascript"
	"github.com/system-inc/cohere/internal/settings/workerd"
	"github.com/system-inc/cohere/internal/testing/format_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/structure"
)

// entryWorkerMainFile is the fixture's Worker's `main`, as its wrangler config names it.
const entryWorkerMainFile = "workers/orders/OrdersWorkerMain.ts"

// The fixture's Enter modules and its Base's preload, each where the program's `paths` map its name.
const (
	entryEnterBuildFile            = "libraries/nexus/source/environment/EnterBuildEnvironment.ts"
	entryEnterCloudflareWorkerFile = "libraries/nexus/source/environment/EnterCloudflareWorkerEnvironment.ts"
	entryEnterWebBrowserFile       = "libraries/nexus/source/environment/EnterWebBrowserEnvironment.ts"
	entryWorkerPreloadFile         = "libraries/base/source/worker/startup/WorkerPreload.ts"
	entryFoundationPreloadFile     = "libraries/base/source/foundation/startup/WorkerPreload.ts"
)

// environmentEnteredFirstTsconfig is a project that reaches Nexus, Base and Structure by their aliases, with TSX files,
// as a Next project with a Worker beside it is.
const environmentEnteredFirstTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"module": "ESNext",
		"moduleResolution": "bundler",
		"moduleDetection": "force",
		"allowImportingTsExtensions": true,
		"noEmit": true,
		"types": [],
		"paths": {
			"@nexus/*": ["./libraries/nexus/*"],
			"@base/*": ["./libraries/base/*"],
			"@structure/*": ["./libraries/structure/*"]
		}
	},
	"include": ["**/*.ts", "**/*.tsx"]
}`

// environmentEnteredFirstVerbatimTsconfig is the same project under `verbatimModuleSyntax`, which keeps an import
// naming only bindings marked `type` as a load.
var environmentEnteredFirstVerbatimTsconfig = strings.Replace(environmentEnteredFirstTsconfig, `"strict": true,`,
	`"strict": true,
		"verbatimModuleSyntax": true,`, 1)

// The lines a case's source is written from: each Enter module's import and the preload's as an entry writes it, and an
// import of Structure's.
const (
	entryEnterBuild            = "import '@nexus/source/environment/EnterBuildEnvironment';\n"
	entryEnterCloudflareWorker = "import '@nexus/source/environment/EnterCloudflareWorkerEnvironment';\n"
	entryEnterWebBrowser       = "import '@nexus/source/environment/EnterWebBrowserEnvironment';\n"
	entryWorkerPreload         = "import '@base/source/worker/startup/WorkerPreload';\n"
	entryFoundationPreload     = "import '@base/source/foundation/startup/WorkerPreload';\n"
	entryStructureImport       = "import { RootLayout } from '@structure/source/layouts/RootLayout';\n"
	entryBody                  = "export const Entry = RootLayout;\n"
	entryTypeOnlyImport        = "import type { RootLayoutType } from '@structure/source/layouts/RootLayout';\n"
	entryTypeSpecifierImport   = "import { type RootLayoutType } from '@structure/source/layouts/RootLayout';\n"
)

// entryPreloadBody is what a preload does beside entering, with the import it does it through.
const entryPreloadBody = "import { Instant } from '@nexus/source/time/Instant';\n\nexport const Prepared = Instant;\n"

// environmentEnteredFirstFiles are the program's files every case holds beside its own: Nexus's three Enter modules
// and the Structure and Nexus modules a case imports.
func environmentEnteredFirstFiles() map[string]string {
	return map[string]string{
		"tsconfig.json":                          environmentEnteredFirstTsconfig,
		entryEnterBuildFile:                      "export {};\n",
		entryEnterCloudflareWorkerFile:           "export {};\n",
		entryEnterWebBrowserFile:                 "export {};\n",
		"libraries/nexus/source/time/Instant.ts": "export const Instant = 1;\n",
		"libraries/structure/source/layouts/RootLayout.ts": "export const RootLayout = 1;\n" +
			"export type RootLayoutType = number;\n",
	}
}

// environmentEnteredFirstOptions are the options the run would hand the rule for the fixture: its one Worker.
func environmentEnteredFirstOptions(directory string) WorkersOptions {
	return WorkersOptions{
		ProjectRoot: directory,
		Workers: []workerd.Worker{{
			Configuration: directory + "/workers/orders/wrangler.toml",
			Entry:         directory + "/" + entryWorkerMainFile,
		}},
	}
}

// environmentEnteredFirstCase is one source at subject, beside the program's other files, less the ones without
// names, and the findings it gives, none where it is silent.
type environmentEnteredFirstCase struct {
	name    string
	subject string
	source  string
	files   map[string]string
	without []string
	wantIds []string
}

// environmentEnteredFirstProgramFiles are a case's program: the shared files, its own, less the ones it goes without,
// and its subject.
func environmentEnteredFirstProgramFiles(entryCase environmentEnteredFirstCase) map[string]string {
	files := environmentEnteredFirstFiles()
	maps.Copy(files, entryCase.files)
	for _, name := range entryCase.without {
		delete(files, name)
	}
	files[entryCase.subject] = entryCase.source
	return files
}

// runEnvironmentEnteredFirst runs the rule on a case's subject under the fixture's Worker.
func runEnvironmentEnteredFirst(test *testing.T, entryCase environmentEnteredFirstCase) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithOptionsFor(test, CorrectnessRequireEnvironmentEnteredFirst,
		environmentEnteredFirstProgramFiles(entryCase), entryCase.subject, environmentEnteredFirstOptions)
}

// runEnvironmentEnteredFirstCases runs each case and expects its findings, or none.
func runEnvironmentEnteredFirstCases(test *testing.T, cases []environmentEnteredFirstCase) {
	test.Helper()
	for _, entryCase := range cases {
		test.Run(entryCase.name, func(test *testing.T) {
			test.Parallel()
			result := runEnvironmentEnteredFirst(test, entryCase)
			if len(entryCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, entryCase.wantIds...)
		})
	}
}

// TestCorrectnessRequireEnvironmentEnteredFirstLeavesEachFileNextStarts: a file Next starts on its own passes without
// the import that enters and with it, first or further down, so neither has a finding or a fix.
func TestCorrectnessRequireEnvironmentEnteredFirstLeavesEachFileNextStarts(test *testing.T) {
	test.Parallel()
	unentered := entryStructureImport + entryBody
	for name, subject := range map[string]string{
		"a root layout":                         "app/layout.tsx",
		"a route group's root layout":           "app/(main)/layout.tsx",
		"a root layout under src's app":         "src/app/layout.tsx",
		"global-error":                          "app/global-error.tsx",
		"a route handler":                       "app/api/orders/route.ts",
		"a sitemap":                             "app/sitemap.ts",
		"robots":                                "app/robots.ts",
		"a manifest":                            "app/manifest.ts",
		"an icon":                               "app/icon.tsx",
		"a numbered icon":                       "app/icon1.tsx",
		"an apple icon":                         "app/apple-icon.tsx",
		"an Open Graph image":                   "app/opengraph-image.tsx",
		"a numbered Twitter image in a segment": "app/blog/twitter-image2.tsx",
		"middleware at the root":                "middleware.ts",
		"middleware in src":                     "src/middleware.ts",
		"proxy at the root":                     "proxy.ts",
		"instrumentation":                       "instrumentation.ts",
		"the browser's entry":                   "instrumentation-client.ts",
		"a page":                                "app/page.tsx",
	} {
		runEnvironmentEnteredFirstCases(test, []environmentEnteredFirstCase{
			{name: name + " without the import", subject: subject, source: unentered},
			{name: name + " that imports nothing", subject: subject, source: "export const Entry = 1;\n"},
			{name: name + " with it first", subject: subject, source: entryEnterBuild + unentered},
			{name: name + " with it below another", subject: subject,
				source: entryStructureImport + entryEnterBuild + entryBody},
		})
	}
}

// TestCorrectnessRequireEnvironmentEnteredFirstReadsTheFirstStatementThatLoadsAModule: a Worker's main whose first
// statement that loads a module is a side-effect import of the Enter module is quiet, after comments and whatever the
// compiler erases; anything else first reports. A module beside the main is none.
func TestCorrectnessRequireEnvironmentEnteredFirstReadsTheFirstStatementThatLoadsAModule(test *testing.T) {
	test.Parallel()
	reported := []string{"workerMain"}
	const main = entryWorkerMainFile
	runEnvironmentEnteredFirstCases(test, []environmentEnteredFirstCase{
		{name: "no Enter import", subject: main, source: entryStructureImport + entryBody, wantIds: reported},
		{name: "a main that imports nothing", subject: main, source: "export const Entry = 1;\n", wantIds: reported},
		{name: "the Enter import below another", subject: main,
			source: entryStructureImport + entryEnterCloudflareWorker + entryBody, wantIds: reported},
		{name: "a namespace import of the Enter module", subject: main,
			source: "import * as Entered from '@nexus/source/environment/EnterCloudflareWorkerEnvironment';\n" +
				entryStructureImport + entryBody + "export const Read = Entered;\n", wantIds: reported},
		{name: "an import of the Enter module with empty braces", subject: main,
			source: "import {} from '@nexus/source/environment/EnterCloudflareWorkerEnvironment';\n" +
				entryStructureImport + entryBody, wantIds: reported},
		{name: "an import of type-only bindings before it under verbatimModuleSyntax", subject: main,
			source: entryTypeSpecifierImport + entryEnterCloudflareWorker + entryStructureImport + entryBody +
				"export type Read = RootLayoutType;\n",
			files: map[string]string{"tsconfig.json": environmentEnteredFirstVerbatimTsconfig}, wantIds: reported},
		{name: "a re-export before it", subject: main,
			source: "export { RootLayout } from '@structure/source/layouts/RootLayout';\n" +
				entryEnterCloudflareWorker, wantIds: reported},
		{name: "an import x = require before it", subject: main,
			source: "import Layouts = require('@structure/source/layouts/RootLayout');\n" +
				entryEnterCloudflareWorker + "export const Entry = Layouts;\n", wantIds: reported},
		{name: "a main entering the build's world", subject: main,
			source: entryEnterBuild + entryStructureImport + entryBody, wantIds: reported},
		{name: "a main entering the browser's world", subject: main,
			source: entryEnterWebBrowser + entryStructureImport + entryBody, wantIds: reported},

		{name: "the Enter import first", subject: main,
			source: entryEnterCloudflareWorker + entryStructureImport + entryBody},
		{name: "the Enter import first under a description", subject: main,
			source: "/*\n * The orders Worker.\n */\n\n// Dependencies - Nexus\n" + entryEnterCloudflareWorker +
				"\n// Dependencies - Structure\n" + entryStructureImport + "\n" + entryBody},
		{name: "a relative path to the Enter module", subject: main,
			source: "import '../../libraries/nexus/source/environment/EnterCloudflareWorkerEnvironment';\n" +
				entryStructureImport + entryBody},
		{name: "a type-only import before it", subject: main, source: entryTypeOnlyImport +
			entryEnterCloudflareWorker + entryStructureImport + entryBody + "export type Read = RootLayoutType;\n"},
		{name: "an import of type-only bindings before it", subject: main, source: entryTypeSpecifierImport +
			entryEnterCloudflareWorker + entryStructureImport + entryBody + "export type Read = RootLayoutType;\n"},
		{name: "a type-only re-export before it", subject: main,
			source: "export type { RootLayoutType } from '@structure/source/layouts/RootLayout';\n" +
				entryEnterCloudflareWorker},
		{name: "a declaration before the first import", subject: main,
			source: "export const region = 'west';\n" + entryEnterCloudflareWorker + entryStructureImport + entryBody},
		{name: "a module beside a Worker's main", subject: "workers/orders/OrdersRoutes.ts",
			source: entryStructureImport + entryBody},
	})
}

// TestCorrectnessRequireEnvironmentEnteredFirstReadsWhatAPreloadDoes: a main may start with a module that itself enters
// first, whatever that module is called, and one that doesn't, or enters through a second module, is no way in.
func TestCorrectnessRequireEnvironmentEnteredFirstReadsWhatAPreloadDoes(test *testing.T) {
	test.Parallel()
	reported := []string{"workerMain"}
	main := entryWorkerPreload + entryStructureImport + entryBody
	const setupFile = "workers/orders/Setup.ts"
	setup := "import './Setup';\n" + entryStructureImport + entryBody
	preload := func(source string) map[string]string {
		return map[string]string{entryWorkerPreloadFile: source}
	}
	runEnvironmentEnteredFirstCases(test, []environmentEnteredFirstCase{
		{name: "a preload that enters first", subject: entryWorkerMainFile, source: main,
			files: preload(entryEnterCloudflareWorker + entryPreloadBody)},
		{name: "a preload that enters by a relative path", subject: entryWorkerMainFile, source: main,
			files: preload("import '../../../../nexus/source/environment/EnterCloudflareWorkerEnvironment';\n" +
				entryPreloadBody)},
		{name: "a preload that enters after a type-only import", subject: entryWorkerMainFile, source: main,
			files: preload("import type { Instant } from '@nexus/source/time/Instant';\n" + entryEnterCloudflareWorker +
				"export type Prepared = typeof Instant;\n")},
		{name: "a module of the project's own that enters first", subject: entryWorkerMainFile, source: setup,
			files: map[string]string{setupFile: entryEnterCloudflareWorker + entryPreloadBody}},
		{name: "the Enter module and then a preload that doesn't enter", subject: entryWorkerMainFile,
			source: entryEnterCloudflareWorker + main, files: preload(entryPreloadBody)},
		{name: "the Enter module and then a preload that enters", subject: entryWorkerMainFile,
			source: entryEnterCloudflareWorker + main, files: preload(entryEnterCloudflareWorker + entryPreloadBody)},

		{name: "an older preload that doesn't enter", subject: entryWorkerMainFile, source: main,
			files: preload(entryPreloadBody), wantIds: reported},
		{name: "a preload that enters below another import", subject: entryWorkerMainFile, source: main,
			files: preload("import { Instant } from '@nexus/source/time/Instant';\n" + entryEnterCloudflareWorker +
				"export const Prepared = Instant;\n"), wantIds: reported},
		{name: "a preload that enters another world", subject: entryWorkerMainFile, source: main,
			files: preload(entryEnterWebBrowser + entryPreloadBody), wantIds: reported},
		{name: "a preload that imports nothing", subject: entryWorkerMainFile, source: main,
			files: preload("export {};\n"), wantIds: reported},
		{name: "a preload that enters through a second module", subject: entryWorkerMainFile, source: setup,
			files: map[string]string{
				setupFile:              entryWorkerPreload,
				entryWorkerPreloadFile: entryEnterCloudflareWorker + entryPreloadBody,
			}, wantIds: reported},
		{name: "a preload that enters, imported for a name", subject: entryWorkerMainFile,
			source: "import { Prepared } from '@base/source/worker/startup/WorkerPreload';\n" +
				"export const Entry = Prepared;\n",
			files: preload(entryEnterCloudflareWorker + entryPreloadBody), wantIds: reported},
		{name: "a preload that enters, below another import", subject: entryWorkerMainFile,
			source: entryStructureImport + entryWorkerPreload + entryBody,
			files:  preload(entryEnterCloudflareWorker + entryPreloadBody), wantIds: reported},
	})
}

// TestCorrectnessRequireEnvironmentEnteredFirstJudgesOnlyWhereNexusHasTheModule: a main is judged only where the
// program's Nexus has the Enter module for a Worker, whichever others it has.
func TestCorrectnessRequireEnvironmentEnteredFirstJudgesOnlyWhereNexusHasTheModule(test *testing.T) {
	test.Parallel()
	unentered := entryStructureImport + entryBody
	runEnvironmentEnteredFirstCases(test, []environmentEnteredFirstCase{
		{name: "a Nexus with no EnterCloudflareWorkerEnvironment", subject: entryWorkerMainFile, source: unentered,
			without: []string{entryEnterCloudflareWorkerFile}},
		{name: "a Nexus with no EnterBuildEnvironment", subject: entryWorkerMainFile, source: unentered,
			without: []string{entryEnterBuildFile}, wantIds: []string{"workerMain"}},
	})
}

// environmentEnteredFirstFixCase is a Worker's main, the program's other files, and the text the fix writes.
type environmentEnteredFirstFixCase struct {
	name   string
	source string
	files  map[string]string
	fixed  string
}

// environmentEnteredFirstFixCases are the fix's placements, each in a file written as the organized rendering writes
// one, so the organizer and the formatter have nothing of their own to say about the fixed file: at the top, under a
// file's description, beside an import of Nexus's own, in a file that imports nothing, above a preload that doesn't
// enter, and as Base's preload where that enters.
var environmentEnteredFirstFixCases = []environmentEnteredFirstFixCase{
	{
		name:   "at the top",
		source: "// Dependencies - Structure\n" + entryStructureImport + "\n" + entryBody,
		fixed: "// Dependencies - Nexus\n" + entryEnterCloudflareWorker + "\n// Dependencies - Structure\n" +
			entryStructureImport + "\n" + entryBody,
	},
	{
		name: "under the file's description",
		source: "/*\n * The orders Worker.\n */\n\n// Dependencies - Structure\n" + entryStructureImport + "\n" +
			entryBody,
		fixed: "/*\n * The orders Worker.\n */\n\n// Dependencies - Nexus\n" + entryEnterCloudflareWorker +
			"\n// Dependencies - Structure\n" + entryStructureImport + "\n" + entryBody,
	},
	{
		name: "above an import of Nexus's own",
		source: "// Dependencies - Nexus\nimport { Instant } from '@nexus/source/time/Instant';\n\n" +
			"// Dependencies - Structure\n" + entryStructureImport + "\nexport const Entry = [RootLayout, Instant];\n",
		fixed: "// Dependencies - Nexus\n" + entryEnterCloudflareWorker + "\n// Dependencies - Nexus\n" +
			"import { Instant } from '@nexus/source/time/Instant';\n\n// Dependencies - Structure\n" +
			entryStructureImport + "\nexport const Entry = [RootLayout, Instant];\n",
	},
	{
		name:   "in a file that imports nothing",
		source: "export const Entry = 1;\n",
		fixed:  "// Dependencies - Nexus\n" + entryEnterCloudflareWorker + "\nexport const Entry = 1;\n",
	},
	{
		name:   "above a preload that doesn't enter",
		source: "// Dependencies - Base\n" + entryWorkerPreload + "\nexport const Entry = 1;\n",
		files:  map[string]string{entryWorkerPreloadFile: entryPreloadBody},
		fixed: "// Dependencies - Nexus\n" + entryEnterCloudflareWorker + "\n// Dependencies - Base\n" +
			entryWorkerPreload + "\nexport const Entry = 1;\n",
	},
	{
		name:   "as Base's preload where it enters",
		source: "// Dependencies - Structure\n" + entryStructureImport + "\n" + entryBody,
		files:  map[string]string{entryWorkerPreloadFile: entryEnterCloudflareWorker + entryPreloadBody},
		fixed: "// Dependencies - Base\n" + entryWorkerPreload + "\n// Dependencies - Structure\n" +
			entryStructureImport + "\n" + entryBody,
	},
	{
		name:   "as the preload of a Base with a foundation folder",
		source: "// Dependencies - Structure\n" + entryStructureImport + "\n" + entryBody,
		files:  map[string]string{entryFoundationPreloadFile: entryEnterCloudflareWorker + entryPreloadBody},
		fixed: "// Dependencies - Base\n" + entryFoundationPreload + "\n// Dependencies - Structure\n" +
			entryStructureImport + "\n" + entryBody,
	},
}

// TestCorrectnessRequireEnvironmentEnteredFirstFixWritesTheImportFirst: the fix writes the Enter import under its
// header, as the file's first import, and the fixed file reads clean to the rule.
func TestCorrectnessRequireEnvironmentEnteredFirstFixWritesTheImportFirst(test *testing.T) {
	test.Parallel()
	for _, fixCase := range environmentEnteredFirstFixCases {
		test.Run(fixCase.name, func(test *testing.T) {
			test.Parallel()
			entryCase := environmentEnteredFirstCase{
				subject: entryWorkerMainFile, source: fixCase.source, files: fixCase.files,
			}
			rule_testing.ExpectFixedSource(test, runEnvironmentEnteredFirst(test, entryCase), fixCase.fixed)
			entryCase.source = fixCase.fixed
			rule_testing.ExpectClean(test, runEnvironmentEnteredFirst(test, entryCase))
		})
	}
}

// TestCorrectnessRequireEnvironmentEnteredFirstFixSurvivesTheOrganizerAndTheFormatter: the next run's organizer and
// formatter leave each fixed file as the fix wrote it, the import still first, since a side-effect import is a barrier
// the organized rendering keeps where it's written.
func TestCorrectnessRequireEnvironmentEnteredFirstFixSurvivesTheOrganizerAndTheFormatter(test *testing.T) {
	test.Parallel()
	for _, fixCase := range environmentEnteredFirstFixCases {
		test.Run(fixCase.name, func(test *testing.T) {
			test.Parallel()
			files := environmentEnteredFirstProgramFiles(environmentEnteredFirstCase{
				subject: entryWorkerMainFile, source: fixCase.source, files: fixCase.files,
			})
			before := rule_testing.RunTypedFiles(test, structure.ConsistencyRequireOrganizedImports, files,
				entryWorkerMainFile)
			rule_testing.ExpectClean(test, before)
			files[entryWorkerMainFile] = fixCase.fixed
			organized := rule_testing.RunTypedFiles(test, structure.ConsistencyRequireOrganizedImports, files,
				entryWorkerMainFile)
			rule_testing.ExpectClean(test, organized)
			formatted, formatError := javascript.Format(entryWorkerMainFile, fixCase.fixed,
				format_testing.StandardForPrinterTests(), nil)
			if formatError != nil {
				test.Fatalf("formatting the fixed file: %v", formatError)
			}
			if formatted != fixCase.fixed {
				test.Fatalf("the formatter rewrites the fixed file:\n%s\nto:\n%s", fixCase.fixed, formatted)
			}
		})
	}
}

// TestCorrectnessRequireEnvironmentEnteredFirstFixDeclines: a main that enters further down, by the Enter module or by
// a module that enters first, gets the finding with no fix, under a note saying why.
func TestCorrectnessRequireEnvironmentEnteredFirstFixDeclines(test *testing.T) {
	test.Parallel()
	const note = "no fix: an import below another enters already"
	cases := []struct {
		name   string
		source string
	}{
		{name: "the Enter import below another",
			source: entryStructureImport + entryEnterCloudflareWorker + entryBody},
		{name: "a preload that enters below another", source: entryStructureImport + entryWorkerPreload + entryBody},
	}
	for _, declineCase := range cases {
		test.Run(declineCase.name, func(test *testing.T) {
			test.Parallel()
			result := runEnvironmentEnteredFirst(test, environmentEnteredFirstCase{
				subject: entryWorkerMainFile, source: declineCase.source,
				files: map[string]string{entryWorkerPreloadFile: entryEnterCloudflareWorker + entryPreloadBody},
			})
			rule_testing.ExpectFindings(test, result, "workerMain")
			if len(result.Diagnostics[0].Fixes) != 0 {
				test.Fatalf("want no fix, got %d", len(result.Diagnostics[0].Fixes))
			}
			if result.Notes[note] != 1 {
				test.Fatalf("want the note %q once, got %v", note, result.Notes)
			}
		})
	}
}

// environmentEnteredFirstFingerprintOf is the rule's program fingerprint over a fixture under its Worker, read through
// the Program the walk hands the rule, viewed under its own reads.
func environmentEnteredFirstFingerprintOf(test *testing.T, files map[string]string) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := CorrectnessRequireEnvironmentEnteredFirst
	probe.Run = func(ruleContext rule.Context, options rule.Given[WorkersOptions]) rule.Listeners {
		fingerprint = CorrectnessRequireEnvironmentEnteredFirst.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFilesWithOptionsFor(test, probe, files, entryWorkerMainFile, environmentEnteredFirstOptions)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// The fingerprint is what a main's verdict reads beyond the main and the files it imports, proven both ways: whether
// Base's preload enters first, which the fix reads, and whether the Enter module is there move it; any other edit
// inside one of them, and a layout, leave it.
func TestCorrectnessRequireEnvironmentEnteredFirstFingerprintsWhatTheFixReads(test *testing.T) {
	test.Parallel()
	base := environmentEnteredFirstFiles()
	base[entryWorkerMainFile] = entryStructureImport + entryBody
	base[entryWorkerPreloadFile] = entryPreloadBody
	with := func(path string, text string) map[string]string {
		files := maps.Clone(base)
		files[path] = text
		return files
	}
	without := func(path string) map[string]string {
		files := maps.Clone(base)
		delete(files, path)
		return files
	}
	original := environmentEnteredFirstFingerprintOf(test, base)

	for name, files := range map[string]map[string]string{
		"Base's preload entering":           with(entryWorkerPreloadFile, entryEnterCloudflareWorker+entryPreloadBody),
		"the Worker's Enter module removed": without(entryEnterCloudflareWorkerFile),
		"an entering preload in a foundation folder": with(entryFoundationPreloadFile,
			entryEnterCloudflareWorker+entryPreloadBody),
	} {
		if environmentEnteredFirstFingerprintOf(test, files) == original {
			test.Errorf("%s left the fingerprint unchanged, so a stale finding would replay", name)
		}
	}

	for name, files := range map[string]map[string]string{
		"Base's preload edited, still not entering":   with(entryWorkerPreloadFile, "export {};\n"),
		"Base's preload removed, which never entered": without(entryWorkerPreloadFile),
		"the Enter module edited":                     with(entryEnterCloudflareWorkerFile, entryBody),
		"a root layout added":                         with("app/layout.tsx", entryBody),
		"EnterBuildEnvironment removed":               without(entryEnterBuildFile),
	} {
		if environmentEnteredFirstFingerprintOf(test, files) != original {
			test.Errorf("%s moved the fingerprint, so files whose verdict cannot change would not replay", name)
		}
	}
}

// An import can follow another statement on its line, and the one the fix writes then goes between the two.
func TestCorrectnessRequireEnvironmentEnteredFirstReadsAnImportBehindAStatement(test *testing.T) {
	test.Parallel()
	const before = "const started = 1; "
	const after = "import './Setup';\nexport default started;\n"
	entryCase := environmentEnteredFirstCase{
		subject: entryWorkerMainFile, source: before + after,
		files: map[string]string{"workers/orders/Setup.ts": "export {};\n"},
	}
	fixed := before + "// Dependencies - Nexus\n" + entryEnterCloudflareWorker + "\n" + after
	result := runEnvironmentEnteredFirst(test, entryCase)
	rule_testing.ExpectFindings(test, result, "workerMain")
	rule_testing.ExpectFixedSource(test, result, fixed)
	entryCase.source = fixed
	rule_testing.ExpectClean(test, runEnvironmentEnteredFirst(test, entryCase))
}
