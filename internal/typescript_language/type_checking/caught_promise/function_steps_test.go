package caught_promise_test

import (
	"fmt"
	"strings"
	"testing"
)

// stepsDeclared is what the rows of steps read besides the rest.
const stepsDeclared = `declare const texts: string[];
declare const kind: 'a' | 'b' | 'c';
declare const table: Record<string, string>;
declare const response: { json(): Promise<any> };
declare const reply: { end(text: string): object };
declare function isReady(): Promise<boolean>;
declare function loadTable(): Promise<Record<string, string>>;
declare function later(run: () => void): void;
declare function wait(run: string | Function, time: number): number;
declare function retry(run: () => Promise<void>): Promise<void>;
declare function hold<Given>(run: () => Given): Given;
declare const anyValue: any;
declare const pending: Promise<void>;
`

// runStepsRows is runCaughtPromiseRows for functions whose body is each of rows.
func runStepsRows(test *testing.T, want string, rows map[string]string) {
	test.Helper()
	programs := map[string]string{}
	for name, body := range rows {
		programs[name] = stepsDeclared + "judge(async () => { " + body + " });"
	}
	runCaughtPromiseRows(test, want, programs)
}

// TestEachStepCatchesItsOwn: nothing gets out of a function where nothing gets out of any of its statements, whatever
// they're put together with (#x2ds211).
func TestEachStepCatchesItsOwn(test *testing.T) {
	test.Parallel()
	runStepsRows(test, "Caught", map[string]string{
		"two trys in a row": `try { await save('a'); } catch { show('a'); } try { await save('b'); } catch { show('b'); }`,
		"three, and plain work between": `try { await save('a'); } catch { show('a'); }
show('next');
try { await save('b'); } catch { show('b'); } finally { show(''); }
const now = read();
try { await save(now); } catch { show(now); }`,

		// A `try` in what holds other statements.
		"a try for each turn":          `for (const each of texts) { try { await save(each); } catch { show(each); } }`,
		"a try for each key":           `for (const each in table) { try { await save(each); } catch { show(each); } }`,
		"a try for each count":         `for (let at = 0; at < texts.length; at++) { try { await save(text); } catch { show(at); } }`,
		"a try in an endless loop":     `for (;;) { try { await save(text); } catch { return; } }`,
		"a try while ready":            `while (ready) { try { await save(text); } catch { break; } }`,
		"a try, then while ready":      `do { try { await save(text); } catch { show(''); } } while (ready);`,
		"a loop with no braces":        `for (const each of texts) try { await save(each); } catch { show(each); }`,
		"a try in a loop with a name":  `turns: for (const each of texts) { try { await save(each); } catch { continue turns; } }`,
		"a try in one branch":          `if (ready) { try { await save(text); } catch { show(''); } }`,
		"a try in each branch":         `if (ready) { try { await save('a'); } catch { show('a'); } } else { try { await save('b'); } catch { show('b'); } }`,
		"a try in a second question":   `if (ready) { show(''); } else if (text) { try { await save('b'); } catch { show('b'); } }`,
		"a try in each case":           `switch (kind) { case 'a': try { await save('a'); } catch { show('a'); } break; case 'b': { try { await save('b'); } catch { show('b'); } break; } default: show(kind); }`,
		"a try in a block":             `{ try { await save(text); } catch { show(''); } } show('done');`,
		"a try in a loop in a branch":  `if (ready) { for (const each of texts) { if (each) { try { await save(each); } catch { show(each); } } } }`,
		"plain work around, in a loop": `for (const each of texts) { if (!each) continue; show(each); try { await save(each); } catch { show(''); } show('next'); }`,

		// What is caught with no `try` around it.
		"a .catch, then a try":             `await save('a').catch(show); try { await save('b'); } catch { show('b'); }`,
		"a try, then a .catch":             `try { await save('a'); } catch { show('a'); } await save('b').catch(show);`,
		"two with a .catch":                `await save('a').catch(show); await save('b').catch(show);`,
		"a caught call, then a try":        `await store('a'); try { await save('b'); } catch { show('b'); }`,
		"a caught call for each":           `for (const each of texts) { await store(each); }`,
		"a caught call given back":         `if (ready) return store('a'); try { await save('b'); } catch { show('b'); }`,
		"a caught call given back at last": `show(''); return store('a');`,
		"a value or none, then a try":      `const now = await load().catch(() => null); if (now === null) { show(''); return; } try { await save(now); } catch { show(now); }`,
		"a caught call and plain work":     `show(''); await store(text); show('done');`,
		"a caught wait in a test":          `if (await load().catch(() => null)) { try { await save(text); } catch { show(''); } }`,
		"a caught wait in a subject":       `switch (await load().catch(() => '')) { case 'a': try { await save(text); } catch { show(''); } }`,
		"a caught wait in a loop's":        `for (const each of (await load().catch(() => '')).split(' ')) { try { await save(each); } catch { show(each); } }`,
		"a caught wait while it's true":    `while (await load().catch(() => null)) { show(''); }`,

		// A `try` where nobody else would hear of a failure.
		"a try in a catch":                `try { await save('a'); } catch { try { await save('b'); } catch (second) { show(second); } }`,
		"a try in a catch's try's catch":  `try { await save('a'); } catch { try { await save('b'); } catch { try { await save('c'); } catch { show('c'); } } }`,
		"a try for each in a catch":       `try { await save('a'); } catch { for (const each of texts) { try { await save(each); } catch { show(each); } } show(''); }`,
		"a throw a catch's try hears":     `try { await save('a'); } catch (error) { try { if (ready) throw error; await save('b'); } catch (second) { show(second); } }`,
		"a try in a finally":              `try { await save('a'); } catch { show('a'); } finally { try { await save('b'); } catch { show('b'); } }`,
		"the only try, in a finally":      `try { show('a'); } finally { try { await save('b'); } catch { show('b'); } }`,
		"a try in one that doesn't catch": `try { for (const each of texts) { try { await save(each); } catch { show(each); } } } finally { show(''); }`,

		// Ways out between two steps.
		"an early way out": `try { await save('a'); } catch { show('a'); return; } if (!ready) return; try { await save('b'); } catch { show('b'); }`,
		"a library's value given back": `if (ready) { return reply.end('no'); }
try { await save(text); } catch { return reply.end('failed'); } return reply.end('done');`,

		// A promise kept for a later step.
		"kept for the first try":       `const early = load(); try { await early; } catch { show('a'); } try { await save('b'); } catch { show('b'); }`,
		"kept in a turn":               `for (const each of texts) { const saving = save(each); show(each); try { await saving; } catch { show(''); } }`,
		"kept past a try with no wait": `const early = load(); try { show('a'); } catch { show('b'); } try { await early; } catch { show('c'); }`,

		// A function handed over, in a step.
		"a callback that catches":           `try { texts.forEach(async (each) => { try { await save(each); } catch { show(each); } }); } catch { show(''); }`,
		"a callback that catches, by name":  `texts.forEach(store); try { await save(''); } catch { show(''); }`,
		"a callback with a .catch":          `try { later(() => save(text).catch(show)); } catch { show(''); } try { await save(''); } catch { show(''); }`,
		"a callback that's waited for":      `try { await retry(async () => { await save(text); }); } catch { show(''); }`,
		"a callback whose promise is given": `try { await hold(async () => { await save(text); }); } catch { show(''); }`,
		"a .finally that waits":             `try { await save(text).finally(async () => { await save(''); }); } catch { show(''); }`,
		"a callback nobody is seen to run":  `try { show(async () => { await save(text); }); await save(''); } catch { show(''); }`,
		"a plain callback":                  `try { texts.forEach((each) => { show(each); }); await save(''); } catch { show(''); }`,
	})
}

// TestATimerThatStartsItselfAgain: the function handed over is the one being asked about.
func TestATimerThatStartsItselfAgain(test *testing.T) {
	test.Parallel()
	runCaughtPromiseRows(test, "Caught", map[string]string{
		"by a timer": stepsDeclared + `async function poll(): Promise<void> {
	try { await save(text); } catch { show(''); }
	wait(poll, 20);
}
judge(poll);`,
	})
}

// TestOneStepLetsSomethingOut: one statement that may fail outside every `try` is enough, wherever it stands.
func TestOneStepLetsSomethingOut(test *testing.T) {
	test.Parallel()
	runStepsRows(test, "GetsOut", map[string]string{
		"nothing but plain work":          `show('a'); show('b');`,
		"plain work in a loop":            `for (const each of texts) { show(each); }`,
		"plain work that gives something": `show('a'); return text;`,
		"a caught one let go, alone":      `void store('a'); process.exit();`,
		"a wait between two trys":         `try { await save('a'); } catch { show('a'); } await save('b'); try { await save('c'); } catch { show('c'); }`,
		"a parse between two trys":        `try { await save('a'); } catch { show('a'); } const now = JSON.parse(text); try { await save(now); } catch { show('c'); }`,
		"a throw after a try":             `try { await save('a'); } catch { show('a'); } throw new Error('a');`,
		"a throw in an if between":        `try { await save('a'); } catch { show('a'); } if (!ready) { throw new Error('a'); } try { await save('b'); } catch { show('b'); }`,
		"a call that throws between":      `try { await save('a'); } catch { show('a'); } if (!ready) fail(''); try { await save('b'); } catch { show('b'); }`,
		"a try that doesn't catch":        `try { await save('a'); } catch { show('a'); } try { await save('b'); } finally { show('b'); }`,
		"a file that closes in a step":    `try { await save('a'); } catch { show('a'); } { await using file = open(); show(file); }`,

		// The head of a statement stands outside what its body catches.
		"a loop that waits for its items": `for await (const line of lines) { try { await save(line); } catch { show(line); } }`,
		"a wait in a test":                `if (await isReady()) { try { await save(text); } catch { show(''); } }`,
		"a test nobody waits for":         `if (isReady()) { try { await save(text); } catch { show(''); } }`,
		"a wait in a second test":         `if (ready) { try { await save(text); } catch { show(''); } } else if (await isReady()) { show(''); }`,
		"a wait in a subject":             `switch (await load()) { case 'a': try { await save(text); } catch { show(''); } }`,
		"a wait in a case":                `switch (text) { case await load(): try { await save(text); } catch { show(''); } }`,
		"a wait in what a loop goes over": `for (const each of (await load()).split(' ')) { try { await save(each); } catch { show(each); } }`,
		"a wait in what a loop's keys":    `for (const each in await loadTable()) { try { await save(each); } catch { show(each); } }`,
		"a wait in a loop's default":      `for (const { name = await load() } of [{} as { name?: string }]) { try { await save(name); } catch { show(name); } }`,
		"a wait while it's true":          `while (await isReady()) { try { await save(text); } catch { show(''); } }`,
		"a wait until it isn't":           `do { try { await save(text); } catch { show(''); } } while (await isReady());`,
		"a wait before a loop":            `for (let now = await load(); now; now = '') { try { await save(now); } catch { show(''); } }`,
		"a wait to go on":                 `for (; await isReady(); ) { try { await save(text); } catch { show(''); } }`,
		"a wait between turns":            `for (let now = text; now; now = await load()) { try { await save(now); } catch { show(''); } }`,
		"a file a loop closes":            `for (await using file = open(); ready; ) { try { await save(text); } catch { show(file); } }`,

		// One of the bodies. What catches stands ahead of it, so nothing but the body tells such a function from one
		// that's caught.
		"a wait in the other branch":  `await store(''); if (ready) { show('a'); } else { await save('b'); }`,
		"a wait in the first branch":  `await store(''); if (ready) { await save('a'); } else { show('b'); }`,
		"a wait in another case":      `await store(''); switch (kind) { case 'a': show('a'); break; case 'b': await save('b'); }`,
		"a wait beside a loop's try":  `await store(''); for (const each of texts) { try { await save(each); } catch { show(each); } await save(''); }`,
		"a wait beside a key's try":   `await store(''); for (const each in table) { try { await save(each); } catch { show(each); } await save(''); }`,
		"a wait beside a while's try": `await store(''); while (ready) { try { await save(text); } catch { show(''); } await save(''); }`,
		"a wait beside a do's try":    `await store(''); do { try { await save(text); } catch { show(''); } await save(''); } while (ready);`,
		"a wait beside a count's try": `await store(''); for (let at = 0; at < 3; at++) { try { await save(text); } catch { show(at); } await save(''); }`,
		"a wait beside a named one":   `await store(''); turns: for (const each of texts) { try { await save(each); } catch { continue turns; } await save(''); }`,
		"a wait beside a block's try": `await store(''); { try { await save(text); } catch { show(''); } await save(''); }`,

		// A `catch` and a `finally`, of the second step as of the first.
		"a finally that waits":             `try { await save('a'); } catch { show('a'); } finally { await save(''); } show('');`,
		"a second finally that waits":      `try { await save('a'); } catch { show('a'); } try { await save('b'); } catch { show('b'); } finally { await save(''); }`,
		"a second catch that throws":       `try { await save('a'); } catch { show('a'); } try { await save('b'); } catch (error) { throw error; }`,
		"a second catch that waits":        `try { await save('a'); } catch { show('a'); } try { await save('b'); } catch (error) { await report(error); }`,
		"a turn's catch that waits":        `for (const each of texts) { try { await save(each); } catch (error) { await report(error); } }`,
		"a .finally that waits, by itself": `await save('a').catch(show).finally(async () => { await save(''); }); show('');`,

		// A `try` in one of them is held to what every `try` is.
		"a throw in a catch's own catch":      `try { await save('a'); } catch { try { await save('b'); } catch (second) { throw second; } }`,
		"a wait in a catch's own catch":       `try { await save('a'); } catch { try { await save('b'); } catch (second) { await report(second); } }`,
		"a wait after a catch's try":          `try { await save('a'); } catch { try { await save('b'); } catch { show('b'); } await save('c'); }`,
		"a wait before a catch's try":         `try { await save('a'); } catch { await save('b'); try { await save('c'); } catch { show('c'); } }`,
		"a throw after a catch's try":         `try { await save('a'); } catch (error) { try { await save('b'); } catch { show('b'); } throw error; }`,
		"a catch's try that lets go":          `try { await save('a'); } catch { try { save('b'); } catch { show('b'); } }`,
		"a catch's try that doesn't catch":    `try { await save('a'); } catch { try { await save('b'); } finally { show('b'); } }`,
		"a throw in a finally's own catch":    `try { await save('a'); } catch { show('a'); } finally { try { await save('b'); } catch (second) { throw second; } }`,
		"a wait after a finally's try":        `try { await save('a'); } catch { show('a'); } finally { try { await save('b'); } catch { show('b'); } await save('c'); }`,
		"a try that only its finally's hears": `try { await save('a'); } finally { try { await save('b'); } catch { show('b'); } }`,
		"plain work in one with a finally":    `try { show('a'); } finally { show('b'); }`,

		// What is given back.
		"a library's promise given back":       `try { await save('a'); } catch { show('a'); } return response.json();`,
		"any given back":                       `try { await save('a'); } catch { show('a'); } return anyValue;`,
		"a promise given back":                 `if (ready) return save('a'); try { await save('b'); } catch { show('b'); }`,
		"one of elsewhere given back in a try": `try { await save('a'); } catch { show('a'); } try { return pending; } catch { show('b'); }`,
		"no wait in a second try":              `try { await save('a'); } catch { show('a'); } try { return save('b'); } catch { show('b'); }`,

		// A promise begun in a step that nothing there waits for.
		"a second try that lets go":       `try { await save('a'); } catch { show('a'); } try { save('b'); await save('c'); } catch { show('b'); }`,
		"let go between two trys":         `try { await save('a'); } catch { show('a'); } save('b'); try { await save('c'); } catch { show('c'); }`,
		"let go in a turn":                `for (const each of texts) { save(each); try { await save(''); } catch { show(each); } }`,
		"an empty .catch in a step":       `await save('a').catch(() => {}); try { await save('b'); } catch { show('b'); }`,
		"two kept, awaited in two trys":   `const first = load(); const second = load(); try { await first; } catch { show('a'); } try { await second; } catch { show('b'); }`,
		"kept past a try that waits":      `const early = load(); try { await save('a'); } catch { show('a'); } try { await early; } catch { show('b'); }`,
		"kept past a try that may leave":  `const early = load(); try { show('a'); } catch { return; } try { await early; } catch { show('b'); }`,
		"kept, and awaited if ready":      `const early = load(); if (ready) { try { await early; } catch { show('a'); } }`,
		"kept as a list, awaited in turn": `const all = texts.map(save); for (const one of all) { try { await one; } catch { show(''); } }`,
		"kept for the next turn":          `let last: Promise<string> | undefined; for (const each of texts) { try { show(await last); } catch { show(each); } last = load(); }`,
		"kept in a loop's head, by var":   `for (var early = load(); ready; ) { try { await save(''); } catch { show(''); } } try { await early; } catch { show(''); }`,
	})
}

// TestMoreGetsOutThanAFunctionHandedOver: where anything else may fail unheard, that is what is said, and the function
// handed over doesn't hide it. Judging that one leaves nothing behind that would take it for caught.
func TestMoreGetsOutThanAFunctionHandedOver(test *testing.T) {
	test.Parallel()
	runStepsRows(test, "GetsOut", map[string]string{
		"a wait after it":               `try { texts.forEach(save); } catch { show('a'); } await save('b');`,
		"a wait before it":              `await save('b'); try { texts.forEach(save); } catch { show('a'); }`,
		"a promise let go beside it":    `try { texts.forEach(save); save('b'); } catch { show('a'); }`,
		"a throw after it":              `try { later(risky); } catch { show('a'); } throw new Error('a');`,
		"the same function, awaited":    `try { later(risky); } catch { show('a'); } await risky();`,
		"one it calls, awaited":         `try { later(async () => { await risky(); }); } catch { show('a'); } await risky();`,
		"a promise made for its call":   `try { [save('a')].forEach(() => { show(''); }); texts.forEach(save); } catch { show('a'); }`,
		"nothing else, and no catch":    `show('a'); texts.forEach(save);`,
		"it alone, in a short function": `texts.forEach(save);`,
	})
}

// TestAFunctionHandedOverInOneHandedOver: the function in between catches everything but for the one it hands over
// itself, so that one is what is left.
func TestAFunctionHandedOverInOneHandedOver(test *testing.T) {
	test.Parallel()
	runStepsRows(test, "HandedOn", map[string]string{
		"in place": `try { texts.forEach(async (each) => { try { later(() => save(each)); } catch { show(each); } }); } catch { show(''); }`,
		"by name": `const start = async () => { try { later(risky); } catch { show(''); } };
try { texts.forEach(start); } catch { show(''); }`,
		"that lets go itself": `try { later(async () => { save('a'); await save('b'); }); } catch { show(''); }`,
		"in a .then":          `await load().then(() => { texts.forEach(save); }).catch(show); show('');`,
	})
	runCaughtPromiseRows(test, "HandedOn", map[string]string{
		"by the name of one written elsewhere": stepsDeclared + `async function start(): Promise<void> {
	try { later(risky); } catch { show(''); }
}
judge(async () => { try { texts.forEach(start); } catch { show(''); } });`,
	})
	runStepsRows(test, "Unheard", map[string]string{
		"before an empty .catch": `await load().then(() => { texts.forEach(save); }).catch(() => {});`,
	})
}

// TestAChainOfFunctionsHandedOverIsJudgedOnce: each of sixty functions hands on the next one twice. Judged anew each
// time, the last would be judged more often than any run could wait for.
func TestAChainOfFunctionsHandedOverIsJudgedOnce(test *testing.T) {
	test.Parallel()
	chainEndingIn := func(after string) string {
		chain := &strings.Builder{}
		chain.WriteString(stepsDeclared)
		for at := range 60 {
			fmt.Fprintf(chain, "async function step%d(): Promise<void> { try { later(step%d); later(step%d); } "+
				"catch { show(''); }%s }\n", at, at+1, at+1, after)
		}
		chain.WriteString("async function step60(): Promise<void> { await save(text); }\njudge(step0);\n")
		return chain.String()
	}
	runCaughtPromiseRows(test, "HandedOn", map[string]string{"each catches the rest": chainEndingIn("")})
	runCaughtPromiseRows(test, "GetsOut", map[string]string{"none does": chainEndingIn(" await save('');")})
}

// TestAFunctionHandedOverIsNotWaitedFor: no `try` hears of a promise that a function gives to whoever takes it with no
// place for the promise, in one step as in several. It's told apart, so that whoever asks can say it at that function.
func TestAFunctionHandedOverIsNotWaitedFor(test *testing.T) {
	test.Parallel()
	first := `try { await save('a'); } catch { show('a'); } `
	rows := map[string]string{}
	for name, step := range map[string]string{
		"to forEach":                       `texts.forEach(async (each) => { await save(each); });`,
		"to forEach, in brackets":          `texts.forEach((async (each) => { await save(each); }));`,
		"to forEach, short":                `texts.forEach((each) => save(each));`,
		"to forEach, by name":              `texts.forEach(save);`,
		"to forEach, asserted":             `texts.forEach(save as (each: string) => Promise<void>);`,
		"to forEach, by a member":          `const box = { save }; texts.forEach(box.save);`,
		"to a function of ours":            `later(async () => { await save(text); });`,
		"to a timer of the DOM":            `wait(async () => { await save(text); }, 20);`,
		"to forEach, of what isn't caught": `texts.forEach(async (each) => { try { await save(each); } finally { show(each); } });`,
		"in a loop":                        `for (const each of texts) { later(() => save(each)); }`,
		"in a function written there":      `const start = () => { later(async () => { await save(text); }); }; start();`,
	} {
		rows[name] = `try { ` + step + ` } catch { show('b'); }`
		rows[name+", as a second step"] = first + `try { ` + step + ` } catch { show('b'); }`
		rows[name+", outside a try"] = first + step
	}
	rows["to a new promise"] = `try {
	await new Promise<void>(async (done) => { await save(text); done(); });
} catch { show('b'); }`
	runStepsRows(test, "HandedOn", rows)
}
