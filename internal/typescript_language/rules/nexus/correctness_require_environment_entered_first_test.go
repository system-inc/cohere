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

// The fixture's Enter modules and the other modules a case imports, each where the program's `paths` map its name.
const (
	entryEnterBuildFile            = "libraries/nexus/source/environment/EnterBuildEnvironment.ts"
	entryEnterCloudflareWorkerFile = "libraries/nexus/source/environment/EnterCloudflareWorkerEnvironment.ts"
	entryEnterWebBrowserFile       = "libraries/nexus/source/environment/EnterWebBrowserEnvironment.ts"
)

// environmentEnteredFirstTsconfig is a Structure project that reaches Nexus and Structure by their aliases, with TSX
// files, as a Next project is.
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
		"paths": { "@nexus/*": ["./libraries/nexus/*"], "@structure/*": ["./libraries/structure/*"] }
	},
	"include": ["**/*.ts", "**/*.tsx"]
}`

// environmentEnteredFirstVerbatimTsconfig is the same project under `verbatimModuleSyntax`, which keeps an import
// naming only bindings marked `type` as a load.
var environmentEnteredFirstVerbatimTsconfig = strings.Replace(environmentEnteredFirstTsconfig, `"strict": true,`,
	`"strict": true,
		"verbatimModuleSyntax": true,`, 1)

// The lines a case's source is written from: each Enter module's import as an entry writes it, and an import of
// Structure's.
const (
	entryEnterBuild            = "import '@nexus/source/environment/EnterBuildEnvironment';\n"
	entryEnterCloudflareWorker = "import '@nexus/source/environment/EnterCloudflareWorkerEnvironment';\n"
	entryEnterWebBrowser       = "import '@nexus/source/environment/EnterWebBrowserEnvironment';\n"
	entryStructureImport       = "import { RootLayout } from '@structure/source/layouts/RootLayout';\n"
	entryBody                  = "export const Entry = RootLayout;\n"
	entryTypeOnlyImport        = "import type { RootLayoutType } from '@structure/source/layouts/RootLayout';\n"
	entryTypeSpecifierImport   = "import { type RootLayoutType } from '@structure/source/layouts/RootLayout';\n"
)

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

// TestCorrectnessRequireEnvironmentEnteredFirstJudgesEachEntryNextStarts: every entry Next starts on its own, and a
// Worker's main, reports when it imports no Enter module first.
func TestCorrectnessRequireEnvironmentEnteredFirstJudgesEachEntryNextStarts(test *testing.T) {
	test.Parallel()
	next := []string{environmentEnteredFirstNextEntry}
	unentered := entryStructureImport + entryBody
	runEnvironmentEnteredFirstCases(test, []environmentEnteredFirstCase{
		{name: "a root layout", subject: "app/layout.tsx", source: unentered, wantIds: next},
		{name: "a root layout that imports nothing", subject: "app/layout.tsx", source: "export const Entry = 1;\n",
			wantIds: next},
		{name: "a route group's root layout under an app with none", subject: "app/(main)/layout.tsx",
			source: unentered, wantIds: next},
		{name: "a root layout under src's app", subject: "src/app/layout.tsx", source: unentered, wantIds: next},
		{name: "global-error", subject: "app/global-error.tsx", source: "'use client';\n" + unentered,
			wantIds: next},
		{name: "a route handler", subject: "app/api/orders/route.ts", source: unentered, wantIds: next},
		{name: "a sitemap", subject: "app/sitemap.ts", source: unentered, wantIds: next},
		{name: "robots", subject: "app/robots.ts", source: unentered, wantIds: next},
		{name: "a manifest", subject: "app/manifest.ts", source: unentered, wantIds: next},
		{name: "an icon", subject: "app/icon.tsx", source: unentered, wantIds: next},
		{name: "a numbered icon", subject: "app/icon1.tsx", source: unentered, wantIds: next},
		{name: "an apple icon", subject: "app/apple-icon.tsx", source: unentered, wantIds: next},
		{name: "an Open Graph image", subject: "app/opengraph-image.tsx", source: unentered, wantIds: next},
		{name: "a numbered Twitter image in a segment", subject: "app/blog/twitter-image2.tsx", source: unentered,
			wantIds: next},
		{name: "middleware at the root", subject: "middleware.ts", source: unentered, wantIds: next},
		{name: "proxy at the root", subject: "proxy.ts", source: unentered, wantIds: next},
		{name: "middleware in src", subject: "src/middleware.ts", source: unentered, wantIds: next},
		{name: "the browser's entry", subject: "instrumentation-client.ts", source: unentered, wantIds: next},
		{name: "a Worker's main", subject: entryWorkerMainFile, source: unentered,
			wantIds: []string{environmentEnteredFirstWorkerMain}},
	})
}

// TestCorrectnessRequireEnvironmentEnteredFirstLeavesWhatNextRendersInsideAnEntry: a nested layout, a page and every
// file Next renders inside a root layout's route module is no entry, nor is a project entry's name anywhere but the
// root or src, nor a route's name outside an app directory, nor instrumentation, nor a module beside a Worker's main.
func TestCorrectnessRequireEnvironmentEnteredFirstLeavesWhatNextRendersInsideAnEntry(test *testing.T) {
	test.Parallel()
	unentered := entryStructureImport + entryBody
	rootLayout := map[string]string{"app/layout.tsx": entryEnterBuild + unentered}
	runEnvironmentEnteredFirstCases(test, []environmentEnteredFirstCase{
		{name: "a nested layout", subject: "app/shop/layout.tsx", source: unentered, files: rootLayout},
		{name: "a layout two segments below the root layout", subject: "app/shop/sale/layout.tsx",
			source: unentered, files: rootLayout},
		{name: "a route group's layout under the app's own", subject: "app/(main)/layout.tsx", source: unentered,
			files: rootLayout},
		{name: "a layout in a route group's segment", subject: "app/(main)/shop/layout.tsx", source: unentered,
			files: map[string]string{"app/(main)/layout.tsx": entryEnterBuild + unentered}},
		{name: "a route group's layout under src's app", subject: "src/app/(main)/layout.tsx", source: unentered,
			files: map[string]string{"src/app/layout.tsx": entryEnterBuild + unentered}},
		{name: "a page", subject: "app/page.tsx", source: unentered},
		{name: "a template", subject: "app/template.tsx", source: unentered},
		{name: "not-found", subject: "app/not-found.tsx", source: unentered},
		{name: "an error boundary", subject: "app/error.tsx", source: "'use client';\n" + unentered},
		{name: "loading", subject: "app/loading.tsx", source: unentered},
		{name: "instrumentation", subject: "instrumentation.ts", source: unentered},
		{name: "middleware deep in a module", subject: "source/network/middleware.ts", source: unentered},
		{name: "the browser's entry name deep in a module", subject: "source/client/instrumentation-client.ts",
			source: unentered},
		{name: "a route's name outside an app directory", subject: "source/orders/route.ts", source: unentered},
		{name: "a layout outside an app directory", subject: "source/layouts/layout.tsx", source: unentered},
		{name: "a module beside a Worker's main", subject: "workers/orders/OrdersRoutes.ts", source: unentered},
	})
}

// TestCorrectnessRequireEnvironmentEnteredFirstReadsTheFirstStatementThatLoadsAModule: the entry's first statement that
// loads a module is a side-effect import of its Enter module, written by its name; anything else first reports, and
// the import first, after a directive and comments, is quiet.
func TestCorrectnessRequireEnvironmentEnteredFirstReadsTheFirstStatementThatLoadsAModule(test *testing.T) {
	test.Parallel()
	next := []string{environmentEnteredFirstNextEntry}
	worker := []string{environmentEnteredFirstWorkerMain}
	const layout = "app/layout.tsx"
	const route = "app/api/orders/route.ts"
	runEnvironmentEnteredFirstCases(test, []environmentEnteredFirstCase{
		{name: "the Enter import below another", subject: layout,
			source: entryStructureImport + entryEnterBuild + entryBody, wantIds: next},
		{name: "a namespace import of the Enter module", subject: layout,
			source: "import * as Entered from '@nexus/source/environment/EnterBuildEnvironment';\n" +
				entryStructureImport + entryBody + "export const Read = Entered;\n", wantIds: next},
		{name: "an import of the Enter module with empty braces", subject: layout,
			source: "import {} from '@nexus/source/environment/EnterBuildEnvironment';\n" + entryStructureImport +
				entryBody, wantIds: next},
		{name: "an import of type-only bindings before it under verbatimModuleSyntax", subject: layout,
			source: entryTypeSpecifierImport + entryEnterBuild + entryStructureImport + entryBody +
				"export type Read = RootLayoutType;\n",
			files: map[string]string{"tsconfig.json": environmentEnteredFirstVerbatimTsconfig}, wantIds: next},
		{name: "a re-export before it", subject: layout,
			source:  "export { RootLayout } from '@structure/source/layouts/RootLayout';\n" + entryEnterBuild,
			wantIds: next},
		{name: "an import x = require before it", subject: layout,
			source: "import Layouts = require('@structure/source/layouts/RootLayout');\n" + entryEnterBuild +
				"export const Entry = Layouts;\n", wantIds: next},
		{name: "a relative path to the Enter module", subject: layout,
			source: "import '../libraries/nexus/source/environment/EnterBuildEnvironment';\n" +
				entryStructureImport + entryBody, wantIds: next},
		{name: "middleware entering the Worker's world itself", subject: "middleware.ts",
			source: entryEnterCloudflareWorker + entryStructureImport + entryBody, wantIds: next},
		{name: "a route entering the browser's world", subject: route,
			source: entryEnterWebBrowser + entryStructureImport + entryBody, wantIds: next},
		{name: "a Worker's main entering the build's world", subject: entryWorkerMainFile,
			source: entryEnterBuild + entryStructureImport + entryBody, wantIds: worker},

		{name: "a root layout entering first under its description", subject: layout,
			source: "/*\n * The root layout.\n */\n\n// Dependencies - Nexus\n" + entryEnterBuild +
				"\n// Dependencies - Structure\n" + entryStructureImport + "\n" + entryBody},
		{name: "global-error entering first below its directive", subject: "app/global-error.tsx",
			source: "'use client';\n" + entryEnterBuild + entryStructureImport + entryBody},
		{name: "a type-only import before it", subject: layout, source: entryTypeOnlyImport + entryEnterBuild +
			entryStructureImport + entryBody + "export type Read = RootLayoutType;\n"},
		{name: "an import of type-only bindings before it", subject: layout, source: entryTypeSpecifierImport +
			entryEnterBuild + entryStructureImport + entryBody + "export type Read = RootLayoutType;\n"},
		{name: "a type-only re-export before it", subject: layout,
			source: "export type { RootLayoutType } from '@structure/source/layouts/RootLayout';\n" + entryEnterBuild},
		{name: "a declaration before the first import", subject: route,
			source: "export const dynamic = 'force-dynamic';\n" + entryEnterBuild + entryStructureImport + entryBody},
		{name: "a route entering first", subject: route, source: entryEnterBuild + entryStructureImport + entryBody},
		{name: "proxy entering first", subject: "proxy.ts", source: entryEnterBuild + entryStructureImport + entryBody},
		{name: "the browser's entry through the build", subject: "instrumentation-client.ts",
			source: entryEnterBuild + entryStructureImport + entryBody},
		{name: "the browser's entry through its own world", subject: "instrumentation-client.ts",
			source: entryEnterWebBrowser + entryStructureImport + entryBody},
		{name: "a Worker's main entering first", subject: entryWorkerMainFile,
			source: entryEnterCloudflareWorker + entryStructureImport + entryBody},
	})
}

// TestCorrectnessRequireEnvironmentEnteredFirstJudgesOnlyWhereNexusHasTheModule: an entry is judged only where the
// program's Nexus has the Enter module it would import, each half by its own module.
func TestCorrectnessRequireEnvironmentEnteredFirstJudgesOnlyWhereNexusHasTheModule(test *testing.T) {
	test.Parallel()
	unentered := entryStructureImport + entryBody
	runEnvironmentEnteredFirstCases(test, []environmentEnteredFirstCase{
		{name: "a root layout on a Nexus with no EnterBuildEnvironment", subject: "app/layout.tsx",
			source: unentered, without: []string{entryEnterBuildFile}},
		{name: "a Worker's main on a Nexus with no EnterCloudflareWorkerEnvironment",
			subject: entryWorkerMainFile, source: unentered,
			without: []string{entryEnterCloudflareWorkerFile}},
		{name: "a Worker's main on a Nexus with no EnterBuildEnvironment", subject: entryWorkerMainFile,
			source: unentered, without: []string{entryEnterBuildFile},
			wantIds: []string{environmentEnteredFirstWorkerMain}},
		{name: "a root layout on a Nexus with no EnterCloudflareWorkerEnvironment", subject: "app/layout.tsx",
			source: unentered, without: []string{entryEnterCloudflareWorkerFile},
			wantIds: []string{environmentEnteredFirstNextEntry}},
	})
}

// environmentEnteredFirstFixCase is one entry and the text its fix writes.
type environmentEnteredFirstFixCase struct {
	name    string
	subject string
	source  string
	fixed   string
}

// environmentEnteredFirstFixCases are the fix's placements, each in a file written as the organized rendering writes
// one, so the organizer and the formatter have nothing of their own to say about the fixed file: under a file's
// description, below a directive, beside an import of Nexus's own, in a file that imports nothing, and a Worker's main.
var environmentEnteredFirstFixCases = []environmentEnteredFirstFixCase{
	{
		name:    "under the file's description",
		subject: "app/layout.tsx",
		source: "/*\n * The root layout.\n */\n\n// Dependencies - Structure\n" + entryStructureImport + "\n" +
			entryBody,
		fixed: "/*\n * The root layout.\n */\n\n// Dependencies - Nexus\n" + entryEnterBuild +
			"\n// Dependencies - Structure\n" + entryStructureImport + "\n" + entryBody,
	},
	{
		name:    "below a directive",
		subject: "app/global-error.tsx",
		source: "'use client'; // Uses client-only features\n\n// Dependencies - Structure\n" + entryStructureImport +
			"\n" + entryBody,
		fixed: "'use client'; // Uses client-only features\n\n// Dependencies - Nexus\n" + entryEnterBuild +
			"\n// Dependencies - Structure\n" + entryStructureImport + "\n" + entryBody,
	},
	{
		name:    "above an import of Nexus's own",
		subject: "app/api/orders/route.ts",
		source: "// Dependencies - Nexus\nimport { Instant } from '@nexus/source/time/Instant';\n\n" +
			"// Dependencies - Structure\n" + entryStructureImport + "\nexport const Entry = [RootLayout, Instant];\n",
		fixed: "// Dependencies - Nexus\n" + entryEnterBuild + "\n// Dependencies - Nexus\n" +
			"import { Instant } from '@nexus/source/time/Instant';\n\n// Dependencies - Structure\n" +
			entryStructureImport + "\nexport const Entry = [RootLayout, Instant];\n",
	},
	{
		name:    "in a file that imports nothing",
		subject: "app/sitemap.ts",
		source:  "export const Entry = 1;\n",
		fixed:   "// Dependencies - Nexus\n" + entryEnterBuild + "\nexport const Entry = 1;\n",
	},
	{
		name:    "in a Worker's main",
		subject: entryWorkerMainFile,
		source:  "// Dependencies - Structure\n" + entryStructureImport + "\n" + entryBody,
		fixed: "// Dependencies - Nexus\n" + entryEnterCloudflareWorker + "\n// Dependencies - Structure\n" +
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
			entryCase := environmentEnteredFirstCase{subject: fixCase.subject, source: fixCase.source}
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
			files := environmentEnteredFirstProgramFiles(
				environmentEnteredFirstCase{subject: fixCase.subject, source: fixCase.source})
			before := rule_testing.RunTypedFiles(test, structure.ConsistencyRequireOrganizedImports, files,
				fixCase.subject)
			rule_testing.ExpectClean(test, before)
			files[fixCase.subject] = fixCase.fixed
			organized := rule_testing.RunTypedFiles(test, structure.ConsistencyRequireOrganizedImports, files,
				fixCase.subject)
			rule_testing.ExpectClean(test, organized)
			formatted, formatError := javascript.Format(fixCase.subject, fixCase.fixed,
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

// TestCorrectnessRequireEnvironmentEnteredFirstFixDeclines: an entry that imports its Enter module further down, or a
// script, gets the finding with no fix, under a note saying why.
func TestCorrectnessRequireEnvironmentEnteredFirstFixDeclines(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name   string
		source string
		note   string
	}{
		{name: "the Enter import below another", source: entryStructureImport + entryEnterBuild + entryBody,
			note: "no fix: the file imports the module below another import"},
	}
	for _, declineCase := range cases {
		test.Run(declineCase.name, func(test *testing.T) {
			test.Parallel()
			result := runEnvironmentEnteredFirst(test,
				environmentEnteredFirstCase{subject: "app/layout.tsx", source: declineCase.source})
			rule_testing.ExpectFindings(test, result, environmentEnteredFirstNextEntry)
			if len(result.Diagnostics[0].Fixes) != 0 {
				test.Fatalf("want no fix, got %d", len(result.Diagnostics[0].Fixes))
			}
			if result.Notes[declineCase.note] != 1 {
				test.Fatalf("want the note %q once, got %v", declineCase.note, result.Notes)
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
	rule_testing.RunTypedFilesWithOptionsFor(test, probe, files, "app/shop/layout.tsx", environmentEnteredFirstOptions)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// The fingerprint is what a file's verdict reads beyond the file, proven both ways: a layout added or removed, which
// decides whether another layout is a root, and an Enter module mapped or not move it; an edit inside a layout or a
// module, or a file that is no layout, leaves it.
func TestCorrectnessRequireEnvironmentEnteredFirstFingerprintsTheLayoutsAndTheModules(test *testing.T) {
	test.Parallel()
	base := environmentEnteredFirstFiles()
	base["app/layout.tsx"] = entryEnterBuild + entryStructureImport + entryBody
	base["app/shop/layout.tsx"] = entryStructureImport + entryBody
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

	moves := map[string]map[string]string{
		"the root layout removed":           without("app/layout.tsx"),
		"a layout added":                    with("app/shop/(sale)/layout.tsx", entryBody),
		"EnterBuildEnvironment removed":     without(entryEnterBuildFile),
		"the Worker's Enter module removed": without(entryEnterCloudflareWorkerFile),
	}
	// The root layout moved into a route group: as many layouts, in another folder.
	moved := without("app/layout.tsx")
	moved["app/(main)/layout.tsx"] = base["app/layout.tsx"]
	moves["the root layout moved into a route group"] = moved
	for name, files := range moves {
		if environmentEnteredFirstFingerprintOf(test, files) == original {
			test.Errorf("%s left the fingerprint unchanged, so a stale finding would replay", name)
		}
	}

	holds := map[string]map[string]string{
		"a layout's own text edited":    with("app/layout.tsx", entryStructureImport+entryBody),
		"an Enter module's text edited": with(entryEnterBuildFile, "export const Entered = true;\n"),
		"a page added":                  with("app/shop/page.tsx", entryBody),
		"a layout outside an app":       with("source/layouts/layout.tsx", entryBody),
	}
	for name, files := range holds {
		if environmentEnteredFirstFingerprintOf(test, files) != original {
			test.Errorf("%s moved the fingerprint, so files whose verdict cannot change would not replay", name)
		}
	}
}
