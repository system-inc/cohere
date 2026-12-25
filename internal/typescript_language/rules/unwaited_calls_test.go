package rules

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/typescript"
)

// unwaitedCallsAmbient is what the rows import by a package's name: Node's test runner the way @types/node 26 writes
// it, where one function has two names and the module gives `test` itself, and another package's.
const unwaitedCallsAmbient = `declare module 'node:test' {
	function test(name?: string, fn?: test.TestFn): Promise<void>;
	namespace test {
		export { test };
		export { suite as describe, test as it };
	}
	namespace test {
		function suite(name?: string, fn?: SuiteFn): Promise<void>;
		function skip(name?: string, fn?: TestFn): Promise<void>;
		function beforeEach(fn?: () => void | Promise<void>): void;
		interface TestContext { test: typeof test }
		type TestFn = (context: TestContext) => void | Promise<void>;
		type SuiteFn = () => void | Promise<void>;
	}
	export = test;
}
declare module 'vitest' {
	export function test(name: string, run: () => void | Promise<void>): Promise<void>;
}
`

// unwaitedCallsDeclarations is what every row reads.
const unwaitedCallsDeclarations = `declare const ready: boolean;
declare const names: string[];
declare function load(): Promise<string>;
`

// runUnwaitedCallsRows holds how many findings no-floating-promises has of each row, run with no options.
func runUnwaitedCallsRows(test *testing.T, want int, rows map[string]string) {
	test.Helper()
	for name, source := range rows {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			contents := unwaitedCallsDeclarations + source
			result := rule_testing.RunTypedFilesGuarded(test, typescript.NoFloatingPromises, map[string]string{
				"file.ts": contents, "ambient.d.ts": unwaitedCallsAmbient,
			}, "file.ts", rule.Given[typescript.NoFloatingPromisesOptions]{}, rule_testing.Guards{})
			if len(result.Diagnostics) != want {
				test.Errorf("no-floating-promises reported %q, want %d",
					reportedTexts(result.Diagnostics, rule_testing.FixtureText(contents)), want)
			}
		})
	}
}

// TestATestNodeWaitsForIsLeftAlone: Node's runner waits for a test at the top of a file and in the body of a `describe`
// or a `suite`, by whatever name it's imported, and reports its failure (#qfr228d).
func TestATestNodeWaitsForIsLeftAlone(test *testing.T) {
	test.Parallel()
	runUnwaitedCallsRows(test, 0, map[string]string{
		"at the top":              `import { test } from 'node:test'; test('a', async () => { await load(); });`,
		"it":                      `import { it } from 'node:test'; it('a', async () => { await load(); });`,
		"describe":                `import { describe } from 'node:test'; describe('a', () => {});`,
		"suite":                   `import { suite } from 'node:test'; suite('a', () => {});`,
		"with brackets around it": `import { test } from 'node:test'; (test('a', () => {}));`,
		"by another name":         `import { test as check } from 'node:test'; check('a', async () => { await load(); });`,
		"the module's own":        `import check from 'node:test'; check('a', async () => { await load(); });`,
		"out of the whole module": `import * as runner from 'node:test'; runner.it('a', async () => { await load(); });`,
		"in a loop at the top":    `import { test } from 'node:test'; for (const name of names) { test(name, () => {}); }`,
		"in a describe":           `import { describe, it } from 'node:test'; describe('a', () => { it('b', async () => { await load(); }); });`,
		"in a suite":              `import { suite, test } from 'node:test'; suite('a', function () { test('b', () => {}); });`,
		"in one inside another": `import { describe, it } from 'node:test';
describe('a', () => { describe('b', () => { if (ready) { it('c', () => {}); } }); });`,
		"in one that waits first": `import { describe, it } from 'node:test'; describe('a', async () => { await load(); it('b', () => {}); });`,
	})
}

// TestATestNodeMayNotWaitForIsStillReported: Node 22 cancels a test inside another as that one ends, and nothing says
// which Node runs it. Nor is a test run by a function of ours seen to be in the right place.
func TestATestNodeMayNotWaitForIsStillReported(test *testing.T) {
	test.Parallel()
	runUnwaitedCallsRows(test, 1, map[string]string{
		"by the test around it":    `import { test } from 'node:test'; test('a', (context) => { context.test('b', () => {}); });`,
		"imported, in a test":      `import { it, test } from 'node:test'; test('a', () => { it('b', () => {}); });`,
		"a describe in a test":     `import { describe, test } from 'node:test'; test('a', () => { describe('b', () => {}); });`,
		"in a function of ours":    `import { test } from 'node:test'; export function checkAll() { test('a', () => {}); }`,
		"in forEach in a describe": `import { describe, it } from 'node:test'; describe('a', () => { names.forEach((name) => { it(name, () => {}); }); });`,
		"in what runs before each": `import { beforeEach, it } from 'node:test'; beforeEach(() => { it('a', () => {}); });`,
		"in a describe of ours": `import { it } from 'node:test'; declare function describe(name: string, run: () => void): void;
describe('a', () => { it('b', () => {}); });`,
		"another package's":  `import { test } from 'vitest'; test('a', () => {});`,
		"a test of our own":  `declare function test(name: string, run: () => void): Promise<void>; test('a', () => {});`,
		"one that's skipped": `import { test } from 'node:test'; test.skip('a', () => {});`,
	})
}
