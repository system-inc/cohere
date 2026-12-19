package nexus

import (
	"maps"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// assertReasonFixture is a project holding Nexus's Assert under its alias, its members' types as Nexus declares them,
// with the file under judgment added by each test.
var assertReasonFixture = map[string]string{
	"tsconfig.json": `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": [],
		"paths": { "@nexus/source/*": ["./nexus/source/*"] }
	},
	"include": ["**/*.ts"]
}`,
	"nexus/source/errors/Assert.ts": `
export interface AssertExpectedErrorInterface { readonly name?: string; readonly message?: string | RegExp; }
export interface AssertInterface {
    readonly true: (condition: boolean, reason?: string) => asserts condition;
    readonly exists: <Value>(value: Value, reason?: string) => NonNullable<Value>;
    readonly impossible: (value: never) => never;
    readonly fail: (message: string) => never;
    readonly equal: <Value>(actual: Value, expected: Value, reason?: string) => void;
    readonly contains: {
        (text: string, part: string, reason?: string): void;
        <Item>(collection: Iterable<Item>, item: Item, reason?: string): void;
    };
    readonly throws: (call: () => unknown, expected?: AssertExpectedErrorInterface, reason?: string) => unknown;
}
export const Assert: AssertInterface = {} as AssertInterface;`,
	"nexus/source/errors/Errors.ts": `export { Assert } from '@nexus/source/errors/Assert';`,
}

// runAssertReason runs the rule on one file of the fixture, the file given at the path given, rooted where the
// fixture was written.
func runAssertReason(test *testing.T, path string, source string) rule_testing.Result {
	test.Helper()
	files := maps.Clone(assertReasonFixture)
	files[path] = source
	return rule_testing.RunTypedFilesWithOptionsFor(
		test,
		ConsistencyRequireAssertReason,
		files,
		path,
		testMaterialAtFixture,
	)
}

// expectAssertWithoutReason holds a result to one finding, on the text given, naming the member.
func expectAssertWithoutReason(test *testing.T, result rule_testing.Result, on string, member string) {
	test.Helper()
	rule_testing.ExpectFindings(test, result, consistencyRequireAssertReasonId)
	diagnostic := result.Diagnostics[0]
	if got := result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]; got != on {
		test.Errorf("finding sits on %q, want %q", got, on)
	}
	want := "`Assert." + member + "` is given no reason. In production code an assertion says why its claim holds, " +
		"as a plain sentence its failure repeats: `Assert.exists(text.split('-')[0], 'Splitting a string always " +
		"yields at least one part.')`. A test may leave it out, since the case's name says what is held."
	if got := diagnostic.Message.Description; got != want {
		test.Errorf("message = %q, want %q", got, want)
	}
}

// An assertion in a product file with no reason is reported on its callee.
func TestConsistencyRequireAssertReasonReportsAMissingReason(test *testing.T) {
	test.Parallel()

	result := runAssertReason(test, "source/Split.ts", `import { Assert } from '@nexus/source/errors/Assert';
export function first(text: string): string { return Assert.exists(text.split('-')[0]); }`)
	expectAssertWithoutReason(test, result, "Assert.exists", "exists")
}

// Assert is known by where it resolves: an alias, a namespace import and a const alias each reach it, the const at
// the top of the file or inside a function, and one a function declared above it calls through.
func TestConsistencyRequireAssertReasonFollowsTheBindingToItsModule(test *testing.T) {
	test.Parallel()

	cases := map[string]string{
		"an alias": `import { Assert as Check } from '@nexus/source/errors/Assert';
export function first(text: string): string { return Check.exists(text.split('-')[0]); }`,
		"a namespace import": `import * as Errors from '@nexus/source/errors/Assert';
export function first(text: string): string { return Errors.Assert.exists(text.split('-')[0]); }`,
		"a const alias": `import { Assert } from '@nexus/source/errors/Assert';
const Claim = Assert;
export function first(text: string): string { return Claim.exists(text.split('-')[0]); }`,
		"a const alias inside a function": `import { Assert } from '@nexus/source/errors/Assert';
export function first(text: string): string { const Claim = Assert; return Claim.exists(text.split('-')[0]); }`,
		"a const alias below its caller": `import { Assert } from '@nexus/source/errors/Assert';
export function first(text: string): string { return Claim.exists(text.split('-')[0]); }
const Claim = Assert;`,
		"a const alias of a namespace": `import * as Errors from '@nexus/source/errors/Assert';
const Claim = Errors.Assert;
export function first(text: string): string { return Claim.exists(text.split('-')[0]); }`,
	}
	for name, source := range cases {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, runAssertReason(test, "source/Split.ts", source),
				consistencyRequireAssertReasonId)
		})
	}
}

// A reason with no words is no reason: an empty string, whitespace, an empty template, `undefined`, `void 0`.
func TestConsistencyRequireAssertReasonReportsAnEmptyReason(test *testing.T) {
	test.Parallel()

	cases := map[string]string{
		"an empty string":   `''`,
		"whitespace":        `'  '`,
		"an empty template": "``",
		"undefined":         `undefined`,
		"parenthesized":     `(undefined)`,
		"void":              `void 0`,
	}
	for name, reason := range cases {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAssertReason(test, "source/Split.ts", `import { Assert } from '@nexus/source/errors/Assert';
export function first(text: string): string { return Assert.exists(text.split('-')[0], `+reason+`); }`)
			expectAssertWithoutReason(test, result, reason, "exists")
		})
	}
}

// The reason is the argument Assert's types name `reason`, wherever it sits: third for a member with an optional
// `expected` before it, so a call giving the call and its expectation alone has none, and one giving `undefined` for
// the expectation and a reason after it has one.
func TestConsistencyRequireAssertReasonFindsTheReasonByItsParameter(test *testing.T) {
	test.Parallel()

	result := runAssertReason(test, "source/Run.ts", `import { Assert } from '@nexus/source/errors/Assert';
export const thrown = Assert.throws(() => JSON.parse('{'), { name: 'SyntaxError' });`)
	expectAssertWithoutReason(test, result, "Assert.throws", "throws")

	rule_testing.ExpectClean(test, runAssertReason(test, "source/Run.ts",
		`import { Assert } from '@nexus/source/errors/Assert';
export const thrown = Assert.throws(() => JSON.parse('{'), undefined, 'A lone brace is never whole JSON.');`))

	// An overloaded member's reason is read from the overload the call resolves to.
	result = runAssertReason(test, "source/Run.ts", `import { Assert } from '@nexus/source/errors/Assert';
export function hold(names: string[]): void { Assert.contains(names, 'ahra'); }`)
	expectAssertWithoutReason(test, result, "Assert.contains", "contains")
}

// A call with its reason is silent, and so is one whose reason is a variable or any other expression, since its
// words exist where it was given them. A spread at or before the reason's place leaves which argument lands there
// unknown, so it is silent too.
func TestConsistencyRequireAssertReasonLeavesAGivenReason(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(test, runAssertReason(test, "source/Split.ts",
		`import { Assert } from '@nexus/source/errors/Assert';
export function first(text: string, why: string): string {
    Assert.true(text.length > 0, 'The caller trims and refuses empty text.');
    Assert.equal(text, text.trim(), why);
    Assert.equal(text, text.trim(), `+"`trimmed by ${why}`"+`);
    const parts: [string, string, string] = [text, text, 'Both sides read the same text.'];
    Assert.equal(...parts);
    return Assert.exists(text.split('-')[0], 'Splitting a string always yields at least one part.');
}`))
}

// fail and impossible carry their own words and declare no reason, so they are out of the rule.
func TestConsistencyRequireAssertReasonLeavesFailAndImpossible(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(test, runAssertReason(test, "source/Kind.ts",
		`import { Assert } from '@nexus/source/errors/Assert';
type KindType = 'Sunlight' | 'Moonlight';
export function describe(kind: KindType): string {
    switch(kind) {
        case 'Sunlight': return 'day';
        case 'Moonlight': return 'night';
        default: return Assert.impossible(kind);
    }
}
export function refuse(): never { return Assert.fail('the queue closed twice'); }`))
}

// An object of the project's own named Assert is someone else's, however its calls and its types look.
func TestConsistencyRequireAssertReasonLeavesALocalAssert(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(test, runAssertReason(test, "source/Split.ts", `
const Assert = { exists: function<Value>(value: Value, reason?: string): Value { return reason === undefined ? value : value; } };
export function first(text: string): string | undefined { return Assert.exists(text.split('-')[0]); }`))
}

// A name a file binds over Nexus's Assert is someone else's, even in a file that imports Nexus's: the checker, not the
// name, decides each call.
func TestConsistencyRequireAssertReasonLeavesAShadowingAssert(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(test, runAssertReason(test, "source/Split.ts",
		`import { Assert } from '@nexus/source/errors/Assert';
type ClaimType = { exists: (value: unknown, reason?: string) => unknown };
export function first(text: string, Assert: ClaimType): unknown { return Assert.exists(text.split('-')[0]); }
export const held = Assert;`))
}

// Assert re-exported through another module is not followed: only imports from Assert's own module are read, since
// asking every binding of every file where it resolves costs hundreds of milliseconds on a large tree, and the house
// keeps no barrels.
func TestConsistencyRequireAssertReasonLeavesAReExport(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(test, runAssertReason(test, "source/Split.ts",
		`import { Assert } from '@nexus/source/errors/Errors';
export function first(text: string): string { return Assert.exists(text.split('-')[0]); }`))
}

// Test material may leave its reasons out (test_material.IsTestMaterial): a `.Test` name before a script extension, a
// scenes file, or a fixture or helper under a `tests` folder at any depth. A folder whose name only holds the word is
// not one, and neither is a `.spec` name, a test's helper with `.test.` in the middle of its name, or the same helper
// kept beside the product.
func TestConsistencyRequireAssertReasonLeavesATestFile(test *testing.T) {
	test.Parallel()

	source := `import { Assert } from '@nexus/source/errors/Assert';
export function first(text: string): string { return Assert.exists(text.split('-')[0]); }`
	for _, path := range []string{
		"source/Split.Test.ts",
		"source/Split.Node.Test.ts",
		"source/tests/Split.ts",
		"source/tests/recorded-streams/Split.ts",
		"source/tests/helpers/Split.ts",
		"source/tests/Split.WebBrowser.Scenes.ts",
		"source/Split.Scene.ts",
	} {
		test.Run(path, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAssertReason(test, path, source))
		})
	}
	for _, path := range []string{
		"source/contests/Split.ts",
		"source/tests-data/Split.ts",
		"source/Split.tests.ts",
		"source/Split.spec.ts",
		"source/Split.test.helpers.ts",
		"source/helpers/Split.ts",
		"source/__tests__/Split.ts",
	} {
		test.Run(path, func(test *testing.T) {
			test.Parallel()
			expectAssertWithoutReason(test, runAssertReason(test, path, source), "Assert.exists", "exists")
		})
	}
}

// A `tests` folder is read from the project root (#cqzwpnc): a project whose root sits under a folder named `tests`
// judges its product's Assert calls as under a plain root, and leaves its own `tests` folder's.
func TestConsistencyRequireAssertReasonReadsTheTestsFolderFromTheRoot(test *testing.T) {
	test.Parallel()

	source := `import { Assert } from '@nexus/source/errors/Assert';
export function first(text: string): string { return Assert.exists(text.split('-')[0]); }`
	optionsFor := func(directory string) rule.Given[ProjectRootOptions] {
		return rule.Configured(testMaterialAtFixture(directory))
	}
	for _, folder := range []string{rule_testing.PlainProjectFolder, "work/tests/project"} {
		test.Run(folder, func(test *testing.T) {
			test.Parallel()
			files := maps.Clone(assertReasonFixture)
			files["source/Split.ts"] = source
			files["source/tests/Split.ts"] = source
			expectAssertWithoutReason(test, rule_testing.RunTypedFilesUnderFolderGivenFor(test,
				ConsistencyRequireAssertReason, folder, files, "source/Split.ts", optionsFor), "Assert.exists",
				"exists")
			rule_testing.ExpectClean(test, rule_testing.RunTypedFilesUnderFolderGivenFor(test,
				ConsistencyRequireAssertReason, folder, files, "source/tests/Split.ts", optionsFor))
		})
	}
}

// With no project root, nothing is judged, since a `tests` folder of the project cannot be told from one above it.
func TestConsistencyRequireAssertReasonJudgesNothingWithoutARoot(test *testing.T) {
	test.Parallel()

	files := maps.Clone(assertReasonFixture)
	files["source/Split.ts"] = `import { Assert } from '@nexus/source/errors/Assert';
export function first(text: string): string { return Assert.exists(text.split('-')[0]); }`
	result := rule_testing.RunTypedFilesGivenFor(
		test,
		ConsistencyRequireAssertReason,
		files,
		"source/Split.ts",
		func(string) rule.Given[ProjectRootOptions] { return rule.Given[ProjectRootOptions]{} },
	)
	rule_testing.ExpectClean(test, result)
}
