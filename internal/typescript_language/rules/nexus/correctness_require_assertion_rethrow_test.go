package nexus

import (
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/structure"
	"github.com/system-inc/cohere/internal/typescript_language/suppression"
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
export function collectAssertionFailures(): AssertionError[] {
    return [];
}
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
		name: "a call written without its import gets the import alone",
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

// assertionRethrowUnsuppressed is the rule's findings on the subject's text that no disable comment covers, as the
// fix phase keeps them: a covered finding is dropped with its fix.
func assertionRethrowUnsuppressed(test *testing.T, text string) []rule.Diagnostic {
	test.Helper()
	ran := runAssertionRethrow(test, assertionRethrowFiles(text, nil), assertionRethrowSubject)
	directives := suppression.Build(text)
	kept := []rule.Diagnostic{}
	for _, diagnostic := range ran.Diagnostics {
		if directives.Suppresses(CorrectnessRequireAssertionRethrow.Name, diagnostic.Range.Pos()) {
			continue
		}
		kept = append(kept, diagnostic)
	}
	return kept
}

// assertionRethrowFixRun is the subject's text after one `--fix` run, driven through the engine's fix pass as a run
// drives it: the rule is asked on the run's first pass only, since a run asks a rule that needs the type checker
// nothing on the passes after it (proposalsForText in the driver), the findings a disable comment covers are
// dropped with their fixes, and overlapping fixes are resolved by the engine's own policy.
func assertionRethrowFixRun(test *testing.T, source string) string {
	test.Helper()
	asked := false
	result, fixTextError := edit.FixText(
		assertionRethrowSubject,
		source,
		func(_ string, text string) ([]edit.Proposal, error) {
			if asked {
				return nil, nil
			}
			asked = true
			return edit.ProposalsFrom(assertionRethrowUnsuppressed(test, text)), nil
		},
		edit.DefaultMaxPasses,
	)
	if fixTextError != nil {
		test.Fatalf("the fix pass failed: %v", fixTextError)
	}
	if !result.Converged {
		test.Fatalf("the fix pass did not converge in %d passes", result.Passes)
	}
	return result.Text
}

// Every fixed catch carries the import, so which catch's fix lands never decides whether the file imports the
// helper. A file's first catch can be one whose fix never lands: a disable comment covers it, or it names
// AssertionError and needs none. Each case is one `--fix` run through the engine's fix pass, and the text it
// settles on must call the helper only where it resolves, read clean to the two import rules, and come out of a
// second run unchanged.
func TestCorrectnessRequireAssertionRethrowEveryFixCarriesTheImport(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name   string
		source string
		fixed  string
	}{
		{
			name: "a file that imports from the module, whose first catch is covered and second names the class",
			source: `import { Assert, AssertionError, collectAssertionFailures } from '@nexus/source/errors/Assert';
import { log, write } from '../world/World';

export function undoAll(orders: string[]): unknown {
    let firstError: unknown;
    for(const order of orders) {
        /* cohere-disable nexus/correctness-require-assertion-rethrow -- every undoing runs, and the first failure is handed on */
        try {
            write(order);
        }
        catch(error) {
            firstError ??= error;
        }
        /* cohere-enable nexus/correctness-require-assertion-rethrow */
    }
    return firstError;
}

export function judge(order: string): void {
    try {
        Assert.true(order !== '', 'an order is named');
    }
    catch(error) {
        if(error instanceof AssertionError) {
            log(collectAssertionFailures());
        }
        log(error);
    }
}

export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        log(error);
    }
}
`,
			fixed: `import { Assert, AssertionError, collectAssertionFailures, rethrowAssertionError } from '@nexus/source/errors/Assert';
import { log, write } from '../world/World';

export function undoAll(orders: string[]): unknown {
    let firstError: unknown;
    for(const order of orders) {
        /* cohere-disable nexus/correctness-require-assertion-rethrow -- every undoing runs, and the first failure is handed on */
        try {
            write(order);
        }
        catch(error) {
            firstError ??= error;
        }
        /* cohere-enable nexus/correctness-require-assertion-rethrow */
    }
    return firstError;
}

export function judge(order: string): void {
    try {
        Assert.true(order !== '', 'an order is named');
    }
    catch(error) {
        if(error instanceof AssertionError) {
            log(collectAssertionFailures());
        }
        log(error);
    }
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
`,
		},
		{
			name: "three catches in a file that imports nothing from nexus yet",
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
        log(error);
    }
    try {
        cleanup();
    }
    catch(error) {
        rethrowAssertionError(error);
        // Nothing to clean.
    }
    try {
        write(order);
    }
    catch(error) {
        rethrowAssertionError(error);
        throw new HttpError(error);
    }
}
`,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			fixed := assertionRethrowFixRun(test, testCase.source)
			if fixed != testCase.fixed {
				test.Fatalf("the run settled on:\n  %q\nwant:\n  %q", fixed, testCase.fixed)
			}
			// A call that resolved to nothing would not be the helper, so the rule would report its catch again.
			if left := assertionRethrowUnsuppressed(test, fixed); len(left) > 0 {
				test.Fatalf("the settled text still has %d findings, so a call it wrote does not resolve to the helper",
					len(left))
			}
			rule_testing.ExpectClean(test, rule_testing.Run(test, ConsistencyRequireSortedNamedImports,
				assertionRethrowSubject, fixed))
			if strings.Contains(fixed, "// Dependencies - ") {
				rule_testing.ExpectClean(test, rule_testing.Run(test, structure.ConsistencyRequireOrganizedImports,
					assertionRethrowSubject, fixed))
			}
			if again := assertionRethrowFixRun(test, fixed); again != fixed {
				test.Fatalf("a second run changed the text:\n  %q\nto\n  %q", fixed, again)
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

// assertionRethrowAssertBeforeTheHelper stands in for a nexus older than the helper: the module, with its error and
// its assertions, and no `rethrowAssertionError`.
const assertionRethrowAssertBeforeTheHelper = `
export class AssertionError extends Error {
    judged = false;
}
export const Assert = {
    true(condition: boolean, reason: string): void {
        if(!condition) throw new AssertionError(reason);
    },
};
`

// assertionRethrowSwallowing is a catch that logs its error and carries on, which reports wherever the rule judges.
const assertionRethrowSwallowing = assertionRethrowWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        log(error);
    }
}
`

// The rule judges a program whose `paths` map the module to a file that exports the helper, and declines every
// file of any other: with no nexus there is no AssertionError to swallow, and with no helper the fix would import a
// name that isn't there.
func TestCorrectnessRequireAssertionRethrowJudgesOnlyAProgramWithTheHelper(test *testing.T) {
	test.Parallel()
	withAssert := func(assert string) map[string]string {
		return assertionRethrowFiles(assertionRethrowSwallowing, map[string]string{assertionRethrowAssertFile: assert})
	}
	for _, testCase := range []struct {
		name     string
		files    map[string]string
		findings int
	}{
		{
			name:     "the house's program, whose nexus exports the helper",
			files:    assertionRethrowFiles(assertionRethrowSwallowing, nil),
			findings: 1,
		},
		{
			name: "a program whose paths don't map the module",
			files: map[string]string{
				"tsconfig.json": strings.Replace(assertionRethrowTsconfig,
					`"paths": { "@nexus/*": ["./libraries/nexus/*"] }`, `"paths": { "@project/*": ["./*"] }`, 1),
				"source/world/World.ts": assertionRethrowWorld,
				assertionRethrowSubject: assertionRethrowSwallowing,
			},
		},
		{
			name: "a program with no paths at all",
			files: map[string]string{
				"tsconfig.json": strings.Replace(assertionRethrowTsconfig,
					`"paths": { "@nexus/*": ["./libraries/nexus/*"] }`, `"noEmit": true`, 1),
				"source/world/World.ts": assertionRethrowWorld,
				assertionRethrowSubject: assertionRethrowSwallowing,
			},
		},
		{
			name: "a program whose paths map the module to no file",
			files: map[string]string{
				"tsconfig.json":         assertionRethrowTsconfig,
				"source/world/World.ts": assertionRethrowWorld,
				assertionRethrowSubject: assertionRethrowSwallowing,
			},
		},
		{
			name:  "a mapped module that predates the helper",
			files: withAssert(assertionRethrowAssertBeforeTheHelper),
		},
		{
			name: "a mapped module that exports the helper under another name only",
			files: withAssert(assertionRethrowAssertBeforeTheHelper + `
function rethrowAssertionError(error: unknown): void {
    if(error instanceof AssertionError) throw error;
}
export { rethrowAssertionError as rethrowBrokenClaim };
`),
		},
		{
			name: "a mapped module that exports another function under the helper's name",
			files: withAssert(assertionRethrowAssertBeforeTheHelper + `
function rethrowBrokenClaim(error: unknown): void {
    if(error instanceof AssertionError) throw error;
}
export { rethrowBrokenClaim as rethrowAssertionError };
`),
		},
		{
			name: "a mapped module that declares the helper and doesn't export it",
			files: withAssert(assertionRethrowAssertBeforeTheHelper + `
function rethrowAssertionError(error: unknown): void {
    if(error instanceof AssertionError) throw error;
}
void rethrowAssertionError;
`),
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runAssertionRethrow(test, testCase.files, assertionRethrowSubject)
			if testCase.findings == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "assertionNotRethrown")
		})
	}
}

// assertionRethrowFingerprintOf is the rule's program fingerprint over a fixture, read through a probe that runs the
// rule's own ProgramFingerprint with the view and options the walk hands it.
func assertionRethrowFingerprintOf(test *testing.T, files map[string]string) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := CorrectnessRequireAssertionRethrow
	probe.Run = func(ruleContext rule.Context, options rule.Given[ProjectRootOptions]) rule.Listeners {
		fingerprint = CorrectnessRequireAssertionRethrow.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFilesWithOptionsFor(test, probe, files, assertionRethrowSubject, testMaterialAtFixture)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// The module gaining the helper turns a file the rule declined into one it reports, with the file's own bytes
// unchanged, so the module is the cache's input: the fingerprint moves with it, and holds across an edit that
// can't change whether any file is judged.
func TestCorrectnessRequireAssertionRethrowFingerprintsTheModuleItReads(test *testing.T) {
	test.Parallel()
	before := assertionRethrowFiles(assertionRethrowSwallowing,
		map[string]string{assertionRethrowAssertFile: assertionRethrowAssertBeforeTheHelper})
	after := assertionRethrowFiles(assertionRethrowSwallowing, nil)

	rule_testing.ExpectClean(test, runAssertionRethrow(test, before, assertionRethrowSubject))
	rule_testing.ExpectFindings(test, runAssertionRethrow(test, after, assertionRethrowSubject), "assertionNotRethrown")

	original := assertionRethrowFingerprintOf(test, before)
	if assertionRethrowFingerprintOf(test, after) == original {
		test.Error("the module gaining the helper left the fingerprint unchanged, so a file's declined verdict " +
			"would replay")
	}
	edited := func(name string, contents string) map[string]string {
		files := assertionRethrowFiles(assertionRethrowSwallowing,
			map[string]string{assertionRethrowAssertFile: assertionRethrowAssertBeforeTheHelper})
		files[name] = contents
		return files
	}
	for name, files := range map[string]map[string]string{
		"an edit to the subject":                 edited(assertionRethrowSubject, assertionRethrowSwallowing+"\n"),
		"an edit to a module that isn't nexus's": edited("source/world/World.ts", assertionRethrowWorld+"\n"),
	} {
		if assertionRethrowFingerprintOf(test, files) != original {
			test.Errorf("%s moved the fingerprint, so the findings cache walks files whose verdict can't change", name)
		}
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
