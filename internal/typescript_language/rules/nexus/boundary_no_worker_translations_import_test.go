package nexus

import (
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// The fixture's files beyond the workers' entries: a module a worker loads, a client page no worker loads, and an
// order's English words.
const (
	wordsModule       = "source/orders/OrderAnswer.ts"
	wordsClientPage   = "source/orders/OrderPage.ts"
	wordsTranslations = "source/orders/translations/en.ts"
)

// wordsTranslationsSource is the order's English words, a value and the type a reader can name it by.
const wordsTranslationsSource = "export const OrderTranslations = { title: 'Orders' };\n" +
	"export type OrderTranslationsType = typeof OrderTranslations;\n"

// wordsLoading is a file that loads the words by specifier and reads them as a value.
func wordsLoading(specifier string) string {
	return "import { OrderTranslations } from '" + specifier + "';\n" +
		"export const answer = OrderTranslations.title;\n"
}

// wordsFiles is the fixture's program: the api worker's entry loading the module, the image worker's entry loading
// nothing, the module, the words, and a client page that loads them, with whatever the case changes.
func wordsFiles(moduleSource string, extra map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json":   workerdTsconfig,
		workerdApiEntry:   "import { answer } from '../../source/orders/OrderAnswer';\nexport default { answer };\n",
		workerdImageEntry: "export default {};\n",
		wordsModule:       moduleSource,
		wordsTranslations: wordsTranslationsSource,
		wordsClientPage:   wordsLoading("./translations/en"),
	}
	for name, contents := range extra {
		files[name] = contents
	}
	return files
}

// apiWorkerOnly is the run finding the api worker alone.
var apiWorkerOnly = map[string]bool{workerdApiEntry: false}

// wordsRun judges subject in the fixture under the given workers.
func wordsRun(test *testing.T, files map[string]string, subject string, workers map[string]bool) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithOptionsFor(test, BoundaryNoWorkerTranslationsImport, files, subject,
		workerdOptions(workers))
}

// A worker's main that loads a translations file is reported on the import, with the words' file, the entry and its
// config named; the same main loading a module of no words is clean, so the finding is the words'.
func TestBoundaryNoWorkerTranslationsImportReportsAWorkersMainLoadingWords(test *testing.T) {
	test.Parallel()
	rule_testing.ExpectClean(test, wordsRun(test, wordsFiles("export const answer = 'order';\n", nil),
		workerdApiEntry, apiWorkerOnly))
	result := wordsRun(test, wordsFiles("export const answer = 'order';\n", map[string]string{
		workerdApiEntry: wordsLoading("../../source/orders/translations/en"),
	}), workerdApiEntry, apiWorkerOnly)
	rule_testing.ExpectFindings(test, result, "workerImportsTranslations")
	want := "This import loads source/orders/translations/en.ts, a translations file, and this file runs on " +
		"workerd from workers/api/ApiWorkerMain.ts (workers/api/wrangler.toml)"
	if len(result.Diagnostics) == 1 && !strings.Contains(result.Diagnostics[0].Message.Description, want) {
		test.Errorf("the message is %q, want it to open %q", result.Diagnostics[0].Message.Description, want)
	}
}

// A file the main loads transitively, here through the tsconfig's `paths`, runs in the worker too, so its import of
// the words is reported.
func TestBoundaryNoWorkerTranslationsImportReportsAFileTheMainLoadsTransitively(test *testing.T) {
	test.Parallel()
	rule_testing.ExpectFindings(test, wordsRun(test, wordsFiles(wordsLoading("@source/orders/translations/en"), nil),
		wordsModule, apiWorkerOnly), "workerImportsTranslations")
}

// A client page no worker loads may import the words, while the same import in the module a worker loads is reported,
// so the silence is the closure's and not the import's.
func TestBoundaryNoWorkerTranslationsImportLeavesAClientFileNoWorkerLoads(test *testing.T) {
	test.Parallel()
	files := wordsFiles(wordsLoading("./translations/en"), nil)
	rule_testing.ExpectFindings(test, wordsRun(test, files, wordsModule, apiWorkerOnly), "workerImportsTranslations")
	rule_testing.ExpectClean(test, wordsRun(test, files, wordsClientPage, apiWorkerOnly))
}

// An import that names types alone loads no words, as wrangler's esbuild erases it: one written `type`, one whose
// binding is used only as a type, and a re-export written `type`. The same specifier read as a value is reported.
func TestBoundaryNoWorkerTranslationsImportLeavesAnImportOfTypesAlone(test *testing.T) {
	test.Parallel()
	rule_testing.ExpectFindings(test, wordsRun(test, wordsFiles(wordsLoading("./translations/en"), nil),
		wordsModule, apiWorkerOnly), "workerImportsTranslations")
	for name, moduleSource := range map[string]string{
		"an import written type": "import type { OrderTranslationsType } from './translations/en';\n" +
			"export const answer: keyof OrderTranslationsType = 'title';\n",
		"a binding used only as a type": "import { OrderTranslationsType } from './translations/en';\n" +
			"export const answer: keyof OrderTranslationsType = 'title';\n",
		"a re-export written type": "export type { OrderTranslationsType } from './translations/en';\n" +
			"export const answer = 'title';\n",
	} {
		result := wordsRun(test, wordsFiles(moduleSource, nil), wordsModule, apiWorkerOnly)
		if len(result.Diagnostics) != 0 {
			test.Errorf("%s was reported, though it loads no words: %v", name, result.Diagnostics)
		}
	}
}

// Every import that loads the words is reported, each on its own specifier: a re-export, a side-effect import, an
// `import()`, and a `_translations` folder's file.
func TestBoundaryNoWorkerTranslationsImportReportsEveryImportThatLoads(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		moduleSource string
		extra        map[string]string
	}{
		"a re-export": {moduleSource: "export { OrderTranslations } from './translations/en';\n" +
			"export const answer = 'title';\n"},
		"a side-effect import": {moduleSource: "import './translations/en';\nexport const answer = 'title';\n"},
		"an import()": {moduleSource: "export const answer = 'title';\n" +
			"export const words = import('./translations/en');\n"},
		"a _translations folder": {
			moduleSource: wordsLoading("./_translations/en"),
			extra:        map[string]string{"source/orders/_translations/en.ts": wordsTranslationsSource},
		},
	} {
		result := wordsRun(test, wordsFiles(row.moduleSource, row.extra), wordsModule, apiWorkerOnly)
		if len(result.Diagnostics) != 1 || result.Diagnostics[0].Message.Id != "workerImportsTranslations" {
			test.Errorf("%s loads the words and was not reported once: %v", name, result.Diagnostics)
		}
	}
	rule_testing.ExpectFindings(test, wordsRun(test, wordsFiles(
		wordsLoading("./translations/en")+"export { OrderTranslations as Words } from './translations/en';\n", nil),
		wordsModule, apiWorkerOnly), "workerImportsTranslations", "workerImportsTranslations")
}

// The folder is a translations folder by a whole path segment, so a `translations-archive` folder's file is no
// translation set and is left, where the same file in `translations` is reported.
func TestBoundaryNoWorkerTranslationsImportReadsTheFolderByAWholeSegment(test *testing.T) {
	test.Parallel()
	archive := "source/orders/translations-archive/en.ts"
	rule_testing.ExpectClean(test, wordsRun(test, wordsFiles(wordsLoading("./translations-archive/en"),
		map[string]string{archive: wordsTranslationsSource}), wordsModule, apiWorkerOnly))
	rule_testing.ExpectFindings(test, wordsRun(test, wordsFiles(wordsLoading("./translations/en"), nil),
		wordsModule, apiWorkerOnly), "workerImportsTranslations")
}

// A translations file that gathers its locales loads another translations file, and only the import that brought the
// set into the worker is reported: the index itself is left.
func TestBoundaryNoWorkerTranslationsImportLeavesATranslationsFileLoadingAnother(test *testing.T) {
	test.Parallel()
	index := "source/orders/translations/index.ts"
	files := wordsFiles(wordsLoading("./translations/index"), map[string]string{
		index: "export { OrderTranslations } from './en';\n",
	})
	rule_testing.ExpectFindings(test, wordsRun(test, files, wordsModule, apiWorkerOnly), "workerImportsTranslations")
	rule_testing.ExpectClean(test, wordsRun(test, files, index, apiWorkerOnly))
}

// A file two workers reach names the first that reaches it, in the order the run lists them.
func TestBoundaryNoWorkerTranslationsImportNamesTheFirstWorkerThatReachesTheFile(test *testing.T) {
	test.Parallel()
	files := wordsFiles(wordsLoading("./translations/en"), map[string]string{
		workerdImageEntry: "import { answer } from '@source/orders/OrderAnswer';\nexport default { answer };\n",
	})
	result := wordsRun(test, files, wordsModule, map[string]bool{workerdApiEntry: false, workerdImageEntry: true})
	rule_testing.ExpectFindings(test, result, "workerImportsTranslations")
	if len(result.Diagnostics) == 1 &&
		!strings.Contains(result.Diagnostics[0].Message.Description, "from workers/api/ApiWorkerMain.ts") {
		test.Errorf("the finding names another worker than the first: %q", result.Diagnostics[0].Message.Description)
	}
}

// A program the run found no workers in, one with no wrangler config, is judged nowhere: the module that reports
// under the api worker is silent with none.
func TestBoundaryNoWorkerTranslationsImportLeavesAProgramWithNoWorkers(test *testing.T) {
	test.Parallel()
	files := wordsFiles(wordsLoading("./translations/en"), nil)
	rule_testing.ExpectFindings(test, wordsRun(test, files, wordsModule, apiWorkerOnly), "workerImportsTranslations")
	rule_testing.ExpectClean(test, wordsRun(test, files, wordsModule, map[string]bool{}))
}

// wordsFingerprintOf is the rule's program fingerprint over a fixture under the given workers, read through a probe
// that runs the rule's own ProgramFingerprint with the view the walk hands it.
func wordsFingerprintOf(test *testing.T, files map[string]string, workers map[string]bool) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	ran := false
	probe := BoundaryNoWorkerTranslationsImport
	probe.Run = func(ruleContext rule.Context, given rule.Given[WorkersOptions]) rule.Listeners {
		fingerprint = BoundaryNoWorkerTranslationsImport.ProgramFingerprint(ruleContext.Program, given)
		ran = true
		return nil
	}
	rule_testing.RunTypedFilesWithOptionsFor(test, probe, files, wordsModule, workerdOptions(workers))
	if !ran {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// The fingerprint moves with what the verdict reads beyond the file: a file loading words joining a worker's reach,
// the worker its finding names changing, and an importer's binding turning from a type use into a value use. A file
// joining the reach that loads no words, an edit to the words and an edit to the module leave it, so the findings
// cache doesn't walk every file again for a change that can't move a finding.
func TestBoundaryNoWorkerTranslationsImportFingerprintsWhatItsVerdictReads(test *testing.T) {
	test.Parallel()
	moduleSource := wordsLoading("./translations/en")
	base := wordsFingerprintOf(test, wordsFiles(moduleSource, nil), apiWorkerOnly)

	moved := map[string]struct {
		files   map[string]string
		workers map[string]bool
	}{
		"a file loading words joining the reach": {files: wordsFiles(moduleSource, map[string]string{
			workerdApiEntry: "import { answer } from '../../source/orders/OrderAnswer';\n" +
				"import { page } from '../../source/orders/Page';\nexport default { answer, page };\n",
			"source/orders/Page.ts": "import { OrderTranslations } from './translations/en';\n" +
				"export const page = OrderTranslations;\n",
		}), workers: apiWorkerOnly},
		"the worker its finding names changing": {files: wordsFiles(moduleSource, map[string]string{
			workerdImageEntry: "import { answer } from '@source/orders/OrderAnswer';\nexport default { answer };\n",
		}), workers: map[string]bool{workerdImageEntry: false}},
	}
	for name, row := range moved {
		if wordsFingerprintOf(test, row.files, row.workers) == base {
			test.Errorf("%s left the fingerprint unchanged, so a stale verdict would replay", name)
		}
	}

	typeUse := wordsFingerprintOf(test, wordsFiles(moduleSource, map[string]string{
		workerdApiEntry: "import { answer } from '../../source/orders/OrderAnswer';\nexport type Answer = typeof answer;\n",
	}), apiWorkerOnly)
	if typeUse == base {
		test.Error("the entry's binding turned from a value use into a type use and the fingerprint held, so the " +
			"module's finding would replay after esbuild stopped bundling it")
	}

	for name, files := range map[string]map[string]string{
		"a file loading no words joining the reach": wordsFiles(moduleSource, map[string]string{
			workerdApiEntry: "import { answer } from '../../source/orders/OrderAnswer';\n" +
				"import { other } from './Other';\nexport default { answer, other };\n",
			"workers/api/Other.ts": "export const other = 1;\n",
		}),
		"an edit to the words": wordsFiles(moduleSource, map[string]string{
			wordsTranslations: wordsTranslationsSource + "\n",
		}),
		"an edit to the module": wordsFiles(moduleSource+"\n", nil),
	} {
		if wordsFingerprintOf(test, files, apiWorkerOnly) != base {
			test.Errorf("%s moved the fingerprint, so the findings cache walks files whose verdict can't change", name)
		}
	}
}
