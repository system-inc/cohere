package nexus

import (
	"crypto/sha256"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// testMaterialAtFixture is the rule's options for a fixture rooted where it was written.
func testMaterialAtFixture(directory string) ProjectRootOptions {
	return ProjectRootOptions{ProjectRoot: tspath.NormalizePath(filepath.ToSlash(directory))}
}

// runTestMaterial runs the rule on one file of a fixture tree written to disk, so the folders it lists are there.
func runTestMaterial(test *testing.T, files map[string]string, subject string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithOptionsFor(
		test,
		ConsistencyRequireTestMaterialInTestsFolder,
		files,
		subject,
		testMaterialAtFixture,
	)
}

// testMaterialReportedOf is the run's reported folders over a fixture, relative to its root, read through the
// Program the walk hands the rule, so a folder no finding names is seen too.
func testMaterialReportedOf(test *testing.T, files map[string]string, subject string) []string {
	test.Helper()
	var reported []string
	ran := false
	probe := ConsistencyRequireTestMaterialInTestsFolder
	probe.Run = func(ruleContext rule.Context, options rule.Given[ProjectRootOptions]) rule.Listeners {
		settings, _ := options.Read()
		ran = true
		for _, folder := range testMaterialFoldersOf(ruleContext.Program, settings.ProjectRoot).reported {
			reported = append(reported, strings.TrimPrefix(folder, settings.ProjectRoot+"/"))
		}
		return nil
	}
	rule_testing.RunTypedFilesWithOptionsFor(test, probe, files, subject, testMaterialAtFixture)
	if !ran {
		test.Fatal("the probe never ran, so no folder was read")
	}
	return reported
}

// expectTestMaterialFindings holds a result to one finding per folder, in order, each on the reach whose source
// text is given and naming the folder.
func expectTestMaterialFindings(test *testing.T, result rule_testing.Result, want ...[2]string) {
	test.Helper()
	ids := make([]string, len(want))
	for index := range want {
		ids[index] = "testMaterialOutsideTestsFolder"
	}
	rule_testing.ExpectFindings(test, result, ids...)
	text := result.SourceFile.Text()
	for index, diagnostic := range result.Diagnostics {
		if got := text[diagnostic.Range.Pos():diagnostic.Range.End()]; got != want[index][0] {
			test.Errorf("finding %d sits on %q, want %q", index, got, want[index][0])
		}
		message := diagnostic.Message.Description
		if !strings.HasPrefix(message, `Folder "`+want[index][1]+`" holds only what tests read`) {
			test.Errorf("finding %d reads %q, want it to name %q", index, message, want[index][1])
		}
		if !strings.Contains(message, "kebab-case, like `tests/recorded-streams/`") {
			test.Errorf("finding %d reads %q, which does not name the kebab-case subfolder", index, message)
		}
	}
}

// codecModule is a module whose test reads two fixtures, by a URL and by a relative literal, the shapes Nexus's
// `encoding/fixtures` is read by.
func codecModule(folder string) map[string]string {
	return map[string]string{
		"codec/Codec.ts": `export function decode(text: string): string { return text; }`,
		"codec/Codec.test.ts": `
import { readFileSync } from 'node:fs';
import { decode } from './Codec';
const vector = readFileSync(new URL('./` + folder + `/vector.json', import.meta.url), 'utf8');
const sample = readFileSync('./` + folder + `/sample.txt', 'utf8');
export const decoded = decode(vector + sample);
`,
		"codec/" + folder + "/vector.json": `{ "input": "a" }`,
		"codec/" + folder + "/sample.txt":  `sample`,
	}
}

func TestConsistencyRequireTestMaterialInTestsFolderReportsAFixturesFolder(test *testing.T) {
	test.Parallel()

	result := runTestMaterial(test, codecModule("fixtures"), "codec/Codec.test.ts")
	// Two reaches into one folder are one finding, on the first.
	expectTestMaterialFindings(test, result,
		[2]string{"new URL('./fixtures/vector.json', import.meta.url)", "codec/fixtures"})
}

// A folder named for anything but tests is judged by what reads it, so a `vectors/` is caught as a `fixtures/` is.
func TestConsistencyRequireTestMaterialInTestsFolderJudgesByReaderNotByName(test *testing.T) {
	test.Parallel()

	result := runTestMaterial(test, codecModule("vectors"), "codec/Codec.test.ts")
	expectTestMaterialFindings(test, result,
		[2]string{"new URL('./vectors/vector.json', import.meta.url)", "codec/vectors"})
}

// The folder's files in `tests/`, or in a subfolder of it named for its contents, are where they belong.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesTestsAlone(test *testing.T) {
	test.Parallel()

	for _, folder := range []string{"tests", "tests/recorded-streams"} {
		test.Run(folder, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runTestMaterial(test, codecModule(folder), "codec/Codec.test.ts"))
		})
	}
}

// A folder read whole, by `path.join(__dirname, 'fixtures')`, reaches every file in it.
func TestConsistencyRequireTestMaterialInTestsFolderReportsAFolderReadWhole(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"hashing/Hash.ts": `export function hash(text: string): string { return text; }`,
		"hashing/Hash.test.ts": `
import path from 'node:path';
import { readdirSync } from 'node:fs';
import { hash } from './Hash';
const fixtures = path.join(__dirname, 'fixtures');
export const hashed = readdirSync(fixtures).map((name) => hash(path.join(fixtures, name)));
export const vector = hash(path.join(fixtures, 'vectors', 'one.txt'));
`,
		"hashing/fixtures/one.bin":         `1`,
		"hashing/fixtures/two.bin":         `2`,
		"hashing/fixtures/vectors/one.txt": `3`,
	}
	result := runTestMaterial(test, files, "hashing/Hash.test.ts")
	// The folder inside it is reached too, and only the outermost is reported, since moving it moves the other.
	expectTestMaterialFindings(test, result, [2]string{"path.join(__dirname, 'fixtures')", "hashing/fixtures"})
}

// A file no test reaches is something the rule cannot account for, a file read by a computed path or nothing at all,
// so the folder is silent.
func TestConsistencyRequireTestMaterialInTestsFolderNeedsEveryFileReached(test *testing.T) {
	test.Parallel()

	files := codecModule("fixtures")
	files["codec/fixtures/unread.json"] = `{}`
	rule_testing.ExpectClean(test, runTestMaterial(test, files, "codec/Codec.test.ts"))

	// A folder a test names that holds nothing, one it writes as it runs, holds no material, and neither does a
	// folder a tool names with a dot.
	written := map[string]string{
		"build/Build.ts":           `export const build = 1;`,
		"build/Build.test.ts":      `import { writeFileSync, readFileSync } from 'node:fs'; import { build } from './Build'; writeFileSync('./out/result.json', String(build)); export const read = readFileSync('./.cache/a.json', 'utf8');`,
		"build/.cache/a.json":      `{}`,
		"build/.cache/nested.json": `{}`,
	}
	written["build/Build.test.ts"] += "\nexport const nested = readFileSync('./.cache/nested.json', 'utf8');"
	rule_testing.ExpectClean(test, runTestMaterial(test, written, "build/Build.test.ts"))
}

// A path joined onto anything but the reader's own place, the working directory here, names nothing the rule can
// find, so its later pieces are never read against the reader's folder.
func TestConsistencyRequireTestMaterialInTestsFolderReadsAJoinFromItsStart(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"codec/Codec.ts":        `export const codec = 1;`,
		"codec/Codec.test.ts":   `import { readFileSync } from 'node:fs'; import path from 'node:path'; import { codec } from './Codec'; export const read = codec + readFileSync(path.join(process.cwd(), './fixtures/a.json'), 'utf8');`,
		"codec/fixtures/a.json": `{}`,
		"codec/fixtures/b.json": `{}`,
		"codec/Codec.b.test.ts": `import { readFileSync } from 'node:fs'; import { codec } from './Codec'; export const read = codec + readFileSync('./fixtures/b.json', 'utf8');`,
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, files, "codec/Codec.b.test.ts"))
}

// A folder held in a constant that is only built on, `const text = join(import.meta.dirname, 'text')` read as
// `join(text, 'preamble', 'a.md')`, is where paths start, so it reaches only the files the longer paths name, as
// ahra's `soul/text/` is read.
func TestConsistencyRequireTestMaterialInTestsFolderReadsABaseThroughItsLongerPaths(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"soul/Build.ts": `export const build = 1;`,
		"soul/Build.test.ts": `
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { build } from './Build';
const text = path.join(import.meta.dirname, 'text');
export const read = build + readFileSync(path.join(text, 'preamble', 'a.md'), 'utf8');
`,
		"soul/text/preamble/a.md": `a`,
		"soul/text/preamble/b.md": `b`,
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, files, "soul/Build.test.ts"))

	// The same constant handed to a read is a folder read whole.
	files["soul/Build.test.ts"] += "export const listed = readdirSync(text);\n"
	files["soul/Build.test.ts"] = strings.Replace(files["soul/Build.test.ts"], "import { readFileSync }",
		"import { readdirSync, readFileSync }", 1)
	result := runTestMaterial(test, files, "soul/Build.test.ts")
	expectTestMaterialFindings(test, result, [2]string{"path.join(import.meta.dirname, 'text')", "soul/text"})
}

// A product file reading a folder by a name it computes, `join(import.meta.dirname, 'clearance', name)` or a
// project-relative `projectPath('parity', 'repositories', name)`, reads it at runtime, so the folder is the product's
// even when tests read every file in it by name.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesAFolderTheProductComputesAlone(test *testing.T) {
	test.Parallel()

	tested := `
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { run } from './Verbs';
export const scripts = run('scan') + readFileSync(path.join(import.meta.dirname, 'clearance', 'scan.py'), 'utf8')
	+ readFileSync(path.join(import.meta.dirname, 'clearance', 'end.py'), 'utf8')
	+ readFileSync(path.join(import.meta.dirname, 'clearance', 'held', 'plant.py'), 'utf8');
`
	// The folder inside it is the product's too: a folder read by a computed name is read at any depth.
	scripts := map[string]string{
		"modules/loom/clearance/scan.py":       `print("scan")`,
		"modules/loom/clearance/end.py":        `print("end")`,
		"modules/loom/clearance/held/plant.py": `print("plant")`,
		"modules/loom/Verbs.test.ts":           tested,
	}
	for name, product := range map[string]string{
		"by a join":         `import path from 'node:path'; export function run(name: string): string { return path.join(import.meta.dirname, 'clearance', name + '.py'); }`,
		"by a project path": `declare function projectPath(...segments: string[]): string; export function run(name: string): string { return projectPath('loom', 'clearance', name); }`,
		"by a path's tail":  `export function run(name: string): string { return process.cwd() + '/loom/clearance/' + name; }`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{"modules/loom/Verbs.ts": product}
			for file, contents := range scripts {
				files[file] = contents
			}
			rule_testing.ExpectClean(test, runTestMaterial(test, files, "modules/loom/Verbs.test.ts"))
		})
	}

	// A product that names the folder in no path, only in a message, leaves it to the tests, and so does one that
	// names its own folder, or the one above it, to find its neighbours.
	files := map[string]string{
		"modules/loom/Verbs.ts": `import path from 'node:path'; export const here = path.join(import.meta.dirname, '..'); export function run(name: string): string { console.log('clearance'); return name; }`,
	}
	for file, contents := range scripts {
		files[file] = contents
	}
	result := runTestMaterial(test, files, "modules/loom/Verbs.test.ts")
	expectTestMaterialFindings(test, result,
		[2]string{"path.join(import.meta.dirname, 'clearance', 'scan.py')", "modules/loom/clearance"})
}

// A product `data/` a product file imports stays silent when a test reads it too.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesProductDataAlone(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"prices/Prices.ts":      `import { Rates } from './data/Rates'; export const prices = Rates;`,
		"prices/data/Rates.ts":  `export const Rates = { usd: 1 };`,
		"prices/data/rates.txt": `usd 1`,
		"prices/Prices.test.ts": `
import { readFileSync } from 'node:fs';
import { Rates } from './data/Rates';
import { prices } from './Prices';
export const same = prices === Rates && readFileSync('./data/rates.txt', 'utf8');
`,
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, files, "prices/Prices.test.ts"))

	// The product reaching it by a path rather than an import holds it as well.
	files["prices/Prices.ts"] = `
import { readFileSync } from 'node:fs';
import path from 'node:path';
export const prices = readFileSync(path.join(__dirname, 'data', 'rates.txt'), 'utf8');
`
	files["prices/Prices.test.ts"] = `
import { readFileSync } from 'node:fs';
import { prices } from './Prices';
export const same = prices === readFileSync('./data/rates.txt', 'utf8');
`
	delete(files, "prices/data/Rates.ts")
	rule_testing.ExpectClean(test, runTestMaterial(test, files, "prices/Prices.test.ts"))

	// And from another module, whose product reads the folder as surely as one beside it.
	far := map[string]string{
		"prices/Prices.ts":      `export const prices = 1;`,
		"prices/data/rates.txt": `usd 1`,
		"prices/Prices.test.ts": `
import { readFileSync } from 'node:fs';
import { prices } from './Prices';
export const same = prices === readFileSync('./data/rates.txt', 'utf8').length;
`,
		"tools/inspect/Inspect.ts": `
import { readFileSync } from 'node:fs';
import path from 'node:path';
export const rates = readFileSync(path.join(__dirname, '..', '..', 'prices', 'data', 'rates.txt'), 'utf8');
`,
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, far, "prices/Prices.test.ts"))

	// And by an alias, which only the program's module resolution can follow into the folder.
	aliased := map[string]string{
		"tsconfig.json": `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": [],
		"paths": { "#rates/*": ["./prices/data/*"] }
	},
	"include": ["**/*.ts"]
}`,
		"prices/Prices.ts":      `import { Rates } from '#rates/Rates'; export const prices = Rates;`,
		"prices/data/Rates.ts":  `export const Rates = { usd: 1 };`,
		"prices/data/rates.txt": `usd 1`,
		"prices/Prices.test.ts": `
import { readFileSync } from 'node:fs';
import { Rates } from './data/Rates';
import { prices } from './Prices';
export const same = prices === Rates && readFileSync('./data/rates.txt', 'utf8');
`,
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, aliased, "prices/Prices.test.ts"))
}

// A folder named `test` holding a page the product routes to is the product's, as www-connected-app's
// `tools/port-checker/test/` is, even when a test imports the page too.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesAProductTestFolderAlone(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"port-checker/Menu.ts":       `import Page from './test/Page'; export const pages = [Page];`,
		"port-checker/test/Page.tsx": `export default function Page(): null { return null; }`,
		"port-checker/Menu.test.ts":  `import Page from './test/Page'; import { pages } from './Menu'; export const has = pages.includes(Page);`,
		// A test inside it, away from any subject of its stem, is test material, and the product still holds the
		// folder.
		"port-checker/test/Checks.test.ts": `import Page from './Page'; export const checked = Page();`,
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, files, "port-checker/test/Checks.test.ts"))
	rule_testing.ExpectClean(test, runTestMaterial(test, files, "port-checker/Menu.test.ts"))
}

// A folder holding a test's subject is a module, even when only that test reaches it: `cli/Run.ts` is what
// `spec/Run.test.ts` tests. The test's own folder, apart from its subject, is the material, and the test is reported
// at its start, since it reaches nothing in its folder. A helpers folder only tests import, with no test of its own,
// is test material.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesASubjectsFolderAlone(test *testing.T) {
	test.Parallel()

	// The subject sits below the folder, so every folder above it is the module's too.
	subject := map[string]string{
		"cli/commands/Run.ts": `export function run(): number { return 1; }`,
		"spec/Run.test.ts":    `import { run } from '../cli/commands/Run'; export const ran = run();`,
	}
	expectTestMaterialFindings(test, runTestMaterial(test, subject, "spec/Run.test.ts"), [2]string{"", "spec"})
	reported := testMaterialReportedOf(test, subject, "spec/Run.test.ts")
	if !slices.Equal(reported, []string{"spec"}) {
		test.Errorf("reported %v, want only spec", reported)
	}

	support := map[string]string{
		"thing/Thing.ts":           `export const thing = 1;`,
		"thing/Thing.test.ts":      `import { make } from './helpers/Make'; import { thing } from './Thing'; export const made = make(thing);`,
		"thing/helpers/Make.ts":    `import { sample } from './Sample'; export function make(value: number): number { return value + sample; }`,
		"thing/helpers/Sample.ts":  `import { readFileSync } from 'node:fs'; export const sample = readFileSync('./sample.txt', 'utf8').length;`,
		"thing/helpers/sample.txt": `2`,
	}
	result := runTestMaterial(test, support, "thing/Thing.test.ts")
	expectTestMaterialFindings(test, result, [2]string{"'./helpers/Make'", "thing/helpers"})
	// The finding is the test's: the support reaching into its own folder carries none.
	rule_testing.ExpectClean(test, runTestMaterial(test, support, "thing/helpers/Sample.ts"))
}

// A finding sits on a test's reach, so a folder only test support reaches, a helper in `tests/` reading a
// `vectors/` beside it, is silent: no test reaches it to carry the finding.
func TestConsistencyRequireTestMaterialInTestsFolderNeedsATestToReachTheFolder(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"codec/Codec.ts":        `export const codec = 1;`,
		"codec/tests/Load.ts":   `import { readFileSync } from 'node:fs'; export function load(): string { return readFileSync('../vectors/a.txt', 'utf8'); }`,
		"codec/vectors/a.txt":   `a`,
		"codec/vectors/b.txt":   `b`,
		"codec/tests/Second.ts": `import { readFileSync } from 'node:fs'; export const second = readFileSync('../vectors/b.txt', 'utf8');`,
		"codec/Codec.test.ts":   `import { load } from './tests/Load'; import { second } from './tests/Second'; import { codec } from './Codec'; export const loaded = load() + second + codec;`,
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, files, "codec/Codec.test.ts"))
	// It is not reported at all, so the fingerprint does not move for a folder no finding names.
	if reported := testMaterialReportedOf(test, files, "codec/Codec.test.ts"); len(reported) != 0 {
		test.Errorf("reported %v, want none", reported)
	}
}

// Go keeps `testdata/` beside a Go package's files, since its toolchain skips that name. The same folder with no Go
// beside it is TypeScript's, and judged.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesGoTestdataAlone(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"tool/Case.ts":            `export const kind = 'case';`,
		"tool/Case.test.ts":       `import { readFileSync } from 'node:fs'; import { kind } from './Case'; export const read = kind + readFileSync('./testdata/case.json', 'utf8');`,
		"tool/testdata/case.json": `{}`,
		"tool/main.go":            `package main`,
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, files, "tool/Case.test.ts"))

	delete(files, "tool/main.go")
	result := runTestMaterial(test, files, "tool/Case.test.ts")
	expectTestMaterialFindings(test, result, [2]string{"'./testdata/case.json'", "tool/testdata"})
}

// A tool's configuration reaching the folder neither holds it for the product nor counts as a test's reach, and a
// configuration file inside it need not be reached.
func TestConsistencyRequireTestMaterialInTestsFolderIgnoresToolConfiguration(test *testing.T) {
	test.Parallel()

	files := codecModule("fixtures")
	files["vitest.config.ts"] = `export default { setupFiles: ['./codec/fixtures/vector.json'] };`
	files["codec/fixtures/project/vitest.config.ts"] = `export default {};`
	result := runTestMaterial(test, files, "codec/Codec.test.ts")
	expectTestMaterialFindings(test, result,
		[2]string{"new URL('./fixtures/vector.json', import.meta.url)", "codec/fixtures"})
}

// A test reading its own folder or its module's whole reaches nothing by that: the folder holding it is where it
// lives. Its own folder, a test of no single file and the case it reads, is the material, never its module.
func TestConsistencyRequireTestMaterialInTestsFolderReadsTheReadersFolderAsWhereItLives(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"module/suite/Suite.test.ts": `import { readFileSync, readdirSync } from 'node:fs'; import path from 'node:path'; export const here = readdirSync(path.join(__dirname, '..')).length + readFileSync('./case.txt', 'utf8').length;`,
		"module/suite/case.txt":      `case`,
		"module/Main.ts":             `export const main = 1;`,
	}
	result := runTestMaterial(test, files, "module/suite/Suite.test.ts")
	expectTestMaterialFindings(test, result, [2]string{"'./case.txt'", "module/suite"})
}

// A folder of tests kept away from their subjects, or of no single file, with the helpers they import, is test
// material: the commonest shape of all, a `test/` beside the source it tests.
func TestConsistencyRequireTestMaterialInTestsFolderReportsAFolderOfTestsAwayFromTheirSubjects(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"module/Thing.ts":                  `export const thing = 1;`,
		"application/Main.ts":              `import { thing } from '../module/Thing'; export const main = thing;`,
		"test/Helper.ts":                   `export function help(value: number): number { return value + 1; }`,
		"test/Flow.integration.test.ts":    `import { thing } from '../module/Thing'; import { help } from './Helper'; export const flowed = help(thing);`,
		"test/Startup.integration.test.ts": `import { thing } from '../module/Thing'; export const started = thing;`,
	}
	// One finding per test: on its first reach into the folder, or at its start when it reaches nothing there.
	expectTestMaterialFindings(test, runTestMaterial(test, files, "test/Flow.integration.test.ts"),
		[2]string{"'./Helper'", "test"})
	expectTestMaterialFindings(test, runTestMaterial(test, files, "test/Startup.integration.test.ts"),
		[2]string{"", "test"})

	// The same files in `tests/` are where they belong.
	moved := map[string]string{}
	for name, contents := range files {
		moved[strings.Replace(name, "test/", "tests/", 1)] = contents
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, moved, "tests/Flow.integration.test.ts"))
	rule_testing.ExpectClean(test, runTestMaterial(test, moved, "tests/Startup.integration.test.ts"))
}

// A module folder holding `Run.ts`, its `Run.test.ts` and an integration test of no single file is the module's: a
// test beside its subject is never material, so the folder holding it is not either.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesAModuleWithItsTestsAlone(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"run/Run.ts":      `export function run(): number { return 1; }`,
		"run/Run.test.ts": `import { run } from './Run'; export const ran = run();`,
		"run/Integration.test.ts": `import { run } from './Run'; import { helper } from './Integration.helpers';
export const ran = run() + helper;`,
		"run/Integration.helpers.ts": `export const helper = 1;`,
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, files, "run/Integration.test.ts"))
	rule_testing.ExpectClean(test, runTestMaterial(test, files, "run/Run.test.ts"))

	// A subject that is no program file, `rates.json` beside the `rates.test.ts` that checks it, is the module's as
	// well, though nothing marks it a subject but the test's name. Two such folders, so each test is answered from
	// its own folder's files, never another's.
	rates := map[string]string{
		"pricing/Pricing.ts":          `export const pricing = 1;`,
		"pricing/rates/rates.json":    `{ "usd": 1 }`,
		"pricing/rates/rates.test.ts": `import { readFileSync } from 'node:fs'; export const rates = readFileSync('./rates.json', 'utf8');`,
		"pricing/taxes/taxes.json":    `{ "vat": 1 }`,
		"pricing/taxes/taxes.test.ts": `import { readFileSync } from 'node:fs'; export const taxes = readFileSync('./taxes.json', 'utf8');`,
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, rates, "pricing/rates/rates.test.ts"))
	rule_testing.ExpectClean(test, runTestMaterial(test, rates, "pricing/taxes/taxes.test.ts"))
}

// Only a test is reported, and only with a project root.
func TestConsistencyRequireTestMaterialInTestsFolderJudgesOnlyTestsWithARoot(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(test, runTestMaterial(test, codecModule("fixtures"), "codec/Codec.ts"))

	unconfigured := rule_testing.RunTypedFilesGivenFor(
		test,
		ConsistencyRequireTestMaterialInTestsFolder,
		codecModule("fixtures"),
		"codec/Codec.test.ts",
		func(string) rule.Given[ProjectRootOptions] { return rule.Given[ProjectRootOptions]{} },
	)
	rule_testing.ExpectClean(test, unconfigured)
}

// A reach lands in a reported folder when it is the folder or sits anywhere below it, and a sibling whose name starts
// with the folder's is another folder.
func TestConsistencyRequireTestMaterialInTestsFolderPlacesAReachInItsFolder(test *testing.T) {
	test.Parallel()

	folders := &testMaterialFolders{
		reported: []string{"/project/codec/fixtures"},
		set:      map[string]bool{"/project/codec/fixtures": true},
	}
	for _, target := range []string{"/project/codec/fixtures", "/project/codec/fixtures/deep/a.json"} {
		if folder, inside := folders.folderOf(target); !inside || folder != "/project/codec/fixtures" {
			test.Errorf("folderOf %s = %q, %v, want the reported folder", target, folder, inside)
		}
	}
	for _, target := range []string{"/project/codec/fixtures-other/a.json", "/project/codec/Codec.ts"} {
		if folder, inside := folders.folderOf(target); inside {
			test.Errorf("folderOf %s = %q, want none", target, folder)
		}
	}
}

// testMaterialFingerprintOf is the rule's program fingerprint over a fixture written to disk, read through the
// Program the walk hands the rule, viewed under its own reads.
func testMaterialFingerprintOf(test *testing.T, files map[string]string, subject string) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := ConsistencyRequireTestMaterialInTestsFolder
	probe.Run = func(ruleContext rule.Context, options rule.Given[ProjectRootOptions]) rule.Listeners {
		fingerprint = ConsistencyRequireTestMaterialInTestsFolder.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFilesWithOptionsFor(test, probe, files, subject, testMaterialAtFixture)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// The fingerprint is the set of reported folders, proven both ways: a file joining the folder that no test reads, a
// product import of it, or a test's reach that completes another folder moves it; an edit that changes no reach
// leaves it, so the findings cache replays across it.
func TestConsistencyRequireTestMaterialInTestsFolderFingerprintsTheReportedFolders(test *testing.T) {
	test.Parallel()

	original := testMaterialFingerprintOf(test, codecModule("fixtures"), "codec/Codec.ts")

	moves := map[string]func(files map[string]string){
		"an unread file joins the folder": func(files map[string]string) {
			files["codec/fixtures/unread.json"] = `{}`
		},
		"the product imports the folder": func(files map[string]string) {
			files["codec/Codec.ts"] = `import vector from './fixtures/vector.json'; export const decode = () => vector;`
		},
		"the reported folder renamed": func(files map[string]string) {
			for name, contents := range codecModule("vectors") {
				files[name] = contents
			}
			delete(files, "codec/fixtures/vector.json")
			delete(files, "codec/fixtures/sample.txt")
		},
		"another test completes a folder": func(files map[string]string) {
			files["other/Other.ts"] = `export const other = 1;`
			files["other/Other.test.ts"] = `import { readFileSync } from 'node:fs'; import { other } from './Other';
export const read = other + readFileSync('./samples/a.txt', 'utf8');`
			files["other/samples/a.txt"] = `a`
		},
	}
	for name, move := range moves {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := codecModule("fixtures")
			move(files)
			if testMaterialFingerprintOf(test, files, "codec/Codec.ts") == original {
				test.Error("the reported folders changed and the fingerprint did not")
			}
		})
	}

	test.Run("an edit that changes no reach", func(test *testing.T) {
		test.Parallel()
		files := codecModule("fixtures")
		files["codec/Codec.ts"] = `export function decode(text: string): string { return text.trim(); }`
		files["codec/fixtures/sample.txt"] = `another sample`
		if testMaterialFingerprintOf(test, files, "codec/Codec.ts") != original {
			test.Error("nothing the verdict reads changed and the fingerprint moved")
		}
	})
}

// A product file is read for the candidates' names as whole path segments, one name at a time when there are few and
// in one pass over the text's segments when there are many, and both ways find the same.
func TestTestMaterialCandidateNamesFindWholeSegments(test *testing.T) {
	test.Parallel()

	few := testMaterialCandidateNamesOf(map[string]bool{"/p/codec/fixtures": true})
	// Four names of different lengths, so the pass's bounds are both a name's own: `data` the shortest, `recordings`
	// the longest.
	many := testMaterialCandidateNamesOf(map[string]bool{
		"/p/codec/fixtures": true, "/p/a/vectors": true, "/p/b/data": true, "/p/c/recordings": true,
	})
	if len(many.list) <= testMaterialNamesSearchedAlone {
		test.Fatalf("%d names are searched one by one, so the pass is not what this reads", len(many.list))
	}
	for _, index := range []testMaterialCandidateNames{few, many} {
		for _, text := range []string{
			`readFileSync('./fixtures/a.json')`,
			"join(__dirname, 'fixtures')",
			"`${root}/fixtures/${name}`",
			`load("x/fixtures")`,
		} {
			if !index.holdsAny(text) {
				test.Errorf("%d names: %q holds fixtures as a segment, and was not found", len(index.list), text)
			}
		}
		for _, text := range []string{
			`const fixturesFound = 1;`,
			`// the fixtures are read elsewhere`,
			`'myfixtures/a'`,
			`'fixtures-old/a'`,
		} {
			if index.holdsAny(text) {
				test.Errorf("%d names: %q holds no segment named fixtures, and was found", len(index.list), text)
			}
		}
	}

	// In the pass, the longest name and the shortest are each found alone: the length bounds include both ends.
	for _, text := range []string{`readFileSync('./recordings/a.json')`, "join(__dirname, 'data')"} {
		if !many.holdsAny(text) {
			test.Errorf("%q holds a candidate's name as a segment, and the pass did not find it", text)
		}
	}
}
