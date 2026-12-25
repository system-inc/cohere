package rules

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// promiseCaughtDeclarations is a function that catches everything itself, one that doesn't, and one with an answer.
const promiseCaughtDeclarations = `import { start } from './library';
declare function show(text: unknown): void;
async function poll(): Promise<void> {
	try { await load(); } catch { names.pop(); }
}
async function risky(): Promise<void> { await load(); }
async function send(): Promise<boolean> {
	try { await load(); return true; } catch { return false; }
}
`

// runPromiseCaughtRow holds how many findings each of the two rules has of source, with no-misused-promises set as
// setting and options say.
func runPromiseCaughtRow(
	test *testing.T,
	source string,
	setting rule_testing.GuardSetting,
	options string,
	wantPromises int,
	wantVoids int,
) {
	test.Helper()
	promises, voids, text := promiseNobodyWaitsForFindings(test, promiseCaughtDeclarations+source, setting, options)
	if len(promises) != wantPromises || len(voids) != wantVoids {
		test.Errorf("no-misused-promises reported %q, want %d; strict-void-return reported %q, want %d",
			reportedTexts(promises, text), wantPromises, reportedTexts(voids, text), wantVoids)
	}
}

// TestAPromiseThatLosesNothingIsLeftAlone: a function that catches everything itself, has no answer to give and is
// called by a library alone is reported by neither rule. strict-void-return doesn't pick up what no-misused-promises
// lets go, which would bring the finding back under another name (#gz30c3q).
func TestAPromiseThatLosesNothingIsLeftAlone(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a timer":                       `setInterval(async () => { try { await load(); } catch { names.pop(); } }, 20);`,
		"a timer, by name":              `setInterval(poll, 20);`,
		"a timer that calls it":         `setInterval(() => poll(), 20);`,
		"a listener":                    `emitter.on('paid', () => load().then(upload).catch(show));`,
		"a server":                      `createServer(async (path, reply) => { try { reply(await load()); } catch { reply(path); } });`,
		"an attribute of an element":    `<button onClick={() => poll()} />;`,
		"a property written to":         `button.onpress = poll;`,
		"a method of a library's class": `class Page extends Component { async mounted() { try { await load(); } catch { names.pop(); } } }`,
		"a property of its class":       `class Page extends Component { mounted = poll; }`,
		"a property of its options":     `start({ onDone: poll });`,
		"a method of its options":       `start({ async onDone() { try { await load(); } catch { names.pop(); } } });`,
		"a null that says why":          `setInterval(async () => { await upload('a').catch(() => null /* tried again */); }, 20);`,
		"a null that says why, short":   `setInterval(() => upload('a').catch(() => null /* tried again */), 20);`,
		"a null read in its catch": `setInterval(async () => {
	try { await upload('a'); } catch { const name = await load().catch(() => null); names.push(name ?? ''); }
}, 20);`,
		"a property written once": `const onDone = async () => { try { await load(); } catch { names.pop(); } }; start({ onDone });`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			runPromiseCaughtRow(test, source, rule_testing.GuardOnEverywhere, "", 0, 0)
		})
	}
}

// TestAPromiseThatMayLoseSomethingIsStillReported: each of the three things that make a promise harmless missing by
// itself, and the places nobody can wait at but ours.
func TestAPromiseThatMayLoseSomethingIsStillReported(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"something gets out": `setInterval(risky, 20);`,
		"it has an answer":   `setInterval(() => send(), 20);`,
		"a prop hears of it, if it's there": `export function Row({ onError }: { onError?: (error: unknown) => void }) {
	return <button onClick={() => upload('a').catch(onError)} />;
}`,
		"a function of ours takes it":      `later(poll);`,
		"a component of ours takes it":     `<Dialog onConfirm={poll} />;`,
		"a variable of ours holds it":      `const run: Handler = poll;`,
		"a list of ours holds it":          `const all: Handler[] = []; all.push(poll);`,
		"a function of ours gives it back": `function make(): Handler { return poll; }`,
		"a type of ours asks for it":       `class Door implements Panel { open = poll; }`,
		"forEach starts it":                `names.forEach(poll);`,
		"a member with no value yet":       `class Page extends Component { mounted: () => Promise<void>; }`,
		"a member an interface asks for":   `interface Page extends Component { mounted(): Promise<void> }`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			runPromiseCaughtRow(test, source, rule_testing.GuardOnEverywhere, "", 1, 0)
		})
	}
}

// TestAHarmlessPromiseWhereTheOtherRuleDoesNotJudge: it's no-misused-promises that sees a promise lose nothing, so
// where that rule is off, only warns or doesn't look, strict-void-return reports the function as it does any other.
func TestAHarmlessPromiseWhereTheOtherRuleDoesNotJudge(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name    string
		setting rule_testing.GuardSetting
		options string
	}{
		{"off", rule_testing.GuardOffHere, ""},
		{"a warning", rule_testing.GuardWarnsHere, ""},
		{"told not to look", rule_testing.GuardOnEverywhere, `{"checksVoidReturn": false}`},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			runPromiseCaughtRow(test, `setInterval(poll, 20);`, row.setting, row.options, 0, 1)
		})
	}
}
