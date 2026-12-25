package caught_promise_test

import "testing"

// TestAKeptPromiseTheNextAwaitTakesIn: a promise kept in a variable of its own is heard of where the next `await` after
// it takes it in, by name, in a list, or with more said after it (#gz30c3q).
func TestAKeptPromiseTheNextAwaitTakesIn(test *testing.T) {
	test.Parallel()
	programs := map[string]string{
		"kept above the try": `judge(async () => { const early = load(); show(''); try { await early; } catch { show(''); } });`,
		"kept above a try, in a list": `judge(async () => {
	const early = load();
	try { await Promise.all([early, save('a')]); } catch { show(''); }
});`,
	}
	for name, body := range map[string]string{
		"awaited later":                 `const answer = load(); show('loading'); await answer;`,
		"awaited for a value":           `const answer = load(); const now = await answer; show(now);`,
		"awaited in a call":             `const answer = load(); await save(await answer);`,
		"awaited to be given back":      `const answer = save(text); return await answer;`,
		"awaited to choose by":          `const answer = load(); if (await answer) { show(''); }`,
		"awaited, then more":            `const answer = load(); await answer; await save('a');`,
		"awaited on the left":           `const answer = load(); show((await answer) || ready);`,
		"awaited, or a text":            `const answer = load(); show((await answer) ? 'a' : 'b');`,
		"asserted":                      `const answer = load(); await (answer as Promise<string>);`,
		"with a .then that waits":       `const answer = load(); await answer.then(async () => { await save('b'); });`,
		"with a .then":                  `const answer = load(); await answer.then((loaded) => { show(loaded); });`,
		"with a .finally":               `const answer = load(); await answer.finally(() => { show(''); });`,
		"two, and all of them":          `const first = load(); const second = save('a'); await Promise.all([first, second]);`,
		"two beside each other":         `const first = load(), second = save('a'); await Promise.all([first, second]);`,
		"the first of two":              `const slow = load(); await Promise.race([save('a'), slow]);`,
		"a list, all of it":             `const all = texts.map(save); show(''); await Promise.all(all);`,
		"a list written out":            `const all = [load(), save('a')]; await Promise.all(all);`,
		"a list in another":             `const all = texts.map(save); await Promise.all([load(), ...all]);`,
		"a list with a .then":           `const all = texts.map(save); await Promise.all(all).then(show);`,
		"one if ready":                  `const answer = ready ? load() : undefined; await answer;`,
		"plain work in between":         `const answer = load(); if (ready) { show(''); } for (const each of texts) { show(each); } await answer;`,
		"a function written in between": `const answer = load(); const later = async () => { await save('a'); }; await answer; await later();`,
		"in a loop":                     `for (const each of texts) { const answer = save(each); show(each); await answer; }`,
		"in a function written there":   `const twice = async () => { const answer = load(); show(''); await answer; }; await twice();`,
		"by let":                        `let answer = load(); await answer;`,
		"in a case":                     `switch (text) { case 'a': const answer = load(); show(''); await answer; break; }`,
		"with a file that closes later": `const answer = load(); await using file = open(); show(file); await answer;`,
		"a race with nothing kept":      `await Promise.race([load(), new Promise((done) => { show(done); })]);`,
	} {
		programs[name] = insideATry(body)
	}
	runCaughtPromiseRows(test, "Caught", programs)
}

// TestAKeptPromiseTheNextAwaitPassesBy: one that anything else is waited for before, or that the function may leave
// behind, can fail with nobody there to hear.
func TestAKeptPromiseTheNextAwaitPassesBy(test *testing.T) {
	test.Parallel()
	programs := map[string]string{
		"kept above the try, after a slower one": `judge(async () => {
	const early = load();
	try { await save('slow'); await early; } catch { show(''); }
});`,
		"kept above the try, awaited after it": `judge(async () => {
	const early = load();
	try { await save('slow'); } catch { show(''); }
	await early.catch(show);
});`,
		"handed on, unawaited": `async function write(given: Promise<string>): Promise<void> {
	try { await save('a'); show(given); } catch (error) { show(error); }
}
judge(() => write(load()));`,
	}
	for name, body := range map[string]string{
		"after a slower one":          `const answer = load(); await save('slow'); await answer;`,
		"beside a slower one":         `const answer = load(), now = await save('slow'); show(now); await answer;`,
		"after another's":             `const first = load(); const second = load(); await first; await second;`,
		"with another handed in":      `const first = load(); const second = load(); await save(await second); await first;`,
		"never awaited":               `const answer = load(); show(answer);`,
		"handed to another":           `const answer = load(); await store(String(answer));`,
		"in a list, awaited":          `const answer = load(); await [answer];`,
		"in a job's all":              `declare const jobs: { all(given: unknown[]): Promise<void> }; const answer = load(); await jobs.all([answer]);`,
		"a list, awaited":             `const all = texts.map(save); await all;`,
		"left behind":                 `const answer = load(); if (!ready) return; await answer;`,
		"left behind by a throw":      `const answer = load(); if (!ready) throw new Error('a'); await answer;`,
		"left behind in a loop":       `for (const each of texts) { const answer = save(each); if (!ready) continue; await answer; }`,
		"left behind by a break":      `for (const each of texts) { const answer = save(each); if (!ready) break; await answer; }`,
		"awaited if ready":            `const answer = load(); if (ready) { await answer; }`,
		"awaited if ready, short":     `const answer = load(); ready && await answer;`,
		"awaited if there was none":   `let held: string | undefined; const answer = load(); held ??= await answer; show(held);`,
		"left behind by a yield":      `async function* each() { const answer = load(); yield 1; await answer; } show(each());`,
		"kept if ready":               `if (ready) var answer = load(); await answer!;`,
		"after a slower one if ready": `const answer = load(); show([ready && await save('slow'), await answer]);`,
		"awaited by one of two":       `const answer = load(); show(ready ? await answer : '');`,
		"awaited if there is a job":   `declare const job: { run(given: string): void } | undefined; const answer = load(); job?.run(await answer);`,
		"after a loop that waits":     `const answer = load(); for await (const line of lines) { show(line); } await answer;`,
		"after a block's file closes": `const answer = load(); { await using file = open(); show(file); } await answer;`,
		"after a loop's file closes":  `const answer = load(); for (await using file = open(); !ready; ) { show(file); } await answer;`,
		"after a file is waited for":  `declare function opening(): Promise<AsyncDisposable>; const answer = load(); await using file = await opening(); show(file); await answer;`,
		"after a try of its own":      `const answer = load(); try { await save('slow'); } finally { show(''); } await answer;`,
		"taken apart":                 `const { length } = loose(); show(length); await save('a');`,
		"kept in a loop's head":       `for (const answer = load(); ready; ) { await answer; }`,
		"an assignment":               `let answer: Promise<string>; answer = load(); await answer;`,
	} {
		programs[name] = insideATry(body)
	}
	runCaughtPromiseRows(test, "GetsOut", programs)
}
