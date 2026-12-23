package nexus

import (
	"crypto/sha256"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/settings/project_kind"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// testMaterialAtFixture is the folder rules' options for a fixture rooted where it was written, which the rules
// beside this one take too.
func testMaterialAtFixture(directory string) ProjectRootOptions {
	return ProjectRootOptions{ProjectRoot: tspath.NormalizePath(filepath.ToSlash(directory))}
}

// testMaterialOptionsAtFixture is this rule's options for a fixture rooted where it was written, an application.
func testMaterialOptionsAtFixture(directory string) TestMaterialOptions {
	return TestMaterialOptions{
		ProjectRoot: tspath.NormalizePath(filepath.ToSlash(directory)),
		ProjectKind: project_kind.Application,
	}
}

// runTestMaterial runs the rule on one file of a fixture tree written to disk, so the folders it lists are there,
// and keeps the findings on folders and on test support (withoutTestPlacement). Its fixtures keep a test beside its
// subject, the layout the folder judgment still meets in a project moving to `tests/` folders, so each would also
// read the test's own placement finding; runTestPlacement's fixtures prove that one.
func runTestMaterial(test *testing.T, files map[string]string, subject string) rule_testing.Result {
	test.Helper()
	return withoutTestPlacement(runTestPlacement(test, files, subject))
}

// runTestPlacement runs the rule on one file of a fixture tree written to disk, every finding kept.
func runTestPlacement(test *testing.T, files map[string]string, subject string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithOptionsFor(
		test,
		ConsistencyRequireTestMaterialInTestsFolder,
		files,
		subject,
		testMaterialOptionsAtFixture,
	)
}

// withoutTestPlacement is a result with the findings on a test or a scenes file kept outside a `tests` folder left
// out, for runTestMaterial's reason. A result that lost one is built anew, which leaves the docs capture behind, so
// the website never shows as clean a test the rule reports.
func withoutTestPlacement(result rule_testing.Result) rule_testing.Result {
	kept := slices.DeleteFunc(slices.Clone(result.Diagnostics), func(diagnostic rule.Diagnostic) bool {
		return diagnostic.Message.Id == consistencyRequireTestInTestsFolderText.Id
	})
	if len(kept) == len(result.Diagnostics) {
		return result
	}
	return rule_testing.Result{Diagnostics: kept, SourceFile: result.SourceFile, Notes: result.Notes}
}

// testMaterialReportedOf is the run's reported folders over a fixture, relative to its root, read through the
// Program the walk hands the rule, so a folder no finding names is seen too.
func testMaterialReportedOf(test *testing.T, files map[string]string, subject string) []string {
	test.Helper()
	var reported []string
	ran := false
	probe := ConsistencyRequireTestMaterialInTestsFolder
	probe.Run = func(ruleContext rule.Context, options rule.Given[TestMaterialOptions]) rule.Listeners {
		settings, _ := options.Read()
		ran = true
		for _, folder := range testMaterialFoldersOf(ruleContext.Program, settings).reported {
			reported = append(reported, strings.TrimPrefix(folder, settings.ProjectRoot+"/"))
		}
		return nil
	}
	rule_testing.RunTypedFilesWithOptionsFor(test, probe, files, subject, testMaterialOptionsAtFixture)
	if !ran {
		test.Fatal("the probe never ran, so no folder was read")
	}
	return reported
}

// testMaterialSupportFilesReportedOf is the run's reported files of test support over a fixture, relative to its
// root, read as testMaterialReportedOf reads the folders, so a file the walk is never handed is seen too.
func testMaterialSupportFilesReportedOf(
	test *testing.T,
	files map[string]string,
	subject string,
	optionsAt func(directory string) TestMaterialOptions,
) []string {
	test.Helper()
	var reported []string
	ran := false
	probe := ConsistencyRequireTestMaterialInTestsFolder
	probe.Run = func(ruleContext rule.Context, options rule.Given[TestMaterialOptions]) rule.Listeners {
		settings, _ := options.Read()
		ran = true
		for _, fileName := range testMaterialFoldersOf(ruleContext.Program, settings).files {
			reported = append(reported, strings.TrimPrefix(fileName, settings.ProjectRoot+"/"))
		}
		return nil
	}
	rule_testing.RunTypedFilesWithOptionsFor(test, probe, files, subject, optionsAt)
	if !ran {
		test.Fatal("the probe never ran, so no file was read")
	}
	return reported
}

// expectTestSupportFinding holds a result to one finding, the file's own, at its start and naming the module's
// `tests/` folder.
func expectTestSupportFinding(test *testing.T, result rule_testing.Result) {
	test.Helper()
	rule_testing.ExpectFindings(test, result, "testSupportOutsideTestsFolder")
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Range.Pos() != 0 || diagnostic.Range.End() != 0 {
			test.Errorf("the finding spans %d to %d, want the file's start", diagnostic.Range.Pos(),
				diagnostic.Range.End())
		}
		if message := diagnostic.Message.Description; !strings.HasPrefix(message,
			"This file holds only what tests use, so it is test support and moves into the module's `tests/` folder.") {
			test.Errorf("the finding reads %q, want it to send the file to the module's tests folder", message)
		}
	}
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

// expectTestsFolderRenames holds a result to one finding per folder, in order, each a folder of test material holding a
// test, on the reach whose source text is given, naming the folder and the `tests` it is renamed to where it sits.
func expectTestsFolderRenames(test *testing.T, result rule_testing.Result, want ...[3]string) {
	test.Helper()
	ids := make([]string, len(want))
	for index := range want {
		ids[index] = "testsFolderMisnamed"
	}
	rule_testing.ExpectFindings(test, result, ids...)
	text := result.SourceFile.Text()
	for index, diagnostic := range result.Diagnostics {
		if got := text[diagnostic.Range.Pos():diagnostic.Range.End()]; got != want[index][0] {
			test.Errorf("finding %d sits on %q, want %q", index, got, want[index][0])
		}
		wantMessage := `Folder "` + want[index][1] + "\" holds tests and nothing but test material, so it is a " +
			"`tests/` folder by another name: rename it to `" + want[index][2] + "/` where it sits, rather than " +
			"nesting a `tests/` inside it. A folder holding a `.Test.` file is named `tests`, so a reader finds " +
			"every test and its material under one name."
		if got := diagnostic.Message.Description; got != wantMessage {
			test.Errorf("finding %d reads %q, want %q", index, got, wantMessage)
		}
	}
}

// codecModule is a module whose test reads two fixtures, by a URL and by a relative literal, the shapes Nexus's
// `encoding/fixtures` is read by.
func codecModule(folder string) map[string]string {
	return map[string]string{
		"codec/Codec.ts": `export function decode(text: string): string { return text; }`,
		"codec/Codec.Test.ts": `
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

	result := runTestMaterial(test, codecModule("fixtures"), "codec/Codec.Test.ts")
	// Two reaches into one folder are one finding, on the first.
	expectTestMaterialFindings(test, result,
		[2]string{"new URL('./fixtures/vector.json', import.meta.url)", "codec/fixtures"})
}

// A reach's glob wildcard is looked for below the project root (#cqzwpnc): under a root planted in a folder whose
// name holds `[`, a test's reach into its fixtures is still the folder it names, and the folder reports as under a
// plain root. The survey reads the project's own files, none the compiler found by searching node_modules, by the
// program's answer, so a root planted in a folder named node_modules reports the folder too.
func TestConsistencyRequireTestMaterialInTestsFolderJudgesTheSameWhereverTheProjectSits(test *testing.T) {
	test.Parallel()

	optionsFor := func(directory string) rule.Given[TestMaterialOptions] {
		return rule.Configured(testMaterialOptionsAtFixture(directory))
	}
	folders := []string{rule_testing.PlainProjectFolder, "work/[app]/project", "work/node_modules/project"}
	for _, folder := range folders {
		test.Run(strings.ReplaceAll(folder, "/", "-"), func(test *testing.T) {
			test.Parallel()
			result := withoutTestPlacement(rule_testing.RunTypedFilesUnderFolderGivenFor(test,
				ConsistencyRequireTestMaterialInTestsFolder, folder, codecModule("fixtures"), "codec/Codec.Test.ts",
				optionsFor))
			expectTestMaterialFindings(test, result,
				[2]string{"new URL('./fixtures/vector.json', import.meta.url)", "codec/fixtures"})
		})
	}
}

// A folder named for anything but tests is judged by what reads it, so a `vectors/` is caught as a `fixtures/` is.
func TestConsistencyRequireTestMaterialInTestsFolderJudgesByReaderNotByName(test *testing.T) {
	test.Parallel()

	result := runTestMaterial(test, codecModule("vectors"), "codec/Codec.Test.ts")
	expectTestMaterialFindings(test, result,
		[2]string{"new URL('./vectors/vector.json', import.meta.url)", "codec/vectors"})
}

// The folder's files in `tests/`, or in a subfolder of it named for its contents, are where they belong.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesTestsAlone(test *testing.T) {
	test.Parallel()

	for _, folder := range []string{"tests", "tests/recorded-streams"} {
		test.Run(folder, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runTestMaterial(test, codecModule(folder), "codec/Codec.Test.ts"))
		})
	}
}

// A folder read whole, by `path.join(__dirname, 'fixtures')`, reaches every file in it.
func TestConsistencyRequireTestMaterialInTestsFolderReportsAFolderReadWhole(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"hashing/Hash.ts": `export function hash(text: string): string { return text; }`,
		"hashing/Hash.Test.ts": `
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
	result := runTestMaterial(test, files, "hashing/Hash.Test.ts")
	// The folder inside it is reached too, and only the outermost is reported, since moving it moves the other.
	expectTestMaterialFindings(test, result, [2]string{"path.join(__dirname, 'fixtures')", "hashing/fixtures"})
}

// A file no test reaches is something the rule cannot account for, a file read by a computed path or nothing at all,
// so the folder is silent.
func TestConsistencyRequireTestMaterialInTestsFolderNeedsEveryFileReached(test *testing.T) {
	test.Parallel()

	files := codecModule("fixtures")
	files["codec/fixtures/unread.json"] = `{}`
	rule_testing.ExpectClean(test, runTestMaterial(test, files, "codec/Codec.Test.ts"))

	// A folder a test names that holds nothing, one it writes as it runs, holds no material, and neither does a
	// folder a tool names with a dot.
	written := map[string]string{
		"build/Build.ts":           `export const build = 1;`,
		"build/Build.Test.ts":      `import { writeFileSync, readFileSync } from 'node:fs'; import { build } from './Build'; writeFileSync('./out/result.json', String(build)); export const read = readFileSync('./.cache/a.json', 'utf8');`,
		"build/.cache/a.json":      `{}`,
		"build/.cache/nested.json": `{}`,
	}
	written["build/Build.Test.ts"] += "\nexport const nested = readFileSync('./.cache/nested.json', 'utf8');"
	rule_testing.ExpectClean(test, runTestMaterial(test, written, "build/Build.Test.ts"))
}

// A path joined onto anything but the reader's own place, the working directory here, names nothing the rule can
// find, so its later pieces are never read against the reader's folder.
func TestConsistencyRequireTestMaterialInTestsFolderReadsAJoinFromItsStart(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"codec/Codec.ts":        `export const codec = 1;`,
		"codec/Codec.Test.ts":   `import { readFileSync } from 'node:fs'; import path from 'node:path'; import { codec } from './Codec'; export const read = codec + readFileSync(path.join(process.cwd(), './fixtures/a.json'), 'utf8');`,
		"codec/fixtures/a.json": `{}`,
		"codec/fixtures/b.json": `{}`,
		"codec/Codec.B.Test.ts": `import { readFileSync } from 'node:fs'; import { codec } from './Codec'; export const read = codec + readFileSync('./fixtures/b.json', 'utf8');`,
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, files, "codec/Codec.B.Test.ts"))
}

// A folder held in a constant that is only built on, `const text = join(import.meta.dirname, 'text')` read as
// `join(text, 'preamble', 'a.md')`, is where paths start, so it reaches only the files the longer paths name, as
// ahra's `soul/text/` is read.
func TestConsistencyRequireTestMaterialInTestsFolderReadsABaseThroughItsLongerPaths(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"soul/Build.ts": `export const build = 1;`,
		"soul/Build.Test.ts": `
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { build } from './Build';
const text = path.join(import.meta.dirname, 'text');
export const read = build + readFileSync(path.join(text, 'preamble', 'a.md'), 'utf8');
`,
		"soul/text/preamble/a.md": `a`,
		"soul/text/preamble/b.md": `b`,
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, files, "soul/Build.Test.ts"))

	// The same constant handed to a read is a folder read whole.
	files["soul/Build.Test.ts"] += "export const listed = readdirSync(text);\n"
	files["soul/Build.Test.ts"] = strings.Replace(files["soul/Build.Test.ts"], "import { readFileSync }",
		"import { readdirSync, readFileSync }", 1)
	result := runTestMaterial(test, files, "soul/Build.Test.ts")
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
		"modules/loom/Verbs.Test.ts":           tested,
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
			rule_testing.ExpectClean(test, runTestMaterial(test, files, "modules/loom/Verbs.Test.ts"))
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
	result := runTestMaterial(test, files, "modules/loom/Verbs.Test.ts")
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
		"prices/Prices.Test.ts": `
import { readFileSync } from 'node:fs';
import { Rates } from './data/Rates';
import { prices } from './Prices';
export const same = prices === Rates && readFileSync('./data/rates.txt', 'utf8');
`,
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, files, "prices/Prices.Test.ts"))

	// The product reaching it by a path rather than an import holds it as well.
	files["prices/Prices.ts"] = `
import { readFileSync } from 'node:fs';
import path from 'node:path';
export const prices = readFileSync(path.join(__dirname, 'data', 'rates.txt'), 'utf8');
`
	files["prices/Prices.Test.ts"] = `
import { readFileSync } from 'node:fs';
import { prices } from './Prices';
export const same = prices === readFileSync('./data/rates.txt', 'utf8');
`
	delete(files, "prices/data/Rates.ts")
	rule_testing.ExpectClean(test, runTestMaterial(test, files, "prices/Prices.Test.ts"))

	// And from another module, whose product reads the folder as surely as one beside it.
	far := map[string]string{
		"prices/Prices.ts":      `export const prices = 1;`,
		"prices/data/rates.txt": `usd 1`,
		"prices/Prices.Test.ts": `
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
	rule_testing.ExpectClean(test, runTestMaterial(test, far, "prices/Prices.Test.ts"))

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
		"prices/Prices.Test.ts": `
import { readFileSync } from 'node:fs';
import { Rates } from './data/Rates';
import { prices } from './Prices';
export const same = prices === Rates && readFileSync('./data/rates.txt', 'utf8');
`,
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, aliased, "prices/Prices.Test.ts"))
}

// A folder named `test` holding a page the product routes to is the product's, as www-connected-app's
// `tools/port-checker/test/` is, even when a test imports the page too.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesAProductTestFolderAlone(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"port-checker/Menu.ts":       `import Page from './test/Page'; export const pages = [Page];`,
		"port-checker/test/Page.tsx": `export default function Page(): null { return null; }`,
		"port-checker/Menu.Test.ts":  `import Page from './test/Page'; import { pages } from './Menu'; export const has = pages.includes(Page);`,
		// A test inside it, away from any subject of its stem, is test material, and the product still holds the
		// folder.
		"port-checker/test/Checks.Test.ts": `import Page from './Page'; export const checked = Page();`,
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, files, "port-checker/test/Checks.Test.ts"))
	rule_testing.ExpectClean(test, runTestMaterial(test, files, "port-checker/Menu.Test.ts"))
}

// A folder holding a test's subject is a module, even when only that test reaches it: `cli/Run.ts` is what
// `spec/Run.Test.ts` tests. The test's own folder, apart from its subject, is the material, and the test is reported
// at its start, since it reaches nothing in its folder. A helpers folder only tests import, with no test of its own,
// is test material.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesASubjectsFolderAlone(test *testing.T) {
	test.Parallel()

	// The subject sits below the folder, so every folder above it is the module's too.
	subject := map[string]string{
		"cli/commands/Run.ts": `export function run(): number { return 1; }`,
		"spec/Run.Test.ts":    `import { run } from '../cli/commands/Run'; export const ran = run();`,
	}
	expectTestsFolderRenames(test, runTestMaterial(test, subject, "spec/Run.Test.ts"), [3]string{"", "spec", "tests"})
	reported := testMaterialReportedOf(test, subject, "spec/Run.Test.ts")
	if !slices.Equal(reported, []string{"spec"}) {
		test.Errorf("reported %v, want only spec", reported)
	}

	support := map[string]string{
		"thing/Thing.ts":           `export const thing = 1;`,
		"thing/Thing.Test.ts":      `import { make } from './helpers/Make'; import { thing } from './Thing'; export const made = make(thing);`,
		"thing/helpers/Make.ts":    `import { sample } from './Sample'; export function make(value: number): number { return value + sample; }`,
		"thing/helpers/Sample.ts":  `import { readFileSync } from 'node:fs'; export const sample = readFileSync('./sample.txt', 'utf8').length;`,
		"thing/helpers/sample.txt": `2`,
	}
	result := runTestMaterial(test, support, "thing/Thing.Test.ts")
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
		"codec/Codec.Test.ts":   `import { load } from './tests/Load'; import { second } from './tests/Second'; import { codec } from './Codec'; export const loaded = load() + second + codec;`,
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, files, "codec/Codec.Test.ts"))
	// It is not reported at all, so the fingerprint does not move for a folder no finding names.
	if reported := testMaterialReportedOf(test, files, "codec/Codec.Test.ts"); len(reported) != 0 {
		test.Errorf("reported %v, want none", reported)
	}
}

// A test is test_material.IsTestFile's, a `.test` name right before the extension, so a `.spec` name or a test's helper
// reading the fixtures is the product's, and the folder it reads is the product's too.
func TestConsistencyRequireTestMaterialInTestsFolderReadsATestAsIsTestFileDoes(test *testing.T) {
	test.Parallel()

	for _, name := range []string{"codec/Codec.spec.ts", "codec/Codec.test.helpers.ts"} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := codecModule("fixtures")
			files[name] = files["codec/Codec.Test.ts"]
			delete(files, "codec/Codec.Test.ts")
			rule_testing.ExpectClean(test, runTestMaterial(test, files, name))
			if reported := testMaterialReportedOf(test, files, name); len(reported) != 0 {
				test.Errorf("reported %v, want none", reported)
			}
		})
	}
}

// Go keeps `testdata/` beside a Go package's files, since its toolchain skips that name. The same folder with no Go
// beside it is TypeScript's, and judged.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesGoTestdataAlone(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"tool/Case.ts":            `export const kind = 'case';`,
		"tool/Case.Test.ts":       `import { readFileSync } from 'node:fs'; import { kind } from './Case'; export const read = kind + readFileSync('./testdata/case.json', 'utf8');`,
		"tool/testdata/case.json": `{}`,
		"tool/main.go":            `package main`,
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, files, "tool/Case.Test.ts"))

	delete(files, "tool/main.go")
	result := runTestMaterial(test, files, "tool/Case.Test.ts")
	expectTestMaterialFindings(test, result, [2]string{"'./testdata/case.json'", "tool/testdata"})
}

// A tool's configuration reaching the folder neither holds it for the product nor counts as a test's reach, and a
// configuration file inside it need not be reached.
func TestConsistencyRequireTestMaterialInTestsFolderIgnoresToolConfiguration(test *testing.T) {
	test.Parallel()

	files := codecModule("fixtures")
	files["vitest.config.ts"] = `export default { setupFiles: ['./codec/fixtures/vector.json'] };`
	files["codec/fixtures/project/vitest.config.ts"] = `export default {};`
	result := runTestMaterial(test, files, "codec/Codec.Test.ts")
	expectTestMaterialFindings(test, result,
		[2]string{"new URL('./fixtures/vector.json', import.meta.url)", "codec/fixtures"})
}

// A test reading its own folder or its module's whole reaches nothing by that: the folder holding it is where it
// lives. Its own folder, a test of no single file and the case it reads, is the material, never its module.
func TestConsistencyRequireTestMaterialInTestsFolderReadsTheReadersFolderAsWhereItLives(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"module/suite/Suite.Test.ts": `import { readFileSync, readdirSync } from 'node:fs'; import path from 'node:path'; export const here = readdirSync(path.join(__dirname, '..')).length + readFileSync('./case.txt', 'utf8').length;`,
		"module/suite/case.txt":      `case`,
		"module/Main.ts":             `export const main = 1;`,
	}
	result := runTestMaterial(test, files, "module/suite/Suite.Test.ts")
	expectTestsFolderRenames(test, result, [3]string{"'./case.txt'", "module/suite", "module/tests"})
}

// A folder of tests kept away from their subjects, or of no single file, with the helpers they import, is test
// material: the commonest shape of all, a `test/` beside the source it tests.
func TestConsistencyRequireTestMaterialInTestsFolderReportsAFolderOfTestsAwayFromTheirSubjects(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"module/Thing.ts":                  `export const thing = 1;`,
		"application/Main.ts":              `import { thing } from '../module/Thing'; export const main = thing;`,
		"test/Helper.ts":                   `export function help(value: number): number { return value + 1; }`,
		"test/Flow.Integration.Test.ts":    `import { thing } from '../module/Thing'; import { help } from './Helper'; export const flowed = help(thing);`,
		"test/Startup.Integration.Test.ts": `import { thing } from '../module/Thing'; export const started = thing;`,
	}
	// One finding per test: on its first reach into the folder, or at its start when it reaches nothing there.
	expectTestsFolderRenames(test, runTestMaterial(test, files, "test/Flow.Integration.Test.ts"),
		[3]string{"'./Helper'", "test", "tests"})
	expectTestsFolderRenames(test, runTestMaterial(test, files, "test/Startup.Integration.Test.ts"),
		[3]string{"", "test", "tests"})

	// The same files in `tests/` are where they belong.
	moved := map[string]string{}
	for name, contents := range files {
		moved[strings.Replace(name, "test/", "tests/", 1)] = contents
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, moved, "tests/Flow.Integration.Test.ts"))
	rule_testing.ExpectClean(test, runTestMaterial(test, moved, "tests/Startup.Integration.Test.ts"))
}

// A module folder holding `Run.ts`, its `Run.Test.ts` and an integration test of no single file is the module's: a
// test beside its subject is never material, so the folder holding it is not either.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesAModuleWithItsTestsAlone(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"run/Run.ts":      `export function run(): number { return 1; }`,
		"run/Run.Test.ts": `import { run } from './Run'; export const ran = run();`,
		"run/Integration.Test.ts": `import { run } from './Run'; import { helper } from './Integration.helpers';
export const ran = run() + helper;`,
		"run/Integration.helpers.ts": `export const helper = 1;`,
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, files, "run/Integration.Test.ts"))
	rule_testing.ExpectClean(test, runTestMaterial(test, files, "run/Run.Test.ts"))

	// A subject that is no program file, `rates.json` beside the `rates.Test.ts` that checks it, is the module's as
	// well, though nothing marks it a subject but the test's name. Two such folders, so each test is answered from
	// its own folder's files, never another's.
	rates := map[string]string{
		"pricing/Pricing.ts":          `export const pricing = 1;`,
		"pricing/rates/rates.json":    `{ "usd": 1 }`,
		"pricing/rates/rates.Test.ts": `import { readFileSync } from 'node:fs'; export const rates = readFileSync('./rates.json', 'utf8');`,
		"pricing/taxes/taxes.json":    `{ "vat": 1 }`,
		"pricing/taxes/taxes.Test.ts": `import { readFileSync } from 'node:fs'; export const taxes = readFileSync('./taxes.json', 'utf8');`,
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, rates, "pricing/rates/rates.Test.ts"))
	rule_testing.ExpectClean(test, runTestMaterial(test, rates, "pricing/taxes/taxes.Test.ts"))
}

// Only a test is reported, and only with a project root.
func TestConsistencyRequireTestMaterialInTestsFolderJudgesOnlyTestsWithARoot(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(test, runTestMaterial(test, codecModule("fixtures"), "codec/Codec.ts"))

	unconfigured := rule_testing.RunTypedFilesGivenFor(
		test,
		ConsistencyRequireTestMaterialInTestsFolder,
		codecModule("fixtures"),
		"codec/Codec.Test.ts",
		func(string) rule.Given[TestMaterialOptions] { return rule.Given[TestMaterialOptions]{} },
	)
	rule_testing.ExpectClean(test, unconfigured)

	// A test in its module's `tests/` folder is silent without a root as with one
	// (TestConsistencyRequireTestMaterialInTestsFolderLeavesATestInItsTestsFolder). Shorter than the codec's, it is
	// the clean case the docs show, since a case run with a root is never shown, so a reader sees the layout the rule
	// asks for rather than a test beside its subject that a run with a root reports.
	rule_testing.ExpectClean(test, rule_testing.RunTypedFilesGivenFor(
		test,
		ConsistencyRequireTestMaterialInTestsFolder,
		placementModule(),
		"source/tests/Run.Test.ts",
		func(string) rule.Given[TestMaterialOptions] { return rule.Given[TestMaterialOptions]{} },
	))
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
	probe.Run = func(ruleContext rule.Context, options rule.Given[TestMaterialOptions]) rule.Listeners {
		fingerprint = ConsistencyRequireTestMaterialInTestsFolder.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFilesWithOptionsFor(test, probe, files, subject, testMaterialOptionsAtFixture)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// The fingerprint is the set of reported folders and files, proven both ways: a file joining the folder that no test
// reads, a product import of it, a test's reach that completes another folder, or a helper reported or renamed moves
// it; an edit that changes no reach leaves it, so the findings cache replays across it.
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
			files["other/Other.Test.ts"] = `import { readFileSync } from 'node:fs'; import { other } from './Other';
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

	test.Run("a helper only a test imports joins the module, or is renamed", func(test *testing.T) {
		test.Parallel()
		withHelper := func(helper string) map[string]string {
			files := codecModule("fixtures")
			files["codec/"+helper+".ts"] = `export const vector = 'a';`
			files["codec/Codec.Test.ts"] = "import { vector } from './" + helper + "';\n" +
				files["codec/Codec.Test.ts"] + "export const both = vector;\n"
			return files
		}
		vectors := testMaterialFingerprintOf(test, withHelper("Vectors"), "codec/Codec.ts")
		if vectors == original {
			test.Error("a file was reported and the fingerprint did not move")
		}
		if testMaterialFingerprintOf(test, withHelper("Samples"), "codec/Codec.ts") == vectors {
			test.Error("another file was reported in its place and the fingerprint did not move")
		}
	})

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

// vectorsModule is a module whose two tests import one helper kept beside the product, the shape Loom's stand-ins and
// secrets' `SecretsUnreachableImport.ts` were found in.
func vectorsModule(helper string) map[string]string {
	importPath := "./" + strings.TrimSuffix(helper, ".ts")
	return map[string]string{
		"codec/Codec.ts":  `export function decode(text: string): string { return text; }`,
		"codec/" + helper: `export const vector = 'a';`,
		"codec/Codec.Test.ts": `import { decode } from './Codec'; import { vector } from '` + importPath +
			`'; export const decoded = decode(vector);`,
		"codec/Codec.Stream.Test.ts": `import { decode } from './Codec'; import { vector } from '` + importPath +
			`'; export const streamed = decode(vector + vector);`,
	}
}

// A helper only tests import, beside product code, is test support kept out of place. Its folder holds product, so
// the folder is silent, and the file is reported at its start.
func TestConsistencyRequireTestMaterialInTestsFolderReportsAHelperBesideTheProduct(test *testing.T) {
	test.Parallel()

	files := vectorsModule("Vectors.ts")
	expectTestSupportFinding(test, runTestMaterial(test, files, "codec/Vectors.ts"))
	// The tests and the product carry nothing: the finding is the file's own, and no folder is reported.
	for _, subject := range []string{"codec/Codec.Test.ts", "codec/Codec.Stream.Test.ts", "codec/Codec.ts"} {
		rule_testing.ExpectClean(test, runTestMaterial(test, files, subject))
	}
	if reported := testMaterialReportedOf(test, files, "codec/Vectors.ts"); len(reported) != 0 {
		test.Errorf("reported folders %v, want none", reported)
	}

	// A stand-in a test imports, and that another helper only tests import imports too, is reported, and so is the
	// helper. A file only the stand-in imports is test material too, though no test imports it itself.
	standIn := map[string]string{
		"store/Store.ts":       `export interface Store { read(key: string): string }`,
		"store/MemoryStore.ts": `import type { Store } from './Store'; import { clock } from './Clock'; export class MemoryStore implements Store { read(key: string): string { return key + clock; } }`,
		"store/Seed.ts":        `import { MemoryStore } from './MemoryStore'; export function seed(): MemoryStore { return new MemoryStore(); }`,
		"store/Clock.ts":       `export const clock = 1;`,
		"store/Store.Test.ts":  `import type { Store } from './Store'; import { MemoryStore } from './MemoryStore'; import { seed } from './Seed'; export const stores: Store[] = [new MemoryStore(), seed()];`,
	}
	expectTestSupportFinding(test, runTestMaterial(test, standIn, "store/MemoryStore.ts"))
	expectTestSupportFinding(test, runTestMaterial(test, standIn, "store/Seed.ts"))
	reported := testMaterialSupportFilesReportedOf(test, standIn, "store/Store.Test.ts", testMaterialOptionsAtFixture)
	if !slices.Equal(reported, []string{"store/Clock.ts", "store/MemoryStore.ts", "store/Seed.ts"}) {
		test.Errorf("reported %v, want the clock, the stand-in and the helper", reported)
	}
	expectTestSupportFinding(test, runTestMaterial(test, standIn, "store/Clock.ts"))

	// Once the stand-in and the helper sit in `tests/`, the clock they import is reported alone.
	moved := map[string]string{
		"store/Store.ts": standIn["store/Store.ts"],
		"store/Clock.ts": standIn["store/Clock.ts"],
		"store/tests/MemoryStore.ts": strings.NewReplacer("'./Store'", "'../Store'", "'./Clock'", "'../Clock'").
			Replace(standIn["store/MemoryStore.ts"]),
		"store/tests/Seed.ts": standIn["store/Seed.ts"],
		"store/Store.Test.ts": strings.NewReplacer("'./MemoryStore'", "'./tests/MemoryStore'", "'./Seed'",
			"'./tests/Seed'").Replace(standIn["store/Store.Test.ts"]),
	}
	reported = testMaterialSupportFilesReportedOf(test, moved, "store/Store.Test.ts", testMaterialOptionsAtFixture)
	if !slices.Equal(reported, []string{"store/Clock.ts"}) {
		test.Errorf("reported %v, want the clock alone", reported)
	}
}

// A helper is silent in `tests/`, where it belongs, when the product imports it too, and inside a folder already
// reported, which moves whole and is reported once as a folder. An entry point only its own test imports is the
// module's, not test support, and a test another test imports is a test.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesAHelperThatBelongsAlone(test *testing.T) {
	test.Parallel()

	inTests := vectorsModule("tests/Vectors.ts")
	rule_testing.ExpectClean(test, runTestMaterial(test, inTests, "codec/tests/Vectors.ts"))

	usedByTheProduct := vectorsModule("Vectors.ts")
	usedByTheProduct["codec/Sample.ts"] = `import { vector } from './Vectors'; export const sample = vector;`
	rule_testing.ExpectClean(test, runTestMaterial(test, usedByTheProduct, "codec/Vectors.ts"))

	entryPoint := map[string]string{
		"run/Run.ts":      `export function run(): number { return 1; }`,
		"run/Run.Test.ts": `import { run } from './Run'; export const ran = run();`,
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, entryPoint, "run/Run.ts"))

	inAReportedFolder := map[string]string{
		"thing/Thing.ts":        `export const thing = 1;`,
		"thing/Thing.Test.ts":   `import { make } from './helpers/Make'; import { thing } from './Thing'; export const made = make(thing);`,
		"thing/helpers/Make.ts": `export function make(value: number): number { return value + 1; }`,
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, inAReportedFolder, "thing/helpers/Make.ts"))
	expectTestMaterialFindings(test, runTestMaterial(test, inAReportedFolder, "thing/Thing.Test.ts"),
		[2]string{"'./helpers/Make'", "thing/helpers"})

	importedTest := map[string]string{
		"codec/Codec.ts":       `export function decode(text: string): string { return text; }`,
		"codec/Shared.Test.ts": `export const shared = 'a';`,
		"codec/Codec.Test.ts":  `import { decode } from './Codec'; import { shared } from './Shared.Test'; export const decoded = decode(shared);`,
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, importedTest, "codec/Shared.Test.ts"))
}

// A product file naming a helper in a path runs it, so the helper is the product's, and so is everything only it
// imports: a command a dispatcher names by its path, `'modules/ai/AiCommandLineInterface.ts'`, which only a test that
// loads every command imports, as ahra's command lines are run.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesAHelperTheProductNamesAlone(test *testing.T) {
	test.Parallel()

	commands := map[string]string{
		"modules/ahra/Dispatch.ts":             `export const commands = { ai: 'modules/ai/AiCommandLineInterface.ts' };`,
		"modules/ai/AiCommandLineInterface.ts": `import { adapter } from './AiAdapter'; export const run = adapter;`,
		"modules/ai/AiAdapter.ts":              `export const adapter = 1;`,
		// A file no test reaches holds the folder for the product, so the files are judged alone.
		"modules/ai/AiArguments.ts": `export const verbs = ['ask'];`,
		"modules/ai/AiLoad.Test.ts": `export const loaded = [import('./AiCommandLineInterface'), import('./AiAdapter')];`,
	}
	for name, spelling := range map[string]string{
		"by its path":           `'modules/ai/AiCommandLineInterface.ts'`,
		"by its name alone":     "`AiCommandLineInterface.ts`",
		"as a module spells it": `'./ai/AiCommandLineInterface.js'`,
		"in a template's piece": "`${process.cwd()}/modules/ai/AiCommandLineInterface.ts`",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := maps.Clone(commands)
			files["modules/ahra/Dispatch.ts"] = `export const commands = { ai: ` + spelling + ` };`
			reported := testMaterialSupportFilesReportedOf(test, files, "modules/ai/AiLoad.Test.ts",
				testMaterialOptionsAtFixture)
			if len(reported) != 0 {
				test.Errorf("reported %v, want none", reported)
			}
		})
	}

	// A name inside a longer one, or written in prose, names no path, and neither does a test or a tool's
	// configuration writing it.
	for name, contents := range map[string]map[string]string{
		"a longer name": {
			"modules/ahra/Dispatch.ts": `export const commands = { ai: 'modules/ai/OldAiCommandLineInterface.ts' };`,
		},
		"a longer extension": {
			"modules/ahra/Dispatch.ts": `export const maps = { ai: 'modules/ai/AiCommandLineInterface.ts.map' };`,
		},
		"prose": {
			"modules/ahra/Dispatch.ts": "// Run `AiCommandLineInterface.ts` by hand.\nexport const commands = {};",
		},
		"a test": {
			"modules/ahra/Dispatch.Test.ts": `export const commands = { ai: 'modules/ai/AiCommandLineInterface.ts' };`,
		},
		"a tool": {
			"vitest.config.ts": `export default { setupFiles: ['modules/ai/AiCommandLineInterface.ts'] };`,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := maps.Clone(commands)
			delete(files, "modules/ahra/Dispatch.ts")
			maps.Copy(files, contents)
			reported := testMaterialSupportFilesReportedOf(test, files, "modules/ai/AiLoad.Test.ts",
				testMaterialOptionsAtFixture)
			if !slices.Equal(reported, []string{"modules/ai/AiAdapter.ts", "modules/ai/AiCommandLineInterface.ts"}) {
				test.Errorf("reported %v, want the command and its adapter", reported)
			}
		})
	}
}

// dispatchedCommandFiles is a command a dispatcher names by its path, the command importing a module that imports a
// `database/` folder, and a load test importing the command and the store, as a command line loads each command.
func dispatchedCommandFiles() map[string]string {
	return map[string]string{
		"modules/main/Dispatch.ts":                `export const commands = { ai: 'modules/ai/AiCommandLineInterface.ts' };`,
		"modules/ai/AiCommandLineInterface.ts":    `export async function run(): Promise<number> { const { cache } = await import('./AiSessionCache'); return cache; }`,
		"modules/ai/AiSessionCache.ts":            `import { store } from './database/AiSessionsStore'; import { documents } from './database/AiDocumentsStore'; export const cache = store + documents;`,
		"modules/ai/database/AiSessionsStore.ts":  `import { connection } from './AiConnection'; export const store = connection;`,
		"modules/ai/database/AiDocumentsStore.ts": `import { connection } from './AiConnection'; export const documents = connection;`,
		"modules/ai/database/AiConnection.ts":     `export const connection = 1;`,
		// A file no test reaches holds the module's folder for the product.
		"modules/ai/AiArguments.ts":         `export const verbs = ['ask'];`,
		"modules/ai/AiCommandsLoad.Test.ts": `export const loaded = [import('./AiCommandLineInterface'), import('./database/AiSessionsStore')];`,
	}
}

// A command a dispatcher runs by its path is the product's, and so is all it imports, so a folder only it and its
// load test reach is the product's too: the `database/` the session cache the command imports reaches. With no
// dispatcher naming the command, the same folder is reached by the test alone and is reported, and a folder only the
// test reaches is reported beside a dispatched command.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesADispatchedCommandsFolderAlone(test *testing.T) {
	test.Parallel()

	files := dispatchedCommandFiles()
	if reported := testMaterialReportedOf(test, files, "modules/ai/AiCommandsLoad.Test.ts"); len(reported) != 0 {
		test.Errorf("reported %v, want none", reported)
	}
	rule_testing.ExpectClean(test, runTestMaterial(test, files, "modules/ai/AiCommandsLoad.Test.ts"))

	undispatched := dispatchedCommandFiles()
	delete(undispatched, "modules/main/Dispatch.ts")
	expectTestMaterialFindings(test, runTestMaterial(test, undispatched, "modules/ai/AiCommandsLoad.Test.ts"),
		[2]string{"'./database/AiSessionsStore'", "modules/ai/database"})

	withFixtures := dispatchedCommandFiles()
	withFixtures["modules/ai/fixtures/session.json"] = `{}`
	withFixtures["modules/ai/AiCommandsLoad.Test.ts"] = `import { readFileSync } from 'node:fs'; ` +
		withFixtures["modules/ai/AiCommandsLoad.Test.ts"] +
		` export const session = readFileSync('./fixtures/session.json', 'utf8');`
	expectTestMaterialFindings(test, runTestMaterial(test, withFixtures, "modules/ai/AiCommandsLoad.Test.ts"),
		[2]string{"'./fixtures/session.json'", "modules/ai/fixtures"})
}

// moduleRootFiles is a project whose test in `tests/` alone imports one file, kept at path, with what else is given.
func moduleRootFiles(path string, beside map[string]string) map[string]string {
	files := map[string]string{
		path: `export function GET(): string { return 'ok'; }`,
		"tests/Health.Test.ts": `import { GET } from '../` + strings.TrimSuffix(path, ".ts") +
			`'; export const ok = GET();`,
	}
	maps.Copy(files, beside)
	return files
}

// A file a framework loads by its name is the product's, though only tests import it: Next.js runs
// `app/health/route.ts` and `instrumentation.ts` by their names, as loom's are. A helper of another name in the same
// place, `RouteHelpers.ts` beside a route's product or `ProjectRoot.ts` at the root, is test support.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesAModuleRootAlone(test *testing.T) {
	test.Parallel()

	besideProduct := map[string]string{"app/health/Status.ts": `export const status = 'up';`}
	expectTestSupportFinding(test, runTestMaterial(test,
		moduleRootFiles("app/health/RouteHelpers.ts", besideProduct), "app/health/RouteHelpers.ts"))
	expectTestSupportFinding(test, runTestMaterial(test, moduleRootFiles("ProjectRoot.ts", nil), "ProjectRoot.ts"))

	for path, beside := range map[string]map[string]string{
		"app/health/route.ts": besideProduct,
		"instrumentation.ts":  nil,
	} {
		test.Run(path, func(test *testing.T) {
			test.Parallel()
			files := moduleRootFiles(path, beside)
			rule_testing.ExpectClean(test, runTestMaterial(test, files, path))
			reported := testMaterialSupportFilesReportedOf(test, files, "tests/Health.Test.ts",
				testMaterialOptionsAtFixture)
			if len(reported) != 0 {
				test.Errorf("reported %v, want none", reported)
			}
		})
	}
}

// A route only tests import holds its folder for the product, alone in it or beside a layout, where a helper of
// another name leaves its folder test material.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesAModuleRootsFolderAlone(test *testing.T) {
	test.Parallel()

	for name, shape := range map[string]struct {
		beside       map[string]string
		helperFolder string
	}{
		"alone":           {nil, "app"},
		"beside a layout": {map[string]string{"app/layout.tsx": `export const layout = 1;`}, "app/health"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			reported := testMaterialReportedOf(test, moduleRootFiles("app/health/RouteHelpers.ts", shape.beside),
				"tests/Health.Test.ts")
			if !slices.Equal(reported, []string{shape.helperFolder}) {
				test.Errorf("a helper's run reported %v, want %s", reported, shape.helperFolder)
			}
			route := moduleRootFiles("app/health/route.ts", shape.beside)
			if reported := testMaterialReportedOf(test, route, "tests/Health.Test.ts"); len(reported) != 0 {
				test.Errorf("a route's run reported %v, want none", reported)
			}
			rule_testing.ExpectClean(test, runTestMaterial(test, route, "tests/Health.Test.ts"))
		})
	}
}

// A helper in another repository kept inside the project, a submodule holding its own `.git`, is a library's, which
// other programs read too, so the importers here are not all its readers: Nexus's `MonetaryDecimalTransformer.ts` is
// Base's, though only its test imports it in ahra.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesAnotherRepositorysHelperAlone(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"libraries/kit/source/money/Money.ts":            `export const money = 1;`,
		"libraries/kit/source/money/MoneyTransformer.ts": `import { money } from './Money'; export const transform = money;`,
		"libraries/kit/source/money/Money.Test.ts":       `import { money } from './Money'; import { transform } from './MoneyTransformer'; export const same = money === transform;`,
	}
	reported := testMaterialSupportFilesReportedOf(test, files, "libraries/kit/source/money/Money.Test.ts",
		testMaterialOptionsAtFixture)
	if !slices.Equal(reported, []string{"libraries/kit/source/money/MoneyTransformer.ts"}) {
		test.Fatalf("reported %v with no repository inside, want the transformer", reported)
	}

	for marker, contents := range map[string]string{
		"libraries/kit/.git":        "gitdir: ../../.git/modules/kit\n",
		"libraries/kit/.git/HEAD":   "ref: refs/heads/main\n",
		"libraries/kit/source/.git": "gitdir: ../../../.git/modules/source\n",
	} {
		test.Run(marker, func(test *testing.T) {
			test.Parallel()
			inside := maps.Clone(files)
			inside[marker] = contents
			reported := testMaterialSupportFilesReportedOf(test, inside, "libraries/kit/source/money/Money.Test.ts",
				testMaterialOptionsAtFixture)
			if len(reported) != 0 {
				test.Errorf("reported %v, want none", reported)
			}
		})
	}
}

// A folder in another repository kept inside the project is that repository's to move, as Nexus's `source/testing`
// is in loom, so it is never reported: whether a `.git` marks it, or only the project's `.gitmodules` declares it, as
// in a copied tree whose submodules kept no `.git`.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesAnotherRepositorysFolderAlone(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"libraries/kit/source/Kit.ts":          `export const kit = 1;`,
		"libraries/kit/source/testing/Test.ts": `export function check(value: boolean): boolean { return value; }`,
		"modules/core/Core.ts":                 `export const core = 1;`,
		"modules/core/Core.Test.ts":            `import { check } from '../../libraries/kit/source/testing/Test'; import { core } from './Core'; export const ok = check(core === 1);`,
	}
	// A `.gitmodules` declaring other paths, one a prefix of the folder's, leaves the folder the project's.
	undeclared := maps.Clone(files)
	undeclared[".gitmodules"] = "[submodule \"ki\"]\n\tpath = libraries/ki\n\turl = ../ki.git\n" +
		"[submodule \"vendor/kit\"]\n\tpath = vendor/kit\n\turl = ../kit.git\n"
	reported := testMaterialReportedOf(test, undeclared, "modules/core/Core.Test.ts")
	if !slices.Equal(reported, []string{"libraries/kit/source/testing"}) {
		test.Fatalf("reported %v with no repository inside, want the testing folder", reported)
	}

	for name, marker := range map[string][2]string{
		"declared in .gitmodules": {".gitmodules", "[submodule \"kit\"]\n\tpath = libraries/kit\n\turl = ../kit.git\n"},
		"marked by .git":          {"libraries/kit/.git", "gitdir: ../../.git/modules/kit\n"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			inside := maps.Clone(files)
			inside[marker[0]] = marker[1]
			if reported := testMaterialReportedOf(test, inside, "modules/core/Core.Test.ts"); len(reported) != 0 {
				test.Errorf("reported %v, want none", reported)
			}
			rule_testing.ExpectClean(test, runTestMaterial(test, inside, "modules/core/Core.Test.ts"))
		})
	}

	// Loom's shape on a runner: Nexus is a submodule of Structure, declared in Structure's own `.gitmodules`, and no
	// `.git` is left in either. The root declaring Structure holds every folder below it, Nexus's among them.
	nested := map[string]string{
		".gitmodules":                                                "[submodule \"libraries/structure\"]\n\tpath = libraries/structure\n\turl = ../structure.git\n",
		"libraries/structure/.gitmodules":                            "[submodule \"libraries/nexus\"]\n\tpath = libraries/nexus\n\turl = ../nexus.git\n",
		"libraries/structure/libraries/nexus/source/Nexus.ts":        `export const nexus = 1;`,
		"libraries/structure/libraries/nexus/source/testing/Test.ts": `export function check(value: boolean): boolean { return value; }`,
		"modules/core/Core.ts":                                       `export const core = 1;`,
		"modules/core/Core.Test.ts":                                  `import { check } from '../../libraries/structure/libraries/nexus/source/testing/Test'; import { core } from './Core'; export const ok = check(core === 1);`,
	}
	undeclaredStructure := maps.Clone(nested)
	delete(undeclaredStructure, ".gitmodules")
	reported = testMaterialReportedOf(test, undeclaredStructure, "modules/core/Core.Test.ts")
	if !slices.Equal(reported, []string{"libraries/structure/libraries/nexus/source/testing"}) {
		test.Errorf("reported %v with Structure undeclared, want Nexus's testing folder", reported)
	}
	if reported := testMaterialReportedOf(test, nested, "modules/core/Core.Test.ts"); len(reported) != 0 {
		test.Errorf("a nested submodule's folder was reported: %v, want none", reported)
	}
}

// A file the rule cannot report on is never in the verdict: a JSON file only tests import, which no walk is handed,
// and a helper outside the project. A helper at the project's root is judged, even when the root sits in a folder
// whose name starts with a dot, which only a folder inside the project is refused for.
func TestConsistencyRequireTestMaterialInTestsFolderReportsOnlyScriptsInTheProject(test *testing.T) {
	test.Parallel()

	jsonHelper := vectorsModule("Vectors.ts")
	jsonHelper["tsconfig.json"] = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"module": "esnext",
		"moduleResolution": "bundler",
		"resolveJsonModule": true,
		"moduleDetection": "force",
		"types": []
	},
	"include": ["**/*.ts"]
}`
	jsonHelper["codec/vector.json"] = `{ "input": "a" }`
	jsonHelper["codec/Codec.Test.ts"] = `import vectorJson from './vector.json'; ` + jsonHelper["codec/Codec.Test.ts"] +
		` export const json = vectorJson.input;`
	reported := testMaterialSupportFilesReportedOf(test, jsonHelper, "codec/Codec.Test.ts",
		testMaterialOptionsAtFixture)
	if !slices.Equal(reported, []string{"codec/Vectors.ts"}) {
		test.Errorf("reported %v, want the script alone", reported)
	}

	rooted := map[string]string{
		"tsconfig.json": `{
	"compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], "moduleDetection": "force", "types": [] },
	"include": [".project/**/*.ts"]
}`,
		".project/codec/Codec.ts":      `export function decode(text: string): string { return text; }`,
		".project/Vectors.ts":          `export const vector = 'a';`,
		"outside/Sample.ts":            `export const sample = 'b';`,
		".project/codec/Codec.Test.ts": `import { decode } from './Codec'; import { vector } from '../Vectors'; import { sample } from '../../outside/Sample'; export const decoded = decode(vector + sample);`,
	}
	atProject := func(directory string) TestMaterialOptions {
		return TestMaterialOptions{
			ProjectRoot: tspath.NormalizePath(filepath.ToSlash(directory)) + "/.project",
			ProjectKind: project_kind.Application,
		}
	}
	reported = testMaterialSupportFilesReportedOf(test, rooted, ".project/codec/Codec.Test.ts", atProject)
	if !slices.Equal(reported, []string{"Vectors.ts"}) {
		test.Errorf("reported %v, want the helper at the project's root alone", reported)
	}
}

// A library's files are imported by projects its own program never holds, so a library's run judges no single file
// of test support, and judges its folders as any project's run does.
func TestConsistencyRequireTestMaterialInTestsFolderJudgesSupportFilesOnlyInAnApplication(test *testing.T) {
	test.Parallel()

	files := vectorsModule("Vectors.ts")
	for name, contents := range codecModule("fixtures") {
		if name != "codec/Codec.Test.ts" {
			files[name] = contents
		}
	}
	files["codec/Codec.Read.Test.ts"] = codecModule("fixtures")["codec/Codec.Test.ts"]
	asLibrary := func(directory string) TestMaterialOptions {
		options := testMaterialOptionsAtFixture(directory)
		options.ProjectKind = project_kind.Library
		return options
	}

	applicationFiles := testMaterialSupportFilesReportedOf(test, files, "codec/Codec.Test.ts",
		testMaterialOptionsAtFixture)
	if !slices.Equal(applicationFiles, []string{"codec/Vectors.ts"}) {
		test.Fatalf("an application reported %v, want the helper", applicationFiles)
	}
	if libraryFiles := testMaterialSupportFilesReportedOf(test, files, "codec/Codec.Test.ts", asLibrary); len(
		libraryFiles,
	) != 0 {
		test.Errorf("a library reported %v, want no single file", libraryFiles)
	}
	library := rule_testing.RunTypedFilesWithOptionsFor(test, ConsistencyRequireTestMaterialInTestsFolder, files,
		"codec/Vectors.ts", asLibrary)
	rule_testing.ExpectClean(test, library)
	folders := withoutTestPlacement(rule_testing.RunTypedFilesWithOptionsFor(test,
		ConsistencyRequireTestMaterialInTestsFolder, files, "codec/Codec.Read.Test.ts", asLibrary))
	expectTestMaterialFindings(test, folders,
		[2]string{"new URL('./fixtures/vector.json', import.meta.url)", "codec/fixtures"})
}

// The rule takes the project's kind from the run, and a run that does not say reads as an application's.
func TestConsistencyRequireTestMaterialInTestsFolderTakesTheProjectsKind(test *testing.T) {
	test.Parallel()

	for given, want := range map[project_kind.Kind]project_kind.Kind{
		"":                       project_kind.Application,
		project_kind.Application: project_kind.Application,
		project_kind.Library:     project_kind.Library,
	} {
		options, decodeError := decodeTestMaterialOptions(nil, rule.OptionsBase{
			ProjectRoot: "/project",
			ProjectKind: given,
		})
		if decodeError != nil {
			test.Fatal(decodeError)
		}
		if options.ProjectKind != want || options.ProjectRoot != "/project" {
			test.Errorf("given %q, decoded %+v, want the kind %q at /project", given, options, want)
		}
	}
	if _, decodeError := decodeTestMaterialOptions([]byte(`{"project": "Library"}`), rule.OptionsBase{
		ProjectRoot: "/project",
	}); decodeError == nil {
		test.Error("an option element declaring the kind was decoded; the kind is the project's to say")
	}
}

// A run that asks under two project kinds in turn, as an application whose nested repository is a library does, keeps
// both verdicts, so neither is built again for the other's next file (#6ytze9x). One verdict kept at a time was built
// again at every change of kind, over every file of the program.
func TestTestMaterialKeepsAVerdictForEachProjectKind(test *testing.T) {
	test.Parallel()
	// Its own verdicts, since the process's hold one program at a time and another test's may replace it.
	var verdicts testMaterialVerdicts
	probe := ConsistencyRequireTestMaterialInTestsFolder
	ran := false
	probe.Run = func(ruleContext rule.Context, options rule.Given[TestMaterialOptions]) rule.Listeners {
		application, _ := options.Read()
		library := TestMaterialOptions{ProjectRoot: application.ProjectRoot, ProjectKind: project_kind.Library}
		ran = true
		first := testMaterialFoldersIn(&verdicts, ruleContext.Program, application)
		other := testMaterialFoldersIn(&verdicts, ruleContext.Program, library)
		if other == first {
			test.Error("a library was given the application's verdict")
		}
		if testMaterialFoldersIn(&verdicts, ruleContext.Program, application) != first {
			test.Error("the application's verdict was built again after a library's")
		}
		return nil
	}
	files := map[string]string{"source/Run.ts": "export const doubled = 2;\n"}
	rule_testing.RunTypedFilesWithOptionsFor(test, probe, files, "source/Run.ts", testMaterialOptionsAtFixture)
	if !ran {
		test.Fatal("the probe never ran, so no verdict was asked for")
	}
}
