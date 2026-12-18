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

// A translations file is told by its path from the project root (#cqzwpnc): under a root planted in a folder named
// translations, the module a worker loads is no translations file and still reports its import of the words, and its
// import of a module of no words stays quiet, each as under a plain root.
func TestBoundaryNoWorkerTranslationsImportJudgesTheSameWhereverTheProjectSits(test *testing.T) {
	test.Parallel()
	archive := "source/orders/translations-archive/en.ts"
	optionsFor := func(directory string) rule.Given[WorkersOptions] {
		return rule.Configured(workerdOptions(apiWorkerOnly)(directory))
	}
	for _, folder := range []string{rule_testing.PlainProjectFolder, "work/translations/project"} {
		test.Run(strings.ReplaceAll(folder, "/", "-"), func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, rule_testing.RunTypedFilesUnderFolderGivenFor(test,
				BoundaryNoWorkerTranslationsImport, folder, wordsFiles(wordsLoading("./translations/en"), nil),
				wordsModule, optionsFor), "workerImportsTranslations")
			rule_testing.ExpectClean(test, rule_testing.RunTypedFilesUnderFolderGivenFor(test,
				BoundaryNoWorkerTranslationsImport, folder, wordsFiles(wordsLoading("./translations-archive/en"),
					map[string]string{archive: wordsTranslationsSource}), wordsModule, optionsFor))
		})
	}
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

// The email fixture's files: the module that renders an order's email, and a local module that names itself render.
const (
	emailMailer         = "source/orders/OrderMailer.ts"
	emailLocalRender    = "source/orders/render.ts"
	emailAliasedRender  = "source/email/render.ts"
	emailRenderPackage  = "node_modules/@react-email/render/index.d.ts"
	emailRenderManifest = "node_modules/@react-email/render/package.json"
)

// emailRenderDeclarations models `@react-email/render` as installed: a function that renders an element to a
// document's markup, and the type of its options.
const emailRenderDeclarations = "export interface Options { pretty?: boolean }\n" +
	"export declare function render(element: unknown, options?: Options): Promise<string>;\n"

// emailRenderManifestSource is the package's manifest, which names its declarations.
const emailRenderManifestSource = `{ "name": "@react-email/render", "version": "1.0.0", "types": "index.d.ts" }`

// emailLocalRenderSource is a project's own module with the package's shape, which renders no email.
const emailLocalRenderSource = "export function render(element: unknown): string { return String(element); }\n"

// emailAliasTsconfig is workerdTsconfig with a `paths` alias that spells the package's name and names the local
// module, so the specifier's text is the package's and the module it resolves to is not.
const emailAliasTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"jsx": "preserve",
		"types": [],
		"paths": { "@source/*": ["./source/*"], "@react-email/render": ["./source/email/render.ts"] }
	},
	"include": ["**/*.ts", "**/*.tsx"]
}`

// emailMailerRendering is the mailer as an email worker writes it: it renders the order's answer through
// `@react-email/render`, and the answer loads the words.
const emailMailerRendering = "import { render } from '@react-email/render';\n" +
	"import { answer } from './OrderAnswer';\n" +
	"export const mail = render(answer);\n"

// emailFiles is the words fixture with the api worker's main loading the mailer, the mailer as given, and
// `@react-email/render` installed, with whatever the case changes.
func emailFiles(mailerSource string, extra map[string]string) map[string]string {
	files := wordsFiles(wordsLoading("./translations/en"), map[string]string{
		workerdApiEntry:     "import { mail } from '../../source/orders/OrderMailer';\nexport default { mail };\n",
		emailMailer:         mailerSource,
		emailRenderPackage:  emailRenderDeclarations,
		emailRenderManifest: emailRenderManifestSource,
	})
	for name, contents := range extra {
		files[name] = contents
	}
	return files
}

// An email worker renders its words: the answer the mailer renders through `@react-email/render` loads the words and
// is left, and so is the mailer when it loads them itself. The same worker with the mailer's render import taken out,
// a worker with no render import, answers with the words and is reported, so the silence is the rendering's.
func TestBoundaryNoWorkerTranslationsImportLeavesWordsAnEmailRenders(test *testing.T) {
	test.Parallel()
	rule_testing.ExpectClean(test, wordsRun(test, emailFiles(emailMailerRendering, nil), wordsModule, apiWorkerOnly))
	rule_testing.ExpectClean(test, wordsRun(test, emailFiles(
		"import { render } from '@react-email/render';\n"+wordsLoading("./translations/en")+
			"export const mail = render(answer);\n", nil), emailMailer, apiWorkerOnly))
	rule_testing.ExpectFindings(test, wordsRun(test, emailFiles(
		"import { answer } from './OrderAnswer';\nexport const mail = answer;\n", nil), wordsModule, apiWorkerOnly),
		"workerImportsTranslations")
}

// An import of `@react-email/render` that names types alone loads nothing on workerd, as wrangler's esbuild erases
// it, so the mailer renders no document and the answer it loads is reported: one written `type`, and one whose
// binding is used only as a type.
func TestBoundaryNoWorkerTranslationsImportReportsWordsBehindATypeOnlyRenderImport(test *testing.T) {
	test.Parallel()
	for name, mailerSource := range map[string]string{
		"an import written type": "import type { Options } from '@react-email/render';\n" +
			"import { answer } from './OrderAnswer';\nexport const options: Options = {};\nexport const mail = answer;\n",
		"a binding used only as a type": "import { render } from '@react-email/render';\n" +
			"import { answer } from './OrderAnswer';\nexport type Render = typeof render;\nexport const mail = answer;\n",
	} {
		result := wordsRun(test, emailFiles(mailerSource, nil), wordsModule, apiWorkerOnly)
		if len(result.Diagnostics) != 1 || result.Diagnostics[0].Message.Id != "workerImportsTranslations" {
			test.Errorf("%s renders nothing and the words it reaches were not reported once: %v", name,
				result.Diagnostics)
		}
	}
}

// The package is the module the specifier resolves to, so a local module named render renders no email, whether the
// mailer imports it by its path or through a `paths` alias spelled `@react-email/render`: the words are reported.
func TestBoundaryNoWorkerTranslationsImportReportsWordsBehindALocalRender(test *testing.T) {
	test.Parallel()
	for name, files := range map[string]map[string]string{
		"a local module named render": emailFiles("import { render } from './render';\n"+
			"import { answer } from './OrderAnswer';\nexport const mail = render(answer);\n",
			map[string]string{emailLocalRender: emailLocalRenderSource}),
		"a paths alias spelled as the package": emailFiles(emailMailerRendering, map[string]string{
			"tsconfig.json":    emailAliasTsconfig,
			emailAliasedRender: emailLocalRenderSource,
		}),
	} {
		result := wordsRun(test, files, wordsModule, apiWorkerOnly)
		if len(result.Diagnostics) != 1 || result.Diagnostics[0].Message.Id != "workerImportsTranslations" {
			test.Errorf("%s renders no email and the words it reaches were not reported once: %v", name,
				result.Diagnostics)
		}
	}
}

// emailMailerApart is a mailer that renders an email and loads nothing of the order's, so the answer is outside its
// reach.
const emailMailerApart = "import { render } from '@react-email/render';\nexport const mail = render('order');\n"

// emailEntryBoth is the api worker's main loading the mailer and the answer side by side.
const emailEntryBoth = "import { mail } from '../../source/orders/OrderMailer';\n" +
	"import { answer } from '../../source/orders/OrderAnswer';\nexport default { mail, answer };\n"

// The known cost of admitting a rendering worker whole. A worker that renders an email can answer a client too, and a
// file it runs that loads the words outside the mailer's reach may be that answer, yet it is left, as the email's
// templates are when the mailer is handed them through a constructor. Narrowing the admission starts here: this row
// turns reported.
func TestBoundaryNoWorkerTranslationsImportLeavesWordsOutsideTheRenderingAsTheKnownCost(test *testing.T) {
	test.Parallel()
	rule_testing.ExpectClean(test, wordsRun(test, emailFiles(emailMailerApart,
		map[string]string{workerdApiEntry: emailEntryBoth}), wordsModule, apiWorkerOnly))
}

// The admission is the rendering worker's alone. Beside an api worker that renders an email, an image worker with no
// render import that runs the answer is reported on it; and when both workers run the answer it is reported too,
// naming the image worker, the one that renders none, though the run lists the api worker first.
func TestBoundaryNoWorkerTranslationsImportReportsWordsInAWorkerThatRendersNoEmail(test *testing.T) {
	test.Parallel()
	bothWorkers := map[string]bool{workerdApiEntry: false, workerdImageEntry: false}
	imageEntry := "import { answer } from '@source/orders/OrderAnswer';\nexport default { answer };\n"
	rule_testing.ExpectFindings(test, wordsRun(test, emailFiles(emailMailerApart,
		map[string]string{workerdImageEntry: imageEntry}), wordsModule, bothWorkers), "workerImportsTranslations")
	result := wordsRun(test, emailFiles(emailMailerApart, map[string]string{
		workerdApiEntry:   emailEntryBoth,
		workerdImageEntry: imageEntry,
	}), wordsModule, bothWorkers)
	rule_testing.ExpectFindings(test, result, "workerImportsTranslations")
	if len(result.Diagnostics) == 1 &&
		!strings.Contains(result.Diagnostics[0].Message.Description, "from workers/image/ImageWorkerMain.ts") {
		test.Errorf("the finding names a worker that renders an email: %q", result.Diagnostics[0].Message.Description)
	}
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
// the worker its finding names changing, an importer's binding turning from a type use into a value use, and a render
// import joining a worker that runs a file loading words. A file joining the reach that loads no words, a render
// import in a worker that runs no words, an edit to the words and an edit to the module leave it, so the findings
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
		"a render import joining the worker": {files: wordsFiles(moduleSource, map[string]string{
			workerdApiEntry: "import { render } from '@react-email/render';\n" +
				"import { answer } from '../../source/orders/OrderAnswer';\nexport default { mail: render(answer) };\n",
			emailRenderPackage:  emailRenderDeclarations,
			emailRenderManifest: emailRenderManifestSource,
		}), workers: apiWorkerOnly},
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

	// The image worker runs no words, so a render import joining it moves nothing.
	bothWorkers := map[string]bool{workerdApiEntry: false, workerdImageEntry: false}
	installed := map[string]string{
		emailRenderPackage:  emailRenderDeclarations,
		emailRenderManifest: emailRenderManifestSource,
	}
	imageRendering := map[string]string{
		workerdImageEntry:   "import { render } from '@react-email/render';\nexport default { mail: render('image') };\n",
		emailRenderPackage:  emailRenderDeclarations,
		emailRenderManifest: emailRenderManifestSource,
	}
	if wordsFingerprintOf(test, wordsFiles(moduleSource, imageRendering), bothWorkers) !=
		wordsFingerprintOf(test, wordsFiles(moduleSource, installed), bothWorkers) {
		test.Error("a render import in a worker that runs no words moved the fingerprint, so the findings cache " +
			"walks files whose verdict can't change")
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
