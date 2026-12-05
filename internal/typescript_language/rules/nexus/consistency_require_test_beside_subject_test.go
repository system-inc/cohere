package nexus

import (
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
	want := message + " A test sits beside the file it tests, `Run.ts` then `Run.test.ts`, so a reader of one " +
		"finds the other without a search, and a move of one carries the other."
	if got := diagnostic.Message.Description; got != want {
		test.Errorf("message = %q, want %q", got, want)
	}
}

// A test in a tree that mirrors the source, as loom's `test/` does, is reported on the import of its subject.
func TestConsistencyRequireTestBesideSubjectReportsAMirroredTest(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"source/server/FeedRoute.ts": `export function route(): string { return 'feed'; }`,
		"test/FeedRoute.test.ts":     `import { route } from '../source/server/FeedRoute'; export const routed = route();`,
	}
	expectTestApart(test, runTestBesideSubject(test, files, "test/FeedRoute.test.ts"), "'../source/server/FeedRoute'",
		"`FeedRoute.test.ts` tests `source/server/FeedRoute.ts` from another folder, so it moves beside "+
			"`source/server/FeedRoute.ts`.")

	// A runner's word between the stem and the marker names the same subject.
	files["test/FeedRoute.node.test.ts"] = files["test/FeedRoute.test.ts"]
	result := runTestBesideSubject(test, files, "test/FeedRoute.node.test.ts")
	rule_testing.ExpectFindings(test, result, "testApartFromSubject")
}

// The subject is the import's target, never a name matched across the tree: `page.test.tsx` importing `../page`
// names one page, however many the app holds.
func TestConsistencyRequireTestBesideSubjectJudgesByTheImportsTarget(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"app/page.tsx":                         `export default function Home(): null { return null; }`,
		"app/settings/page.tsx":                `export default function Settings(): null { return null; }`,
		"app/settings/__tests__/page.test.tsx": `import Settings from '../page'; export const rendered = Settings();`,
	}
	expectTestApart(test, runTestBesideSubject(test, files, "app/settings/__tests__/page.test.tsx"), "'../page'",
		"`page.test.tsx` tests `app/settings/page.tsx` from another folder, so it moves beside `app/settings/page.tsx`.")
}

// A test beside its subject is where it belongs, and so is one that imports its subject beside it and a file of
// the same stem elsewhere.
func TestConsistencyRequireTestBesideSubjectLeavesATestBesideItsSubject(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"source/Run.ts":       `export function run(): number { return 1; }`,
		"source/Run.test.ts":  `import { run } from './Run'; export const ran = run();`,
		"legacy/Run.ts":       `export function run(): number { return 0; }`,
		"source/Both.test.ts": `export const both = 1;`,
	}
	rule_testing.ExpectClean(test, runTestBesideSubject(test, files, "source/Run.test.ts"))

	files["source/Run.test.ts"] = `import { run } from './Run'; import { run as old } from '../legacy/Run';
export const ran = run() + old();`
	rule_testing.ExpectClean(test, runTestBesideSubject(test, files, "source/Run.test.ts"))
}

// A test whose stem matches a file it does not import tests something else, so it is silent: `Run.test.ts` that
// imports only `Runner` is not a test of `source/Run.ts`.
func TestConsistencyRequireTestBesideSubjectLeavesATestOfSomethingElse(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"source/Run.ts":     `export function run(): number { return 1; }`,
		"source/Runner.ts":  `export function runner(): number { return 2; }`,
		"test/Run.test.ts":  `import { runner } from '../source/Runner'; export const ran = runner();`,
		"test/Run.ts":       `export const local = 1;`,
		"test/Other.ts":     `import { run } from '../source/Run'; export const other = run();`,
		"source/Plain.ts":   `import { run } from './Run'; export const plain = run();`,
		"test/Helper.ts":    `export const helper = 1;`,
		"test/Helper.ts.ts": `export const strange = 1;`,
	}
	rule_testing.ExpectClean(test, runTestBesideSubject(test, files, "test/Run.test.ts"))
	// A file that is not a test is never judged, whatever it imports.
	rule_testing.ExpectClean(test, runTestBesideSubject(test, files, "test/Other.ts"))
}

// A package installed under node_modules is never a subject, whatever its file is named.
func TestConsistencyRequireTestBesideSubjectLeavesAPackageAlone(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"node_modules/run/package.json": `{ "name": "run", "types": "Run.ts" }`,
		"node_modules/run/Run.ts":       `export function run(): number { return 1; }`,
		"test/Run.test.ts":              `import { run } from 'run'; export const ran = run();`,
	}
	rule_testing.ExpectClean(test, runTestBesideSubject(test, files, "test/Run.test.ts"))
}

// With no project root, nothing is judged, since the subject's path has nothing to be named from.
func TestConsistencyRequireTestBesideSubjectJudgesNothingWithoutARoot(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"source/Run.ts":    `export function run(): number { return 1; }`,
		"test/Run.test.ts": `import { run } from '../source/Run'; export const ran = run();`,
	}
	result := rule_testing.RunTypedFilesGivenFor(
		test,
		ConsistencyRequireTestBesideSubject,
		files,
		"test/Run.test.ts",
		func(string) rule.Given[ProjectRootOptions] { return rule.Given[ProjectRootOptions]{} },
	)
	rule_testing.ExpectClean(test, result)
}

// A test names its subject by the words before its marker, most specific first, and a file is a test only by a
// marker before a script extension.
func TestTestFileStemsReadTheNameBeforeTheMarker(test *testing.T) {
	test.Parallel()

	cases := map[string][]string{
		"/p/Run.test.ts":             {"Run"},
		"/p/Run.node.test.ts":        {"Run.node", "Run"},
		"/p/Run.spec.tsx":            {"Run"},
		"/p/page.test.tsx":           {"page"},
		"/p/a.b.integration.test.js": {"a.b.integration", "a.b", "a"},
		"/p/test.ts":                 nil,
		"/p/Run.ts":                  nil,
		"/p/Run.test.json":           nil,
		"/p/.test.ts":                nil,
		"/p/Run.test-d.ts":           nil,
	}
	for fileName, want := range cases {
		got, isTest := testFileStems(fileName)
		if isTest != (want != nil) || len(got) != len(want) {
			test.Errorf("testFileStems(%s) = %v, %v, want %v", fileName, got, isTest, want)
			continue
		}
		for index := range want {
			if got[index] != want[index] {
				test.Errorf("testFileStems(%s) = %v, want %v", fileName, got, want)
			}
		}
	}
}
