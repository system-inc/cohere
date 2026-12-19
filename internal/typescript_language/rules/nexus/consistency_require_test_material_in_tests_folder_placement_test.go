package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/project_kind"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// expectTestPlacementFinding holds a result to one finding, the test's or the scenes file's own, at its start, naming
// the `tests/` folder it moves into.
func expectTestPlacementFinding(test *testing.T, result rule_testing.Result, folder string) {
	test.Helper()
	rule_testing.ExpectFindings(test, result, "testOutsideTestsFolder")
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Range.Pos() != 0 || diagnostic.Range.End() != 0 {
			test.Errorf("the finding spans %d to %d, want the file's start", diagnostic.Range.Pos(),
				diagnostic.Range.End())
		}
		want := "This file is a test or a web browser test's scenes, so it moves into `" + folder + "`, the " +
			"`tests/` folder beside the code it tests, as `source/time/tests/Duration.Test.ts` tests " +
			"`source/time/Duration.ts`. " +
			"A folder then lists only the product, and all of a module's test material has one home."
		if got := diagnostic.Message.Description; got != want {
			test.Errorf("the finding reads %q, want %q", got, want)
		}
	}
}

// placementModule is a module whose test and scenes files sit in its `tests/` folder, as Kirk's ruling of Dec 18
// keeps them: `source/Run.ts` tested by `source/tests/Run.Test.ts`, which shows what
// `source/tests/Page.WebBrowser.Scenes.tsx` and `source/tests/Page.Scene.tsx` hold.
func placementModule() map[string]string {
	return map[string]string{
		"source/Run.ts":                           `export function doubled(value: number): number { return value * 2; }`,
		"source/Page.ts":                          `export const page = 'page';`,
		"source/tests/Run.Test.ts":                `import { doubled } from '../Run'; export const doublesTwo = doubled(2) === 4;`,
		"source/tests/Page.WebBrowser.Scenes.tsx": `import { page } from '../Page'; export const scenes = [page];`,
		"source/tests/Page.Scene.tsx":             `import { page } from '../Page'; export const scene = page;`,
		"source/tests/Page.WebBrowser.Test.ts":    `import { scenes } from './Page.WebBrowser.Scenes'; import { scene } from './Page.Scene'; export const shown = scenes.length + scene.length;`,
	}
}

// A test and a scenes file in the `tests/` folder beside the code they test are where they belong, either spelling of
// the scenes role among them.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesATestInItsTestsFolder(test *testing.T) {
	test.Parallel()

	files := placementModule()
	for _, name := range []string{
		"source/tests/Run.Test.ts",
		"source/tests/Page.WebBrowser.Scenes.tsx",
		"source/tests/Page.Scene.tsx",
		"source/tests/Page.WebBrowser.Test.ts",
		"source/Run.ts",
	} {
		rule_testing.ExpectClean(test, runTestPlacement(test, files, name))
	}
}

// A test beside the file it tests, and a scenes file beside the page it shows, move into the `tests/` folder beside
// them, each reported at its start and naming the folder. A test at the project's root moves into the root's
// `tests/`.
func TestConsistencyRequireTestMaterialInTestsFolderReportsATestOutsideATestsFolder(test *testing.T) {
	test.Parallel()

	files := placementModule()
	files["source/Run.Test.ts"] = `import { doubled } from './Run'; export const doublesTwo = doubled(2) === 4;`
	expectTestPlacementFinding(test, runTestPlacement(test, files, "source/Run.Test.ts"), "source/tests/")

	files = placementModule()
	files["source/Page.WebBrowser.Scenes.tsx"] = `import { page } from './Page'; export const scenes = [page];`
	expectTestPlacementFinding(test, runTestPlacement(test, files, "source/Page.WebBrowser.Scenes.tsx"),
		"source/tests/")

	files = placementModule()
	files["source/Page.Scene.tsx"] = `import { page } from './Page'; export const scene = page;`
	expectTestPlacementFinding(test, runTestPlacement(test, files, "source/Page.Scene.tsx"), "source/tests/")

	files = placementModule()
	files["Flow.Test.ts"] = `import { doubled } from './source/Run'; export const flows = doubled(1);`
	expectTestPlacementFinding(test, runTestPlacement(test, files, "Flow.Test.ts"), "tests/")
}

// A test's place is its name's alone, so a library's tests are judged as an application's are, though a library's
// single files of test support are not.
func TestConsistencyRequireTestMaterialInTestsFolderJudgesALibrarysTests(test *testing.T) {
	test.Parallel()

	files := placementModule()
	files["source/Run.Test.ts"] = `import { doubled } from './Run'; export const doublesTwo = doubled(2) === 4;`
	asLibrary := func(directory string) TestMaterialOptions {
		options := testMaterialOptionsAtFixture(directory)
		options.ProjectKind = project_kind.Library
		return options
	}
	result := rule_testing.RunTypedFilesWithOptionsFor(test, ConsistencyRequireTestMaterialInTestsFolder, files,
		"source/Run.Test.ts", asLibrary)
	expectTestPlacementFinding(test, result, "source/tests/")
}

// A test inside a folder the rule reports is renamed with the folder, so it reads the folder's finding alone, which
// asks to rename the folder `tests`, since it holds a test.
func TestConsistencyRequireTestMaterialInTestsFolderReportsATestInAReportedFolderOnce(test *testing.T) {
	test.Parallel()

	files := placementModule()
	files["integration/Flow.Test.ts"] = `export const flows = 1;`
	expectTestsFolderRenames(test, runTestPlacement(test, files, "integration/Flow.Test.ts"),
		[3]string{"", "integration", "tests"})
}

// Rule 1 read from the folder's side (Kirk, Dec 18): a folder holding a `.Test.` file is named `tests`. A folder of
// tests and nothing else is told to rename itself `tests` where it sits, never to nest one inside it, and a folder
// holding product keeps it while its test moves into the `tests/` folder beside it.
func TestConsistencyRequireTestMaterialInTestsFolderRenamesAFolderOfTestsAndMovesATestBesideProduct(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"image-processing/Thing.ts":           `export const thing = 1;`,
		"image-processing/test/Thing.Test.ts": `import { thing } from '../Thing'; export const read = thing;`,
		"source/Run.ts":                       `export const run = 1;`,
		"source/Run.Test.ts":                  `import { run } from './Run'; export const ran = run;`,
	}
	expectTestsFolderRenames(test, runTestPlacement(test, files, "image-processing/test/Thing.Test.ts"),
		[3]string{"", "image-processing/test", "image-processing/tests"})
	expectTestPlacementFinding(test, runTestPlacement(test, files, "source/Run.Test.ts"), "source/tests/")
}

// A test in its `tests/` folder reading fixtures kept in another folder beside the module is told that folder holds
// only test material and moves into `tests/`: the folder holds no test, so it is moved, never renamed.
func TestConsistencyRequireTestMaterialInTestsFolderMovesAFixturesFolderOfATestInItsTestsFolder(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"codec/Codec.ts":             `export function decode(text: string): string { return text; }`,
		"codec/fixtures/vector.json": `{ "input": "a" }`,
		"codec/tests/Codec.Test.ts": `import { readFileSync } from 'node:fs'; import { decode } from '../Codec';
export const decoded = decode(readFileSync('../fixtures/vector.json', 'utf8'));`,
	}
	expectTestMaterialFindings(test, runTestPlacement(test, files, "codec/tests/Codec.Test.ts"),
		[2]string{"'../fixtures/vector.json'", "codec/fixtures"})
}

// Tests grouped anywhere below a `tests` segment are in a tests folder, as api's integration tests are under
// `workers/api/tests/modules/commerce/` and `workers/api/tests/command-line/`: no test there is misplaced, and no
// folder below a `tests` segment is told to rename itself `tests`, the grouping folders holding only tests among them.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesTestsGroupedBelowATestsTree(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"workers/api/modules/commerce/Orders.ts":                 `export const orders = 1;`,
		"workers/api/command-line/Run.ts":                        `export const run = 1;`,
		"workers/api/Main.ts":                                    `import { orders } from './modules/commerce/Orders'; import { run } from './command-line/Run'; export const main = orders + run;`,
		"workers/api/tests/modules/commerce/Checkout.Test.ts":    `import { orders } from '../../../modules/commerce/Orders'; import { cart } from './Cart'; export const checkedOut = orders + cart;`,
		"workers/api/tests/modules/commerce/Cart.ts":             `export const cart = 1;`,
		"workers/api/tests/command-line/CommandLineFlow.Test.ts": `import { run } from '../../command-line/Run'; export const flowed = run;`,
	}
	for _, name := range []string{
		"workers/api/tests/modules/commerce/Checkout.Test.ts",
		"workers/api/tests/modules/commerce/Cart.ts",
		"workers/api/tests/command-line/CommandLineFlow.Test.ts",
	} {
		rule_testing.ExpectClean(test, runTestPlacement(test, files, name))
	}
	if reported := testMaterialReportedOf(test, files, "workers/api/tests/command-line/CommandLineFlow.Test.ts"); len(
		reported,
	) != 0 {
		test.Errorf("reported %v, want no folder below a tests segment", reported)
	}

	// With nothing of the product importing them, the whole of `workers/` holds only what tests read, and is moved as
	// material: its tests already sit in a `tests` folder, so they name no rename.
	delete(files, "workers/api/Main.ts")
	expectTestMaterialFindings(test,
		runTestPlacement(test, files, "workers/api/tests/modules/commerce/Checkout.Test.ts"),
		[2]string{"'../../../modules/commerce/Orders'", "workers"})
}

// A `tests` folder Next serves as a route, www-connected-app's `app/(main-layout)/tests/` holding `page.tsx`, is
// product, and the rule says nothing of its page or its page component. A tests folder inside a route folder, one
// holding web browser tests and no page, and one under a private folder holding a `page.tsx` are tests folders still,
// so the tests in them are where they belong; and a test kept in the route itself is outside any tests folder.
func TestConsistencyRequireTestMaterialInTestsFolderReadsATestsFolderNextServesAsAProduct(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"app/(main-layout)/tests/page.tsx":                         `import { TestsPage } from './TestsPage'; export default function Page(): string { return TestsPage(); }`,
		"app/(main-layout)/tests/TestsPage.tsx":                    `export function TestsPage(): string { return 'tests'; }`,
		"app/(main-layout)/checkout/page.tsx":                      `export default function Page(): string { return 'checkout'; }`,
		"app/(main-layout)/checkout/tests/Checkout.Test.tsx":       `import Page from '../page'; export const shown = Page();`,
		"app/(app-layout)/chat/page.tsx":                           `export default function Page(): string { return 'chat'; }`,
		"app/(app-layout)/chat/tests/ChatPage.WebBrowser.Test.tsx": `import Page from '../page'; export const shown = Page();`,
		"app/_components/media/Magnifier.tsx":                      `export function Magnifier(): string { return 'magnifier'; }`,
		"app/_components/media/tests/page.tsx":                     `export const fixturePage = 1;`,
		"app/_components/media/tests/Magnifier.Test.tsx":           `import { Magnifier } from '../Magnifier'; export const shown = Magnifier();`,
	}
	for _, silent := range []string{
		"app/(main-layout)/tests/page.tsx",
		"app/(main-layout)/tests/TestsPage.tsx",
		"app/(main-layout)/checkout/tests/Checkout.Test.tsx",
		"app/(app-layout)/chat/tests/ChatPage.WebBrowser.Test.tsx",
		"app/_components/media/tests/Magnifier.Test.tsx",
	} {
		rule_testing.ExpectClean(test, runTestPlacement(test, files, silent))
	}

	files["app/(main-layout)/tests/Tests.Test.tsx"] = "import { TestsPage } from './TestsPage';\n" +
		"export const shown = TestsPage();"
	expectTestPlacementFinding(test, runTestPlacement(test, files, "app/(main-layout)/tests/Tests.Test.tsx"),
		"app/(main-layout)/tests/tests/")
}

// A folder named `test` holding no test is product, never judged by its name: Nexus's `source/test/Test.ts`, with its
// own test in `source/test/tests/Test.Test.ts`, is silent, and so is that test.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesAProductFolderNamedTest(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"source/test/Test.ts":            `export function check(): boolean { return true; }`,
		"source/test/tests/Test.Test.ts": `import { check } from '../Test'; export const checked = check();`,
		"source/Main.ts":                 `import { check } from './test/Test'; export const main = check();`,
	}
	rule_testing.ExpectClean(test, runTestPlacement(test, files, "source/test/Test.ts"))
	rule_testing.ExpectClean(test, runTestPlacement(test, files, "source/test/tests/Test.Test.ts"))
	rule_testing.ExpectClean(test, runTestBesideSubject(test, files, "source/test/tests/Test.Test.ts"))
}

// A `tests` folder is read from the project root (#cqzwpnc): a project whose root sits under a folder named `tests`
// judges its tests as one under a plain root does, its `source/tests/Run.Test.ts` silent and its `source/Run.Test.ts`
// reported.
func TestConsistencyRequireTestMaterialInTestsFolderReadsTheTestsFolderFromTheRoot(test *testing.T) {
	test.Parallel()

	optionsFor := func(directory string) rule.Given[TestMaterialOptions] {
		return rule.Configured(testMaterialOptionsAtFixture(directory))
	}
	for _, folder := range []string{rule_testing.PlainProjectFolder, "work/tests/project"} {
		test.Run(strings.ReplaceAll(folder, "/", "-"), func(test *testing.T) {
			test.Parallel()
			files := placementModule()
			rule_testing.ExpectClean(test, rule_testing.RunTypedFilesUnderFolderGivenFor(test,
				ConsistencyRequireTestMaterialInTestsFolder, folder, files, "source/tests/Run.Test.ts", optionsFor))
			files["source/Run.Test.ts"] = `import { doubled } from './Run'; export const doublesTwo = doubled(2) === 4;`
			expectTestPlacementFinding(test, rule_testing.RunTypedFilesUnderFolderGivenFor(test,
				ConsistencyRequireTestMaterialInTestsFolder, folder, files, "source/Run.Test.ts", optionsFor),
				"source/tests/")
		})
	}
}

// A test in another repository kept in the project, one the project's `.gitmodules` declares, is that repository's to
// move.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesAnotherRepositorysTestsAlone(test *testing.T) {
	test.Parallel()

	files := placementModule()
	files[".gitmodules"] = "[submodule \"ki\"]\n\tpath = libraries/ki\n\turl = ../ki.git\n"
	files["libraries/ki/Ki.ts"] = `export const ki = 1;`
	files["libraries/ki/Ki.Test.ts"] = `import { ki } from './Ki'; export const read = ki;`
	rule_testing.ExpectClean(test, runTestPlacement(test, files, "libraries/ki/Ki.Test.ts"))

	delete(files, ".gitmodules")
	expectTestPlacementFinding(test, runTestPlacement(test, files, "libraries/ki/Ki.Test.ts"),
		"libraries/ki/tests/")
}
