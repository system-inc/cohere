package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// consistencyNoHandRolledDelayRun runs the rule in a project that has nexus's `delay` and imports it nowhere.
func consistencyNoHandRolledDelayRun(test *testing.T, lines ...string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFiles(test, ConsistencyNoHandRolledDelay,
		unimportedNexus(strings.Join(lines, "\n")+"\n", "coordination/Delay"), unimportedNexusSubject)
}

// A project that can't import `delay` has no primitive the wait spells again, so the rule says nothing: one with no
// nexus, one whose nexus has no Delay, and a file with no program.
func TestConsistencyNoHandRolledDelayIsQuietWithoutDelay(test *testing.T) {
	test.Parallel()
	const wait = "await new Promise((resolve) => setTimeout(resolve, 500));\nexport {};\n"
	rule_testing.ExpectFindings(test, consistencyNoHandRolledDelayRun(test, wait), consistencyNoHandRolledDelayId)
	for name, result := range map[string]rule_testing.Result{
		"no nexus": rule_testing.RunTyped(test, ConsistencyNoHandRolledDelay, "Case.ts", wait),
		"a nexus with no Delay": rule_testing.RunTypedFiles(test, ConsistencyNoHandRolledDelay,
			unimportedNexus(wait, "errors/Assert"), unimportedNexusSubject),
		"no program": rule_testing.Run(test, ConsistencyNoHandRolledDelay, "/repository/source/Case.ts", wait),
	} {
		if len(result.Diagnostics) != 0 {
			test.Errorf("%s: want nothing, got %v", name, result.MessageIds())
		}
	}
}

// Every spelling of a plain timed wait. One finding per case, anchored on the `new` expression.
func TestConsistencyNoHandRolledDelayReports(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		lines []string
	}{
		{"a type argument, at the top level", []string{
			"await new Promise<void>(function(resolve) {",
			"    setTimeout(resolve, 500);",
			"});",
			"export {};",
		}},
		{"a named function expression", []string{
			"await new Promise(function pause(resolve) {",
			"    setTimeout(resolve, 500);",
			"});",
			"export {};",
		}},
		// Not awaited on the spot, and still a plain timed wait: `const turn = delay(500);` is the same promise.
		{"held in a variable", []string{
			"const turn = new Promise((resolve) => setTimeout(resolve, 500));",
		}},
		{"the callback wraps resolve in an arrow", []string{
			"async function wait() {",
			"    await new Promise((resolve) => setTimeout(() => resolve(), 500));",
			"}",
		}},
		{"the callback wraps resolve in a block-bodied function", []string{
			"async function wait() {",
			"    await new Promise(function(resolve) {",
			"        setTimeout(function() {",
			"            resolve();",
			"        }, 500);",
			"    });",
			"}",
		}},
		{"globalThis.setTimeout", []string{
			"async function wait() {",
			"    await new Promise((resolve) => globalThis.setTimeout(resolve, 500));",
			"}",
		}},
		{"window.setTimeout, with a block holding a return", []string{
			"async function wait() {",
			"    await new Promise((resolve) => { return window.setTimeout(resolve, 500); });",
			"}",
		}},
		{"an unused reject parameter", []string{
			"async function wait() {",
			"    await new Promise((resolve, reject) => setTimeout(resolve, 500));",
			"}",
		}},
		// A function with a fixed duration is a use with a name around it, not a definition.
		{"a helper with a fixed duration", []string{
			"function waitASecond() {",
			"    return new Promise((resolve) => setTimeout(resolve, 1000));",
			"}",
		}},
		// The duration is a parameter, but the promise is not the whole body.
		{"a parameter duration with other statements around it", []string{
			"function wait(milliseconds: number) {",
			"    log('waiting');",
			"    return new Promise((resolve) => setTimeout(resolve, milliseconds));",
			"}",
		}},
		// The duration is computed from a parameter rather than being one, so the function is a use
		// of a wait (`return delay(seconds * 1000);`), not the primitive.
		{"a duration computed from a parameter", []string{
			"function waitSeconds(seconds: number) {",
			"    return new Promise((resolve) => setTimeout(resolve, seconds * 1000));",
			"}",
		}},
		// The function has a parameter, and the duration names something else.
		{"a duration that is not the function's parameter", []string{
			"function waitFor(label: string) {",
			"    return new Promise((resolve) => setTimeout(resolve, defaultWait));",
			"}",
		}},
		// A conditional return of the shape is a use, braced or not.
		{"a braceless conditional return inside a would-be primitive", []string{
			"function wait(milliseconds: number) {",
			"    if(ready) return new Promise((resolve) => setTimeout(resolve, milliseconds));",
			"    return undefined;",
			"}",
		}},
		{"a braced conditional return inside a would-be primitive", []string{
			"function wait(milliseconds: number) {",
			"    if(ready) {",
			"        return new Promise((resolve) => setTimeout(resolve, milliseconds));",
			"    }",
			"    return undefined;",
			"}",
		}},
		{"a parenthesized arrow body", []string{
			"async function wait() {",
			"    await new Promise((resolve) => (setTimeout(resolve, 500)));",
			"}",
		}},
		{"a defaulted resolve, which Promise always supplies", []string{
			"async function wait() {",
			"    await new Promise((resolve = noop) => setTimeout(resolve, 500));",
			"}",
		}},
		// The duration names a parameter of an outer function, not of the one the promise is the body of.
		{"the duration is an outer function's parameter", []string{
			"function outer(milliseconds: number) {",
			"    return function inner() {",
			"        return new Promise((resolve) => setTimeout(resolve, milliseconds));",
			"    };",
			"}",
		}},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := consistencyNoHandRolledDelayRun(test, testCase.lines...)
			rule_testing.ExpectFindings(test, result, consistencyNoHandRolledDelayId)
			sourceText := result.SourceFile.Text()
			if !strings.HasPrefix(sourceText[result.Diagnostics[0].Range.Pos():], "new Promise") {
				test.Fatalf(
					"finding starts at %q, not at the new expression",
					sourceText[result.Diagnostics[0].Range.Pos():][:12],
				)
			}
			if len(result.Diagnostics[0].Fixes) != 0 {
				test.Fatalf("expected no fix, got %d", len(result.Diagnostics[0].Fixes))
			}
		})
	}
}

// Promises that wait on a timer and do something `delay` does not, each the reason a condition exists.
func TestConsistencyNoHandRolledDelayStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		lines []string
	}{
		// The definition of the primitive: the promise is the function's single return and the duration is the
		// function's own parameter.
		{"the definition of a delay", []string{
			"export function wait(milliseconds: number): Promise<void> {",
			"    return new Promise((resolve) => setTimeout(resolve, milliseconds));",
			"}",
		}},
		{"an arrow definition of the same primitive", []string{
			"export const pause = (milliseconds: number) => new Promise((resolve) => setTimeout(resolve, milliseconds));",
		}},
		// The handle is kept, so something else can cancel the wait.
		{"the timer's handle is kept", []string{
			"let timer: unknown;",
			"const turn = new Promise((resolve) => { timer = setTimeout(resolve, 50); });",
		}},
		// The timer is a fallback beside the real resolution.
		{"a fallback timer beside other work", []string{
			"const closed = new Promise((resolve) => {",
			"    door.onclose = resolve;",
			"    setTimeout(resolve, 2000);",
			"});",
		}},
		// A timed value, not a wait.
		{"resolving with a value", []string{
			"const label = new Promise((resolve) => setTimeout(() => resolve('slow'), 50));",
		}},
		{"a value passed through setTimeout's third argument", []string{
			"const slow = new Promise((resolve) => setTimeout(resolve, 50, 'slow'));",
		}},
		{"a reject path", []string{
			"const timedOut = new Promise((resolve, reject) => setTimeout(() => reject(new Error('timeout')), 50));",
		}},
		{"a reject parameter the body uses", []string{
			"const timedOut = new Promise((resolve, reject) => setTimeout(reject, 50));",
		}},
		{"no duration", []string{
			"const nextTask = new Promise((resolve) => setTimeout(resolve));",
		}},
		{"a callback that does more than resolve", []string{
			"const done = new Promise((resolve) => setTimeout(() => { log('tick'); resolve(); }, 50));",
		}},
		{"a callback with a parameter", []string{
			"const done = new Promise((resolve) => setTimeout((value: unknown) => resolve(), 50));",
		}},
		{"a different timer", []string{
			"const done = new Promise((resolve) => setInterval(resolve, 50));",
			"const later = new Promise((resolve) => clock.setTimeout(resolve, 50));",
		}},
		{"an executor that resolves immediately", []string{
			"const done = new Promise((resolve) => resolve(undefined));",
		}},
		{"a destructured or defaulted resolve", []string{
			"const done = new Promise((...callbacks) => setTimeout(callbacks[0], 50));",
		}},
		{"a second argument to the constructor", []string{
			"const done = new Promise((resolve) => setTimeout(resolve, 50), extra);",
		}},
		{"an executor passed by reference", []string{
			"const done = new Promise(startTimer);",
		}},
		{"a third executor parameter", []string{
			"const done = new Promise((resolve, reject, extra) => setTimeout(resolve, 50));",
		}},
		{"a reject parameter handed to the duration's computation", []string{
			"const done = new Promise((resolve, reject) => setTimeout(resolve, durationFor(reject)));",
		}},
		{"the timer followed by another statement", []string{
			"const done = new Promise((resolve) => {",
			"    setTimeout(resolve, 50);",
			"    log('scheduled');",
			"});",
		}},
		{"a different timer on globalThis", []string{
			"const done = new Promise((resolve) => globalThis.setInterval(resolve, 50));",
		}},
		{"a rest parameter in the resolve position", []string{
			"const done = new Promise((...resolve) => setTimeout(resolve, 50));",
		}},
		{"an executor with no parameters", []string{
			"const done = new Promise(() => setTimeout(markDone, 50));",
		}},
		{"a destructured second parameter", []string{
			"const done = new Promise((resolve, { length }) => setTimeout(resolve, 50));",
		}},
		// In a server render `window` is undefined, the optional chain skips the call, and the promise
		// never settles, which is not what `delay` does.
		{"an optional chain to the timer", []string{
			"const done = new Promise((resolve) => window?.setTimeout(resolve, 50));",
		}},
		{"a promise that is not Promise", []string{
			"const done = new Deferred((resolve) => setTimeout(resolve, 50));",
		}},
		{"the replacement", []string{
			"import { delay } from '@nexus/source/coordination/Delay';",
			"await delay(500);",
		}},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, consistencyNoHandRolledDelayRun(test, testCase.lines...))
		})
	}
}
