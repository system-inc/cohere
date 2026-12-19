package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// runTestBesideSubject runs the rule on one file of a fixture tree, rooted where it was written.
func runTestBesideSubject(test *testing.T, files map[string]string, subject string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithOptionsFor(
		test,
		ConsistencyRequireTestBesideSubject,
		files,
		subject,
		testMaterialAtFixture,
	)
}

// expectTestApart holds a result to one finding, on the import whose source text is given, with the message whole.
func expectTestApart(test *testing.T, result rule_testing.Result, specifier string, message string) {
	test.Helper()
	rule_testing.ExpectFindings(test, result, "testApartFromSubject")
	diagnostic := result.Diagnostics[0]
	if got := result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]; got != specifier {
		test.Errorf("finding sits on %q, want %q", got, specifier)
	}
	want := message + " A test sits in the `tests/` folder beside the file it tests, `Run.ts` then " +
		"`tests/Run.Test.ts`, so a reader of one finds the other without a search, and a move of one carries the other."
	if got := diagnostic.Message.Description; got != want {
		test.Errorf("message = %q, want %q", got, want)
	}
}

// A test in a tree that mirrors the source, as loom's `test/` does, is reported on the import of its subject.
func TestConsistencyRequireTestBesideSubjectReportsAMirroredTest(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"source/server/FeedRoute.ts": `export function route(): string { return 'feed'; }`,
		"test/FeedRoute.Test.ts":     `import { route } from '../source/server/FeedRoute'; export const routed = route();`,
	}
	expectTestApart(test, runTestBesideSubject(test, files, "test/FeedRoute.Test.ts"), "'../source/server/FeedRoute'",
		"`FeedRoute.Test.ts` tests `source/server/FeedRoute.ts` from another folder, so it moves into "+
			"`source/server/tests/`, the `tests/` folder beside `source/server/FeedRoute.ts`.")

	// A runner's word between the stem and the marker names the same subject.
	files["test/FeedRoute.Node.Test.ts"] = files["test/FeedRoute.Test.ts"]
	result := runTestBesideSubject(test, files, "test/FeedRoute.Node.Test.ts")
	rule_testing.ExpectFindings(test, result, "testApartFromSubject")

	// A test is test_material.IsTestFile's, a `.test` name right before the extension, so a `.spec` name and a test's
	// helper name no subject and are silent.
	for _, name := range []string{"test/FeedRoute.spec.ts", "test/FeedRoute.test.helpers.ts"} {
		files[name] = files["test/FeedRoute.Test.ts"]
		rule_testing.ExpectClean(test, runTestBesideSubject(test, files, name))
	}
}

// The subject is the import's target, never a name matched across the tree: `page.Test.tsx` importing `../page`
// names one page, however many the app holds.
func TestConsistencyRequireTestBesideSubjectJudgesByTheImportsTarget(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"app/page.tsx":                         `export default function Home(): null { return null; }`,
		"app/settings/page.tsx":                `export default function Settings(): null { return null; }`,
		"app/settings/__tests__/page.Test.tsx": `import Settings from '../page'; export const rendered = Settings();`,
	}
	expectTestApart(test, runTestBesideSubject(test, files, "app/settings/__tests__/page.Test.tsx"), "'../page'",
		"`page.Test.tsx` tests `app/settings/page.tsx` from another folder, so it moves into `app/settings/tests/`, "+
			"the `tests/` folder beside `app/settings/page.tsx`.")
}

// A test beside its subject is where it belongs, and so is one that imports its subject beside it and a file of
// the same stem elsewhere.
func TestConsistencyRequireTestBesideSubjectLeavesATestBesideItsSubject(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"source/Run.ts":       `export function run(): number { return 1; }`,
		"source/Run.Test.ts":  `import { run } from './Run'; export const ran = run();`,
		"legacy/Run.ts":       `export function run(): number { return 0; }`,
		"source/Both.Test.ts": `export const both = 1;`,
	}
	rule_testing.ExpectClean(test, runTestBesideSubject(test, files, "source/Run.Test.ts"))

	files["source/Run.Test.ts"] = `import { run } from './Run'; import { run as old } from '../legacy/Run';
export const ran = run() + old();`
	rule_testing.ExpectClean(test, runTestBesideSubject(test, files, "source/Run.Test.ts"))
}

// A test in the `tests/` folder beside its subject is beside it (Kirk's ruling of Dec 18): `source/tests/Run.Test.ts`
// importing `../Run` is the layout every test takes, as phi_api's reproduction of 0.2.1318's finding holds it. A test
// in a `tests` folder's subfolder sits beside the folder holding that `tests`, and a flow test named for no file it
// imports is silent in any `tests` folder.
func TestConsistencyRequireTestBesideSubjectLeavesATestInTheTestsFolderBesideItsSubject(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"source/Run.ts":                          `export function doubled(value: number): number { return value * 2; }`,
		"source/tests/Run.Test.ts":               `import { doubled } from '../Run'; export const doublesTwo = doubled(2) === 4;`,
		"source/tests/recorded/Run.Node.Test.ts": `import { doubled } from '../../Run'; export const ran = doubled(1);`,
		"source/other/Page.ts":                   `export const page = 'page';`,
		"source/tests/Signup.Test.ts":            `import { doubled } from '../Run'; import { page } from '../other/Page'; export const flows = doubled(1) + page;`,
		"tests/Checkout.Test.ts":                 `import { doubled } from '../source/Run'; export const checkedOut = doubled(3);`,
	}
	for _, name := range []string{
		"source/tests/Run.Test.ts",
		"source/tests/recorded/Run.Node.Test.ts",
		"source/tests/Signup.Test.ts",
		"tests/Checkout.Test.ts",
	} {
		rule_testing.ExpectClean(test, runTestBesideSubject(test, files, name))
	}
}

// A file of the test's stem in a `tests` folder is a fixture, test material and never a subject: `tests/Run.Test.ts`
// importing its own `./Run` is silent, and so is one importing a `Run` from another module's `tests` folder. The same
// fixture outside any `tests` folder is a subject apart from the test, and reported.
func TestConsistencyRequireTestBesideSubjectLeavesAFixtureInATestsFolder(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"source/tests/Run.ts":         `export const recorded = 1;`,
		"source/tests/Run.Test.ts":    `import { recorded } from './Run'; export const read = recorded;`,
		"source/other/tests/Page.ts":  `export const page = 'page';`,
		"source/tests/Page.Test.ts":   `import { page } from '../other/tests/Page'; export const shown = page;`,
		"source/other/fixtures/Ok.ts": `export const ok = 1;`,
		"source/tests/Ok.Test.ts":     `import { ok } from '../other/fixtures/Ok'; export const read = ok;`,
	}
	rule_testing.ExpectClean(test, runTestBesideSubject(test, files, "source/tests/Run.Test.ts"))
	rule_testing.ExpectClean(test, runTestBesideSubject(test, files, "source/tests/Page.Test.ts"))
	rule_testing.ExpectFindings(test, runTestBesideSubject(test, files, "source/tests/Ok.Test.ts"),
		"testApartFromSubject")
}

// A test whose import resolves to a file of its stem in the folder holding its `tests` folder is beside its subject,
// however many other files of that stem it imports: Base's `source/foundation/graphql/tests/Decimal.Test.ts` imports
// its `../Decimal` and Nexus's `Decimal` through a mapped path, in either order, and is silent. The same test without
// its own `../Decimal` is apart from Nexus's, and reported.
func TestConsistencyRequireTestBesideSubjectFindsItsSubjectAmongFilesOfItsStem(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"tsconfig.json": `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"types": [],
		"paths": { "@nexus/source/*": ["./libraries/nexus/source/*"] }
	},
	"include": ["**/*.ts"]
}`,
		"libraries/nexus/source/numbers/Decimal.ts": `export class NexusDecimal { readonly value = 0; }`,
		"source/foundation/graphql/Decimal.ts":      `export class GraphQlDecimal { readonly value = 0; }`,
		"source/foundation/graphql/tests/Decimal.Test.ts": `import { NexusDecimal } from '@nexus/source/numbers/Decimal';
import { GraphQlDecimal } from '../Decimal';
export const both = [new NexusDecimal(), new GraphQlDecimal()];`,
		"source/foundation/graphql/tests/Decimal.Node.Test.ts": `import { GraphQlDecimal } from '../Decimal';
import { NexusDecimal } from '@nexus/source/numbers/Decimal';
export const both = [new GraphQlDecimal(), new NexusDecimal()];`,
		"source/foundation/money/tests/Decimal.Test.ts": `import { NexusDecimal } from '@nexus/source/numbers/Decimal';
export const nexus = new NexusDecimal();`,
	}
	rule_testing.ExpectClean(test, runTestBesideSubject(test, files, "source/foundation/graphql/tests/Decimal.Test.ts"))
	rule_testing.ExpectClean(test,
		runTestBesideSubject(test, files, "source/foundation/graphql/tests/Decimal.Node.Test.ts"))
	rule_testing.ExpectFindings(test,
		runTestBesideSubject(test, files, "source/foundation/money/tests/Decimal.Test.ts"),
		"testApartFromSubject")
}

// Integration tests grouped below a `tests` tree that holds no product, as api's `workers/api/tests/modules/commerce/`
// keeps them, are named for no file they import, so each is silent.
func TestConsistencyRequireTestBesideSubjectLeavesTestsGroupedBelowATestsTree(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"workers/api/modules/commerce/Orders.ts":                     `export const orders = 1;`,
		"workers/api/command-line/Run.ts":                            `export const run = 1;`,
		"workers/api/tests/modules/commerce/Checkout.Test.ts":        `import { orders } from '../../../modules/commerce/Orders'; export const checkedOut = orders;`,
		"workers/api/tests/command-line/CommandLineFlow.Test.ts":     `import { run } from '../../command-line/Run'; export const flowed = run;`,
		"workers/api/tests/modules/commerce/CheckoutFixture.ts":      `export const fixture = 1;`,
		"workers/api/tests/modules/commerce/CheckoutFixture.Test.ts": `import { fixture } from './CheckoutFixture'; export const read = fixture;`,
	}
	for _, name := range []string{
		"workers/api/tests/modules/commerce/Checkout.Test.ts",
		"workers/api/tests/command-line/CommandLineFlow.Test.ts",
		"workers/api/tests/modules/commerce/CheckoutFixture.Test.ts",
	} {
		rule_testing.ExpectClean(test, runTestBesideSubject(test, files, name))
	}
}

// A test in a `tests` folder importing a file of its stem from anywhere but the folder holding that `tests` is
// reported, and told the `tests/` folder beside its subject.
func TestConsistencyRequireTestBesideSubjectReportsATestsFolderApartFromItsSubject(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"source/other/Run.ts":      `export function doubled(value: number): number { return value * 2; }`,
		"source/tests/Run.Test.ts": `import { doubled } from '../other/Run'; export const ran = doubled(1);`,
		"tests/Run.Test.ts":        `import { doubled } from '../source/other/Run'; export const ran = doubled(1);`,
	}
	expectTestApart(test, runTestBesideSubject(test, files, "source/tests/Run.Test.ts"), "'../other/Run'",
		"`Run.Test.ts` tests `source/other/Run.ts` from another folder, so it moves into `source/other/tests/`, the "+
			"`tests/` folder beside `source/other/Run.ts`.")
	expectTestApart(test, runTestBesideSubject(test, files, "tests/Run.Test.ts"), "'../source/other/Run'",
		"`Run.Test.ts` tests `source/other/Run.ts` from another folder, so it moves into `source/other/tests/`, the "+
			"`tests/` folder beside `source/other/Run.ts`.")
}

// The `tests` folder is read from the project root (#cqzwpnc): under a root that sits in a folder named `tests`, the
// test in `source/tests/` is beside `source/Run.ts` as under a plain root, and one apart from its subject is reported
// as under a plain root.
func TestConsistencyRequireTestBesideSubjectReadsTheTestsFolderFromTheRoot(test *testing.T) {
	test.Parallel()

	optionsFor := func(directory string) rule.Given[ProjectRootOptions] {
		return rule.Configured(testMaterialAtFixture(directory))
	}
	files := map[string]string{
		"source/Run.ts":             `export function doubled(value: number): number { return value * 2; }`,
		"source/tests/Run.Test.ts":  `import { doubled } from '../Run'; export const doublesTwo = doubled(2) === 4;`,
		"source/other/Page.ts":      `export const page = 'page';`,
		"source/tests/Page.Test.ts": `import { page } from '../other/Page'; export const shown = page;`,
	}
	for _, folder := range []string{rule_testing.PlainProjectFolder, "work/tests/project"} {
		test.Run(strings.ReplaceAll(folder, "/", "-"), func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.RunTypedFilesUnderFolderGivenFor(test,
				ConsistencyRequireTestBesideSubject, folder, files, "source/tests/Run.Test.ts", optionsFor))
			rule_testing.ExpectFindings(test, rule_testing.RunTypedFilesUnderFolderGivenFor(test,
				ConsistencyRequireTestBesideSubject, folder, files, "source/tests/Page.Test.ts", optionsFor),
				"testApartFromSubject")
		})
	}
}

// A test whose stem matches a file it does not import tests something else, so it is silent: `Run.Test.ts` that
// imports only `Runner` is not a test of `source/Run.ts`.
func TestConsistencyRequireTestBesideSubjectLeavesATestOfSomethingElse(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"source/Run.ts":     `export function run(): number { return 1; }`,
		"source/Runner.ts":  `export function runner(): number { return 2; }`,
		"test/Run.Test.ts":  `import { runner } from '../source/Runner'; export const ran = runner();`,
		"test/Run.ts":       `export const local = 1;`,
		"test/Other.ts":     `import { run } from '../source/Run'; export const other = run();`,
		"source/Plain.ts":   `import { run } from './Run'; export const plain = run();`,
		"test/Helper.ts":    `export const helper = 1;`,
		"test/Helper.ts.ts": `export const strange = 1;`,
	}
	rule_testing.ExpectClean(test, runTestBesideSubject(test, files, "test/Run.Test.ts"))
	// A file that is not a test is never judged, whatever it imports.
	rule_testing.ExpectClean(test, runTestBesideSubject(test, files, "test/Other.ts"))
}

// A package installed under node_modules is never a subject, whatever its file is named.
func TestConsistencyRequireTestBesideSubjectLeavesAPackageAlone(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"node_modules/run/package.json": `{ "name": "run", "types": "Run.ts" }`,
		"node_modules/run/Run.ts":       `export function run(): number { return 1; }`,
		"test/Run.Test.ts":              `import { run } from 'run'; export const ran = run();`,
	}
	rule_testing.ExpectClean(test, runTestBesideSubject(test, files, "test/Run.Test.ts"))
}

// With no project root, nothing is judged, since the subject's path has nothing to be named from.
func TestConsistencyRequireTestBesideSubjectJudgesNothingWithoutARoot(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"source/Run.ts":    `export function run(): number { return 1; }`,
		"test/Run.Test.ts": `import { run } from '../source/Run'; export const ran = run();`,
	}
	result := rule_testing.RunTypedFilesGivenFor(
		test,
		ConsistencyRequireTestBesideSubject,
		files,
		"test/Run.Test.ts",
		func(string) rule.Given[ProjectRootOptions] { return rule.Given[ProjectRootOptions]{} },
	)
	rule_testing.ExpectClean(test, result)

	// A test in the `tests/` folder beside its subject is silent without a root as with one. Shorter than the mirrored
	// test, it is the clean case the docs show, since a case run with a root is never shown, so a reader sees the
	// layout the rule asks for rather than a mirrored test a run with a root reports.
	files["source/tests/Run.Test.ts"] = `import { run } from '../Run'; export const ran = run();`
	rule_testing.ExpectClean(test, rule_testing.RunTypedFilesGivenFor(
		test,
		ConsistencyRequireTestBesideSubject,
		files,
		"source/tests/Run.Test.ts",
		func(string) rule.Given[ProjectRootOptions] { return rule.Given[ProjectRootOptions]{} },
	))
}
