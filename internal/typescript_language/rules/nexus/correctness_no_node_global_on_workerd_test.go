package nexus

import (
	"crypto/sha256"
	"path"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/workerd"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// The fixture's files: two workers' entries, a module both import, and the program's other files.
const (
	workerdApiEntry   = "workers/api/ApiWorkerMain.ts"
	workerdImageEntry = "workers/image/ImageWorkerMain.ts"
	workerdModule     = "source/Region.ts"
	workerdTest       = "source/Region.Test.ts"
)

// workerdTsconfig is a project with no Node types, so a Node global resolves to nothing the program declares, and an
// alias by which a worker can reach a module as wrangler's esbuild would.
const workerdTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"jsx": "preserve",
		"types": [],
		"paths": { "@source/*": ["./source/*"] }
	},
	"include": ["**/*.ts", "**/*.tsx"]
}`

// workerdEntryImporting is an entry that loads module by specifier.
func workerdEntryImporting(specifier string) string {
	return "import { region } from '" + specifier + "';\nexport default { region };\n"
}

// workerdFiles is the fixture's program: the api worker's entry importing the module, the image worker's entry
// importing it too, the module's source, a test of it, and whatever else the case adds.
func workerdFiles(moduleSource string, extra map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json":   workerdTsconfig,
		workerdApiEntry:   workerdEntryImporting("../../source/Region"),
		workerdImageEntry: workerdEntryImporting("@source/Region"),
		workerdModule:     moduleSource,
		workerdTest:       "import { region } from './Region';\nexport const where = process.cwd() + region;\n",
	}
	for name, contents := range extra {
		files[name] = contents
	}
	return files
}

// workerdWorker is a worker whose config sits beside its entry, under the fixture's directory.
func workerdWorker(directory string, entry string, nodeGlobals bool) workerd.Worker {
	return workerd.Worker{
		Configuration: directory + "/" + path.Dir(entry) + "/wrangler.toml",
		Entry:         directory + "/" + entry,
		NodeGlobals:   nodeGlobals,
	}
}

// workerdOptions are the options the run would hand the rule for the fixture: each worker named by its entry, with or
// without Node's globals.
func workerdOptions(workers map[string]bool) func(directory string) WorkersOptions {
	return func(directory string) WorkersOptions {
		options := WorkersOptions{ProjectRoot: directory}
		for _, entry := range []string{workerdApiEntry, workerdImageEntry} {
			if nodeGlobals, present := workers[entry]; present {
				options.Workers = append(options.Workers, workerdWorker(directory, entry, nodeGlobals))
			}
		}
		return options
	}
}

// workerdRun judges subject in the fixture under the given workers.
func workerdRun(test *testing.T, files map[string]string, subject string, workers map[string]bool) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithOptionsFor(test, CorrectnessNoNodeGlobalOnWorkerd, files, subject,
		workerdOptions(workers))
}

// workerdDefining are the options for workers without Node's globals, each named by its entry with the define keys
// its config gives it.
func workerdDefining(workers map[string][]string) func(directory string) WorkersOptions {
	return func(directory string) WorkersOptions {
		options := WorkersOptions{ProjectRoot: directory}
		for _, entry := range []string{workerdApiEntry, workerdImageEntry} {
			if defines, present := workers[entry]; present {
				worker := workerdWorker(directory, entry, false)
				worker.Defines = defines
				options.Workers = append(options.Workers, worker)
			}
		}
		return options
	}
}

// A module a worker's main imports runs on workerd, so its `process` is reported, with the worker named; the same
// module reading nothing of Node's is clean, so the finding is the global's.
func TestCorrectnessNoNodeGlobalOnWorkerdReportsAGlobalInAWorkersModule(test *testing.T) {
	test.Parallel()
	apiOnly := map[string]bool{workerdApiEntry: false}
	rule_testing.ExpectClean(test, workerdRun(test,
		workerdFiles("export const region = 'auto';\n", nil), workerdModule, apiOnly))
	result := workerdRun(test, workerdFiles("export const region = process.env.REGION;\n", nil), workerdModule, apiOnly)
	rule_testing.ExpectFindings(test, result, "process")
	want := "`process` is Node's, and this file runs on workerd from workers/api/ApiWorkerMain.ts, whose worker " +
		"(workers/api/wrangler.toml) doesn't have Node's globals"
	if len(result.Diagnostics) == 1 && !strings.Contains(result.Diagnostics[0].Message.Description, want) {
		test.Errorf("the message is %q, want it to open %q", result.Diagnostics[0].Message.Description, want)
	}
}

// Under a worker with Node's globals the same module's `process` is defined, so it is silent, and `__dirname`, which
// no compatibility flag defines for an ES module, is still reported.
func TestCorrectnessNoNodeGlobalOnWorkerdLetsACompatibleWorkerUseNodesGlobals(test *testing.T) {
	test.Parallel()
	compatible := map[string]bool{workerdApiEntry: true}
	rule_testing.ExpectClean(test, workerdRun(test,
		workerdFiles("export const region = process.env.REGION;\n", nil), workerdModule, compatible))
	rule_testing.ExpectFindings(test, workerdRun(test,
		workerdFiles("export const region = process.env.REGION + __dirname;\n", nil), workerdModule, compatible),
		"moduleScope")
	rule_testing.ExpectFindings(test, workerdRun(test,
		workerdFiles("export const region = require('./settings');\n", nil), workerdModule, compatible),
		"commonJs")
}

// A test is in no worker's closure, so it is Node's and its `process` is silent, while the module it tests reports the
// same global: the silence is the closure's.
func TestCorrectnessNoNodeGlobalOnWorkerdLeavesAFileOutsideEveryClosure(test *testing.T) {
	test.Parallel()
	apiOnly := map[string]bool{workerdApiEntry: false}
	files := workerdFiles("export const region = process.env.REGION;\n", nil)
	rule_testing.ExpectFindings(test, workerdRun(test, files, workerdModule, apiOnly), "process")
	rule_testing.ExpectClean(test, workerdRun(test, files, workerdTest, apiOnly))
}

// A file two workers reach runs under both, so one worker without Node's globals is enough to report it, and the
// finding names that worker. Two workers that both have them leave it silent.
func TestCorrectnessNoNodeGlobalOnWorkerdNeedsEveryWorkerToHaveNodesGlobals(test *testing.T) {
	test.Parallel()
	files := workerdFiles("export const region = process.env.REGION;\n", nil)
	rule_testing.ExpectClean(test, workerdRun(test, files, workerdModule,
		map[string]bool{workerdApiEntry: true, workerdImageEntry: true}))
	result := workerdRun(test, files, workerdModule, map[string]bool{workerdApiEntry: true, workerdImageEntry: false})
	rule_testing.ExpectFindings(test, result, "process")
	if len(result.Diagnostics) == 1 &&
		!strings.Contains(result.Diagnostics[0].Message.Description, "from workers/image/ImageWorkerMain.ts") {
		test.Errorf("the finding names another worker than the one without Node's globals: %q",
			result.Diagnostics[0].Message.Description)
	}
}

// A binding the program declares under a global's name is not the global, and a property or a type of that name is
// no read of it.
func TestCorrectnessNoNodeGlobalOnWorkerdLeavesALocalOfTheSameName(test *testing.T) {
	test.Parallel()
	apiOnly := map[string]bool{workerdApiEntry: false}
	rule_testing.ExpectFindings(test, workerdRun(test,
		workerdFiles("export const region = process.env.REGION;\n", nil), workerdModule, apiOnly), "process")
	rule_testing.ExpectClean(test, workerdRun(test, workerdFiles(
		"const process = { env: { REGION: 'auto' } };\nexport const region = process.env.REGION;\n"+
			"export const settings = { process: 1, global: 2 };\nexport const read = settings.process;\n"+
			"export function run(module: string): string { return module; }\n",
		nil), workerdModule, apiOnly))
}

// A `.tsx` file a worker loads, an email template, runs on workerd as a `.ts` one does.
func TestCorrectnessNoNodeGlobalOnWorkerdReportsATsxFileInTheClosure(test *testing.T) {
	test.Parallel()
	files := workerdFiles("export { region } from './Template';\n", map[string]string{
		"source/Template.tsx": "export const region = <p>{process.env.REGION}</p>;\n",
	})
	rule_testing.ExpectFindings(test, workerdRun(test, files, "source/Template.tsx",
		map[string]bool{workerdApiEntry: false}), "process")
}

// A file reached only by an import written `type` is loaded by no worker.
func TestCorrectnessNoNodeGlobalOnWorkerdFollowsOnlyImportsThatLoad(test *testing.T) {
	test.Parallel()
	apiOnly := map[string]bool{workerdApiEntry: false}
	reached := workerdFiles("export const region = process.env.REGION;\n", nil)
	rule_testing.ExpectFindings(test, workerdRun(test, reached, workerdModule, apiOnly), "process")
	typed := workerdFiles("export const region = process.env.REGION;\n", map[string]string{
		workerdApiEntry: "import type { region } from '../../source/Region';\nexport type Region = typeof region;\n",
	})
	rule_testing.ExpectClean(test, workerdRun(test, typed, workerdModule, apiOnly))
}

// Nexus's own source is never judged, since nexus wraps the runtimes and probes for them: a nexus file a worker loads
// that reads `process.versions` is silent, where the same text in the product's own module reports.
func TestCorrectnessNoNodeGlobalOnWorkerdLeavesNexusOwnSource(test *testing.T) {
	test.Parallel()
	apiOnly := map[string]bool{workerdApiEntry: false}
	probe := "export const region = process.versions ? 'node' : 'workerd';\n"
	nexusProbe := "libraries/nexus/source/system/Runtime.ts"
	files := workerdFiles(probe, map[string]string{
		workerdApiEntry: "import { region } from '../../source/Region';\n" +
			"import { region as runtime } from '../../libraries/nexus/source/system/Runtime';\n" +
			"export default { region, runtime };\n",
		nexusProbe: probe,
	})
	rule_testing.ExpectFindings(test, workerdRun(test, files, workerdModule, apiOnly), "process")
	rule_testing.ExpectClean(test, workerdRun(test, files, nexusProbe, apiOnly))
}

// Nexus's own source is told by its path from the project root (#cqzwpnc): a project checked out under a folder named
// libraries/nexus judges the product's module as a plain root does, and nexus's folder inside the root is still left.
func TestCorrectnessNoNodeGlobalOnWorkerdJudgesTheSameWhereverTheProjectSits(test *testing.T) {
	test.Parallel()
	apiOnly := map[string]bool{workerdApiEntry: false}
	probe := "export const region = process.versions ? 'node' : 'workerd';\n"
	nexusProbe := "libraries/nexus/source/system/Runtime.ts"
	files := workerdFiles(probe, map[string]string{
		workerdApiEntry: "import { region } from '../../source/Region';\n" +
			"import { region as runtime } from '../../libraries/nexus/source/system/Runtime';\n" +
			"export default { region, runtime };\n",
		nexusProbe: probe,
	})
	optionsFor := func(directory string) rule.Given[WorkersOptions] {
		return rule.Configured(workerdOptions(apiOnly)(directory))
	}
	for _, folder := range []string{rule_testing.PlainProjectFolder, "work/libraries/nexus/project"} {
		test.Run(strings.ReplaceAll(folder, "/", "-"), func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, rule_testing.RunTypedFilesUnderFolderGivenFor(test,
				CorrectnessNoNodeGlobalOnWorkerd, folder, files, workerdModule, optionsFor), "process")
			rule_testing.ExpectClean(test, rule_testing.RunTypedFilesUnderFolderGivenFor(test,
				CorrectnessNoNodeGlobalOnWorkerd, folder, files, nexusProbe, optionsFor))
		})
	}
}

// A program the run found no workers in is judged nowhere.
func TestCorrectnessNoNodeGlobalOnWorkerdLeavesAProgramWithNoWorkers(test *testing.T) {
	test.Parallel()
	files := workerdFiles("export const region = process.env.REGION;\n", nil)
	rule_testing.ExpectFindings(test, workerdRun(test, files, workerdModule, map[string]bool{workerdApiEntry: false}),
		"process")
	rule_testing.ExpectClean(test, workerdRun(test, files, workerdModule, map[string]bool{}))
}

// `Buffer` is reported where no other rule reports it, and in a program with nexus's byte encodings it is left to
// nexus/consistency-no-node-buffer, which reports it there, and the skip says so.
func TestCorrectnessNoNodeGlobalOnWorkerdLeavesBufferToNexusWhereNexusReportsIt(test *testing.T) {
	test.Parallel()
	apiOnly := map[string]bool{workerdApiEntry: false}
	source := "export const region = Buffer.from('auto').length;\n"
	rule_testing.ExpectFindings(test, workerdRun(test, workerdFiles(source, nil), workerdModule, apiOnly), "buffer")
	withNexus := workerdFiles(source, map[string]string{
		"tsconfig.json": `{
			"compilerOptions": {"strict": true, "target": "ES2022", "lib": ["ES2022"], "moduleDetection": "force",
				"types": [], "paths": {"@source/*": ["./source/*"], "@nexus/*": ["./libraries/nexus/*"]}},
			"include": ["**/*.ts"]
		}`,
		"libraries/nexus/source/encoding/ByteEncoding.ts": "export function utf8ToBytes(text: string): Uint8Array " +
			"{\n    return new TextEncoder().encode(text);\n}\n",
	})
	result := workerdRun(test, withNexus, workerdModule, apiOnly)
	rule_testing.ExpectClean(test, result)
	covered := rule.CoveredSkipNotePrefix + string(rule.CoverNodeBuffer) + ": "
	noted := false
	for key := range result.Notes {
		noted = noted || strings.HasPrefix(key, covered)
	}
	if !noted {
		test.Errorf("the skip left no covered note: %v", result.Notes)
	}
}

// workerdFingerprintOf is the rule's program fingerprint over a fixture under the given workers, read through a probe
// that runs the rule's own ProgramFingerprint with the view the walk hands it.
func workerdFingerprintOf(test *testing.T, files map[string]string, workers map[string]bool) [sha256.Size]byte {
	test.Helper()
	return workerdFingerprintUnder(test, files, workerdOptions(workers))
}

// workerdFingerprintUnder is the rule's program fingerprint over a fixture under the options given, read as
// workerdFingerprintOf reads it.
func workerdFingerprintUnder(
	test *testing.T,
	files map[string]string,
	options func(directory string) WorkersOptions,
) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := CorrectnessNoNodeGlobalOnWorkerd
	probe.Run = func(ruleContext rule.Context, given rule.Given[WorkersOptions]) rule.Listeners {
		fingerprint = CorrectnessNoNodeGlobalOnWorkerd.ProgramFingerprint(ruleContext.Program, given)
		return nil
	}
	rule_testing.RunTypedFilesWithOptionsFor(test, probe, files, workerdModule, options)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// The fingerprint moves with what the verdict reads beyond the file: a worker gaining Node's globals, and a file that
// names a global joining the closure. A file the closure gains that names none, and an edit to the module, leave it,
// so the findings cache doesn't walk every file again for an import that can't change a finding.
func TestCorrectnessNoNodeGlobalOnWorkerdFingerprintsWhatItsVerdictReads(test *testing.T) {
	test.Parallel()
	moduleSource := "export const region = process.env.REGION;\n"
	apiOnly := map[string]bool{workerdApiEntry: false}
	base := workerdFingerprintOf(test, workerdFiles(moduleSource, nil), apiOnly)

	if workerdFingerprintOf(test, workerdFiles(moduleSource, nil), map[string]bool{workerdApiEntry: true}) == base {
		test.Error("the worker gaining Node's globals left the fingerprint unchanged, so its findings would replay")
	}
	joined := workerdFiles(moduleSource, map[string]string{
		workerdApiEntry: "import { region } from '../../source/Region';\nimport { other } from './Other';\n" +
			"export default { region, other };\n",
		"workers/api/Other.ts": "export const other = process.env.OTHER;\n",
	})
	if workerdFingerprintOf(test, joined, apiOnly) == base {
		test.Error("a file naming a global joined the closure and the fingerprint held, so its clean verdict would " +
			"replay")
	}
	for name, files := range map[string]map[string]string{
		"a file naming no global joining the closure": workerdFiles(moduleSource, map[string]string{
			workerdApiEntry: "import { region } from '../../source/Region';\nimport { other } from './Other';\n" +
				"export default { region, other };\n",
			"workers/api/Other.ts": "export const other = 1;\n",
		}),
		"an edit to the module": workerdFiles(moduleSource+"\n", nil),
	} {
		if workerdFingerprintOf(test, files, apiOnly) != base {
			test.Errorf("%s moved the fingerprint, so the findings cache walks files whose verdict can't change", name)
		}
	}
}

// wrangler's bundle replaces `process.env.NODE_ENV` in every worker, spelled off `process`, `global` or `globalThis`,
// by a dot or a string in brackets, so each is silent; `process.env.OTHER`, `process.env` alone and an optional chain,
// which esbuild never replaces, are still read on workerd and reported.
func TestCorrectnessNoNodeGlobalOnWorkerdLeavesWhatWranglerReplacesEverywhere(test *testing.T) {
	test.Parallel()
	apiOnly := map[string]bool{workerdApiEntry: false}
	for _, source := range []string{
		"export const region = process.env.NODE_ENV;\n",
		"export const region = global.process.env.NODE_ENV;\n",
		"export const region = globalThis.process.env.NODE_ENV;\n",
		"export const region = process.env['NODE_ENV'];\n",
		"export const region = (process).env.NODE_ENV.length;\n",
	} {
		rule_testing.ExpectClean(test, workerdRun(test, workerdFiles(source, nil), workerdModule, apiOnly))
	}
	for source, want := range map[string]string{
		"export const region = process.env.OTHER;\n":            "process",
		"export const region = Object.keys(process.env);\n":     "process",
		"export const region = process.env?.NODE_ENV;\n":        "process",
		"export const region = global.process.env.OTHER;\n":     "global",
		"export const region = process.env.NODE_ENVIRONMENT;\n": "process",
	} {
		rule_testing.ExpectFindings(test, workerdRun(test, workerdFiles(source, nil), workerdModule, apiOnly), want)
	}
}

// A key of a worker's `define` is replaced in that worker's bundle alone: the expression is silent in a file only the
// defining worker reaches, reported where the other worker reaches it, and reported where both do, since the other
// still reads it. A longer expression the key starts is replaced too.
func TestCorrectnessNoNodeGlobalOnWorkerdLeavesAWorkersDefines(test *testing.T) {
	test.Parallel()
	source := "export const region = process.env.API_URL + process.env.API_URL.length;\n"
	files := workerdFiles(source, nil)
	defined := []string{"process.env.API_URL"}
	run := func(workers map[string][]string) rule_testing.Result {
		return rule_testing.RunTypedFilesWithOptionsFor(test, CorrectnessNoNodeGlobalOnWorkerd, files, workerdModule,
			workerdDefining(workers))
	}
	rule_testing.ExpectClean(test, run(map[string][]string{workerdApiEntry: defined}))
	rule_testing.ExpectFindings(test, run(map[string][]string{workerdImageEntry: nil}), "process", "process")
	rule_testing.ExpectFindings(test, run(map[string][]string{workerdApiEntry: defined, workerdImageEntry: nil}),
		"process", "process")
	rule_testing.ExpectFindings(test, rule_testing.RunTypedFilesWithOptionsFor(test, CorrectnessNoNodeGlobalOnWorkerd,
		workerdFiles("export const region = process.env.API;\n", nil), workerdModule,
		workerdDefining(map[string][]string{workerdApiEntry: defined})), "process")
}

// `typeof process` asks whether the global is there and never throws on workerd, so it is silent, while a read
// through it, `typeof process.env`, still reads `process` and is reported.
func TestCorrectnessNoNodeGlobalOnWorkerdLeavesATypeofProbe(test *testing.T) {
	test.Parallel()
	apiOnly := map[string]bool{workerdApiEntry: false}
	rule_testing.ExpectClean(test, workerdRun(test, workerdFiles(
		"export const region = typeof process === 'object' && typeof (Buffer) === 'function';\n", nil),
		workerdModule, apiOnly))
	rule_testing.ExpectFindings(test, workerdRun(test, workerdFiles(
		"export const region = typeof process.env === 'object';\n", nil), workerdModule, apiOnly), "process")
}

// The fingerprint holds each file's mode and every worker that reaches it, not its path alone: a worker without
// Node's globals that starts reaching a file a worker with them already reaches moves it, though the file, the
// workers and every other member are as they were. A worker's defines move it too.
func TestCorrectnessNoNodeGlobalOnWorkerdFingerprintsWhoReachesAFile(test *testing.T) {
	test.Parallel()
	moduleSource := "export const region = process.env.REGION;\n"
	workers := map[string]bool{workerdApiEntry: true, workerdImageEntry: false}
	apart := workerdFingerprintOf(test, workerdFiles(moduleSource, map[string]string{
		workerdImageEntry: "export default {};\n",
	}), workers)
	if workerdFingerprintOf(test, workerdFiles(moduleSource, nil), workers) == apart {
		test.Error("a worker without Node's globals began reaching the module and the fingerprint held, so the " +
			"module's clean verdict under the worker with them would replay")
	}

	var undefinedFingerprint [sha256.Size]byte
	var definedFingerprint [sha256.Size]byte
	for _, row := range []struct {
		defines     []string
		fingerprint *[sha256.Size]byte
	}{{nil, &undefinedFingerprint}, {[]string{"process.env.REGION"}, &definedFingerprint}} {
		probe := CorrectnessNoNodeGlobalOnWorkerd
		probe.Run = func(ruleContext rule.Context, options rule.Given[WorkersOptions]) rule.Listeners {
			*row.fingerprint = CorrectnessNoNodeGlobalOnWorkerd.ProgramFingerprint(ruleContext.Program, options)
			return nil
		}
		rule_testing.RunTypedFilesWithOptionsFor(test, probe, workerdFiles(moduleSource, nil), workerdModule,
			workerdDefining(map[string][]string{workerdApiEntry: row.defines}))
	}
	if undefinedFingerprint == definedFingerprint {
		test.Error("the worker gaining a define left the fingerprint unchanged, so its findings would replay")
	}
}

// workerdModuleWithTypes is the module the import fixtures reach: a value reading `process`, and a type, a decorator
// and a component an importer can use either way.
const workerdModuleWithTypes = "export const region = process.env.REGION;\n" +
	"export interface Shape { name: string }\n" +
	"export function mark(target: unknown): void { void target; }\n" +
	"export function Banner(): null { return null; }\n"

// workerdReachedThrough judges the module when the api worker's entry is entrySource, with any other files given.
func workerdReachedThrough(test *testing.T, entrySource string, extra map[string]string) rule_testing.Result {
	test.Helper()
	files := map[string]string{workerdApiEntry: entrySource}
	for name, contents := range extra {
		files[name] = contents
	}
	return workerdRun(test, workerdFiles(workerdModuleWithTypes, files), workerdModule,
		map[string]bool{workerdApiEntry: false})
}

// esbuild drops an import none of whose bindings is used as a value, so a module reached only through one is in no
// worker's bundle: each use that names a type alone leaves the module silent, and so do an import with nothing bound,
// one bound only by `type` however its name is read, and a value use that reads a parameter shadowing the import.
func TestCorrectnessNoNodeGlobalOnWorkerdFollowsNoImportUsedOnlyAsAType(test *testing.T) {
	test.Parallel()
	for name, entry := range map[string]string{
		"an annotation": "import { Shape } from '../../source/Region';\n" +
			"export const shape: Shape = { name: 'a' };\n",
		"implements": "import { Shape } from '../../source/Region';\n" +
			"export class Thing implements Shape { name = 'a'; }\n",
		"a generic argument": "import { Shape } from '../../source/Region';\n" +
			"export const shapes = new Array<Shape>();\n",
		"a typeof type query": "import { region } from '../../source/Region';\n" +
			"export type Region = typeof region;\n",
		"a member of a namespace in a type": "import * as module from '../../source/Region';\n" +
			"export const shape: module.Shape = { name: 'a' };\n",
		"a computed key of an interface": "import { region } from '../../source/Region';\n" +
			"export interface Keys { [region]: string }\n",
		"a declare statement": "import { region } from '../../source/Region';\n" +
			"declare const copy: string;\ndeclare namespace Ambient { const held = region; }\nexport { copy };\n",
		"nothing bound": "import {} from '../../source/Region';\nexport default {};\n",
		"a binding written type": "import { type Shape } from '../../source/Region';\n" +
			"export const shape: Shape = { name: 'a' };\n",
		"a binding written type, though read": "import { type region } from '../../source/Region';\n" +
			"export const copy = region;\n",
		"a parameter of the same name": "import { region } from '../../source/Region';\n" +
			"export type Region = typeof region;\nexport function read(region: string): string { return region; }\n",
	} {
		if result := workerdReachedThrough(test, entry, nil); len(result.Diagnostics) != 0 {
			test.Errorf("an import used only as %s reached the module, which esbuild drops: %v", name,
				result.Diagnostics)
		}
	}
}

// A use esbuild keeps as an expression keeps the import, so the module runs on workerd and its `process` is reported:
// a read, a shorthand property, a decorator, a component's JSX tag, a namespace's member read, a local export and a
// default export of the binding, a local export of a binding that is a type (one file alone can't tell), an
// import-equals that calls require, the root of an import-equals's name, which esbuild counts even when it drops that
// declaration, a side-effect import, and one value use among type uses.
func TestCorrectnessNoNodeGlobalOnWorkerdFollowsAnImportUsedAsAValue(test *testing.T) {
	test.Parallel()
	for name, entry := range map[string]string{
		"a read": "import { region } from '../../source/Region';\nexport const where = region + '!';\n",
		"a shorthand property": "import { region } from '../../source/Region';\n" +
			"export const settings = { region };\n",
		"a decorator": "import { mark } from '../../source/Region';\n@mark\nexport class Thing {}\n",
		"a namespace's member": "import * as module from '../../source/Region';\n" +
			"export const where = module.region;\n",
		"a local export":           "import { region } from '../../source/Region';\nexport { region };\n",
		"a default export":         "import { region } from '../../source/Region';\nexport default region;\n",
		"a local export of a type": "import { Shape } from '../../source/Region';\nexport { Shape };\n",
		"an import-equals of require": "import module = require('../../source/Region');\n" +
			"export default {};\n",
		"a side-effect import": "import '../../source/Region';\nexport default {};\n",
		"the root of an import-equals": "import * as module from '../../source/Region';\n" +
			"import alias = module.region;\nexport default {};\n",
		"one value use among type uses": "import { region, Shape } from '../../source/Region';\n" +
			"export type Region = typeof region;\nexport const shape: Shape = { name: region };\n",
	} {
		if result := workerdReachedThrough(test, entry, nil); len(result.Diagnostics) != 1 {
			test.Errorf("an import used by %s did not reach the module, which esbuild keeps: %v", name,
				result.Diagnostics)
		}
	}
	rule_testing.ExpectFindings(test, workerdReachedThrough(test,
		"import { view } from './View';\nexport default { view };\n", map[string]string{
			"workers/api/View.tsx": "import { Banner } from '../../source/Region';\n" +
				"export const view = <Banner />;\n",
		}), "process")
}

// Under verbatimModuleSyntax esbuild keeps every import not written `import type`, so an import used only as a type
// reaches the module and its `process` is reported, while `import type` still reaches nothing.
func TestCorrectnessNoNodeGlobalOnWorkerdFollowsEveryImportUnderVerbatimModuleSyntax(test *testing.T) {
	test.Parallel()
	verbatim := strings.Replace(workerdTsconfig, `"strict": true,`, `"strict": true, "verbatimModuleSyntax": true,`, 1)
	typeUse := "import { Shape } from '../../source/Region';\nexport const shape: Shape = { name: 'a' };\n"
	rule_testing.ExpectClean(test, workerdReachedThrough(test, typeUse, nil))
	rule_testing.ExpectFindings(test, workerdReachedThrough(test, typeUse, map[string]string{
		"tsconfig.json": verbatim,
	}), "process")
	rule_testing.ExpectClean(test, workerdReachedThrough(test,
		"import type { Shape } from '../../source/Region';\nexport const shape: Shape = { name: 'a' };\n",
		map[string]string{"tsconfig.json": verbatim}))
}

// Whether an importer uses a binding as a value decides whether the module it imports runs on workerd, and the
// importer is another file, so the fingerprint moves when a binding's one use turns from a type into a value.
func TestCorrectnessNoNodeGlobalOnWorkerdFingerprintsHowAnImporterUsesItsBinding(test *testing.T) {
	test.Parallel()
	apiOnly := map[string]bool{workerdApiEntry: false}
	typeUse := workerdFingerprintOf(test, workerdFiles(workerdModuleWithTypes, map[string]string{
		workerdApiEntry: "import { region } from '../../source/Region';\nexport type Region = typeof region;\n",
	}), apiOnly)
	valueUse := workerdFingerprintOf(test, workerdFiles(workerdModuleWithTypes, map[string]string{
		workerdApiEntry: "import { region } from '../../source/Region';\nexport const copy = region;\n",
	}), apiOnly)
	if typeUse == valueUse {
		test.Error("the entry's binding turned from a type use into a value use and the fingerprint held, so the " +
			"module's clean verdict would replay after esbuild began bundling it")
	}
}

// A local export of an imported binding keeps the import, since esbuild can't tell from one file that it is a type,
// while an export written `type`, whole or by its specifier, is dropped as esbuild parses it and keeps nothing: the
// module is reported through the first and silent through the other two.
func TestCorrectnessNoNodeGlobalOnWorkerdFollowsNoImportReExportedAsAType(test *testing.T) {
	test.Parallel()
	rule_testing.ExpectFindings(test, workerdReachedThrough(test,
		"import { Shape } from '../../source/Region';\nexport { Shape };\n", nil), "process")
	rule_testing.ExpectClean(test, workerdReachedThrough(test,
		"import { Shape } from '../../source/Region';\nexport type { Shape };\n", nil))
	rule_testing.ExpectClean(test, workerdReachedThrough(test,
		"import { Shape } from '../../source/Region';\nexport { type Shape };\n", nil))
}

// A file's verdict reads every worker that reaches it, not only its mode and the worker a finding would name: a worker
// that defines `process.env.API_URL` reaching a file that reads it leaves the file silent, and a second worker without
// that define starting to reach it makes the read a finding, though the file's mode and the worker its finding names
// are as they were. So the fingerprint moves, or the silent verdict replays.
func TestCorrectnessNoNodeGlobalOnWorkerdFingerprintsEveryWorkerThatReachesAFile(test *testing.T) {
	test.Parallel()
	moduleSource := "export const region = process.env.API_URL;\n"
	workers := workerdDefining(map[string][]string{
		workerdApiEntry:   {"process.env.API_URL"},
		workerdImageEntry: nil,
	})
	apart := workerdFiles(moduleSource, map[string]string{workerdImageEntry: "export default {};\n"})
	together := workerdFiles(moduleSource, nil)
	rule_testing.ExpectClean(test, rule_testing.RunTypedFilesWithOptionsFor(test, CorrectnessNoNodeGlobalOnWorkerd,
		apart, workerdModule, workers))
	rule_testing.ExpectFindings(test, rule_testing.RunTypedFilesWithOptionsFor(test, CorrectnessNoNodeGlobalOnWorkerd,
		together, workerdModule, workers), "process")
	if workerdFingerprintUnder(test, apart, workers) == workerdFingerprintUnder(test, together, workers) {
		test.Error("a worker without the define began reaching the module and the fingerprint held, so the module's " +
			"silent verdict would replay over the finding it now has")
	}
}
