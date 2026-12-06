package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/structure"
)

// assertionRethrowSubject is the file each case judges, a module of the product.
const assertionRethrowSubject = "source/orders/Orders.ts"

// assertionRethrowAssertFile is where the fixture's `paths` map `@nexus/source/errors/Assert`.
const assertionRethrowAssertFile = "libraries/nexus/source/errors/Assert.ts"

// assertionRethrowTsconfig is a project that reaches nexus by its alias, as every Structure project does.
const assertionRethrowTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": [],
		"paths": { "@nexus/*": ["./libraries/nexus/*"] }
	},
	"include": ["**/*.ts"]
}`

// assertionRethrowAssert stands in for nexus's Assert module: the error every assertion throws, the helper, and
// one assertion besides, so a file can import something else from the module first.
const assertionRethrowAssert = `
export class AssertionError extends Error {
    judged = false;
}
export function rethrowAssertionError(error: unknown): void {
    if(error instanceof AssertionError) throw error;
}
export const Assert = {
    true(condition: boolean, reason: string): void {
        if(!condition) throw new AssertionError(reason);
    },
};
export const verified = true;
`

// assertionRethrowWorld is what the product's code calls, declared in a module of its own so a case's file holds
// only the catch it is about.
const assertionRethrowWorld = `
export class HttpError extends Error {
    constructor(readonly cause: unknown) {
        super('request failed');
    }
}
export function write(order: string): void {
    if(order === '') throw new Error('empty');
}
export function log(value: unknown): void {
    void value;
}
export function cleanup(): void {}
`

// assertionRethrowWorldImport is how a case's file reaches the world module, in its organized group.
const assertionRethrowWorldImport = "// Dependencies - Local Components\n" +
	"import { cleanup, HttpError, log, write } from '../world/World';\n"

// assertionRethrowNexusSection is the group a fix writes above it, in a file that imports nothing from nexus.
const assertionRethrowNexusSection = "// Dependencies - Nexus\n" +
	"import { rethrowAssertionError } from '@nexus/source/errors/Assert';\n\n"

// assertionRethrowFiles is the fixture's program with source as the subject, and any other files a case adds.
func assertionRethrowFiles(source string, others map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json":            assertionRethrowTsconfig,
		assertionRethrowAssertFile: assertionRethrowAssert,
		"source/world/World.ts":    assertionRethrowWorld,
		assertionRethrowSubject:    source,
	}
	for name, contents := range others {
		files[name] = contents
	}
	return files
}

// runAssertionRethrow runs the rule over the subject of a fixture, rooted where the fixture was written.
func runAssertionRethrow(test *testing.T, files map[string]string, subject string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithOptionsFor(
		test,
		CorrectnessRequireAssertionRethrow,
		files,
		subject,
		testMaterialAtFixture,
	)
}

// assertionRethrowFixCase is a catch that reports, and the file its fix writes.
type assertionRethrowFixCase struct {
	name     string
	source   string
	fixed    string
	findings int
}

var assertionRethrowFixCases = []assertionRethrowFixCase{
	{
		name: "a catch that logs its error and carries on, in a file that imports nothing from nexus",
		source: assertionRethrowWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        log(error);
    }
}
`,
		fixed: assertionRethrowNexusSection + assertionRethrowWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        rethrowAssertionError(error);
        log(error);
    }
}
`,
		findings: 1,
	},
	{
		name: "an empty catch with no binding gets one",
		source: assertionRethrowWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch {}
}
`,
		fixed: assertionRethrowNexusSection + assertionRethrowWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        rethrowAssertionError(error);
    }
}
`,
		findings: 1,
	},
	{
		name: "a binding named e, on one line with the code it runs",
		source: assertionRethrowWorldImport + `
export function save(order: string): void {
    try { write(order); } catch(e) { log(e); }
}
`,
		fixed: assertionRethrowNexusSection + assertionRethrowWorldImport + `
export function save(order: string): void {
    try { write(order); } catch(e) {
        rethrowAssertionError(e);
        log(e); }
}
`,
		findings: 1,
	},
	{
		name: "a catch that wraps its error in another",
		source: assertionRethrowWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        throw new HttpError(error);
    }
}
`,
		fixed: assertionRethrowNexusSection + assertionRethrowWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        rethrowAssertionError(error);
        throw new HttpError(error);
    }
}
`,
		findings: 1,
	},
	{
		name: "a catch that rethrows its error on one branch only",
		source: assertionRethrowWorldImport + `
export function save(order: string, strict: boolean): void {
    try {
        write(order);
    }
    catch(error) {
        if(strict) {
            throw error;
        }
        log(error);
    }
}
`,
		fixed: assertionRethrowNexusSection + assertionRethrowWorldImport + `
export function save(order: string, strict: boolean): void {
    try {
        write(order);
    }
    catch(error) {
        rethrowAssertionError(error);
        if(strict) {
            throw error;
        }
        log(error);
    }
}
`,
		findings: 1,
	},
	{
		name: "a file that already imports something else from the module takes the helper into that import",
		source: `// Dependencies - Nexus
import { Assert } from '@nexus/source/errors/Assert';

// Dependencies - Local Components
import { log, write } from '../world/World';

export function save(order: string): void {
    Assert.true(order !== '', 'an order has text');
    try {
        write(order);
    }
    catch(error) {
        log(error);
    }
}
`,
		fixed: `// Dependencies - Nexus
import { Assert, rethrowAssertionError } from '@nexus/source/errors/Assert';

// Dependencies - Local Components
import { log, write } from '../world/World';

export function save(order: string): void {
    Assert.true(order !== '', 'an order has text');
    try {
        write(order);
    }
    catch(error) {
        rethrowAssertionError(error);
        log(error);
    }
}
`,
		findings: 1,
	},
	{
		name: "a name across lines takes its sorted place among them",
		source: `// Dependencies - Nexus
import {
    Assert,
    AssertionError,
} from '@nexus/source/errors/Assert';

// Dependencies - Local Components
import { log, write } from '../world/World';

export const failureName = AssertionError.name;

export function save(order: string): void {
    Assert.true(order !== '', 'an order has text');
    try {
        write(order);
    }
    catch(error) {
        log(error);
    }
}
`,
		fixed: `// Dependencies - Nexus
import {
    Assert,
    AssertionError,
    rethrowAssertionError,
} from '@nexus/source/errors/Assert';

// Dependencies - Local Components
import { log, write } from '../world/World';

export const failureName = AssertionError.name;

export function save(order: string): void {
    Assert.true(order !== '', 'an order has text');
    try {
        write(order);
    }
    catch(error) {
        rethrowAssertionError(error);
        log(error);
    }
}
`,
		findings: 1,
	},
	{
		name: "a name that sorts before one already imported goes in front of it",
		source: `// Dependencies - Nexus
import { Assert, verified } from '@nexus/source/errors/Assert';

// Dependencies - Local Components
import { log, write } from '../world/World';

export function save(order: string): void {
    Assert.true(verified, 'checks are on');
    try {
        write(order);
    }
    catch(error) {
        log(error);
    }
}
`,
		fixed: `// Dependencies - Nexus
import { Assert, rethrowAssertionError, verified } from '@nexus/source/errors/Assert';

// Dependencies - Local Components
import { log, write } from '../world/World';

export function save(order: string): void {
    Assert.true(verified, 'checks are on');
    try {
        write(order);
    }
    catch(error) {
        rethrowAssertionError(error);
        log(error);
    }
}
`,
		findings: 1,
	},
	{
		name: "a name that sorts before one already imported across lines takes a line in front of it",
		source: `// Dependencies - Nexus
import {
    Assert,
    verified,
} from '@nexus/source/errors/Assert';

// Dependencies - Local Components
import { log, write } from '../world/World';

export function save(order: string): void {
    Assert.true(verified, 'checks are on');
    try {
        write(order);
    }
    catch(error) {
        log(error);
    }
}
`,
		fixed: `// Dependencies - Nexus
import {
    Assert,
    rethrowAssertionError,
    verified,
} from '@nexus/source/errors/Assert';

// Dependencies - Local Components
import { log, write } from '../world/World';

export function save(order: string): void {
    Assert.true(verified, 'checks are on');
    try {
        write(order);
    }
    catch(error) {
        rethrowAssertionError(error);
        log(error);
    }
}
`,
		findings: 1,
	},
	{
		name: "a new import joins the Nexus group in module order",
		source: `// Dependencies - Nexus
import { AssertionError } from '@nexus/source/aaa/Errors';
import { Strings } from '@nexus/source/text/Strings';

// Dependencies - Local Components
import { log, write } from '../world/World';

export function save(order: string): void {
    try {
        write(order + Strings + String(AssertionError));
    }
    catch(error) {
        log(error);
    }
}
`,
		fixed: `// Dependencies - Nexus
import { AssertionError } from '@nexus/source/aaa/Errors';
import { rethrowAssertionError } from '@nexus/source/errors/Assert';
import { Strings } from '@nexus/source/text/Strings';

// Dependencies - Local Components
import { log, write } from '../world/World';

export function save(order: string): void {
    try {
        write(order + Strings + String(AssertionError));
    }
    catch(error) {
        rethrowAssertionError(error);
        log(error);
    }
}
`,
		findings: 1,
	},
	{
		name: "a new Nexus group goes under its header above the first group that renders below it",
		source: `// Dependencies - Node
import * as nodeFileSystem from 'node:fs';

// Dependencies - Local Components
import { log, write } from '../world/World';

export function save(order: string): void {
    try {
        write(order + String(nodeFileSystem));
    }
    catch(error) {
        log(error);
    }
}
`,
		fixed: `// Dependencies - Node
import * as nodeFileSystem from 'node:fs';

// Dependencies - Nexus
import { rethrowAssertionError } from '@nexus/source/errors/Assert';

// Dependencies - Local Components
import { log, write } from '../world/World';

export function save(order: string): void {
    try {
        write(order + String(nodeFileSystem));
    }
    catch(error) {
        rethrowAssertionError(error);
        log(error);
    }
}
`,
		findings: 1,
	},
	{
		name: "a file with no imports takes the import below the block comment that describes it",
		source: `/*
 * Orders, saved.
 */

export function save(order: string, write: (order: string) => void): void {
    try {
        write(order);
    }
    catch {}
}
`,
		fixed: `/*
 * Orders, saved.
 */

// Dependencies - Nexus
import { rethrowAssertionError } from '@nexus/source/errors/Assert';

export function save(order: string, write: (order: string) => void): void {
    try {
        write(order);
    }
    catch(error) {
        rethrowAssertionError(error);
    }
}
`,
		findings: 1,
	},
	{
		name: "a catch with no binding, where error is already a name the block reads, binds another",
		source: assertionRethrowWorldImport + `
export function save(order: string, error: string): void {
    try {
        write(order);
    }
    catch {
        log(error);
    }
}
`,
		fixed: assertionRethrowNexusSection + assertionRethrowWorldImport + `
export function save(order: string, error: string): void {
    try {
        write(order);
    }
    catch(caughtError) {
        rethrowAssertionError(caughtError);
        log(error);
    }
}
`,
		findings: 1,
	},
	{
		name: "a catch with no binding, where error is a name in scope the block never reads, binds another",
		source: assertionRethrowWorldImport + `
export function save(order: string, error: string): void {
    try {
        write(order + error);
    }
    catch {}
}
`,
		fixed: assertionRethrowNexusSection + assertionRethrowWorldImport + `
export function save(order: string, error: string): void {
    try {
        write(order + error);
    }
    catch(caughtError) {
        rethrowAssertionError(caughtError);
    }
}
`,
		findings: 1,
	},
	{
		name: "a catch with no binding, whose block reads an error declared nowhere, binds another",
		source: assertionRethrowWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch {
        log(error);
    }
}
`,
		fixed: assertionRethrowNexusSection + assertionRethrowWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(caughtError) {
        rethrowAssertionError(caughtError);
        log(error);
    }
}
`,
		findings: 1,
	},
	{
		name: "two catches in one file share one import",
		source: assertionRethrowWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        log(error);
    }
    try {
        cleanup();
    }
    catch {
        // Nothing to clean.
    }
}
`,
		fixed: assertionRethrowNexusSection + assertionRethrowWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        rethrowAssertionError(error);
        log(error);
    }
    try {
        cleanup();
    }
    catch(error) {
        rethrowAssertionError(error);
        // Nothing to clean.
    }
}
`,
		findings: 2,
	},
	{
		name: "a call the fix wrote whose import was crowded out gets the import alone",
		source: assertionRethrowWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        rethrowAssertionError(error);
        log(error);
    }
}
`,
		fixed: assertionRethrowNexusSection + assertionRethrowWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        rethrowAssertionError(error);
        log(error);
    }
}
`,
		findings: 1,
	},
}

func TestCorrectnessRequireAssertionRethrowFixes(test *testing.T) {
	test.Parallel()
	for _, testCase := range assertionRethrowFixCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runAssertionRethrow(test, assertionRethrowFiles(testCase.source, nil), assertionRethrowSubject)
			want := make([]string, testCase.findings)
			for index := range want {
				want[index] = "assertionNotRethrown"
			}
			rule_testing.ExpectFindings(test, result, want...)
			text := result.SourceFile.Text()
			for _, diagnostic := range result.Diagnostics {
				if reported := text[diagnostic.Range.Pos():diagnostic.Range.End()]; reported != "catch" {
					test.Fatalf("the finding covers %q, want the catch keyword", reported)
				}
			}
			rule_testing.ExpectFixedSource(test, result, rule_testing.FixtureText(testCase.fixed))
		})
	}
}

// The fix is run twice over every fix case, the second time over the program holding the text the first wrote, and
// the second must find nothing, so it proposes nothing. The text it wrote must also read clean to the two rules
// whose places it writes the import into.
func TestCorrectnessRequireAssertionRethrowFixIsIdempotent(test *testing.T) {
	test.Parallel()
	for _, testCase := range assertionRethrowFixCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			first := runAssertionRethrow(test, assertionRethrowFiles(testCase.source, nil), assertionRethrowSubject)
			once := applySortedNamedImportsFixes(test, first.SourceFile.Text(), first.Diagnostics)
			if once == first.SourceFile.Text() {
				test.Fatal("the first pass changed nothing, so there is no second pass to judge")
			}
			second := runAssertionRethrow(test, assertionRethrowFiles(once, nil), assertionRethrowSubject)
			rule_testing.ExpectClean(test, second)
			if twice := applySortedNamedImportsFixes(test, once, second.Diagnostics); twice != once {
				test.Fatalf("the second pass changed the text:\n  %q\nto\n  %q", once, twice)
			}
			rule_testing.ExpectClean(test, rule_testing.Run(test, ConsistencyRequireSortedNamedImports,
				assertionRethrowSubject, once))
			if strings.Contains(once, "// Dependencies - ") {
				rule_testing.ExpectClean(test, rule_testing.Run(test, structure.ConsistencyRequireOrganizedImports,
					assertionRethrowSubject, once))
			}
		})
	}
}

func TestCorrectnessRequireAssertionRethrowStaysSilent(test *testing.T) {
	test.Parallel()
	swallowing := assertionRethrowWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        log(error);
    }
}
`
	for _, testCase := range []struct {
		name    string
		files   map[string]string
		subject string
	}{
		{
			name: "a catch that opens with the helper",
			files: assertionRethrowFiles(`// Dependencies - Nexus
import { rethrowAssertionError } from '@nexus/source/errors/Assert';

// Dependencies - Local Components
import { log, write } from '../world/World';

export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        rethrowAssertionError(error);
        log(error);
    }
}
`, nil),
			subject: assertionRethrowSubject,
		},
		{
			name: "a short catch that opens with the helper",
			files: assertionRethrowFiles(`import { rethrowAssertionError } from '@nexus/source/errors/Assert';
try { JSON.parse('{'); } catch(error) { rethrowAssertionError(error); }
`, nil),
			subject: assertionRethrowSubject,
		},
		{
			name: "a catch that opens with the helper imported under another name",
			files: assertionRethrowFiles(`import {
    rethrowAssertionError as rethrowBrokenClaim,
} from '@nexus/source/errors/Assert';
import { log, write } from '../world/World';

export function save(order: string): void {
    try {
        write(order);
    }
    catch(failure) {
        rethrowBrokenClaim(failure);
        log(failure);
    }
}
`, nil),
			subject: assertionRethrowSubject,
		},
		{
			name: "a catch that opens with the helper through a namespace import",
			files: assertionRethrowFiles(`import * as Assertions from '@nexus/source/errors/Assert';
import { log, write } from '../world/World';

export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        Assertions.rethrowAssertionError(error);
        log(error);
    }
}
`, nil),
			subject: assertionRethrowSubject,
		},
		{
			name: "a catch that opens with the helper reached through a module that re-exports it",
			files: assertionRethrowFiles(`import { rethrowAssertionError } from '../errors/Errors';
import { log, write } from '../world/World';

export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        rethrowAssertionError(error);
        log(error);
    }
}
`, map[string]string{
				"source/errors/Errors.ts": "export { rethrowAssertionError } from '@nexus/source/errors/Assert';\n",
			}),
			subject: assertionRethrowSubject,
		},
		{
			name: "a project whose paths map the module through its longest matching pattern",
			files: map[string]string{
				"tsconfig.json": strings.Replace(assertionRethrowTsconfig,
					`"paths": { "@nexus/*": ["./libraries/nexus/*"] }`,
					`"paths": { "@nexus/source/errors/*": ["./libraries/nexus/source/errors/*"], "@nexus/*": ["./decoy/*"] }`,
					1),
				assertionRethrowAssertFile: assertionRethrowAssert,
				"decoy/source/errors/Assert.ts": "export function rethrowAssertionError(error: unknown): void {\n" +
					"    void error;\n}\n",
				"source/world/World.ts": assertionRethrowWorld,
				assertionRethrowSubject: `import { rethrowAssertionError } from '@nexus/source/errors/Assert';
import { log, write } from '../world/World';

export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        rethrowAssertionError(error);
        log(error);
    }
}
`,
			},
			subject: assertionRethrowSubject,
		},
		{
			name: "a catch that names AssertionError, as Assert.throws marks a failure it holds judged",
			files: assertionRethrowFiles(`import { AssertionError } from '@nexus/source/errors/Assert';
import { log, write } from '../world/World';

export function attempt(order: string): unknown {
    try {
        write(order);
        return undefined;
    }
    catch(thrown) {
        if(thrown instanceof AssertionError) {
            thrown.judged = true;
        }
        log(thrown);
        return thrown;
    }
}
`, nil),
			subject: assertionRethrowSubject,
		},
		{
			name: "a catch that names AssertionError imported under another name",
			files: assertionRethrowFiles(`import { AssertionError as BrokenClaim } from '@nexus/source/errors/Assert';
import { log, write } from '../world/World';

export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        log(error instanceof BrokenClaim ? 'a broken claim' : 'a failed write');
    }
}
`, nil),
			subject: assertionRethrowSubject,
		},
		{
			name: "a catch whose every path rethrows its binding",
			files: assertionRethrowFiles(assertionRethrowWorldImport+`
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        cleanup();
        throw error;
    }
}
`, nil),
			subject: assertionRethrowSubject,
		},
		{
			name: "a catch that rethrows its binding on both branches",
			files: assertionRethrowFiles(assertionRethrowWorldImport+`
export function save(order: string, strict: boolean): void {
    try {
        write(order);
    }
    catch(error) {
        if(strict) {
            log(error);
            throw error;
        }
        else {
            throw (error);
        }
    }
}
`, nil),
			subject: assertionRethrowSubject,
		},
		{
			name: "the helper's own module, calling the helper it declares",
			files: assertionRethrowFiles(swallowing, map[string]string{
				assertionRethrowAssertFile: assertionRethrowAssert + `
export function attempt(work: () => void): boolean {
    try {
        work();
        return true;
    }
    catch(error) {
        rethrowAssertionError(error);
        return false;
    }
}
`,
			}),
			subject: assertionRethrowAssertFile,
		},
		{
			name:    "a swallowing catch in a test",
			files:   assertionRethrowFiles(swallowing, map[string]string{"source/orders/Orders.test.ts": swallowing}),
			subject: "source/orders/Orders.test.ts",
		},
		{
			name: "a swallowing catch in a test's helper, under a tests folder",
			files: assertionRethrowFiles(swallowing, map[string]string{
				"source/orders/tests/Saving.ts": strings.ReplaceAll(swallowing,
					"'../world/World'", "'../../world/World'"),
			}),
			subject: "source/orders/tests/Saving.ts",
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAssertionRethrow(test, testCase.files, testCase.subject))
		})
	}
}

// Each of these reports, and none can be fixed safely, so each is reported with no fix.
func TestCorrectnessRequireAssertionRethrowReportsWithoutAFix(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name  string
		files map[string]string
	}{
		{
			name: "a local function named like the helper, which isn't nexus's",
			files: assertionRethrowFiles(assertionRethrowWorldImport+`
function rethrowAssertionError(error: unknown): void {
    log(error);
}

export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        rethrowAssertionError(error);
        log(error);
    }
}
`, nil),
		},
		{
			name: "a project whose paths don't reach nexus",
			files: map[string]string{
				"tsconfig.json": strings.Replace(assertionRethrowTsconfig,
					`"paths": { "@nexus/*": ["./libraries/nexus/*"] }`, `"paths": { "@project/*": ["./*"] }`, 1),
				"source/world/World.ts": assertionRethrowWorld,
				assertionRethrowSubject: assertionRethrowWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        log(error);
    }
}
`,
			},
		},
		{
			name: "a destructured binding, which has no name to pass",
			files: assertionRethrowFiles(assertionRethrowWorldImport+`
export function save(order: string): void {
    try {
        write(order);
    }
    catch({ message }) {
        log(message);
    }
}
`, nil),
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runAssertionRethrow(test, testCase.files, assertionRethrowSubject)
			rule_testing.ExpectFindings(test, result, "assertionNotRethrown")
			if len(result.Diagnostics[0].Fixes) != 0 {
				test.Fatalf("the finding offers %d fixes, want none", len(result.Diagnostics[0].Fixes))
			}
		})
	}
}

// Each of these reports, with the fix that puts the helper first: the helper is there, but not as the opening
// statement a reader can trust.
func TestCorrectnessRequireAssertionRethrowReportsAHelperOutOfPlace(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name   string
		source string
	}{
		{
			name: "the helper after another statement",
			source: `import { rethrowAssertionError } from '@nexus/source/errors/Assert';
import { log, write } from '../world/World';

export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        log(error);
        rethrowAssertionError(error);
    }
}
`,
		},
		{
			name: "the helper passed something other than the binding",
			source: `import { rethrowAssertionError } from '@nexus/source/errors/Assert';
import { log, write } from '../world/World';

export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        rethrowAssertionError(order);
        log(error);
    }
}
`,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runAssertionRethrow(test, assertionRethrowFiles(testCase.source, nil), assertionRethrowSubject)
			rule_testing.ExpectFindings(test, result, "assertionNotRethrown")
			fixed := strings.Replace(rule_testing.FixtureText(testCase.source), "    catch(error) {\n",
				"    catch(error) {\n        rethrowAssertionError(error);\n", 1)
			rule_testing.ExpectFixedSource(test, result, fixed)
		})
	}
}

// Each finding is counted under the kind of catch it is, so a census reads the kinds from the notes.
func TestCorrectnessRequireAssertionRethrowCountsEachKind(test *testing.T) {
	test.Parallel()
	result := runAssertionRethrow(test, assertionRethrowFiles(assertionRethrowWorldImport+`
export function save(order: string, strict: boolean): void {
    try {
        write(order);
    }
    catch(error) {
        log(error);
    }
    try {
        write(order);
    }
    catch(error) {
        throw new HttpError(error);
    }
    try {
        write(order);
    }
    catch(error) {
        if(strict) throw error;
    }
}
`, nil), assertionRethrowSubject)
	rule_testing.ExpectFindings(test, result, "assertionNotRethrown", "assertionNotRethrown", "assertionNotRethrown")
	for _, kind := range []string{assertionRethrowNeverThrows, assertionRethrowWraps, assertionRethrowThrowsOnSome} {
		if result.Notes[kind] != 1 {
			test.Errorf("the note %q counted %d, want 1 (all: %v)", kind, result.Notes[kind], result.Notes)
		}
	}
}

// A host that doesn't tell file names apart by case maps a module whose path is spelled in another case; one that
// does, doesn't.
func TestCorrectnessRequireAssertionRethrowReadsTheModuleFileByTheHostsCase(test *testing.T) {
	test.Parallel()
	modulePaths := []string{"/repository/Libraries/nexus/source/errors/Assert"}
	fileName := "/repository/libraries/nexus/source/errors/Assert.ts"
	insensitive := &assertionRethrowJudgment{modulePaths: modulePaths, caseSensitive: false}
	if !insensitive.isModuleFile(fileName) {
		test.Errorf("a case-insensitive host reads %s as another file than %s", fileName, modulePaths[0])
	}
	sensitive := &assertionRethrowJudgment{modulePaths: modulePaths, caseSensitive: true}
	if sensitive.isModuleFile(fileName) {
		test.Errorf("a case-sensitive host reads %s as the file %s", fileName, modulePaths[0])
	}
	if !sensitive.isModuleFile("/repository/Libraries/nexus/source/errors/Assert/index.ts") {
		test.Error("the index file of a mapped directory is not read as the module")
	}
}

// With no project root, nothing is judged, since a `tests` folder of the project cannot be told from one above it.
func TestCorrectnessRequireAssertionRethrowJudgesNothingWithoutARoot(test *testing.T) {
	test.Parallel()
	result := rule_testing.RunTypedFilesGivenFor(
		test,
		CorrectnessRequireAssertionRethrow,
		assertionRethrowFiles(assertionRethrowWorldImport+`
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        log(error);
    }
}
`, nil),
		assertionRethrowSubject,
		func(string) rule.Given[ProjectRootOptions] { return rule.Given[ProjectRootOptions]{} },
	)
	// Read by hand rather than through ExpectClean, which would offer the docs this swallowing catch as the
	// rule's clean example: a run with no options is the one the docs show.
	if len(result.Diagnostics) != 0 {
		test.Fatalf("with no root the rule reported %d findings, want none", len(result.Diagnostics))
	}
}

// A `tests` folder is read below the project root, so a project kept inside a folder of that name is still
// judged.
func TestCorrectnessRequireAssertionRethrowReadsTestsFoldersBelowTheRoot(test *testing.T) {
	test.Parallel()
	subject := "tests/app/source/orders/Orders.ts"
	files := map[string]string{
		"tsconfig.json":                   assertionRethrowTsconfig,
		assertionRethrowAssertFile:        assertionRethrowAssert,
		"tests/app/source/world/World.ts": assertionRethrowWorld,
		subject: assertionRethrowWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        log(error);
    }
}
`,
	}
	result := rule_testing.RunTypedFilesWithOptionsFor(
		test,
		CorrectnessRequireAssertionRethrow,
		files,
		subject,
		func(directory string) ProjectRootOptions {
			return ProjectRootOptions{ProjectRoot: testMaterialAtFixture(directory).ProjectRoot + "/tests/app"}
		},
	)
	rule_testing.ExpectFindings(test, result, "assertionNotRethrown")
}

// A catch that names an AssertionError that isn't the module's, or names the module's only where the catch's path
// may never run it, still reports, with the fix that opens it with the helper.
func TestCorrectnessRequireAssertionRethrowReportsANameThatIsNotTheModulesClass(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name   string
		source string
	}{
		{
			name: "a local class named AssertionError",
			source: `import { log, write } from '../world/World';

class AssertionError extends Error {}

export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        log(error instanceof AssertionError);
    }
}
`,
		},
		{
			name: "the module's class named only inside a nested function",
			source: `import { AssertionError } from '@nexus/source/errors/Assert';
import { log, write } from '../world/World';

export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        log(function() {
            return error instanceof AssertionError;
        });
    }
}
`,
		},
		{
			name: "the module's class named only as a type",
			source: `import type { AssertionError } from '@nexus/source/errors/Assert';
import { log, write } from '../world/World';

export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        const failure: AssertionError | undefined = undefined;
        log(failure ?? error);
    }
}
`,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runAssertionRethrow(test, assertionRethrowFiles(testCase.source, nil), assertionRethrowSubject)
			rule_testing.ExpectFindings(test, result, "assertionNotRethrown")
			if len(result.Diagnostics[0].Fixes) == 0 {
				test.Fatal("the finding offers no fix, want the one that opens the catch with the helper")
			}
		})
	}
}
