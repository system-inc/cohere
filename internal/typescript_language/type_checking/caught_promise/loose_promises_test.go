package caught_promise_test

import "testing"

// insideATry is body in the `try` of a function that would catch everything, with what the rows of promises read.
func insideATry(body string) string {
	return `declare const cache: Map<string, Promise<string>>;
declare const texts: string[];
declare const holder: { loading?: Promise<string> };
declare function keep(given: unknown): void;
declare function query(text: TemplateStringsArray, ...given: unknown[]): Promise<string>;
judge(async () => { try { ` + body + ` } catch (error) { show(error); } });`
}

// TestAPromiseMadeInsideIsWaitedFor: a promise is heard of where it's awaited as it's made, where it's in the list that
// `Promise.all` and its like take, where a function written there gives it back to a call that is, and where it catches
// everything itself, however it's kept (#gz30c3q).
func TestAPromiseMadeInsideIsWaitedFor(test *testing.T) {
	test.Parallel()
	rows := map[string]string{
		"awaited":                    `await save(text);`,
		"in brackets":                `await (save(text));`,
		"asserted":                   `await (save(text) as Promise<void>);`,
		"surely there":               `await save(text)!;`,
		"kept once awaited":          `const answer = await load(); show(answer);`,
		"one of two":                 `await (ready ? save('a') : save('b'));`,
		"where there is none":        `await (holder.loading ?? load());`,
		"either of two calls":        `declare function maybe(): Promise<string> | undefined; await (maybe() ?? load());`,
		"where the other is false":   `await (ready && save(text));`,
		"after a comma":              `await (show(''), save(text));`,
		"a list, all of them":        `await Promise.all([save('a'), load()]);`,
		"all of them, settled":       `await Promise.allSettled([save('a'), load()]);`,
		"the first of them":          `await Promise.race([save('a'), load()]);`,
		"any of them":                `await Promise.any([save('a'), load()]);`,
		"a map, all of it":           `await Promise.all(texts.map((each) => save(each)));`,
		"a map by name":              `await Promise.all(texts.map(save));`,
		"a map in braces":            `await Promise.all(texts.map((each) => { return save(each); }));`,
		"a map that is async":        `await Promise.all(texts.map(async (each) => { await save(each); }));`,
		"a list with a map in it":    `await Promise.all([save('a'), ...texts.map((each) => save(each))]);`,
		"a list if ready":            `await Promise.all([ready ? save('a') : undefined]);`,
		"a list handed back":         `await Promise.all(texts.flatMap((each) => [save(each), save('')]));`,
		"a .then":                    `await load().then((loaded) => save(loaded));`,
		"a .then in braces":          `await load().then(async (loaded) => { await save(loaded); });`,
		"a .finally":                 `await save(text).finally(() => show(''));`,
		"an empty .catch, awaited":   `await save(text).catch(() => {});`,
		"a function called there":    `const twice = async () => { await save('a'); await save('b'); }; await twice();`,
		"called where it is written": `await (async () => { await save(text); })();`,
		"a delay":                    `await new Promise<void>((done) => { show(done); });`,
		"one made elsewhere, read":   `if (holder.loading) { show(holder.loading); } await save(text);`,
		"parsed":                     `const now = JSON.parse(text); await save(now);`,
		"kept, caught itself":        `const saving = store(text); show(saving);`,
		"let go, caught itself":      `store(text);`,
		"let go with a .catch":       `save(text).catch(show); await save('');`,
		"in a list, caught itself":   `const all: Promise<void>[] = []; all.push(save(text).catch(show)); await Promise.all(all);`,
		"a query by its tag":         "await query`a ${text}`;",
		"a plain text by its tag":    "show(String.raw`a`); await save(text);",
		"a null that is read":        `const value = await load().catch(() => null); show(value);`,
		"a null kept to be read":     `const old = load().catch(() => null); await save('a'); show(await old);`,
	}
	programs := map[string]string{
		// This parses, and only the checker rejects it.
		"an error with a plain default": `judge(async () => { try { await save(text); } catch (error = read()) { show(error); } });`,
	}
	for name, body := range rows {
		programs[name] = insideATry(body)
	}
	runCaughtPromiseRows(test, "Caught", programs)
}

// TestAPromiseMadeInsideIsLetGo: no `try` hears of a promise that is made in it and not awaited there, however it's
// kept.
func TestAPromiseMadeInsideIsLetGo(test *testing.T) {
	test.Parallel()
	rows := map[string]string{
		"a statement":                    `save(text);`,
		"a constant":                     `const answer = load(); show(answer);`,
		"two, awaited in turn":           `const first = load(); const second = load(); await first; await second;`,
		"an assignment":                  `holder.loading = load();`,
		"an assignment, awaited":         `await (holder.loading = load());`,
		"where there was none":           `holder.loading ??= load();`,
		"pushed on a list":               `const sending: Promise<void>[] = []; sending.push(save(text)); await Promise.all(sending);`,
		"kept in a map":                  `cache.set('a', load());`,
		"a property":                     `keep({ job: load() });`,
		"a property of what is awaited":  `await Promise.resolve({ job: load() });`,
		"an argument":                    `keep(load());`,
		"an argument of what is awaited": `await store(String(load()));`,
		"a list":                         `const all = [load(), save('a')]; show(all);`,
		"a list, awaited":                `await [load(), save('a')];`,
		"a map":                          `texts.map((each) => save(each));`,
		"a map, awaited":                 `await texts.map((each) => save(each));`,
		"a list handed to another's all": `const Promise = { all(given: unknown) { show(given); } }; Promise.all([load()]);`,
		"a list handed to a job's all":   `declare const jobs: { all(given: unknown[]): Promise<void> }; await jobs.all([load()]);`,
		"a .then of whatever":            `await loose().then(show);`,
		"all of them, not awaited":       `const both = Promise.all([load(), save('a')]); show(both);`,
		"on the left of &&":              `await (load() && save(text));`,
		"before a comma":                 `await (load(), save(text));`,
		"what is chosen by":              `await (load() ? save('a') : save('b'));`,
		"in a text":                      "show(`${load()}`);",
		"what may be one":                `declare function maybe(): Promise<void> | undefined; maybe();`,
		"whatever a call gives":          `const answer = loose(); show(answer);`,
		"a new one":                      `const wait = new Promise<void>((done) => { show(done); }); show(wait);`,
		"a .then":                        `load().then((loaded) => { show(loaded); });`,
		"an empty .catch":                `save(text).catch(() => {});`,
		"a .catch that gives null":       `save(text).catch(() => null);`,
		"a null, awaited as a list":      `const both = (): Promise<unknown> | Promise<unknown>[] => save(text).catch(() => null); await both();`,
		"in a .then's function":          `await load().then((loaded) => { save(loaded); });`,
		"in a .catch's function":         `await load().catch((error) => { report(error); });`,
		"in a loop over a list":          `for (const each of texts) { save(each); }`,
		"in a loop's function":           `for (const each of [() => { save(text); }]) { each(); }`,
		"in a function's default":        `const twice = (now = load()) => { show(now); }; twice();`,
		"in a class written there":       `class Job { running = load(); } show(new Job());`,
		"a loop that awaits a list":      `for await (const each of [load(), load()]) { show(each); }`,
		"made as it is called":           `(async () => { await save(text); })();`,
		"a query by its tag, let go":     "query`a ${text}`;",
		"a query by its tag, kept":       "const answer = query`a`; await save('a'); await answer;",
	}
	programs := map[string]string{
		"an error with a default":     `judge(async () => { try { await save(text); } catch (error = load()) { show(error); } });`,
		"in the catch":                `judge(async () => { try { await save(text); } catch (error) { const telling = report(error); show(telling); } });`,
		"in the finally":              `judge(async () => { try { await save(text); } catch { show(''); } finally { show(save('')); } });`,
		"before the try":              `judge(async () => { const early = load(); try { await save(text); } catch { show(early); } });`,
		"after the try":               `judge(async () => { try { await save(text); } catch { show(''); } save(''); });`,
		"in what is given":            `judge(() => store(String(load())));`,
		"in a .then, before a .catch": `judge(() => load().then((loaded) => { save(loaded); }).catch(show));`,
		"in a .catch":                 `judge(() => save(text).catch((error) => { report(error); }));`,
	}
	for name, body := range rows {
		programs[name] = insideATry(body)
	}
	runCaughtPromiseRows(test, "GetsOut", programs)
}
