package rules

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/typescript"
)

// unwaitedCallWordsDeclarations is what every row below reads. pay catches everything itself and has nothing to tell.
const unwaitedCallWordsDeclarations = `declare const ready: boolean;
declare const names: string[];
declare function load(): Promise<string>;
declare function show(given?: unknown): void;
declare function later(run: () => void): void;
async function pay(given?: unknown): Promise<void> {
	try { show(given); await load(); } catch (error) { show(error); }
}
async function risky(): Promise<void> { await load(); }
async function send(): Promise<boolean> {
	try { await load(); return true; } catch { return false; }
}
const ignore = () => risky().catch(() => {});
`

// caughtCallId is the id of the words for a call that catches everything itself.
const caughtCallId = "floatingCaught"

// runUnwaitedCallWords is what no-floating-promises reports of source, in a file by that name, under options.
func runUnwaitedCallWords(
	test *testing.T,
	fileName string,
	source string,
	options typescript.NoFloatingPromisesOptions,
) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesGiven(test, typescript.NoFloatingPromises, map[string]string{
		fileName: unwaitedCallWordsDeclarations + source,
		"ambient.d.ts": "declare module 'node:os' { export function hostname(): string }\n" +
			"declare module 'tools' { export function tidy(): string }\n",
	}, fileName, rule.Configured(options))
}

// TestTheWordsForACallThatCatchesEverythingItself holds every form of the words whole, and what each offers to write
// (#qfr228d). A `.catch` would hear nothing there, so they ask what else may go wrong.
func TestTheWordsForACallThatCatchesEverythingItself(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		fileName string
		source   string
		want     string
		// offers is what each suggestion makes of the line, in the order they're offered.
		offers []string
	}{
		"lines below": {
			"file.ts", `later(() => { pay(); show(); });`,
			"Nothing waits for `pay()`. What if the lines below run first, if it's called again before it's " +
				"done, or if the page or the process is gone by then? If all of that is fine, write `void pay();`" +
				" to say so. If not, mend that first: a line that depends on it belongs in `pay`, after the work.",
			[]string{"void pay();"},
		},
		"no line below": {
			"file.ts", `later(() => { pay(); });`,
			"Nothing waits for `pay()`. What if it's called again before it's done, or if the page or the " +
				"process is gone by then? If all of that is fine, write `void pay();` to say so. If not, mend " +
				"that first.",
			[]string{"void pay();"},
		},
		"lines below, and it can wait": {
			"file.ts", `later(async () => { pay(); show(); });`,
			"Nothing waits for `pay()`. What if the lines below run first, if it's called again before it's " +
				"done, or if the page or the process is gone by then? If all of that is fine, write `void pay();`" +
				" to say so. If not, mend that first: `await pay();` keeps the lines below waiting.",
			[]string{"await pay();", "void pay();"},
		},
		"no line below, and it can wait": {
			"file.ts", `later(async () => { pay(); });`,
			"Nothing waits for `pay()`. What if it's called again before it's done, or if the page or the " +
				"process is gone by then? If all of that is fine, write `void pay();` to say so. If not, mend " +
				"that first.",
			[]string{"await pay();", "void pay();"},
		},
		"on a page": {
			"file.tsx", `later(() => { pay(); });`,
			"Nothing waits for `pay()`. What if it's called again before it's done, or if the page is gone by" +
				" then? If all of that is fine, write `void pay();` to say so. If not, mend that first.",
			[]string{"void pay();"},
		},
		"in a process": {
			"file.ts", `import { hostname } from 'node:os'; later(() => { pay(); show(hostname()); });`,
			"Nothing waits for `pay()`. What if the lines below run first, if it's called again before it's " +
				"done, or if the process is gone by then? If all of that is fine, write `void pay();` to say so. " +
				"If not, mend that first: a line that depends on it belongs in `pay`, after the work.",
			[]string{"void pay();"},
		},
		"beside another module": {
			"file.ts", `import { tidy } from 'tools'; later(() => { pay(); show(tidy()); });`,
			"Nothing waits for `pay()`. What if the lines below run first, if it's called again before it's " +
				"done, or if the page or the process is gone by then? If all of that is fine, write `void pay();`" +
				" to say so. If not, mend that first: a line that depends on it belongs in `pay`, after the work.",
			[]string{"void pay();"},
		},
		"on a page and in a process": {
			"file.tsx", `import { hostname } from 'node:os'; show(hostname()); later(() => { pay(); });`,
			"Nothing waits for `pay()`. What if it's called again before it's done, or if the page or the " +
				"process is gone by then? If all of that is fine, write `void pay();` to say so. If not, mend " +
				"that first.",
			[]string{"void pay();"},
		},
		"with what it's handed": {
			"file.ts", `later(() => { pay('a'); });`,
			"Nothing waits for `pay('a')`. What if it's called again before it's done, or if the page or the " +
				"process is gone by then? If all of that is fine, write `void pay('a');` to say so. If not, mend " +
				"that first.",
			[]string{"void pay('a');"},
		},
		"handed a lot": {
			"file.ts", `later(() => { pay([1111111111, 2222222222, 3333333333, 4]); show(); });`,
			"Nothing waits for `pay(...)`. What if the lines below run first, if it's called again before " +
				"it's done, or if the page or the process is gone by then? If all of that is fine, put `void` in " +
				"front of it to say so. If not, mend that first: a line that depends on it belongs in `pay`, " +
				"after the work.",
			[]string{"void pay([1111111111, 2222222222, 3333333333, 4]);"},
		},
		"handed a lot, and it can wait": {
			"file.ts", `later(async () => { pay([1111111111, 2222222222, 3333333333, 4]); show(); });`,
			"Nothing waits for `pay(...)`. What if the lines below run first, if it's called again before " +
				"it's done, or if the page or the process is gone by then? If all of that is fine, put `void` in " +
				"front of it to say so. If not, mend that first: `await` in front of it keeps the lines below " +
				"waiting.",
			[]string{
				"await pay([1111111111, 2222222222, 3333333333, 4]);",
				"void pay([1111111111, 2222222222, 3333333333, 4]);",
			},
		},
		"handed a text in ticks": {
			"file.ts", "later(() => { pay(`a`); });",
			"Nothing waits for `pay(...)`. What if it's called again before it's done, or if the page or the " +
				"process is gone by then? If all of that is fine, put `void` in front of it to say so. If not, " +
				"mend that first.",
			[]string{"void pay(`a`);"},
		},
		"over two lines": {
			"file.ts", "later(() => { pay(\n'a'); });",
			"Nothing waits for `pay(...)`. What if it's called again before it's done, or if the page or the " +
				"process is gone by then? If all of that is fine, put `void` in front of it to say so. If not, " +
				"mend that first.",
			[]string{"void pay(\n'a');"},
		},
		"with two steps, each caught by itself": {
			"file.ts", `async function payTwice(): Promise<void> {
	try { await load(); } catch (error) { show(error); }
	try { await load(); } catch (error) { show(error); }
}
later(() => { payTwice(); });`,
			"Nothing waits for `payTwice()`. What if it's called again before it's done, or if the page or the " +
				"process is gone by then? If all of that is fine, write `void payTwice();` to say so. If not, " +
				"mend that first.",
			[]string{"void payTwice();"},
		},
		"with no name": {
			"file.ts", `later(() => { (async () => { try { await load(); } catch { show(); } })(); show(); });`,
			"Nothing waits for this call. What if the lines below run first, if it's called again before it's" +
				" done, or if the page or the process is gone by then? If all of that is fine, put `void` in " +
				"front of it to say so. If not, mend that first: a line that depends on it belongs in the " +
				"function it calls, after the work.",
			[]string{"void (async () => { try { await load(); } catch { show(); } })();"},
		},
		"short, with no name": {
			"file.ts", `later(() => { (pay)(); show(); });`,
			"Nothing waits for this call. What if the lines below run first, if it's called again before it's" +
				" done, or if the page or the process is gone by then? If all of that is fine, write " +
				"`void (pay)();` to say so. If not, mend that first: a line that depends on it belongs in the " +
				"function it calls, after the work.",
			[]string{"void (pay)();"},
		},
		"in brackets": {
			"file.ts", `later(() => { (pay()); });`,
			"Nothing waits for `pay()`. What if it's called again before it's done, or if the page or the " +
				"process is gone by then? If all of that is fine, write `void pay();` to say so. If not, mend " +
				"that first.",
			[]string{"(void pay());"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runUnwaitedCallWords(test, row.fileName, row.source, typescript.NoFloatingPromisesOptions{})
			// Asserted this way, the id is one that documentation/generated/rules.json lists for the rule.
			rule_testing.ExpectFindings(test, result, caughtCallId)
			found := result.Diagnostics
			if got := found[0].Message.Description; got != row.want {
				test.Errorf("the finding says\n%s\nwant\n%s", got, row.want)
			}
			text := rule_testing.FixtureText(unwaitedCallWordsDeclarations + row.source)
			var offers []string
			for _, suggestion := range found[0].Suggestions {
				line := text[found[0].Range.Pos():found[0].Range.End()]
				at := suggestion.Fixes[0].Range.Pos() - found[0].Range.Pos()
				offers = append(offers, line[:at]+suggestion.Fixes[0].Text+line[at:])
			}
			if !slices.Equal(offers, row.offers) {
				test.Errorf("it offers %q, want %q", offers, row.offers)
			}
		})
	}
}

// TestWhatCountsAsALineBelow: only what runs after the call and before the function is left can run too early.
func TestWhatCountsAsALineBelow(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		source  string
		isBelow bool
	}{
		"after the block it stands in": {`later(() => { if (ready) { pay(); } show(); });`, true},
		"after a break": {
			`later(() => { for (const name of names) { show(name); pay(); break; } show(); });`, true,
		},
		"after its case": {
			`later(() => { switch (names[0]) { case 'a': pay(); break; } show(); });`, true,
		},
		"in its case":                 {`later(() => { switch (names[0]) { case 'a': pay(); show(); } });`, true},
		"in a finally":                {`later(() => { try { pay(); } finally { show(); } });`, true},
		"in a finally, once left":     {`later(() => { try { pay(); return; } finally { show(); } });`, true},
		"an answer that's worked out": {`export function name() { pay(); return names[0]; }`, true},
		"at the top of a file":        {`pay(); show();`, true},
		"an else":                     {`later(() => { if (ready) { pay(); } else { show(); } });`, false},
		"another case": {
			`later(() => { switch (names[0]) { case 'a': pay(); break; default: show(); } });`, false,
		},
		"a line above":                 {`later(() => { show(); pay(); });`, false},
		"after the function around it": {`later(() => { pay(); }); show();`, false},
		"past a break": {
			`later(() => { for (const name of names) { if (ready) { pay(name); break; } show(name); } });`,
			false,
		},
		"past a return in a loop": {
			`later(() => { for (const name of names) { pay(name); return; } show(); });`, false,
		},
		"past a continue": {
			`later(() => { for (const name of names) { if (ready) { pay(name); continue; } show(name); } });`, false,
		},
		"past a continue in a case": {
			`later(() => { for (const name of names) { switch (name) { case 'a': pay(); continue; } show(name); } });`,
			false,
		},
		"after a loop it goes on with": {
			`later(() => { for (const name of names) { pay(name); continue; } show(); });`, true,
		},
		"a plain return":                   {`later(() => { pay(); return; });`, false},
		"past a plain return":              {`later(() => { if (ready) { pay(); return; } show(); });`, false},
		"past a plain return, in brackets": {`later(() => { { pay(); return; } show(); });`, false},
		"a cleanup": {
			`declare function effect(run: () => void | (() => void)): void; effect(() => { pay(); return () => { show(); }; });`,
			false,
		},
		"a function written below": {`later(() => { pay(); function other() { show(); } });`, false},
		"a type written below": {
			`later(() => { pay(); type Name = string; interface Named { name: Name } });`, false,
		},
		"in an empty finally":         {`later(() => { try { pay(); } finally { } });`, false},
		"in the finally it stands in": {`later(() => { try { show(); } finally { pay(); } });`, false},
		"after a class's block": {
			`later(() => { class Store { static { pay(); } } show(Store); });`, false,
		},
		"imports and exports below at last": {`pay(); export { ready }; ;`, false},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runUnwaitedCallWords(test, "file.ts", row.source, typescript.NoFloatingPromisesOptions{})
			found := result.Diagnostics
			if len(found) != 1 || found[0].Message.Id != caughtCallId {
				test.Fatalf("no-floating-promises reported %+v, want %s alone", found, caughtCallId)
			}
			if got := strings.Contains(found[0].Message.Description, "the lines below"); got != row.isBelow {
				test.Errorf("it speaks of lines below: %t, want %t", got, row.isBelow)
			}
		})
	}
}

// TestWhereACallCanBeAwaited: `await` is offered in an `async` function and at the top of a module, and nowhere else.
func TestWhereACallCanBeAwaited(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		source  string
		offered int
	}{
		"in an async function":           {`later(async () => { pay(); });`, 2},
		"in an async method":             {`class Store { async save() { pay(); } } show(Store);`, 2},
		"at the top of a module":         {`pay();`, 2},
		"in a block at its top":          {`if (ready) { pay(); }`, 2},
		"in a function":                  {`export function save() { pay(); }`, 1},
		"in a function in an async one":  {`later(async () => { later(() => { pay(); }); });`, 1},
		"in a constructor":               {`class Store { constructor() { pay(); } } show(Store);`, 1},
		"in a generator":                 {`export function* save() { pay(); }`, 1},
		"in a class's block in an async": {`later(async () => { class Store { static { pay(); } } show(Store); });`, 1},
		"in a namespace":                 {`export namespace Store { pay(); }`, 1},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runUnwaitedCallWords(test, "file.ts", row.source, typescript.NoFloatingPromisesOptions{})
			found := result.Diagnostics
			if len(found) != 1 || found[0].Message.Id != caughtCallId || len(found[0].Suggestions) != row.offered {
				test.Errorf("no-floating-promises reported %+v, want %s alone with %d to offer", found, caughtCallId,
					row.offered)
			}
		})
	}
}

// TestTheTopOfAScriptCannotWait: a file with no import and no export is a script where the project says so, and `await`
// at its top is an error.
func TestTheTopOfAScriptCannotWait(test *testing.T) {
	test.Parallel()
	result := rule_testing.RunTypedVerbatimFilesBound(test, rule.Bind(typescript.NoFloatingPromises,
		rule.Given[typescript.NoFloatingPromisesOptions]{}), map[string]string{
		"tsconfig.json": scriptsTsconfig, "file.ts": unwaitedCallWordsDeclarations + "pay();\n",
	}, "file.ts")
	found := result.Diagnostics
	if len(found) != 1 || found[0].Message.Id != caughtCallId || len(found[0].Suggestions) != 1 {
		test.Errorf("no-floating-promises reported %+v, want %s alone with one to offer", found, caughtCallId)
	}
}

// TestALineThatNeededTheWorkDoneIsStillTold: ten shapes of programs whose next line, or whose next turn, needed the
// work of a call that catches everything itself. Nothing in the code tells them from ones that lose nothing, so each is
// told.
func TestALineThatNeededTheWorkDoneIsStillTold(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a store closed on the next line": `declare const store: { close(): void }; later(() => { pay(); store.close(); });`,
		"a lock released":                 `declare const lock: { release(): void }; later(() => { try { pay(); } finally { lock.release(); } });`,
		"a text box cleared":              `declare const box: { value: string }; later(() => { pay(); box.value = ''; });`,
		"a time limit cancelled":          `declare function cancel(limit: number): void; declare const limit: number; later(() => { pay(); cancel(limit); });`,
		"an answer looked up too early":   `declare const cache: Map<string, string>; export function find() { pay('a'); return cache.get('a'); }`,
		"a notice that it went well":      `later(() => { pay(); show('Saved'); });`,
		"a dialog closed":                 `export function confirm(close: () => void) { pay(); close(); }`,
		"a process ended":                 `declare const process: { exit(code: number): never }; later(() => { pay(); process.exit(0); });`,
		"a pause only the call respects":  `export function payAll() { for (const name of names) { pay(name); } }`,
		"a list emptied while it's read":  `later(() => { pay(names); names.length = 0; });`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			found := runUnwaitedCallWords(test, "file.ts", source, typescript.NoFloatingPromisesOptions{}).Diagnostics
			if len(found) != 1 || found[0].Message.Id != caughtCallId {
				test.Errorf("no-floating-promises reported %+v, want %s alone", found, caughtCallId)
			}
		})
	}
}

// TestWhereUpstreamsWordsStay: a failure that may get out, an answer that is lost, a finding that isn't of one call by
// itself, and a project that takes no `void` for an answer keep upstream's words and what they offer.
func TestWhereUpstreamsWordsStay(test *testing.T) {
	test.Parallel()
	isNoAnswer := false
	for name, row := range map[string]struct {
		source  string
		options typescript.NoFloatingPromisesOptions
		want    string
	}{
		"something gets out": {
			`later(() => { risky(); });`, typescript.NoFloatingPromisesOptions{}, "floatingVoid",
		},
		"it has an answer": {
			`later(() => { send(); });`, typescript.NoFloatingPromisesOptions{}, "floatingVoid",
		},
		"an empty .catch in it": {
			`later(() => { ignore(); });`, typescript.NoFloatingPromisesOptions{}, "floatingVoid",
		},
		"a function it hands on": {
			`async function payAll(): Promise<void> { try { names.forEach(async () => { await load(); }); } catch { show(); } }
later(() => { payAll(); });`, typescript.NoFloatingPromisesOptions{}, "floatingVoid",
		},
		"a promise it's handed": {
			`later(() => { pay(load()); });`, typescript.NoFloatingPromisesOptions{}, "floatingVoid",
		},
		"more said after it": {
			`later(() => { pay().then(show); });`, typescript.NoFloatingPromisesOptions{}, "floatingVoid",
		},
		"beside a condition": {
			`later(() => { ready && pay(); });`, typescript.NoFloatingPromisesOptions{}, "floatingVoid",
		},
		"where void is no answer": {
			`later(() => { pay(); });`, typescript.NoFloatingPromisesOptions{IgnoreVoid: &isNoAnswer}, "floating",
		},
		"void where it's no answer": {`later(() => { void pay(); });`,
			typescript.NoFloatingPromisesOptions{IgnoreVoid: &isNoAnswer}, "floating"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			found := runUnwaitedCallWords(test, "file.ts", row.source, row.options).Diagnostics
			if len(found) != 1 || found[0].Message.Id != row.want {
				test.Errorf("no-floating-promises reported %+v, want %s alone", found, row.want)
			}
		})
	}
}

// TestACallThatTakesAListenerAwayKeepsUpstreamsWords: closeAll catches everything, since Node's `off` never runs what
// it's handed, and its call is still told in upstream's words. The finding is right either way. To see whose `off` it
// is, the rule would have to read which package a file belongs to, and declare that, for the sake of better words.
func TestACallThatTakesAListenerAwayKeepsUpstreamsWords(test *testing.T) {
	test.Parallel()
	files := maps.Clone(libraryCallsFiles)
	files["file.ts"] = libraryCallsDeclarations + `async function closeAll(): Promise<void> {
	try { emitter.off('end', save); await load(); } catch (error) { show(error); }
}
closeAll();`
	rule_testing.ExpectFindings(test, rule_testing.RunTypedFilesGiven(test, typescript.NoFloatingPromises, files,
		"file.ts", rule.Given[typescript.NoFloatingPromisesOptions]{}), "floatingVoid")
}
