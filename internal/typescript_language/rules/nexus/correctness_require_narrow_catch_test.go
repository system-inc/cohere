package nexus

import (
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// narrowCatchSubject is the file each case judges, a module of the product.
const narrowCatchSubject = "source/orders/Orders.ts"

// narrowCatchBugFile is where the fixture's `paths` map `@nexus/source/errors/Bug`.
const narrowCatchBugFile = "libraries/nexus/source/errors/Bug.ts"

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

// narrowCatchBug stands in for nexus's Bug module: the test of a bug, the check that rethrows one, the one that
// hands one to a record where no caller can take it, and the one that writes it, so a file can import something else
// from the module first.
const narrowCatchBug = `
export function isBug(value: unknown): boolean {
    return value instanceof TypeError || (value instanceof Error && 'bug' in value && value.bug === true);
}
export function rethrowIfBug(error: unknown): void {
    if(isBug(error)) throw error;
}
export function recordIfBug(error: unknown, record: (bug: Error) => void): boolean {
    if(!isBug(error)) return false;
    record(error instanceof Error ? error : new Error(String(error)));
    return true;
}
export function reportIfBug(error: unknown, where: string, write: (text: string) => void = () => {}): boolean {
    if(!isBug(error)) return false;
    write('bug in ' + where);
    return true;
}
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
export class EmptyError extends Error {}
export function isCoded(value: unknown): value is { code: string } {
    return typeof value === 'object' && value !== null && 'code' in value && typeof value.code === 'string';
}
export function isObjectRecord(value: unknown): value is Record<string, unknown> {
    return typeof value === 'object' && value !== null;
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
	"import {\n" +
	"    cleanup,\n    EmptyError,\n    HttpError,\n    isCoded,\n    isNotFound,\n    isObjectRecord,\n" +
	"    isTransient,\n" +
	"    log,\n    NotFoundError,\n    read,\n    write,\n} from '../world/World';\n"

// narrowCatchNexusImport is how a case's file reaches the bug check, in its organized group.
const narrowCatchNexusImport = "// Dependencies - Nexus\n" +
	"import { rethrowIfBug } from '@nexus/source/errors/Bug';\n\n"

// narrowCatchReportImport is how a case's file reaches the report of a bug, in its organized group.
const narrowCatchReportImport = "// Dependencies - Nexus\n" +
	"import { reportIfBug } from '@nexus/source/errors/Bug';\n\n"

// narrowCatchRecordImport is how a case's file reaches the record of a bug, in its organized group.
const narrowCatchRecordImport = "// Dependencies - Nexus\n" +
	"import { recordIfBug } from '@nexus/source/errors/Bug';\n\n"

// narrowCatchFiles is the fixture's program with source as the subject, and any other files a case adds.
func narrowCatchFiles(source string, others map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json":         narrowCatchTsconfig,
		narrowCatchBugFile:      narrowCatchBug,
		"source/world/World.ts": narrowCatchWorld,
		narrowCatchSubject:      source,
	}
	for name, contents := range others {
		files[name] = contents
	}
	return files
}

// narrowCatchLoad is a read whose catch binds binding and runs body, written unindented, so a case states only the
// catch it is about.
func narrowCatchLoad(binding string, body string) string {
	lines := strings.Split(strings.Trim(body, "\n"), "\n")
	indented := "        " + strings.Join(lines, "\n        ")
	return narrowCatchWorldImport + `
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch(` + binding + `) {
` + indented + `
    }
}
`
}

// narrowCatchLoadWith is a read whose catch returns a fallback where the test holds and rethrows the rest, so the
// test alone decides whether the catch narrows.
func narrowCatchLoadWith(test string) string {
	return narrowCatchLoad("error", "if("+test+") return undefined;\nthrow error;\n")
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
			files: narrowCatchFiles(narrowCatchLoad("error", `
if(error instanceof NotFoundError) {
    return undefined;
}
throw error;
`), nil),
		},
		{
			name: "a narrowing test after other statements",
			files: narrowCatchFiles(narrowCatchLoad("error", `
cleanup();
if(error instanceof NotFoundError) {
    return undefined;
}
throw error;
`), nil),
		},
		{
			name: "a narrowing test before other statements",
			files: narrowCatchFiles(narrowCatchLoad("error", `
if(error instanceof NotFoundError) {
    return undefined;
}
cleanup();
throw error;
`), nil),
		},
		{
			name: "a negated narrowing test that rethrows first, then handles",
			files: narrowCatchFiles(narrowCatchLoad("error", `
if(!(error instanceof NotFoundError)) {
    throw error;
}
return undefined;
`), nil),
		},
		{
			name: "a type predicate called with the binding",
			files: narrowCatchFiles(narrowCatchLoad("error", `
if(isNotFound(error)) {
    return undefined;
}
throw error;
`), nil),
		},
		{
			name: "a property compared with a literal, after an in test",
			files: narrowCatchFiles(narrowCatchLoad("error", `
if(typeof error === 'object' && error !== null && 'code' in error && error.code === 'ENOENT') {
    return undefined;
}
throw error;
`), nil),
		},
		{
			name: "a literal on the left of the comparison",
			files: narrowCatchFiles(narrowCatchLoad("error: any", `
if('ENOENT' == error.code) return undefined;
throw error;
`), nil),
		},
		{
			name: "an inequality that rethrows where it holds",
			files: narrowCatchFiles(narrowCatchLoad("error: any", `
if(error.kind !== 'Timeout') {
    throw error;
}
return undefined;
`), nil),
		},
		{
			name: "a switch on a property, whose default rethrows",
			files: narrowCatchFiles(narrowCatchLoad("error: any", `
switch(error.code) {
    case 'ENOENT':
        return undefined;
    case 'EACCES':
        log(error);
        return '';
    default:
        throw error;
}
`), nil),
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
			files: narrowCatchFiles(narrowCatchLoad("error", `
if(!isTransient(error)) throw error;
return undefined;
`), nil),
		},
		{
			name: "a property read through a cast, compared with a literal",
			files: narrowCatchFiles(narrowCatchLoad("error", `
if((error as { code?: string }).code !== 'EEXIST') throw error;
return undefined;
`), nil),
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
			name:  "instanceof a lib subclass of Error",
			files: narrowCatchFiles(narrowCatchLoadWith("error instanceof TypeError"), nil),
		},
		{
			name:  "instanceof a subclass of Error that adds no member",
			files: narrowCatchFiles(narrowCatchLoadWith("error instanceof EmptyError"), nil),
		},
		{
			name:  "a predicate to a type with a member Error lacks",
			files: narrowCatchFiles(narrowCatchLoadWith("isCoded(error)"), nil),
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
			name: "a boundary that opens with the bug check and logs",
			files: narrowCatchFiles(narrowCatchNexusImport+narrowCatchWorldImport+`
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        rethrowIfBug(error);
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
        rethrowIfBug(error);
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
        rethrowIfBug(error);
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
        rethrowIfBug(error);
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
            rethrowIfBug(error);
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
        rethrowIfBug(error);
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
    rethrowIfBug as rethrowBug,
} from '@nexus/source/errors/Bug';
import { log, write } from '../world/World';

export function save(order: string): void {
    try {
        write(order);
    }
    catch(failure) {
        rethrowBug(failure);
        log(failure);
    }
}
`, nil),
		},
		{
			name: "a boundary that opens with the check through a namespace import",
			files: narrowCatchFiles(`import * as Bugs from '@nexus/source/errors/Bug';
import { log, write } from '../world/World';

export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        Bugs.rethrowIfBug(error);
        log(error);
    }
}
`, nil),
		},
		{
			name: "a boundary that opens with the check reached through a module that re-exports it",
			files: narrowCatchFiles(`import { rethrowIfBug } from '../errors/Errors';
import { log, write } from '../world/World';

export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        rethrowIfBug(error);
        log(error);
    }
}
`, map[string]string{
				"source/errors/Errors.ts": "export { rethrowIfBug } from '@nexus/source/errors/Bug';\n",
			}),
		},
		{
			name: "a boundary that opens with the report of a bug and logs",
			files: narrowCatchFiles(narrowCatchReportImport+narrowCatchWorldImport+`
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        reportIfBug(error, 'the order save');
        log(error);
    }
}
`, nil),
		},
		{
			name: "a boundary that returns where the report of a bug holds, then logs",
			files: narrowCatchFiles(narrowCatchReportImport+narrowCatchWorldImport+`
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(reportIfBug(error, 'the order save')) return;
        log(error);
    }
}
`, nil),
		},
		{
			name: "a boundary that returns from a block where the report of a bug holds",
			files: narrowCatchFiles(narrowCatchReportImport+narrowCatchWorldImport+`
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(reportIfBug(error, 'the order save')) {
            return;
        }
        log(`+"`the order was not saved: ${String(error)}`"+`);
    }
}
`, nil),
		},
		{
			name: "a boundary that returns a value where the report of a bug holds",
			files: narrowCatchFiles(narrowCatchReportImport+narrowCatchLoad("error", `
if(reportIfBug(error, 'the read')) return undefined;
log(error);
return '';
`), nil),
		},
		{
			name: "a boundary in a loop that goes on to the next item where the report of a bug holds",
			files: narrowCatchFiles(narrowCatchReportImport+narrowCatchWorldImport+`
export function saveAll(orders: string[]): void {
    for(const order of orders) {
        try {
            write(order);
        }
        catch(error) {
            if(reportIfBug(error, 'one order save')) continue;
            log(error);
        }
    }
}
`, nil),
		},
		{
			name: "a boundary in a loop that stops where the report of a bug holds",
			files: narrowCatchFiles(narrowCatchReportImport+narrowCatchWorldImport+`
export function saveAll(orders: string[]): void {
    for(const order of orders) {
        try {
            write(order);
        }
        catch(error) {
            if(reportIfBug(error, 'one order save')) {
                break;
            }
            log(error);
        }
    }
}
`, nil),
		},
		{
			name: "a boundary whose bug branch does more, then returns",
			files: narrowCatchFiles(narrowCatchReportImport+narrowCatchWorldImport+`
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(reportIfBug(error, 'the order save')) {
            cleanup();
            return;
        }
        log(error);
    }
}
`, nil),
		},
		{
			name: "a boundary whose bug branch leaves on every path, one of them a rethrow",
			files: narrowCatchFiles(narrowCatchReportImport+narrowCatchWorldImport+`
export function save(order: string, strict: boolean): void {
    try {
        write(order);
    }
    catch(error) {
        if(reportIfBug(error, `+"`the order save`"+`)) {
            if(strict) {
                throw error;
            }
            cleanup();
            return;
        }
        log(error);
    }
}
`, nil),
		},
		{
			name: "a boundary in a loop whose bug branch does more, then goes on to the next item",
			files: narrowCatchFiles(narrowCatchReportImport+narrowCatchWorldImport+`
export function saveAll(orders: string[]): void {
    for(const order of orders) {
        try {
            write(order);
        }
        catch(error) {
            if(reportIfBug(error, 'one order save')) {
                cleanup();
                continue;
            }
            log(error);
        }
    }
}
`, nil),
		},
		{
			name: "a boundary whose bug branch returns on both arms of an if",
			files: narrowCatchFiles(narrowCatchReportImport+narrowCatchWorldImport+`
export function save(order: string, strict: boolean): void {
    try {
        write(order);
    }
    catch(error) {
        if(reportIfBug(error, 'the order save')) {
            if(strict) return;
            else return;
        }
        log(error);
    }
}
`, nil),
		},
		{
			name: "a boundary whose bug branch keeps the bug for the caller, then reports the rest",
			files: narrowCatchFiles(narrowCatchReportImport+narrowCatchWorldImport+`
export let firstFailure: unknown;

export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(reportIfBug(error, 'the order save')) {
            firstFailure ??= error;
            return;
        }
        log(error);
    }
}
`, nil),
		},
		{
			name: "a boundary that returns where the record of a bug holds, then logs",
			files: narrowCatchFiles(narrowCatchRecordImport+narrowCatchWorldImport+`
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(recordIfBug(error, (bug) => log(bug))) return;
        log(error);
    }
}
`, nil),
		},
		{
			name: "a boundary that opens with the record of a bug and logs",
			files: narrowCatchFiles(narrowCatchRecordImport+narrowCatchWorldImport+`
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        recordIfBug(error, log);
        log(error);
    }
}
`, nil),
		},
		{
			name: "a boundary whose where is a template that names the place around its substitution",
			files: narrowCatchFiles(narrowCatchReportImport+narrowCatchWorldImport+`
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(reportIfBug(error, `+"`the save of order ${order}`"+`)) return;
        log(error);
    }
}
`, nil),
		},
		{
			name: "a boundary whose negated record of a bug reports the failure in its branch",
			files: narrowCatchFiles(narrowCatchRecordImport+narrowCatchWorldImport+`
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(!recordIfBug(error, log)) {
            log(error);
        }
    }
}
`, nil),
		},
		{
			name: "a boundary whose negated report of a bug, in parentheses, reports the failure after its branch",
			files: narrowCatchFiles(narrowCatchReportImport+narrowCatchWorldImport+`
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(!(reportIfBug(error, 'the order save'))) {
            cleanup();
        }
        log(error);
    }
}
`, nil),
		},
		{
			name: "a boundary that opens with the report of a bug imported under another name",
			files: narrowCatchFiles(`import {
    reportIfBug as reportBug,
} from '@nexus/source/errors/Bug';
import { log, write } from '../world/World';

export function save(order: string): void {
    try {
        write(order);
    }
    catch(failure) {
        if(reportBug(failure, 'the order save')) return;
        log(failure);
    }
}
`, nil),
		},
		{
			name: "a boundary that opens with the report of a bug through a namespace import",
			files: narrowCatchFiles(`import * as Bugs from '@nexus/source/errors/Bug';
import { log, write } from '../world/World';

export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        Bugs.reportIfBug(error, 'the order save');
        log(error);
    }
}
`, nil),
		},
		{
			name: "a project whose paths map the module through its longest matching pattern",
			files: map[string]string{
				"tsconfig.json": strings.Replace(narrowCatchTsconfig,
					`"paths": { "@nexus/*": ["./libraries/nexus/*"] }`,
					`"paths": { "@nexus/source/errors/*": ["./libraries/nexus/source/errors/*"], "@nexus/*": ["./decoy/*"] }`,
					1),
				narrowCatchBugFile: narrowCatchBug,
				"decoy/source/errors/Bug.ts": "export function rethrowIfBug(error: unknown): void {\n" +
					"    void error;\n}\n",
				"source/world/World.ts": narrowCatchWorld,
				narrowCatchSubject: `import { rethrowIfBug } from '@nexus/source/errors/Bug';
import { log, write } from '../world/World';

export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        rethrowIfBug(error);
        log(error);
    }
}
`,
			},
		},
		{
			name: "a catch inside a catch, each narrowing on what it handles",
			files: narrowCatchFiles(narrowCatchLoad("error", `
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
`), nil),
		},
		{
			name: "a narrowing branch that holds a try of its own",
			files: narrowCatchFiles(narrowCatchLoad("error", `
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
`), nil),
		},
		{
			name: "the bug check's own module, calling the check it declares",
			files: narrowCatchFiles(swallowing, map[string]string{
				narrowCatchBugFile: narrowCatchBug + `
export function attempt(work: () => void): unknown {
    try {
        work();
        return undefined;
    }
    catch(error) {
        rethrowIfBug(error);
        return error;
    }
}
`,
			}),
			subject: narrowCatchBugFile,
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

// Each of these reports on its `catch` keyword, counted under the kind it is, and under the note for a catch that
// hands its error on where it does.
func TestCorrectnessRequireNarrowCatchRefuses(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name    string
		source  string
		kind    string
		handsOn bool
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
			source: narrowCatchLoad("error", `
return undefined;
`),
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
			name:   "instanceof Error narrows nothing, since every error is one",
			source: narrowCatchLoadWith("error instanceof Error"),
			kind:   narrowCatchFallback,
		},
		{
			name:   "instanceof Object narrows nothing",
			source: narrowCatchLoadWith("error instanceof Object"),
			kind:   narrowCatchFallback,
		},
		{
			name:   "a predicate to Record<string, unknown> narrows nothing",
			source: narrowCatchLoadWith("isObjectRecord(error)"),
			kind:   narrowCatchFallback,
		},
		{
			name: "a log and drop with no bug check",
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
			handsOn: true,
		},
		{
			name: "a bug check whose block never hands the binding on",
			source: narrowCatchNexusImport + narrowCatchWorldImport + `
export function count(order: string): number {
    try {
        write(order);
        return 1;
    }
    catch(error) {
        rethrowIfBug(error);
        return 0;
    }
}
`,
			kind: narrowCatchUnreported,
		},
		{
			name: "a bug check followed only by void",
			source: narrowCatchNexusImport + narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        rethrowIfBug(error);
        void error;
    }
}
`,
			kind: narrowCatchUnreported,
		},
		{
			name: "a bug check followed only by a narrowing test",
			source: narrowCatchNexusImport + narrowCatchWorldImport + `
export function load(path: string): string | undefined {
    try {
        return read(path);
    }
    catch(error) {
        rethrowIfBug(error);
        if(error instanceof NotFoundError) return undefined;
        return '';
    }
}
`,
			kind: narrowCatchUnreported,
		},
		{
			name: "a report of a bug whose block never hands the binding on",
			source: narrowCatchReportImport + narrowCatchWorldImport + `
export function count(order: string): number {
    try {
        write(order);
        return 1;
    }
    catch(error) {
        reportIfBug(error, 'the order count');
        return 0;
    }
}
`,
			kind: narrowCatchUnreported,
		},
		{
			name: "a return where the report of a bug holds, and nothing after that hands the binding on",
			source: narrowCatchReportImport + narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(reportIfBug(error, 'the order save')) {
            return;
        }
        cleanup();
    }
}
`,
			kind: narrowCatchUnreported,
		},
		{
			name: "a report of a bug whose branch keeps the bug for the caller, and nothing after it reports the rest",
			source: narrowCatchReportImport + narrowCatchWorldImport + `
export let firstFailure: unknown;

export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(reportIfBug(error, 'the order save')) {
            firstFailure ??= error;
            return;
        }
        cleanup();
    }
}
`,
			kind: narrowCatchUnreported,
		},
		{
			name: "a record of a bug whose block never hands the binding on",
			source: narrowCatchRecordImport + narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(recordIfBug(error, log)) return;
        cleanup();
    }
}
`,
			kind: narrowCatchUnreported,
		},
		{
			name: "a negated record of a bug, with nothing reporting the binding anywhere",
			source: narrowCatchRecordImport + narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(!recordIfBug(error, log)) {
            cleanup();
        }
    }
}
`,
			kind: narrowCatchUnreported,
		},
		{
			name: "a negated record of a bug with an else branch, which is not the opener",
			source: narrowCatchRecordImport + narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(!recordIfBug(error, log)) {
            log(error);
        }
        else {
            cleanup();
        }
    }
}
`,
			kind:    narrowCatchDrops,
			handsOn: true,
		},
		{
			name: "a negated report of a bug with an empty where",
			source: narrowCatchReportImport + narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(!reportIfBug(error, '')) {
            log(error);
        }
    }
}
`,
			kind:    narrowCatchDrops,
			handsOn: true,
		},
		{
			name: "a report of a bug whose own branch is its only use of the binding",
			source: narrowCatchReportImport + narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(reportIfBug(error, 'the order save')) {
            log(error);
            return;
        }
        cleanup();
    }
}
`,
			kind: narrowCatchUnreported,
		},
		{
			name: "a report of a bug with an else branch, which is not the opener",
			source: narrowCatchReportImport + narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(reportIfBug(error, 'the order save')) {
            return;
        }
        else {
            log(error);
        }
    }
}
`,
			kind:    narrowCatchDrops,
			handsOn: true,
		},
		{
			name: "a report of a bug whose if runs something other than an exit",
			source: narrowCatchReportImport + narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(reportIfBug(error, 'the order save')) cleanup();
        log(error);
    }
}
`,
			kind:    narrowCatchDrops,
			handsOn: true,
		},
		{
			name: "a report of a bug whose block falls into the code below",
			source: narrowCatchReportImport + narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(reportIfBug(error, 'the order save')) {
            cleanup();
        }
        log(error);
    }
}
`,
			kind:    narrowCatchDrops,
			handsOn: true,
		},
		{
			name: "a report of a bug whose block leaves on one path and falls through on another",
			source: narrowCatchReportImport + narrowCatchWorldImport + `
export function save(order: string, strict: boolean): void {
    try {
        write(order);
    }
    catch(error) {
        if(reportIfBug(error, 'the order save')) {
            if(strict) return;
            cleanup();
        }
        log(error);
    }
}
`,
			kind:    narrowCatchDrops,
			handsOn: true,
		},
		{
			name: "a report of a bug whose block throws something other than the binding",
			source: narrowCatchReportImport + narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(reportIfBug(error, 'the order save')) {
            throw new HttpError(error);
        }
        log(error);
    }
}
`,
			kind:    narrowCatchDrops,
			handsOn: true,
		},
		{
			name: "a report of a bug with an empty where",
			source: narrowCatchReportImport + narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(reportIfBug(error, '')) return;
        log(error);
    }
}
`,
			kind:    narrowCatchDrops,
			handsOn: true,
		},
		{
			name: "a report of a bug with an empty template for its where",
			source: narrowCatchReportImport + narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        reportIfBug(error, ` + "``" + `);
        log(error);
    }
}
`,
			kind:    narrowCatchDrops,
			handsOn: true,
		},
		{
			name: "a report of a bug whose where is a template of a substitution alone",
			source: narrowCatchReportImport + narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(reportIfBug(error, ` + "`${order}`" + `)) return;
        log(error);
    }
}
`,
			kind:    narrowCatchDrops,
			handsOn: true,
		},
		{
			name: "a report of a bug whose where is a template of whitespace around its substitutions",
			source: narrowCatchReportImport + narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(reportIfBug(error, ` + "` ${order} ${order} `" + `)) return;
        log(error);
    }
}
`,
			kind:    narrowCatchDrops,
			handsOn: true,
		},
		{
			name: "a report of a bug whose where is whitespace",
			source: narrowCatchReportImport + narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(reportIfBug(error, '  ')) return;
        log(error);
    }
}
`,
			kind:    narrowCatchDrops,
			handsOn: true,
		},
		{
			name: "a report of a bug whose where is read from a value",
			source: narrowCatchReportImport + narrowCatchWorldImport + `
export function save(order: string, where: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(reportIfBug(error, where)) return;
        log(error);
    }
}
`,
			kind:    narrowCatchDrops,
			handsOn: true,
		},
		{
			name: "a report of a bug passed something other than the binding",
			source: narrowCatchReportImport + narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(reportIfBug(order, 'the order save')) return;
        log(error);
    }
}
`,
			kind:    narrowCatchDrops,
			handsOn: true,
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
			name: "a wrap with no bug check",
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
			handsOn: true,
		},
		{
			name: "a narrowing branch that wraps",
			source: narrowCatchLoad("error", `
if(error instanceof NotFoundError) return undefined;
throw new HttpError(error);
`),
			kind:    narrowCatchWraps,
			handsOn: true,
		},
		{
			name: "a test held in a let, which may hold something else by the branch",
			source: narrowCatchLoad("error", `
let isMissing = isNotFound(error);
if(!isMissing) throw error;
return undefined;
`),
			kind: narrowCatchFallback,
		},
		{
			name: "a bug check whose only later use is a test inside a callback",
			source: narrowCatchNexusImport + narrowCatchWorldImport + `
export function save(order: string): () => boolean {
    try {
        write(order);
    }
    catch(error) {
        rethrowIfBug(error);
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
			if testCase.handsOn != (result.Notes[narrowCatchHandsOn] == 1) {
				test.Errorf("the note %q counted %d, want it %v", narrowCatchHandsOn, result.Notes[narrowCatchHandsOn],
					testCase.handsOn)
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
			source: narrowCatchLoad("error", `
try {
    cleanup();
}
catch(cleanupError) {
    log(cleanupError);
}
if(error instanceof NotFoundError) return undefined;
throw error;
`),
		},
		{
			name: "a swallowing catch inside a narrowing branch",
			source: narrowCatchLoad("error", `
if(error instanceof NotFoundError) {
    try {
        return read(path + '.default');
    }
    catch(fallbackError) {
        return undefined;
    }
}
throw error;
`),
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

// narrowCatchBugBeforeTheCheck stands in for a Bug module without the check: its test of a bug, and no
// `rethrowIfBug`.
const narrowCatchBugBeforeTheCheck = `
export function isBug(value: unknown): boolean {
    return value instanceof TypeError;
}
`

// narrowCatchAssertBeforeBug stands in for the Assert module of a Nexus older than the Bug module, whose helper
// the bug check replaced.
const narrowCatchAssertBeforeBug = `
export function rethrowAssertionError(error: unknown): void {
    void error;
}
`

// narrowCatchDefectBeforeBug stands in for the Defect module of a Nexus between the two, whose `rethrowDefect` the
// Bug module's `rethrowIfBug` renamed.
const narrowCatchDefectBeforeBug = `
export function rethrowDefect(error: unknown): void {
    void error;
}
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

// The rule judges a program whose `paths` map the module to a file that exports the bug check, and declines
// every file of any other: with no check the boundary shape names a call the program can't make.
func TestCorrectnessRequireNarrowCatchJudgesOnlyAProgramWithTheBugCheck(test *testing.T) {
	test.Parallel()
	withBug := func(bug string) map[string]string {
		return narrowCatchFiles(narrowCatchSwallowing, map[string]string{narrowCatchBugFile: bug})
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
			name: "a project on a Nexus older than the check, whose Assert module has the helper it replaced",
			files: map[string]string{
				"tsconfig.json": narrowCatchTsconfig,
				"libraries/nexus/source/errors/Assert.ts": narrowCatchAssertBeforeBug,
				"source/world/World.ts":                   narrowCatchWorld,
				narrowCatchSubject:                        narrowCatchSwallowing,
			},
		},
		{
			name: "a project on a Nexus whose Defect module has the check under its earlier name",
			files: map[string]string{
				"tsconfig.json": narrowCatchTsconfig,
				"libraries/nexus/source/errors/Defect.ts": narrowCatchDefectBeforeBug,
				"source/world/World.ts":                   narrowCatchWorld,
				narrowCatchSubject:                        narrowCatchSwallowing,
			},
		},
		{
			name:  "a mapped module without the check",
			files: withBug(narrowCatchBugBeforeTheCheck),
		},
		{
			name: "a mapped module that exports the check under another name only",
			files: withBug(narrowCatchBugBeforeTheCheck + `
function rethrowIfBug(error: unknown): void {
    if(isBug(error)) throw error;
}
export { rethrowIfBug as rethrowBug };
`),
		},
		{
			name: "a mapped module that exports another function under the check's name",
			files: withBug(narrowCatchBugBeforeTheCheck + `
function rethrowBug(error: unknown): void {
    if(isBug(error)) throw error;
}
export { rethrowBug as rethrowIfBug };
`),
		},
		{
			name: "a mapped module that declares the check and doesn't export it",
			files: withBug(narrowCatchBugBeforeTheCheck + `
function rethrowIfBug(error: unknown): void {
    if(isBug(error)) throw error;
}
void rethrowIfBug;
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

// The module gaining the bug check turns a file the rule declined into one it reports, with the file's own
// bytes unchanged, so the module is the cache's input: the fingerprint moves with it, and holds across an edit that
// can't change whether any file is judged.
func TestCorrectnessRequireNarrowCatchFingerprintsTheModuleItReads(test *testing.T) {
	test.Parallel()
	before := narrowCatchFiles(narrowCatchSwallowing,
		map[string]string{narrowCatchBugFile: narrowCatchBugBeforeTheCheck})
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
			map[string]string{narrowCatchBugFile: narrowCatchBugBeforeTheCheck})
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

// A local function named like the bug check, the record of a bug or its report is not nexus's, so the catch that
// opens with it reports.
func TestCorrectnessRequireNarrowCatchReportsALocalCheck(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a local rethrowIfBug": narrowCatchWorldImport + `
function rethrowIfBug(error: unknown): void {
    log(error);
}

export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        rethrowIfBug(error);
        log(error);
    }
}
`,
		"a local recordIfBug": narrowCatchWorldImport + `
function recordIfBug(error: unknown, record: (bug: Error) => void): boolean {
    record(new Error('recorded'));
    return error instanceof TypeError;
}

export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(recordIfBug(error, log)) return;
        log(error);
    }
}
`,
		"a local reportIfBug": narrowCatchWorldImport + `
function reportIfBug(error: unknown, where: string): boolean {
    log(where);
    return error instanceof TypeError;
}

export function save(order: string): void {
    try {
        write(order);
    }
    catch(error) {
        if(reportIfBug(error, 'the order save')) return;
        log(error);
    }
}
`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runNarrowCatch(test, narrowCatchFiles(source, nil), narrowCatchSubject)
			rule_testing.ExpectFindings(test, result, "catchTakesAll")
		})
	}
}

// narrowCatchEveryKind is a file with one catch of every refused kind, in the order narrowCatchKinds names them.
const narrowCatchEveryKind = narrowCatchNexusImport + narrowCatchWorldImport + `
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
        rethrowIfBug(error);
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
`

// narrowCatchKinds are the refused kinds, in the order narrowCatchEveryKind holds them.
var narrowCatchKinds = []string{
	narrowCatchNoBinding,
	narrowCatchEmpty,
	narrowCatchDrops,
	narrowCatchUnreported,
	narrowCatchNarrowsSome,
	narrowCatchWraps,
	narrowCatchFallback,
}

// Each finding is counted under the kind of catch it is, so a census reads the kinds from the notes.
func TestCorrectnessRequireNarrowCatchCountsEachKind(test *testing.T) {
	test.Parallel()
	result := runNarrowCatch(test, narrowCatchFiles(narrowCatchEveryKind, nil), narrowCatchSubject)
	kinds := narrowCatchKinds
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
	if result.Notes[narrowCatchHandsOn] != 2 {
		test.Errorf("the note %q counted %d, want 2 (all: %v)", narrowCatchHandsOn, result.Notes[narrowCatchHandsOn],
			result.Notes)
	}
}

// The rule offers no fix for any kind: whether a catch that takes everything is a boundary or a fallback is a
// person's call, so no edit settles one by machine.
func TestCorrectnessRequireNarrowCatchOffersNoFix(test *testing.T) {
	test.Parallel()
	result := runNarrowCatch(test, narrowCatchFiles(narrowCatchEveryKind, nil), narrowCatchSubject)
	if len(result.Diagnostics) != len(narrowCatchKinds) {
		test.Fatalf("the rule reported %d findings, want one of each of the %d kinds", len(result.Diagnostics),
			len(narrowCatchKinds))
	}
	for index, diagnostic := range result.Diagnostics {
		if diagnostic.Fixes != nil {
			test.Errorf("the finding of kind %q offers %d fixes, want none", narrowCatchKinds[index],
				len(diagnostic.Fixes))
		}
	}
}

// A host that doesn't tell file names apart by case maps a module whose path is spelled in another case; one that
// does, doesn't.
func TestCorrectnessRequireNarrowCatchReadsTheModuleFileByTheHostsCase(test *testing.T) {
	test.Parallel()
	modulePaths := []string{"/repository/Libraries/nexus/source/errors/Bug"}
	fileName := "/repository/libraries/nexus/source/errors/Bug.ts"
	insensitive := bugFunctions{modulePaths: modulePaths, caseSensitive: false}
	if !insensitive.isModuleFile(fileName) {
		test.Errorf("a case-insensitive host reads %s as another file than %s", fileName, modulePaths[0])
	}
	sensitive := bugFunctions{modulePaths: modulePaths, caseSensitive: true}
	if sensitive.isModuleFile(fileName) {
		test.Errorf("a case-sensitive host reads %s as the file %s", fileName, modulePaths[0])
	}
	if !sensitive.isModuleFile("/repository/Libraries/nexus/source/errors/Bug/index.ts") {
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
		narrowCatchBugFile:                narrowCatchBug,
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

// A test is source_name.IsTestFile's, a `.test` name right before the extension, so a `.spec` name and a test's
// helper, `.test.` in the middle of its name, are judged as any module is.
func TestCorrectnessRequireNarrowCatchJudgesASpecAndATestHelper(test *testing.T) {
	test.Parallel()
	for _, subject := range []string{"source/orders/Orders.spec.ts", "source/orders/Orders.test.helpers.ts"} {
		test.Run(subject, func(test *testing.T) {
			test.Parallel()
			files := narrowCatchFiles(narrowCatchSwallowing, map[string]string{subject: narrowCatchSwallowing})
			rule_testing.ExpectFindings(test, runNarrowCatch(test, files, subject), "catchTakesAll")
		})
	}
}

// nexus may keep the report of a bug in a module of its own, `errors/BugReport`: a catch opening with it is a boundary
// wherever nexus declares it, and the same function declared outside nexus still is not.
func TestCorrectnessRequireNarrowCatchReadsTheReportFromItsOwnModule(test *testing.T) {
	test.Parallel()
	report := "import { isBug } from '@nexus/source/errors/Bug';\n" +
		"export function reportIfBug(error: unknown, where: string): boolean { return isBug(error) && where !== ''; }\n"
	for _, module := range []string{"@nexus/source/errors/BugReport", "../elsewhere/BugReport"} {
		source := strings.Replace(narrowCatchReportImport, "@nexus/source/errors/Bug", module, 1) +
			narrowCatchLoad("error", "reportIfBug(error, 'the read');\nlog(error);\nreturn undefined;\n")
		result := runNarrowCatch(test, narrowCatchFiles(source, map[string]string{
			"libraries/nexus/source/errors/BugReport.ts": report, "source/elsewhere/BugReport.ts": report,
		}), narrowCatchSubject)
		if (len(result.Diagnostics) == 0) != strings.HasPrefix(module, "@nexus") {
			test.Errorf("a reportIfBug from %s: %d findings, want a boundary only from nexus",
				module, len(result.Diagnostics))
		}
	}
}
