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
	workerdTest       = "source/Region.test.ts"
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
// that asks `typeof process` is silent, where the same text in the product's own module reports.
func TestCorrectnessNoNodeGlobalOnWorkerdLeavesNexusOwnSource(test *testing.T) {
	test.Parallel()
	apiOnly := map[string]bool{workerdApiEntry: false}
	probe := "export const region = typeof process === 'object' ? 'node' : 'workerd';\n"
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
	var fingerprint [sha256.Size]byte
	probe := CorrectnessNoNodeGlobalOnWorkerd
	probe.Run = func(ruleContext rule.Context, options rule.Given[WorkersOptions]) rule.Listeners {
		fingerprint = CorrectnessNoNodeGlobalOnWorkerd.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFilesWithOptionsFor(test, probe, files, workerdModule, workerdOptions(workers))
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
