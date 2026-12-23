package nexus

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// narrowCatchFailures is a module of parses: one that answers a failure for the errors it recognizes and undefined
// for the rest, as nexus's SQLite parses do.
const narrowCatchFailures = `
export interface Failure {
    readonly message: string;
}
export function failureOf(value: unknown): Failure | undefined {
    return value instanceof Error && 'failure' in value ? { message: value.message } : undefined;
}
export function isText(value: unknown): value is string {
    return typeof value === 'string';
}
export function attemptsOf(value: unknown): number | undefined {
    return value instanceof Error && 'attempts' in value && typeof value.attempts === 'number' ? value.attempts : undefined;
}
`

// narrowCatchGuarded is a read whose catch binds `error` and runs body, with the parses imported beside the world.
func narrowCatchGuarded(body string) string {
	return "// Dependencies - Local Components\nimport { attemptsOf, failureOf, isText } from '../world/Failures';\n" +
		narrowCatchLoad("error", body)
}

// #gbea7wf: two more narrowings, each sound because every error the catch doesn't handle is rethrown unchanged. A
// guard on the binding's own members, an `in` check on it or a predicate on a property of it, joined by `&&` to an
// `instanceof` that takes every error, with the rethrow on the edge where the guard fails (esbuild's BuildFailure has
// no name or code to compare). And a parse: a local bound to a call passed the binding, tested against undefined, with
// the rethrow on the edge where it is undefined. Which edge is the graph's, read off each test's truth.
func TestCorrectnessRequireNarrowCatchReadsAGuardOrAParse(test *testing.T) {
	test.Parallel()
	const wrap = "throw new Error('build failed', { cause: error });\n"
	for _, testCase := range []struct {
		name string
		body string
		// kind is the note a finding is counted under, empty where the catch is allowed.
		kind string
	}{
		{
			name: "a guard on the binding's members, rethrowing where it fails",
			body: "if(!(error instanceof Error && 'errors' in error && Array.isArray(error.errors))) {\n" +
				"    throw error;\n}\n" + wrap,
		},
		{
			name: "an in check alone beside instanceof Error",
			body: "if(!(error instanceof Error && 'errors' in error)) {\n    throw error;\n}\n" + wrap,
		},
		{
			name: "a predicate on a property alone beside instanceof Error",
			body: "if(!(error instanceof Error && Array.isArray((error as { errors?: unknown }).errors))) {\n" +
				"    throw error;\n}\n" + wrap,
		},
		{
			name: "a parse rethrowing where it answers undefined",
			body: "const failure = failureOf(error);\nif(failure === undefined) {\n    throw error;\n}\n" +
				"return failure.message;\n",
		},
		{
			name: "a parse tested as defined, rethrowing after",
			body: "const failure = failureOf(error);\nif(failure !== undefined) {\n    return failure.message;\n}\n" +
				"throw error;\n",
		},
		{
			name: "a parse held in a let the block never writes again",
			body: "let failure = failureOf(error);\nif(failure === undefined) {\n    throw error;\n}\n" +
				"return failure.message;\n",
		},
		{
			name: "the guard with the rethrow on the wrong edge",
			body: "if(error instanceof Error && 'errors' in error && Array.isArray(error.errors)) {\n" +
				"    throw error;\n}\n" + wrap,
			kind: narrowCatchWraps,
		},
		{
			name: "an in check on something other than the binding",
			body: "const detail = { errors: [] };\nif(!(error instanceof Error && 'errors' in detail)) {\n" +
				"    throw error;\n}\n" + wrap,
			kind: narrowCatchWraps,
		},
		{
			name: "a predicate on a property of something other than the binding",
			body: "const detail = { errors: [] };\n" +
				"if(!(error instanceof Error && Array.isArray(detail.errors))) {\n    throw error;\n}\n" + wrap,
			kind: narrowCatchWraps,
		},
		{
			name: "an in check for a member every Error has",
			body: "if(!(error instanceof Error && 'message' in error)) {\n    throw error;\n}\n" + wrap,
			kind: narrowCatchWraps,
		},
		{
			name: "an in check whose key isn't a literal",
			body: "const key: string = 'errors';\nif(!(error instanceof Error && key in error)) {\n" +
				"    throw error;\n}\n" + wrap,
			kind: narrowCatchWraps,
		},
		{
			name: "a predicate the property's own type already meets",
			body: "if(!(error instanceof Error && isText(error.message))) {\n    throw error;\n}\n" + wrap,
			kind: narrowCatchWraps,
		},
		{
			name: "a boolean call on a property, no predicate",
			body: "if(!(error instanceof Error && Boolean(error.message))) {\n    throw error;\n}\n" + wrap,
			kind: narrowCatchWraps,
		},
		{
			name: "a parse whose result is ignored",
			body: "failureOf(error);\nreturn undefined;\n",
			kind: narrowCatchDrops,
		},
		{
			name: "a parse of something other than the binding",
			body: "const failure = failureOf(path);\nif(failure === undefined) {\n    throw error;\n}\n" +
				"return failure.message;\n",
			kind: narrowCatchFallback,
		},
		{
			name: "a local reassigned between the parse and the test",
			body: "let failure = failureOf(error);\nfailure = failureOf(path);\n" +
				"if(failure === undefined) {\n    throw error;\n}\nreturn failure.message;\n",
			kind: narrowCatchDrops,
		},
		{
			name: "a local written through a cast between the parse and the test",
			body: "let failure = failureOf(error);\n(failure as unknown) = failureOf(path);\n" +
				"if(failure === undefined) {\n    throw error;\n}\nreturn failure.message;\n",
			kind: narrowCatchDrops,
		},
		{
			name: "a local written by a destructuring assignment between the parse and the test",
			body: "let failure = failureOf(error);\nconst other = { failure: failureOf(path) };\n" +
				"({ failure } = other);\nif(failure === undefined) {\n    throw error;\n}\nreturn failure.message;\n",
			kind: narrowCatchDrops,
		},
		{
			name: "a local rebound by a for-of loop between the parse and the test",
			body: "let failure = failureOf(error);\nconst candidates = [failureOf(path)];\n" +
				"for(failure of candidates) {}\n" +
				"if(failure === undefined) {\n    throw error;\n}\nreturn failure.message;\n",
			kind: narrowCatchDrops,
		},
		{
			name: "a local incremented between the parse and the test",
			body: "let attempts = attemptsOf(error);\nif(attempts !== undefined) {\n    attempts++;\n}\n" +
				"if(attempts === undefined) {\n    throw error;\n}\nreturn String(attempts);\n",
			kind: narrowCatchDrops,
		},
		{
			name: "a parse with the rethrow on the defined edge",
			body: "const failure = failureOf(error);\nif(failure !== undefined) {\n    throw error;\n}\n" +
				"return undefined;\n",
			kind: narrowCatchDrops,
		},
		{
			name: "a parse compared with null rather than undefined",
			body: "const failure = failureOf(error);\nif(failure === null) {\n    throw error;\n}\n" +
				"return failure?.message;\n",
			kind: narrowCatchDrops,
		},
		{
			name: "a cast standing in for a parse",
			body: "const failure = error as { message: string } | undefined;\nif(failure === undefined) {\n" +
				"    throw error;\n}\nreturn failure.message;\n",
			kind: narrowCatchDrops,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runNarrowCatch(test, narrowCatchFiles(narrowCatchGuarded(testCase.body), map[string]string{
				"source/world/Failures.ts": narrowCatchFailures,
			}), narrowCatchSubject)
			if testCase.kind == "" {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "catchTakesAll")
			if result.Notes[testCase.kind] != 1 {
				test.Errorf("the note %q counted %d, want 1 (all: %v)", testCase.kind, result.Notes[testCase.kind],
					result.Notes)
			}
		})
	}
}
