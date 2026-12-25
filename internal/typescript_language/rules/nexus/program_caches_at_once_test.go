package nexus

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"math/rand/v2"
	"path"
	"slices"
	"sync"
	"testing"

	"github.com/system-inc/cohere/internal/settings/project_kind"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// programCacheAsk is one question a rule asks of a cache that holds what it knows of a whole program, and the answer
// it was given alone.
type programCacheAsk struct {
	name  string
	ask   func() string
	alone string
}

// programCacheAsks are the questions gathered for one cache.
type programCacheAsks struct {
	asks []programCacheAsk
}

// add gathers a question, asked once here, before any other goroutine asks.
func (gathered *programCacheAsks) add(name string, ask func() string) {
	gathered.asks = append(gathered.asks, programCacheAsk{name: name, ask: ask, alone: ask()})
}

// programCacheFixture is a program the questions are asked over, and the file of it a rule asks about.
type programCacheFixture struct {
	name    string
	files   map[string]string
	subject string
}

// programCacheWorkerFixtures are programs that differ in what their workers run: two whose module reads Node's globals,
// one whose worker loads an order's words, and one whose worker renders an email.
func programCacheWorkerFixtures() []programCacheFixture {
	const globals = "export const region = process.env.REGION + String(Buffer);\n"
	return []programCacheFixture{
		{"globals", workerdFiles(globals, nil), workerdModule},
		{"more globals", workerdFiles(globals+"export const more = global;\n", nil), workerdModule},
		{"words", wordsFiles(wordsLoading("./translations/en"), nil), wordsModule},
		{"an email", emailFiles(emailMailerRendering, nil), wordsModule},
	}
}

// workerdClosureAsks gathers what the two rules on workers ask of workerdClosureCache: the files workerd runs, and the
// email renderers found from them, each under three lists of workers.
func workerdClosureAsks(test *testing.T, gathered *programCacheAsks) {
	test.Helper()
	workerLists := []map[string]bool{
		{workerdApiEntry: false},
		{workerdApiEntry: true, workerdImageEntry: false},
		{workerdImageEntry: true},
	}
	for _, fixture := range programCacheWorkerFixtures() {
		globalsProbe := CorrectnessNoNodeGlobalOnWorkerd
		globalsProbe.Run = func(ruleContext rule.Context, options rule.Given[WorkersOptions]) rule.Listeners {
			view, file := ruleContext.Program, ruleContext.SourceFile
			atFixture, _ := options.Read()
			for _, workers := range workerLists {
				settings := workerdOptions(workers)(atFixture.ProjectRoot)
				name := fmt.Sprintf("%s under %v", fixture.name, workers)
				gathered.add(name+", the globals' fingerprint", func() string {
					return fmt.Sprintf("%x",
						correctnessNoNodeGlobalOnWorkerdFingerprint(view, rule.Configured(settings)))
				})
				gathered.add(name+", what the file runs under", func() string {
					member, found := workerdMembership(view, settings.Workers, file)
					return fmt.Sprint(found, member.nodeGlobals, member.worker, member.reachedBy)
				})
			}
			return nil
		}
		wordsProbe := BoundaryNoWorkerTranslationsImport
		wordsProbe.Run = func(ruleContext rule.Context, options rule.Given[WorkersOptions]) rule.Listeners {
			view, file := ruleContext.Program, ruleContext.SourceFile
			atFixture, _ := options.Read()
			for _, workers := range workerLists {
				settings := workerdOptions(workers)(atFixture.ProjectRoot)
				name := fmt.Sprintf("%s under %v", fixture.name, workers)
				gathered.add(name+", the words' fingerprint", func() string {
					return fmt.Sprintf("%x",
						boundaryNoWorkerTranslationsImportFingerprint(view, rule.Configured(settings)))
				})
				gathered.add(name+", the worker that answers", func() string {
					member, _ := workerdMembership(view, settings.Workers, file)
					worker, answers := workerAnswering(view, settings.Workers, member)
					return fmt.Sprint(answers, worker)
				})
			}
			return nil
		}
		rule_testing.RunTypedFilesWithOptionsFor(test, globalsProbe, fixture.files, fixture.subject,
			workerdOptions(workerLists[0]))
		rule_testing.RunTypedFilesWithOptionsFor(test, wordsProbe, fixture.files, fixture.subject,
			workerdOptions(workerLists[0]))
	}
}

// testMaterialVerdictAsks gathers what the folder rule asks of testMaterialFoldersCache: a program's verdict as an
// application and as a library, which the cache holds side by side.
func testMaterialVerdictAsks(test *testing.T, gathered *programCacheAsks) {
	test.Helper()
	for _, fixture := range programCacheWorkerFixtures() {
		probe := ConsistencyRequireTestMaterialInTestsFolder
		probe.Run = func(ruleContext rule.Context, options rule.Given[TestMaterialOptions]) rule.Listeners {
			view := ruleContext.Program
			atFixture, _ := options.Read()
			for _, kind := range []project_kind.Kind{project_kind.Application, project_kind.Library} {
				settings := TestMaterialOptions{ProjectRoot: atFixture.ProjectRoot, ProjectKind: kind}
				gathered.add(fmt.Sprintf("%s as %s", fixture.name, kind), func() string {
					return fmt.Sprintf("%x", testMaterialInTestsFolderFingerprint(view, rule.Configured(settings)))
				})
			}
			return nil
		}
		rule_testing.RunTypedFilesWithOptionsFor(test, probe, fixture.files, fixture.subject,
			testMaterialOptionsAtFixture)
	}
}

// constantCasingIndexAsks gathers what the constant casing rule asks of importerCache: every file's importers, and
// whether nothing imports one name of the subject, over programs that import it differently.
func constantCasingIndexAsks(test *testing.T, gathered *programCacheAsks) {
	test.Helper()
	const subject = "source/Source.ts"
	const reader = "source/Reader.ts"
	const exports = "export const archivePath = 'archive';\nexport const otherPath = 'other';\n"
	for _, fixture := range []programCacheFixture{
		{"nothing imported", map[string]string{
			subject: exports,
			reader:  "export const Reading = 'nothing';\n",
		}, subject},
		{"one name imported", map[string]string{
			subject: exports,
			reader:  "import { archivePath } from './Source';\nexport const Reading = archivePath;\n",
		}, subject},
		{"the other name imported", map[string]string{
			subject: exports,
			reader:  "import { otherPath } from './Source';\nexport const Reading = otherPath;\n",
		}, subject},
		{"everything exported again", map[string]string{
			subject: exports,
			reader:  "export * from './Source';\n",
		}, subject},
	} {
		probe := ConsistencyRequireConstantCasing
		probe.Run = func(
			ruleContext rule.Context,
			options rule.Given[ConsistencyRequireConstantCasingOptions],
		) rule.Listeners {
			view, file := ruleContext.Program, ruleContext.SourceFile
			gathered.add(fixture.name+", the fingerprint", func() string {
				return fmt.Sprintf("%x", constantCasingFingerprint(view, options))
			})
			gathered.add(fixture.name+", whether nothing imports the name", func() string {
				return fmt.Sprint(importerIndexFor(view).provablyUnimported(file, "archivePath"))
			})
			return nil
		}
		rule_testing.RunTypedFilesGivenFor(test, probe, fixture.files, fixture.subject,
			func(string) rule.Given[ConsistencyRequireConstantCasingOptions] {
				return rule.Given[ConsistencyRequireConstantCasingOptions]{}
			})
	}
}

// fingerprintAsks gathers subject's program fingerprint over each fixture, for a rule whose cache its fingerprint asks.
func fingerprintAsks(
	test *testing.T,
	gathered *programCacheAsks,
	subject rule.Rule[rule.NoOptions],
	fixtures []programCacheFixture,
) {
	test.Helper()
	for _, fixture := range fixtures {
		probe := subject
		probe.Run = func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			view := ruleContext.Program
			gathered.add(fixture.name, func() string {
				return fmt.Sprintf("%x", subject.ProgramFingerprint(view, options))
			})
			return nil
		}
		rule_testing.RunTypedFilesGivenFor(test, probe, fixture.files, fixture.subject,
			func(string) rule.Given[rule.NoOptions] { return rule.Given[rule.NoOptions]{} })
	}
}

// importCycleFixtures are programs whose imports make different cycles.
func importCycleFixtures() []programCacheFixture {
	const first = "source/First.ts"
	const second = "source/Second.ts"
	const third = "source/Third.ts"
	const loadsFirst = "import { First } from './First';\n"
	const loadsSecond = "import { Second } from './Second';\n"
	const loadsThird = "import { Third } from './Third';\n"
	return []programCacheFixture{
		{"no cycle", map[string]string{
			first:  loadsSecond + "export const First = () => Second;\n",
			second: "export const Second = () => 2;\n",
			third:  "export const Third = () => 3;\n",
		}, first},
		{"a cycle of two", map[string]string{
			first:  loadsSecond + "export const First = () => Second;\n",
			second: loadsFirst + "export const Second = () => First;\n",
			third:  "export const Third = () => 3;\n",
		}, first},
		{"a cycle of three", map[string]string{
			first:  loadsSecond + "export const First = () => Second;\n",
			second: loadsThird + "export const Second = () => Third;\n",
			third:  loadsFirst + "export const Third = () => First;\n",
		}, first},
		{"the cycle of three, the other way round", map[string]string{
			first:  loadsThird + "export const First = () => Third;\n",
			second: loadsFirst + "export const Second = () => First;\n",
			third:  loadsSecond + "export const Third = () => Second;\n",
		}, first},
	}
}

// importCycleAsks gathers what the import cycle rule's fingerprint asks of
// correctnessNoImportCycleLoadTimeReadSyntacticCache: the cycles a program's imports make.
func importCycleAsks(test *testing.T, gathered *programCacheAsks) {
	test.Helper()
	fingerprintAsks(test, gathered, CorrectnessNoImportCycleLoadTimeRead, importCycleFixtures())
}

// importCycleGraphAsks gathers what the import cycle rule asks of correctnessNoImportCycleLoadTimeReadCache as it
// judges a file: the cycles left once the checker has said which imports survive. The graph is built with the asker's
// checker, which nothing else holds, since each fixture here is built for its own run.
func importCycleGraphAsks(test *testing.T, gathered *programCacheAsks) {
	test.Helper()
	for _, fixture := range importCycleFixtures() {
		probe := CorrectnessNoImportCycleLoadTimeRead
		probe.Run = func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
			gathered.add(fixture.name, func() string {
				graph := correctnessNoImportCycleLoadTimeReadGraphFor(ruleContext)
				return fmt.Sprint(graph.component, graph.edges)
			})
			return nil
		}
		rule_testing.RunTypedFilesGivenFor(test, probe, fixture.files, fixture.subject,
			func(string) rule.Given[rule.NoOptions] { return rule.Given[rule.NoOptions]{} })
	}
}

// englishTableAsks gathers what the untranslated value rule asks of localizationNoUntranslatedValueFingerprints: the
// English tables of a program, over programs whose tables differ in words, in number and in place.
func englishTableAsks(test *testing.T, gathered *programCacheAsks) {
	test.Helper()
	const orders = "source/orders/translations/en.ts"
	const billing = "source/billing/translations/en.ts"
	const page = "source/Page.ts"
	const greeting = "export default { Greeting: 'Hello there' };\n"
	const pageSource = "export const Page = 'page';\n"
	fingerprintAsks(test, gathered, LocalizationNoUntranslatedValue, []programCacheFixture{
		{"no table", map[string]string{page: pageSource}, page},
		{"one table", map[string]string{page: pageSource, orders: greeting}, page},
		{"one table in other words", map[string]string{
			page:   pageSource,
			orders: "export default { Greeting: 'Good morning' };\n",
		}, page},
		{"one table in another folder", map[string]string{page: pageSource, billing: greeting}, page},
		{"two tables", map[string]string{page: pageSource, orders: greeting, billing: greeting}, page},
	})
}

// ambientModuleAsks gathers what the path alias rules ask of ambientModuleNamesCache: the modules a program declares by
// name, over programs that declare different ones.
func ambientModuleAsks(test *testing.T, gathered *programCacheAsks) {
	test.Helper()
	const subject = "source/Page.ts"
	const declarations = "source/names.d.ts"
	const page = "export const Page = 'page';\n"
	for _, fixture := range []programCacheFixture{
		{"no module declared", map[string]string{subject: page}, subject},
		{"one module declared", map[string]string{
			subject:      page,
			declarations: "declare module 'orders' {}\n",
		}, subject},
		{"two modules declared", map[string]string{
			subject:      page,
			declarations: "declare module 'orders' {}\ndeclare module 'billing' {}\n",
		}, subject},
	} {
		probe := ImportRequirePathAlias
		probe.Run = func(ruleContext rule.Context, _ rule.Given[ImportRequirePathAliasOptions]) rule.Listeners {
			view := ruleContext.Program
			gathered.add(fixture.name, func() string {
				return fmt.Sprint(slices.Sorted(maps.Keys(ambientModuleNames(view))))
			})
			return nil
		}
		rule_testing.RunTypedFilesGivenFor(test, probe, fixture.files, fixture.subject,
			func(string) rule.Given[ImportRequirePathAliasOptions] {
				return rule.Given[ImportRequirePathAliasOptions]{}
			})
	}
}

// moduleExportAsks gathers what the forbidden source rule asks of moduleExportNamesCache: the names two modules of a
// program export, over programs whose modules export different ones.
func moduleExportAsks(test *testing.T, gathered *programCacheAsks) {
	test.Helper()
	const subject = "source/Page.ts"
	const page = "export const Page = 'page';\n"
	for _, fixture := range []programCacheFixture{
		{"one name each", map[string]string{
			subject:             page,
			"source/Orders.ts":  "export const Orders = 1;\n",
			"source/Billing.ts": "export const Billing = 1;\n",
		}, subject},
		{"a default beside a name", map[string]string{
			subject:             page,
			"source/Orders.ts":  "export const Orders = 1;\nexport default Orders;\n",
			"source/Billing.ts": "export const Invoices = 1;\n",
		}, subject},
		{"one exporting the other's", map[string]string{
			subject:             page,
			"source/Orders.ts":  "export * from './Billing';\n",
			"source/Billing.ts": "export const Billing = 1;\nexport const Invoices = 1;\n",
		}, subject},
	} {
		probe := ImportNoForbiddenSource
		probe.Run = func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
			view := ruleContext.Program
			folder := path.Dir(ruleContext.SourceFile.FileName().AsString())
			for _, module := range []string{"Orders.ts", "Billing.ts"} {
				gathered.add(fixture.name+", "+module, func() string {
					exports := moduleExportNamesOf(view, folder+"/"+module)
					return fmt.Sprint(exports.isWhole, slices.Sorted(maps.Keys(exports.names)))
				})
			}
			return nil
		}
		rule_testing.RunTypedFilesGivenFor(test, probe, fixture.files, fixture.subject,
			func(string) rule.Given[rule.NoOptions] { return rule.Given[rule.NoOptions]{} })
	}
}

// nextConfigurationAsks gathers what the rules a next.config is exempt from ask of nextConfigurationClosureCache: the
// files it loads, and those nothing else loads, over programs whose next.config loads different ones.
func nextConfigurationAsks(test *testing.T, gathered *programCacheAsks) {
	test.Helper()
	const subject = "source/Settings.ts"
	const settings = "export const Settings = {};\n"
	const loadsSettings = "import { Settings } from './source/Settings';\nexport default Settings;\n"
	for _, fixture := range []programCacheFixture{
		{"no next.config", map[string]string{subject: settings}, subject},
		{"loaded by next.config alone", map[string]string{
			subject:          settings,
			"next.config.ts": loadsSettings,
		}, subject},
		{"loaded by a page too", map[string]string{
			subject:          settings,
			"next.config.ts": loadsSettings,
			"source/Page.ts": "import { Settings } from './Settings';\nexport const Page = Settings;\n",
		}, subject},
	} {
		probe := CorrectnessNoLoadTimeImportMetaPath
		probe.Run = func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
			view, file := ruleContext.Program, ruleContext.SourceFile
			for name, ask := range map[string]func() string{
				"whether it is loaded": func() string {
					return fmt.Sprint(isInNextConfigurationClosure(view, file))
				},
				"whether nothing else loads it": func() string {
					return fmt.Sprint(isLoadedOnlyByNextConfiguration(view, file))
				},
				"the loaded files' fingerprint": func() string {
					return fmt.Sprintf("%x", nextConfigurationClosureFingerprint(view, [sha256.Size]byte{}))
				},
				"the fingerprint of those nothing else loads": func() string {
					return fmt.Sprintf("%x", nextConfigurationLoadedOnlyFingerprint(view, [sha256.Size]byte{}))
				},
			} {
				gathered.add(fixture.name+", "+name, ask)
			}
			return nil
		}
		rule_testing.RunTypedFilesGivenFor(test, probe, fixture.files, fixture.subject,
			func(string) rule.Given[rule.NoOptions] { return rule.Given[rule.NoOptions]{} })
	}
}

// loadTimeEntryAsks gathers what the load time work rules ask of noLoadTimeWorkEntriesCache: the files a program starts
// from, over programs that start from different ones, each with a worker and with none.
func loadTimeEntryAsks(test *testing.T, gathered *programCacheAsks) {
	test.Helper()
	const index = "source/Index.ts"
	for _, fixture := range []programCacheFixture{
		{"no entry", map[string]string{
			noLoadTimeWorkSubject:     "export const Orders = [];\n",
			noLoadTimeWorkWorkerEntry: "export {};\n",
		}, noLoadTimeWorkSubject},
		{"a package's entry", map[string]string{
			"package.json":            `{ "main": "source/Index.ts" }`,
			index:                     "export {};\n",
			noLoadTimeWorkSubject:     "export const Orders = [];\n",
			noLoadTimeWorkWorkerEntry: "export {};\n",
		}, noLoadTimeWorkSubject},
	} {
		probe := CorrectnessNoLoadTimeWork
		probe.Run = func(ruleContext rule.Context, options rule.Given[WorkersOptions]) rule.Listeners {
			view := ruleContext.Program
			for name, given := range map[string]rule.Given[WorkersOptions]{
				"with a worker": options,
				"with none":     {},
			} {
				gathered.add(fixture.name+", "+name, func() string {
					return fmt.Sprint(noLoadTimeWorkEntriesFor(view, given).names)
				})
			}
			return nil
		}
		rule_testing.RunTypedFilesWithOptionsFor(test, probe, fixture.files, fixture.subject, noLoadTimeWorkOptions)
	}
}

// folderFixtures are programs whose folders differ in which is a Go package and which holds a route handler.
func folderFixtures() []programCacheFixture {
	const subject = "markdown_blocks/Heading.ts"
	const value = "export const Value = 1;\n"
	return []programCacheFixture{
		{"neither", map[string]string{subject: value, "app/feed.csv/Feed.ts": value}, subject},
		{"a Go package", map[string]string{
			subject:                     value,
			"app/feed.csv/Feed.ts":      value,
			"go.mod":                    kebabCaseFolderNameGoModule,
			"markdown_blocks/blocks.go": "package markdown_blocks\n",
		}, subject},
		{"a route handler", map[string]string{
			subject:                 value,
			"app/feed.csv/route.ts": value,
		}, subject},
	}
}

// folderAsks gathers ask's answer for each folder of each fixture, handed the folder's absolute path.
func folderAsks(
	test *testing.T,
	gathered *programCacheAsks,
	ask func(program rule.Program, directory string) bool,
) {
	test.Helper()
	for _, fixture := range folderFixtures() {
		probe := ConsistencyRequireKebabCaseFolderName
		probe.Run = func(ruleContext rule.Context, options rule.Given[ProjectRootOptions]) rule.Listeners {
			view := ruleContext.Program
			atFixture, _ := options.Read()
			for _, folder := range []string{"markdown_blocks", "app", "app/feed.csv"} {
				gathered.add(fixture.name+", "+folder, func() string {
					return fmt.Sprint(ask(view, atFixture.ProjectRoot+"/"+folder))
				})
			}
			return nil
		}
		rule_testing.RunTypedFilesWithOptionsFor(test, probe, fixture.files, fixture.subject,
			kebabCaseFolderNameAtFixture)
	}
}

// goPackageAsks gathers what the folder rules ask of goPackageFoldersByProgram: whether a folder is a Go package.
func goPackageAsks(test *testing.T, gathered *programCacheAsks) {
	test.Helper()
	folderAsks(test, gathered, func(program rule.Program, directory string) bool {
		return goPackageFoldersOf(program).isPackage(directory)
	})
}

// routeHandlerAsks gathers what the kebab-case folder rule asks of routeFoldersByProgram: whether a folder directly
// holds a route handler.
func routeHandlerAsks(test *testing.T, gathered *programCacheAsks) {
	test.Helper()
	folderAsks(test, gathered, func(program rule.Program, directory string) bool {
		return routeFoldersOf(program).holdsRouteHandler(directory)
	})
}

// programCacheRow is one cache the rules keep of a whole program: the package's variables and types that hold it, as
// keptState names them, and what gathers the questions asked of it.
type programCacheRow struct {
	name   string
	holds  []string
	gather func(test *testing.T, gathered *programCacheAsks)
}

// programCacheRows is every cache the rules keep of a whole program (TestEveryCacheTheRulesKeepIsAskedAtOnce).
func programCacheRows() []programCacheRow {
	return []programCacheRow{
		{"the files workerd runs", []string{"workerdClosureCache"}, workerdClosureAsks},
		{"the test material verdicts", []string{"testMaterialFoldersCache", "testMaterialVerdicts"},
			testMaterialVerdictAsks},
		{"the constant casing index", []string{"importerCache"}, constantCasingIndexAsks},
		{"the import cycles", []string{"correctnessNoImportCycleLoadTimeReadSyntacticCache"}, importCycleAsks},
		{"the import cycles that load", []string{"correctnessNoImportCycleLoadTimeReadCache"}, importCycleGraphAsks},
		{"the English tables", []string{"localizationNoUntranslatedValueFingerprints"}, englishTableAsks},
		{"the modules declared by name", []string{"ambientModuleNamesCache"}, ambientModuleAsks},
		{"the names modules export", []string{"moduleExportNamesCache"}, moduleExportAsks},
		{"the files next.config loads", []string{"nextConfigurationClosureCache"}, nextConfigurationAsks},
		{"the files a program starts from", []string{"noLoadTimeWorkEntriesCache"}, loadTimeEntryAsks},
		{"the Go packages' folders", []string{"goPackageFolders", "goPackageFoldersByProgram"}, goPackageAsks},
		{"the route handlers' folders", []string{"routeFolders", "routeFoldersByProgram"}, routeHandlerAsks},
	}
}

// What a nexus rule knows of a whole program is built on its first ask and kept in a package variable, which every
// worker of a walk reads and which another program's ask replaces. Sixteen askers at once ask over several programs, so
// what is kept is replaced under every reader, and each must be answered as it was alone (#c1krx1y). An answer can come
// out right through a race, so what holds each cache's lock in place is this test's run under -race
// (command/steward's race_gated.go).
func TestProgramCachesAskedAtOnceAnswerAsTheyDoAlone(test *testing.T) {
	test.Parallel()
	for _, cache := range programCacheRows() {
		test.Run(cache.name, func(test *testing.T) {
			test.Parallel()
			gathered := &programCacheAsks{}
			cache.gather(test, gathered)
			distinct := map[string]bool{}
			for _, question := range gathered.asks {
				distinct[question.alone] = true
			}
			if len(distinct) < 2 {
				test.Fatalf("%d questions have %d answers between them, so one given another's would pass",
					len(gathered.asks), len(distinct))
			}
			var wait sync.WaitGroup
			for asker := range uint64(16) {
				wait.Go(func() {
					random := rand.New(rand.NewPCG(asker, 0))
					for range 200 {
						question := gathered.asks[random.IntN(len(gathered.asks))]
						if answer := question.ask(); answer != question.alone {
							test.Errorf("%s: answered %s at once, and %s alone", question.name, answer, question.alone)
							return
						}
					}
				})
			}
			wait.Wait()
		})
	}
}
