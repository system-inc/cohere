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

// narrowCatchSubject is the file each case judges, a module of the product.
const narrowCatchSubject = "source/orders/Orders.ts"

// narrowCatchAssertFile is where the fixture's `paths` map `@nexus/source/errors/Assert`.
const narrowCatchAssertFile = "libraries/nexus/source/errors/Assert.ts"

// narrowCatchTsconfig is a project that reaches nexus by its alias, as every Structure project does.
const narrowCatchTsconfig = `{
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

// narrowCatchAssert stands in for nexus's Assert module: the error every assertion throws, the defect check, and
// one assertion besides, so a file can import something else from the module first.
const narrowCatchAssert = `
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

// narrowCatchWorld is what the product's code calls, declared in a module of its own so a case's file holds only
// the catch it is about: errors to narrow on, a type predicate and a plain boolean test, and calls that fail.
const narrowCatchWorld = `
export class HttpError extends Error {
    constructor(readonly cause: unknown) {
        super('request failed');
    }
}
export class NotFoundError extends Error {
    readonly code = 'ENOENT';
}
export function isNotFound(value: unknown): value is NotFoundError {
    return value instanceof NotFoundError;
}
export function isTransient(value: unknown): boolean {
    return value instanceof HttpError;
}
export function write(order: string): void {
    if(order === '') throw new Error('empty');
}
export function read(path: string): string {
    if(path === '') throw new NotFoundError('missing');
    return path;
}
export function log(value: unknown): void {
    void value;
}
export function cleanup(): void {}
`

// narrowCatchWorldImport is how a case's file reaches the world module, in its organized group.
const narrowCatchWorldImport = "// Dependencies - Local Components\n" +
	"import { cleanup, HttpError, isNotFound, isTransient, log, NotFoundError, read, write } from '../world/World';\n"

// narrowCatchNexusImport is how a case's file reaches the defect check, in its organized group.
const narrowCatchNexusImport = "// Dependencies - Nexus\n" +
	"import { rethrowAssertionError } from '@nexus/source/errors/Assert';\n\n"

// narrowCatchFiles is the fixture's program with source as the subject, and any other files a case adds.
func narrowCatchFiles(source string, others map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json":         narrowCatchTsconfig,
		narrowCatchAssertFile:   narrowCatchAssert,
		"source/world/World.ts": narrowCatchWorld,
		narrowCatchSubject:      source,
	}
	for name, contents := range others {
		files[name] = contents
	}
	return files
}

// runNarrowCatch runs the rule over the subject of a fixture, rooted where the fixture was written.
func runNarrowCatch(test *testing.T, files map[string]string, subject string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithOptionsFor(test, CorrectnessRequireNarrowCatch, files, subject,
		testMaterialAtFixture)
}

// Each of these takes a shape the rule allows, the narrowing first, then the rethrow, then the boundary, and
// last the files and the module the rule leaves alone.
func TestCorrectnessRequireNarrowCatchAllows(test *testing.T) {
	test.Parallel()
	swallowing := narrowCatchWorldImport + `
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
			name: "a narrowing test that handles one kind and rethrows the rest",
			files: narrowCatchFiles(narrowCatchWorldImport+`
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch(error) {
        if(error instanceof NotFoundError) {
            return undefined;
        }
        throw error;
    }
}
`, nil),
		},
		{
			name: "a narrowing test after other statements",
			files: narrowCatchFiles(narrowCatchWorldImport+`
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch(error) {
        cleanup();
        if(error instanceof NotFoundError) {
            return undefined;
        }
        throw error;
    }
}
`, nil),
		},
		{
			name: "a narrowing test before other statements",
			files: narrowCatchFiles(narrowCatchWorldImport+`
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch(error) {
        if(error instanceof NotFoundError) {
            return undefined;
        }
        cleanup();
        throw error;
    }
}
`, nil),
		},
		{
			name: "a negated narrowing test that rethrows first, then handles",
			files: narrowCatchFiles(narrowCatchWorldImport+`
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch(error) {
        if(!(error instanceof NotFoundError)) {
            throw error;
        }
        return undefined;
    }
}
`, nil),
		},
		{
			name: "a type predicate called with the binding",
			files: narrowCatchFiles(narrowCatchWorldImport+`
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch(error) {
        if(isNotFound(error)) {
            return undefined;
        }
        throw error;
    }
}
`, nil),
		},
		{
			name: "a property compared with a literal, after an in test",
			files: narrowCatchFiles(narrowCatchWorldImport+`
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch(error) {
        if(typeof error === 'object' && error !== null && 'code' in error && error.code === 'ENOENT') {
            return undefined;
        }
        throw error;
    }
}
`, nil),
		},
		{
			name: "a literal on the left of the comparison",
			files: narrowCatchFiles(narrowCatchWorldImport+`
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch(error: any) {
        if('ENOENT' == error.code) return undefined;
        throw error;
    }
}
`, nil),
		},
		{
			name: "an inequality that rethrows where it holds",
			files: narrowCatchFiles(narrowCatchWorldImport+`
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch(error: any) {
        if(error.kind !== 'Timeout') {
            throw error;
        }
        return undefined;
    }
}
`, nil),
		},
		{
			name: "a switch on a property, whose default rethrows",
			files: narrowCatchFiles(narrowCatchWorldImport+`
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch(error: any) {
        switch(error.code) {
            case 'ENOENT':
                return undefined;
            case 'EACCES':
                log(error);
                return '';
            default:
                throw error;
        }
    }
}
`, nil),
		},
		{
			name: "a switch case that falls through into the default that rethrows",
			files: narrowCatchFiles(narrowCatchWorldImport+`
export function load(path: string): string {
    try {
        return read(path);
    }
    catch(error: any) {
        switch(error.code) {
            case 'ENOENT':
                cleanup();
            default:
                throw error;
        }
    }
}
`, nil),
		},
		{
			name: "a boolean test of the binding",
			files: narrowCatchFiles(narrowCatchWorldImport+`
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch(error) {
        if(!isTransient(error)) throw error;
        return undefined;
    }
}
`, nil),
		},
		{
			name: "a property read through a cast, compared with a literal",
			files: narrowCatchFiles(narrowCatchWorldImport+`
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch(error) {
        if((error as { code?: string }).code !== 'EEXIST') throw error;
        return undefined;
    }
}
`, nil),
		},
		{
			name: "a test named in a constant and read at the branch",
			files: narrowCatchFiles(narrowCatchWorldImport+`
export function load(path: string, attempt: number): string | undefined {
    try {
        return read(path);
    }
    catch(error) {
        const isGone = error instanceof Error && error.message === 'gone';
        if(!isGone || attempt > 3) throw error;
        return undefined;
    }
}
`, nil),
		},
		{
			name: "a catch that rethrows on every path",
			files: narrowCatchFiles(narrowCatchWorldImport+`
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
		},
		{
			name: "a catch that rethrows on both branches",
			files: narrowCatchFiles(narrowCatchWorldImport+`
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
		},
		{
			name: "a boundary that opens with the defect check and logs",
			files: narrowCatchFiles(narrowCatchNexusImport+narrowCatchWorldImport+`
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
			name: "a boundary that wraps the error as a cause",
			files: narrowCatchFiles(narrowCatchNexusImport+narrowCatchWorldImport+`
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        rethrowAssertionError(error);
        throw new Error('the order was not saved', { cause: error });
    }
}
`, nil),
		},
		{
			name: "a nexus wrapper that turns a throw into an outcome",
			files: narrowCatchFiles(narrowCatchNexusImport+narrowCatchWorldImport+`
export function attempt(order: string): { outcome: 'Success' } | { outcome: 'Failure'; error: unknown } {
    try {
        write(order);
        return { outcome: 'Success' };
    }
    catch(error) {
        rethrowAssertionError(error);
        return { outcome: 'Failure', error };
    }
}
`, nil),
		},
		{
			name: "a boundary that interpolates the error",
			files: narrowCatchFiles(narrowCatchNexusImport+narrowCatchWorldImport+`
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        rethrowAssertionError(error);
        log(`+"`the order was not saved: ${String(error)}`"+`);
    }
}
`, nil),
		},
		{
			name: "a boundary in a loop that keeps the first error",
			files: narrowCatchFiles(narrowCatchNexusImport+narrowCatchWorldImport+`
export function saveAll(orders: string[]): unknown {
    let firstError: unknown;
    for(const order of orders) {
        try {
            write(order);
        }
        catch(error) {
            rethrowAssertionError(error);
            firstError ??= error;
        }
    }
    return firstError;
}
`, nil),
		},
		{
			name: "a boundary that hands the error to a function that throws it later",
			files: narrowCatchFiles(narrowCatchNexusImport+narrowCatchWorldImport+`
export function prepare(order: string): () => void {
    try {
        write(order);
        return cleanup;
    }
    catch(error) {
        rethrowAssertionError(error);
        return function() {
            throw error;
        };
    }
}
`, nil),
		},
		{
			name: "a boundary that opens with the check imported under another name",
			files: narrowCatchFiles(`import {
    rethrowAssertionError as rethrowDefect,
} from '@nexus/source/errors/Assert';
import { log, write } from '../world/World';

export function save(order: string): void {
    try {
        write(order);
    }
    catch(failure) {
        rethrowDefect(failure);
        log(failure);
    }
}
`, nil),
		},
		{
			name: "a boundary that opens with the check through a namespace import",
			files: narrowCatchFiles(`import * as Assertions from '@nexus/source/errors/Assert';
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
		},
		{
			name: "a boundary that opens with the check reached through a module that re-exports it",
			files: narrowCatchFiles(`import { rethrowAssertionError } from '../errors/Errors';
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
		},
		{
			name: "a project whose paths map the module through its longest matching pattern",
			files: map[string]string{
				"tsconfig.json": strings.Replace(narrowCatchTsconfig,
					`"paths": { "@nexus/*": ["./libraries/nexus/*"] }`,
					`"paths": { "@nexus/source/errors/*": ["./libraries/nexus/source/errors/*"], "@nexus/*": ["./decoy/*"] }`,
					1),
				narrowCatchAssertFile: narrowCatchAssert,
				"decoy/source/errors/Assert.ts": "export function rethrowAssertionError(error: unknown): void {\n" +
					"    void error;\n}\n",
				"source/world/World.ts": narrowCatchWorld,
				narrowCatchSubject: `import { rethrowAssertionError } from '@nexus/source/errors/Assert';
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
		},
		{
			name: "a catch inside a catch, each narrowing on what it handles",
			files: narrowCatchFiles(narrowCatchWorldImport+`
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch(error) {
        try {
            cleanup();
        }
        catch(cleanupError) {
            if(!(cleanupError instanceof HttpError)) {
                throw cleanupError;
            }
        }
        if(error instanceof NotFoundError) {
            return undefined;
        }
        throw error;
    }
}
`, nil),
		},
		{
			name: "a narrowing branch that holds a try of its own",
			files: narrowCatchFiles(narrowCatchWorldImport+`
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch(error) {
        if(error instanceof NotFoundError) {
            try {
                return read(path + '.default');
            }
            catch(fallbackError) {
                if(isNotFound(fallbackError)) {
                    return undefined;
                }
                throw fallbackError;
            }
        }
        throw error;
    }
}
`, nil),
		},
		{
			name: "the defect check's own module, calling the check it declares",
			files: narrowCatchFiles(swallowing, map[string]string{
				narrowCatchAssertFile: narrowCatchAssert + `
export function attempt(work: () => void): unknown {
    try {
        work();
        return undefined;
    }
    catch(error) {
        rethrowAssertionError(error);
        return error;
    }
}
`,
			}),
			subject: narrowCatchAssertFile,
		},
		{
			name:    "a swallowing catch in a test",
			files:   narrowCatchFiles(swallowing, map[string]string{"source/orders/Orders.test.ts": swallowing}),
			subject: "source/orders/Orders.test.ts",
		},
		{
			name: "a swallowing catch in a test's helper, under a tests folder",
			files: narrowCatchFiles(swallowing, map[string]string{
				"source/orders/tests/Saving.ts": strings.ReplaceAll(swallowing,
					"'../world/World'", "'../../world/World'"),
			}),
			subject: "source/orders/tests/Saving.ts",
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			subject := testCase.subject
			if subject == "" {
				subject = narrowCatchSubject
			}
			rule_testing.ExpectClean(test, runNarrowCatch(test, testCase.files, subject))
		})
	}
}

// Each of these reports on its `catch` keyword, counted under the kind it is, with the fix only where opening the
// block with the defect check makes it pass.
func TestCorrectnessRequireNarrowCatchRefuses(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name    string
		source  string
		kind    string
		fixable bool
	}{
		{
			name: "a catch with no binding",
			source: narrowCatchWorldImport + `
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch {
        return undefined;
    }
}
`,
			kind: narrowCatchNoBinding,
		},
		{
			name: "a destructured binding, which has no error to rethrow",
			source: narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch({ message }) {
        log(message);
    }
}
`,
			kind: narrowCatchNoBinding,
		},
		{
			name: "an empty block",
			source: narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {}
}
`,
			kind: narrowCatchEmpty,
		},
		{
			name: "a blanket fallback",
			source: narrowCatchWorldImport + `
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch(error) {
        return undefined;
    }
}
`,
			kind: narrowCatchFallback,
		},
		{
			name: "an if on something other than the binding narrows nothing",
			source: narrowCatchWorldImport + `
export function load(path: string, strict: boolean): string | undefined {
    try {
        return read(path);
    }
    catch(error) {
        if(strict) {
            return undefined;
        }
        throw error;
    }
}
`,
			kind: narrowCatchFallback,
		},
		{
			name: "a property compared with something other than a literal narrows nothing",
			source: narrowCatchWorldImport + `
export function load(path: string, expected: string): string | undefined {
    try {
        return read(path);
    }
    catch(error: any) {
        if(error.code === expected) return undefined;
        throw error;
    }
}
`,
			kind: narrowCatchFallback,
		},
		{
			name: "a log and drop with no defect check",
			source: narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        log(error);
    }
}
`,
			kind:    narrowCatchDrops,
			fixable: true,
		},
		{
			name: "a defect check whose block never hands the binding on",
			source: narrowCatchNexusImport + narrowCatchWorldImport + `
export function count(order: string): number {
    try {
        write(order);
        return 1;
    }
    catch(error) {
        rethrowAssertionError(error);
        return 0;
    }
}
`,
			kind: narrowCatchUnreported,
		},
		{
			name: "a defect check followed only by void",
			source: narrowCatchNexusImport + narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        rethrowAssertionError(error);
        void error;
    }
}
`,
			kind: narrowCatchUnreported,
		},
		{
			name: "a defect check followed only by a narrowing test",
			source: narrowCatchNexusImport + narrowCatchWorldImport + `
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch(error) {
        rethrowAssertionError(error);
        if(error instanceof NotFoundError) return undefined;
        return '';
    }
}
`,
			kind: narrowCatchUnreported,
		},
		{
			name: "a narrowing that handles one kind and lets the rest fall out the bottom",
			source: narrowCatchWorldImport + `
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch(error) {
        if(error instanceof NotFoundError) return undefined;
    }
    return '';
}
`,
			kind: narrowCatchNarrowsSome,
		},
		{
			name: "a narrowing test or'd with another, which leads past it",
			source: narrowCatchWorldImport + `
export function load(path: string, lenient: boolean): string | undefined {
    try {
        return read(path);
    }
    catch(error) {
        if(error instanceof NotFoundError || lenient) return undefined;
        throw error;
    }
}
`,
			kind: narrowCatchNarrowsSome,
		},
		{
			name: "a switch on a property with no default, so the rest falls out",
			source: narrowCatchWorldImport + `
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch(error: any) {
        switch(error.code) {
            case 'ENOENT':
                return undefined;
        }
    }
    return '';
}
`,
			kind: narrowCatchNarrowsSome,
		},
		{
			name: "a wrap with no defect check",
			source: narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        throw new HttpError(error);
    }
}
`,
			kind:    narrowCatchWraps,
			fixable: true,
		},
		{
			name: "a narrowing branch that wraps",
			source: narrowCatchWorldImport + `
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch(error) {
        if(error instanceof NotFoundError) return undefined;
        throw new HttpError(error);
    }
}
`,
			kind:    narrowCatchWraps,
			fixable: true,
		},
		{
			name: "a test held in a let, which may hold something else by the branch",
			source: narrowCatchWorldImport + `
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch(error) {
        let isMissing = isNotFound(error);
        if(!isMissing) throw error;
        return undefined;
    }
}
`,
			kind:    narrowCatchDrops,
			fixable: true,
		},
		{
			name: "a defect check whose only later use is a test inside a callback",
			source: narrowCatchNexusImport + narrowCatchWorldImport + `
export function save(order: string): () => boolean {
    try {
        write(order);
    }
    catch(error) {
        rethrowAssertionError(error);
        return () => error instanceof HttpError;
    }
    return () => false;
}
`,
			kind: narrowCatchUnreported,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runNarrowCatch(test, narrowCatchFiles(testCase.source, nil), narrowCatchSubject)
			rule_testing.ExpectFindings(test, result, "catchTakesAll")
			reported := result.SourceFile.Text()[result.Diagnostics[0].Range.Pos():result.Diagnostics[0].Range.End()]
			if reported != "catch" {
				test.Fatalf("the finding covers %q, want the catch keyword", reported)
			}
			if result.Notes[testCase.kind] != 1 {
				test.Errorf("the note %q counted %d, want 1 (all: %v)", testCase.kind, result.Notes[testCase.kind],
					result.Notes)
			}
			if fixes := len(result.Diagnostics[0].Fixes); testCase.fixable != (fixes > 0) {
				test.Errorf("the finding offers %d fixes, want a fix %v", fixes, testCase.fixable)
			}
			if testCase.fixable != (result.Notes[narrowCatchFixed] == 1) {
				test.Errorf("the note %q counted %d, want a fix %v", narrowCatchFixed, result.Notes[narrowCatchFixed],
					testCase.fixable)
			}
		})
	}
}

// Nested catches are each judged on their own block: the inner one here swallows, and the outer one, which narrows
// around it, doesn't, in both orders.
func TestCorrectnessRequireNarrowCatchJudgesNestedCatchesApart(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name   string
		source string
	}{
		{
			name: "a swallowing catch inside a narrowing one",
			source: narrowCatchWorldImport + `
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch(error) {
        try {
            cleanup();
        }
        catch(cleanupError) {
            log(cleanupError);
        }
        if(error instanceof NotFoundError) return undefined;
        throw error;
    }
}
`,
		},
		{
			name: "a swallowing catch inside a narrowing branch",
			source: narrowCatchWorldImport + `
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch(error) {
        if(error instanceof NotFoundError) {
            try {
                return read(path + '.default');
            }
            catch(fallbackError) {
                return undefined;
            }
        }
        throw error;
    }
}
`,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runNarrowCatch(test, narrowCatchFiles(testCase.source, nil), narrowCatchSubject)
			rule_testing.ExpectFindings(test, result, "catchTakesAll")
			text := result.SourceFile.Text()
			catchAt := result.Diagnostics[0].Range.Pos()
			if !strings.HasPrefix(text[catchAt:], "catch(cleanupError)") &&
				!strings.HasPrefix(text[catchAt:], "catch(fallbackError)") {
				test.Fatalf("the finding is on %q, want the inner catch", text[catchAt:catchAt+20])
			}
		})
	}
}

// narrowCatchFixCase is a catch that reports, and the file its fix writes.
type narrowCatchFixCase struct {
	name   string
	source string
	fixed  string
}

var narrowCatchFixCases = []narrowCatchFixCase{
	{
		name: "a catch that logs its error and carries on, in a file that imports nothing from nexus",
		source: narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        log(error);
    }
}
`,
		fixed: narrowCatchNexusImport + narrowCatchWorldImport + `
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
		name: "a binding named e, on one line with the code it runs",
		source: narrowCatchWorldImport + `
export function save(order: string): void {
    try { write(order); } catch(e) { log(e); }
}
`,
		fixed: narrowCatchNexusImport + narrowCatchWorldImport + `
export function save(order: string): void {
    try { write(order); } catch(e) {
        rethrowAssertionError(e);
        log(e); }
}
`,
	},
	{
		name: "a catch that wraps its error in another",
		source: narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        throw new HttpError(error);
    }
}
`,
		fixed: narrowCatchNexusImport + narrowCatchWorldImport + `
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
	},
	{
		name: "a catch that rethrows its error on one branch and logs on the other",
		source: narrowCatchWorldImport + `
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
		fixed: narrowCatchNexusImport + narrowCatchWorldImport + `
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
	},
	{
		name: "a file that already imports something else from the module takes the check into that import",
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
    catch(error) {
        write(String(error));
    }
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
        write(String(error));
    }
}
`,
	},
	{
		name: "a call written without its import gets the import alone",
		source: narrowCatchWorldImport + `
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
		fixed: narrowCatchNexusImport + narrowCatchWorldImport + `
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
		name: "the check after another statement is put first",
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
		fixed: `import { rethrowAssertionError } from '@nexus/source/errors/Assert';
import { log, write } from '../world/World';

export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        rethrowAssertionError(error);
        log(error);
        rethrowAssertionError(error);
    }
}
`,
	},
}

func TestCorrectnessRequireNarrowCatchFixes(test *testing.T) {
	test.Parallel()
	for _, testCase := range narrowCatchFixCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runNarrowCatch(test, narrowCatchFiles(testCase.source, nil), narrowCatchSubject)
			rule_testing.ExpectFindings(test, result, "catchTakesAll")
			rule_testing.ExpectFixedSource(test, result, rule_testing.FixtureText(testCase.fixed))
		})
	}
}

// The fix is run twice over every fix case, the second time over the program holding the text the first wrote, and
// the second must find nothing, so the one edit settled the catch. The text it wrote must also read clean to the
// two rules whose places it writes the import into.
func TestCorrectnessRequireNarrowCatchFixIsIdempotent(test *testing.T) {
	test.Parallel()
	for _, testCase := range narrowCatchFixCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			first := runNarrowCatch(test, narrowCatchFiles(testCase.source, nil), narrowCatchSubject)
			once := applySortedNamedImportsFixes(test, first.SourceFile.Text(), first.Diagnostics)
			if once == first.SourceFile.Text() {
				test.Fatal("the first pass changed nothing, so there is no second pass to judge")
			}
			second := runNarrowCatch(test, narrowCatchFiles(once, nil), narrowCatchSubject)
			rule_testing.ExpectClean(test, second)
			rule_testing.ExpectClean(test, rule_testing.Run(test, ConsistencyRequireSortedNamedImports,
				narrowCatchSubject, once))
			if strings.Contains(once, "// Dependencies - ") {
				rule_testing.ExpectClean(test, rule_testing.Run(test, structure.ConsistencyRequireOrganizedImports,
					narrowCatchSubject, once))
			}
		})
	}
}

// narrowCatchUnsuppressed is the rule's findings on the subject's text that no disable comment covers, as the fix
// phase keeps them: a covered finding is dropped with its fix.
func narrowCatchUnsuppressed(test *testing.T, text string) []rule.Diagnostic {
	test.Helper()
	ran := runNarrowCatch(test, narrowCatchFiles(text, nil), narrowCatchSubject)
	directives := suppression.Build(text)
	kept := []rule.Diagnostic{}
	for _, diagnostic := range ran.Diagnostics {
		if directives.Suppresses(CorrectnessRequireNarrowCatch.Name, diagnostic.Range.Pos()) {
			continue
		}
		kept = append(kept, diagnostic)
	}
	return kept
}

// narrowCatchFixRun is the subject's text after one `--fix` run, driven through the engine's fix pass as a run
// drives it: the rule is asked on the run's first pass only, since a run asks a rule that needs the type checker
// nothing on the passes after it (proposalsForText in the driver), the findings a disable comment covers are
// dropped with their fixes, and overlapping fixes are resolved by the engine's own policy.
func narrowCatchFixRun(test *testing.T, source string) string {
	test.Helper()
	asked := false
	result, fixTextError := edit.FixText(
		narrowCatchSubject,
		source,
		func(_ string, text string) ([]edit.Proposal, error) {
			if asked {
				return nil, nil
			}
			asked = true
			return edit.ProposalsFrom(narrowCatchUnsuppressed(test, text)), nil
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
// check. A file's first catch can be one whose fix never lands: a disable comment covers it, or it narrows and
// needs none. Each case is one `--fix` run through the engine's fix pass, and the text it settles on must call the
// check only where it resolves, read clean to the two import rules, and come out of a second run unchanged.
func TestCorrectnessRequireNarrowCatchEveryFixCarriesTheImport(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name   string
		source string
		fixed  string
	}{
		{
			name: "a file that imports from the module, whose first catch is covered and second narrows",
			source: `import { Assert, AssertionError } from '@nexus/source/errors/Assert';
import { log, write } from '../world/World';

export function undoAll(orders: string[]): unknown {
    let firstError: unknown;
    for(const order of orders) {
        /* cohere-disable nexus/correctness-require-narrow-catch -- every undoing runs, and the first failure is handed on */
        try {
            write(order);
        }
        catch(error) {
            firstError ??= error;
        }
        /* cohere-enable nexus/correctness-require-narrow-catch */
    }
    return firstError;
}

export function judge(order: string): void {
    try {
        Assert.true(order !== '', 'an order is named');
    }
    catch(error) {
        if(error instanceof AssertionError) {
            log(error.message);
            return;
        }
        throw error;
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
			fixed: `import { Assert, AssertionError, rethrowAssertionError } from '@nexus/source/errors/Assert';
import { log, write } from '../world/World';

export function undoAll(orders: string[]): unknown {
    let firstError: unknown;
    for(const order of orders) {
        /* cohere-disable nexus/correctness-require-narrow-catch -- every undoing runs, and the first failure is handed on */
        try {
            write(order);
        }
        catch(error) {
            firstError ??= error;
        }
        /* cohere-enable nexus/correctness-require-narrow-catch */
    }
    return firstError;
}

export function judge(order: string): void {
    try {
        Assert.true(order !== '', 'an order is named');
    }
    catch(error) {
        if(error instanceof AssertionError) {
            log(error.message);
            return;
        }
        throw error;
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
			source: narrowCatchWorldImport + `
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
    catch(error) {
        // Nothing to clean, so the failure is only told.
        log(error);
    }
    try {
        write(order);
    }
    catch(error) {
        throw new HttpError(error);
    }
}
`,
			fixed: narrowCatchNexusImport + narrowCatchWorldImport + `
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
        // Nothing to clean, so the failure is only told.
        log(error);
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
			fixed := narrowCatchFixRun(test, testCase.source)
			if fixed != testCase.fixed {
				test.Fatalf("the run settled on:\n  %q\nwant:\n  %q", fixed, testCase.fixed)
			}
			// A call that resolved to nothing would not be the check, so the rule would report its catch again.
			if left := narrowCatchUnsuppressed(test, fixed); len(left) > 0 {
				test.Fatalf("the settled text still has %d findings, so a call it wrote does not resolve to the check",
					len(left))
			}
			rule_testing.ExpectClean(test, rule_testing.Run(test, ConsistencyRequireSortedNamedImports,
				narrowCatchSubject, fixed))
			if strings.Contains(fixed, "// Dependencies - ") {
				rule_testing.ExpectClean(test, rule_testing.Run(test, structure.ConsistencyRequireOrganizedImports,
					narrowCatchSubject, fixed))
			}
			if again := narrowCatchFixRun(test, fixed); again != fixed {
				test.Fatalf("a second run changed the text:\n  %q\nto\n  %q", fixed, again)
			}
		})
	}
}

// narrowCatchAssertBeforeTheCheck stands in for a nexus older than the defect check: the module, with its error and
// its assertions, and no `rethrowAssertionError`.
const narrowCatchAssertBeforeTheCheck = `
export class AssertionError extends Error {
    judged = false;
}
export const Assert = {
    true(condition: boolean, reason: string): void {
        if(!condition) throw new AssertionError(reason);
    },
};
`

// narrowCatchSwallowing is a catch that logs its error and carries on, which reports wherever the rule judges.
const narrowCatchSwallowing = narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        log(error);
    }
}
`

// The rule judges a program whose `paths` map the module to a file that exports the defect check, and declines
// every file of any other: with no check the boundary shape names a call the program can't make, and the fix would
// import a name that isn't there.
func TestCorrectnessRequireNarrowCatchJudgesOnlyAProgramWithTheDefectCheck(test *testing.T) {
	test.Parallel()
	withAssert := func(assert string) map[string]string {
		return narrowCatchFiles(narrowCatchSwallowing, map[string]string{narrowCatchAssertFile: assert})
	}
	for _, testCase := range []struct {
		name     string
		files    map[string]string
		findings int
	}{
		{
			name:     "the house's program, whose nexus exports the check",
			files:    narrowCatchFiles(narrowCatchSwallowing, nil),
			findings: 1,
		},
		{
			name: "a program whose paths don't map the module",
			files: map[string]string{
				"tsconfig.json": strings.Replace(narrowCatchTsconfig,
					`"paths": { "@nexus/*": ["./libraries/nexus/*"] }`, `"paths": { "@project/*": ["./*"] }`, 1),
				"source/world/World.ts": narrowCatchWorld,
				narrowCatchSubject:      narrowCatchSwallowing,
			},
		},
		{
			name: "a program with no paths at all",
			files: map[string]string{
				"tsconfig.json": strings.Replace(narrowCatchTsconfig,
					`"paths": { "@nexus/*": ["./libraries/nexus/*"] }`, `"noEmit": true`, 1),
				"source/world/World.ts": narrowCatchWorld,
				narrowCatchSubject:      narrowCatchSwallowing,
			},
		},
		{
			name: "a program whose paths map the module to no file",
			files: map[string]string{
				"tsconfig.json":         narrowCatchTsconfig,
				"source/world/World.ts": narrowCatchWorld,
				narrowCatchSubject:      narrowCatchSwallowing,
			},
		},
		{
			name:  "a mapped module that predates the check",
			files: withAssert(narrowCatchAssertBeforeTheCheck),
		},
		{
			name: "a mapped module that exports the check under another name only",
			files: withAssert(narrowCatchAssertBeforeTheCheck + `
function rethrowAssertionError(error: unknown): void {
    if(error instanceof AssertionError) throw error;
}
export { rethrowAssertionError as rethrowDefect };
`),
		},
		{
			name: "a mapped module that exports another function under the check's name",
			files: withAssert(narrowCatchAssertBeforeTheCheck + `
function rethrowDefect(error: unknown): void {
    if(error instanceof AssertionError) throw error;
}
export { rethrowDefect as rethrowAssertionError };
`),
		},
		{
			name: "a mapped module that declares the check and doesn't export it",
			files: withAssert(narrowCatchAssertBeforeTheCheck + `
function rethrowAssertionError(error: unknown): void {
    if(error instanceof AssertionError) throw error;
}
void rethrowAssertionError;
`),
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runNarrowCatch(test, testCase.files, narrowCatchSubject)
			if testCase.findings == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "catchTakesAll")
		})
	}
}

// narrowCatchFingerprintOf is the rule's program fingerprint over a fixture, read through a probe that runs the
// rule's own ProgramFingerprint with the view and options the walk hands it.
func narrowCatchFingerprintOf(test *testing.T, files map[string]string) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := CorrectnessRequireNarrowCatch
	probe.Run = func(ruleContext rule.Context, options rule.Given[ProjectRootOptions]) rule.Listeners {
		fingerprint = CorrectnessRequireNarrowCatch.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFilesWithOptionsFor(test, probe, files, narrowCatchSubject, testMaterialAtFixture)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// The module gaining the defect check turns a file the rule declined into one it reports, with the file's own
// bytes unchanged, so the module is the cache's input: the fingerprint moves with it, and holds across an edit that
// can't change whether any file is judged.
func TestCorrectnessRequireNarrowCatchFingerprintsTheModuleItReads(test *testing.T) {
	test.Parallel()
	before := narrowCatchFiles(narrowCatchSwallowing,
		map[string]string{narrowCatchAssertFile: narrowCatchAssertBeforeTheCheck})
	after := narrowCatchFiles(narrowCatchSwallowing, nil)

	rule_testing.ExpectClean(test, runNarrowCatch(test, before, narrowCatchSubject))
	rule_testing.ExpectFindings(test, runNarrowCatch(test, after, narrowCatchSubject), "catchTakesAll")

	original := narrowCatchFingerprintOf(test, before)
	if narrowCatchFingerprintOf(test, after) == original {
		test.Error("the module gaining the check left the fingerprint unchanged, so a file's declined verdict " +
			"would replay")
	}
	edited := func(name string, contents string) map[string]string {
		files := narrowCatchFiles(narrowCatchSwallowing,
			map[string]string{narrowCatchAssertFile: narrowCatchAssertBeforeTheCheck})
		files[name] = contents
		return files
	}
	for name, files := range map[string]map[string]string{
		"an edit to the subject":                 edited(narrowCatchSubject, narrowCatchSwallowing+"\n"),
		"an edit to a module that isn't nexus's": edited("source/world/World.ts", narrowCatchWorld+"\n"),
	} {
		if narrowCatchFingerprintOf(test, files) != original {
			test.Errorf("%s moved the fingerprint, so the findings cache walks files whose verdict can't change", name)
		}
	}
}

// A local function named like the defect check is not nexus's, so the catch that opens with it reports, and its
// fix is declined: an import of the check's name would collide with the local one.
func TestCorrectnessRequireNarrowCatchReportsALocalCheckWithoutAFix(test *testing.T) {
	test.Parallel()
	result := runNarrowCatch(test, narrowCatchFiles(narrowCatchWorldImport+`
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
`, nil), narrowCatchSubject)
	rule_testing.ExpectFindings(test, result, "catchTakesAll")
	if len(result.Diagnostics[0].Fixes) != 0 {
		test.Fatalf("the finding offers %d fixes, want none", len(result.Diagnostics[0].Fixes))
	}
}

// Each finding is counted under the kind of catch it is, so a census reads the kinds from the notes.
func TestCorrectnessRequireNarrowCatchCountsEachKind(test *testing.T) {
	test.Parallel()
	result := runNarrowCatch(test, narrowCatchFiles(narrowCatchNexusImport+narrowCatchWorldImport+`
export function save(order: string): unknown {
    try {
        write(order);
    }
    catch {
        log(order);
    }
    try {
        write(order);
    }
    catch(error) {}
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
        rethrowAssertionError(error);
        cleanup();
    }
    try {
        write(order);
    }
    catch(error) {
        if(error instanceof NotFoundError) return undefined;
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
        return undefined;
    }
    return order;
}
`, nil), narrowCatchSubject)
	kinds := []string{
		narrowCatchNoBinding,
		narrowCatchEmpty,
		narrowCatchDrops,
		narrowCatchUnreported,
		narrowCatchNarrowsSome,
		narrowCatchWraps,
		narrowCatchFallback,
	}
	want := make([]string, len(kinds))
	for index := range want {
		want[index] = "catchTakesAll"
	}
	rule_testing.ExpectFindings(test, result, want...)
	for _, kind := range kinds {
		if result.Notes[kind] != 1 {
			test.Errorf("the note %q counted %d, want 1 (all: %v)", kind, result.Notes[kind], result.Notes)
		}
	}
	if result.Notes[narrowCatchFixed] != 2 {
		test.Errorf("the note %q counted %d, want 2 (all: %v)", narrowCatchFixed, result.Notes[narrowCatchFixed],
			result.Notes)
	}
}

// A host that doesn't tell file names apart by case maps a module whose path is spelled in another case; one that
// does, doesn't.
func TestCorrectnessRequireNarrowCatchReadsTheModuleFileByTheHostsCase(test *testing.T) {
	test.Parallel()
	modulePaths := []string{"/repository/Libraries/nexus/source/errors/Assert"}
	fileName := "/repository/libraries/nexus/source/errors/Assert.ts"
	insensitive := &narrowCatchJudgment{modulePaths: modulePaths, caseSensitive: false}
	if !insensitive.isModuleFile(fileName) {
		test.Errorf("a case-insensitive host reads %s as another file than %s", fileName, modulePaths[0])
	}
	sensitive := &narrowCatchJudgment{modulePaths: modulePaths, caseSensitive: true}
	if sensitive.isModuleFile(fileName) {
		test.Errorf("a case-sensitive host reads %s as the file %s", fileName, modulePaths[0])
	}
	if !sensitive.isModuleFile("/repository/Libraries/nexus/source/errors/Assert/index.ts") {
		test.Error("the index file of a mapped directory is not read as the module")
	}
}

// With no project root, nothing is judged, since a `tests` folder of the project cannot be told from one above it.
func TestCorrectnessRequireNarrowCatchJudgesNothingWithoutARoot(test *testing.T) {
	test.Parallel()
	result := rule_testing.RunTypedFilesGivenFor(
		test,
		CorrectnessRequireNarrowCatch,
		narrowCatchFiles(narrowCatchSwallowing, nil),
		narrowCatchSubject,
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
func TestCorrectnessRequireNarrowCatchReadsTestsFoldersBelowTheRoot(test *testing.T) {
	test.Parallel()
	subject := "tests/app/source/orders/Orders.ts"
	files := map[string]string{
		"tsconfig.json":                   narrowCatchTsconfig,
		narrowCatchAssertFile:             narrowCatchAssert,
		"tests/app/source/world/World.ts": narrowCatchWorld,
		subject:                           narrowCatchSwallowing,
	}
	result := rule_testing.RunTypedFilesWithOptionsFor(
		test,
		CorrectnessRequireNarrowCatch,
		files,
		subject,
		func(directory string) ProjectRootOptions {
			return ProjectRootOptions{ProjectRoot: testMaterialAtFixture(directory).ProjectRoot + "/tests/app"}
		},
	)
	rule_testing.ExpectFindings(test, result, "catchTakesAll")
}
