package rules

import (
	"maps"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/typescript"
)

// TestAFinallyWhosePromiseIsHeardIsLeftAlone: `finally` hands the failure of its function on, and where somebody takes
// it, by a `.catch` or by waiting or keeping it, nothing is lost. A `void` says that it's let go on purpose.
func TestAFinallyWhosePromiseIsHeardIsLeftAlone(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"awaited":                      `await load().catch(show).finally(save);`,
		"on purpose":                   `void load().catch(show).finally(save);`,
		"given back":                   `export function run(): unknown { return load().catch(show).finally(save); }`,
		"given back, short":            `export const run = () => load().catch(show).finally(save);`,
		"kept":                         `export const loading = load().catch(show).finally(save);`,
		"kept, written later":          `let loading: Promise<unknown>; loading = load().catch(show).finally(save);`,
		"handed on":                    `await Promise.all([load().catch(show).finally(save)]);`,
		"a catch after":                `load().catch(show).finally(save).catch(show);`,
		"a then with two after":        `load().catch(show).finally(save).then(show, show);`,
		"a catch after another":        `load().catch(show).finally(save).finally(tidy).catch(show);`,
		"a catch in brackets after":    `(load().catch(show).finally(save))['catch'](show);`,
		"it catches everything itself": `load().catch(show).finally(tidy);`,
		"it catches everything, with an answer that nobody misses": `load().catch(show).finally(async () => {
	try { await save(); return true; } catch (error) { show(error); return false; }
});`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			runLibraryCallsRow(test, source, libraryCallsSettings{}, libraryCallsReported{})
		})
	}
}

// TestAFinallyThatIsAStatementIsReportedOnce: no-floating-promises looks past a `finally` to what stands before it, and
// a `.catch` there satisfies it. So where the whole chain is a statement, the function is reported, unless that rule
// does speak of the statement.
func TestAFinallyThatIsAStatementIsReportedOnce(test *testing.T) {
	test.Parallel()
	save := libraryCallsReported{promises: []string{"save"}}
	floating := func(statement string) libraryCallsReported {
		return libraryCallsReported{floating: []string{statement}}
	}
	for name, row := range map[string]struct {
		source string
		want   libraryCallsReported
	}{
		"a catch before":            {`load().catch(show).finally(save);`, save},
		"a then with two before":    {`load().then(show, show).finally(save);`, save},
		"in a function":             {`export function run(): void { load().catch(show).finally(save); }`, save},
		"another finally after":     {`load().catch(show).finally(save).finally(() => { show('done'); });`, save},
		"where it's ready":          {`ready && load().catch(show).finally(save);`, save},
		"another, its name written": {`load().catch(show).finally(save)['finally'](() => { show('done'); });`, save},
		"in brackets":               {`(load().catch(show).finally(save));`, save},
		"one of two":                {`ready ? load().catch(show).finally(save) : undefined;`, save},
		"the other of two":          {`ready ? undefined : load().catch(show).finally(save);`, save},
		"where there is none":       {`declare const none: undefined; none ?? load().catch(show).finally(save);`, save},
		"where it isn't ready":      {`ready || load().catch(show).finally(save);`, save},
		"beside another":            {`load().catch(show).finally(save), names.pop();`, save},
		"two of them": {
			`load().catch(show).finally(save).finally(save);`, libraryCallsReported{promises: []string{"save", "save"}},
		},
		"the second, where the first is caught": {
			`load().finally(tidy).catch(show).finally(save);`, save,
		},

		"no catch":          {`load().finally(save);`, floating(`load().finally(save);`)},
		"two, and no catch": {`load().finally(save).finally(save);`, floating(`load().finally(save).finally(save);`)},
		"a then after": {
			`load().catch(show).finally(save).then(show);`, floating(`load().catch(show).finally(save).then(show);`),
		},
		"a catch with nothing after": {
			`load().catch(show).finally(save).catch();`, floating(`load().catch(show).finally(save).catch();`),
		},
		"in brackets, then another": {
			`(load().catch(show).finally(save)).finally(tidy);`,
			floating(`(load().catch(show).finally(save)).finally(tidy);`),
		},
		"held to a type": {
			`load().catch(show).finally(save) as Promise<unknown>;`,
			floating(`load().catch(show).finally(save) as Promise<unknown>;`),
		},

		"upstream's own": {
			`Promise.reject(3).finally(async () => {});`, floating(`Promise.reject(3).finally(async () => {});`),
		},
		"upstream's own, by a name kept apart": {
			`const f = 'finally'; Promise.reject(3)[f](async () => {});`,
			floating(`Promise.reject(3)[f](async () => {});`),
		},

		"a condition, which has a finding of its own": {
			`load().catch(show).finally(save) ? show('a') : show('b');`,
			libraryCallsReported{promises: []string{"load().catch(show).finally(save)"}},
		},
		"one, and then one the other rule speaks of": {
			`load().catch(show).finally(save); load().finally(save); load().catch(show).finally(save);`,
			libraryCallsReported{promises: []string{"save", "save"}, floating: []string{`load().finally(save);`}},
		},

		"what a short function gives back, where nobody waits": {
			`later(() => load().catch(show).finally(save));`,
			libraryCallsReported{promises: []string{"() => load().catch(show).finally(save)"}},
		},
		"awaited, in a function nobody waits for": {
			`later(async () => { await load().catch(show).finally(save); });`,
			libraryCallsReported{promises: []string{"async () => { await load().catch(show).finally(save); }"}},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			runLibraryCallsRow(test, row.source, libraryCallsSettings{}, row.want)
		})
	}
}

// TestAFinallyIsLeftOnlyWhereTheOtherRuleSpeaks: no-floating-promises is relied on for what it says in this file, by
// its own options, and as severely as the rule that asks.
func TestAFinallyIsLeftOnlyWhereTheOtherRuleSpeaks(test *testing.T) {
	test.Parallel()
	const source = `load().finally(save);`
	for name, row := range map[string]struct {
		settings libraryCallsSettings
		want     libraryCallsReported
	}{
		"on": {libraryCallsSettings{}, libraryCallsReported{floating: []string{source}}},
		"off": {
			libraryCallsSettings{floating: rule_testing.GuardOffHere},
			libraryCallsReported{promises: []string{"save"}},
		},
		"a warning": {
			libraryCallsSettings{floating: rule_testing.GuardWarnsHere},
			libraryCallsReported{promises: []string{"save"}, floating: []string{source}},
		},
		"told that a promise is safe": {
			libraryCallsSettings{
				floatingOptions: `{"allowForKnownSafePromises": [{"from": "lib", "name": "Promise"}]}`,
			},
			libraryCallsReported{promises: []string{"save"}},
		},
		"on, and the first rule off": {
			libraryCallsSettings{promises: rule_testing.GuardOffHere}, libraryCallsReported{floating: []string{source}},
		},
		"off, and the first rule too": {
			libraryCallsSettings{promises: rule_testing.GuardOffHere, floating: rule_testing.GuardOffHere},
			libraryCallsReported{voids: []string{"save"}},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			runLibraryCallsRow(test, source, row.settings, row.want)
		})
	}
}

// TestAFinallyIsFollowedToItsStatement: with no-floating-promises off, nobody hears at the end of any of these, so the
// function is reported whatever the promise goes through on the way.
func TestAFinallyIsFollowedToItsStatement(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a then after":              `load().catch(show).finally(save).then(show);`,
		"a catch with nothing":      `load().catch(show).finally(save).catch();`,
		"in brackets, then another": `(load().catch(show).finally(save)).finally(tidy);`,
		"held to a type":            `load().catch(show).finally(save) as Promise<unknown>;`,
		"held to a type, in front":  `<Promise<unknown>>load().catch(show).finally(save);`,
		"checked for a type":        `load().catch(show).finally(save) satisfies Promise<unknown>;`,
		"said to be there":          `load().catch(show).finally(save)!;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			runLibraryCallsRow(test, source, libraryCallsSettings{floating: rule_testing.GuardOffHere},
				libraryCallsReported{promises: []string{"save"}})
		})
	}
}

// TestAFinallyNobodyHearsWithTheFirstRuleOff: strict-void-return then reports the function itself.
func TestAFinallyNobodyHearsWithTheFirstRuleOff(test *testing.T) {
	test.Parallel()
	runLibraryCallsRow(test, `load().catch(show).finally(save);`,
		libraryCallsSettings{promises: rule_testing.GuardOffHere}, libraryCallsReported{voids: []string{"save"}})
}

// TestTheWordsForAFinally: it does wait, so the finding speaks of the failure alone and of where a `.catch` would
// hear it.
func TestTheWordsForAFinally(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		source string
		want   string
	}{
		"a failure gets out": {
			`load().catch(show).finally(save);`,
			"`finally` waits for this function, and nothing catches a failure that gets out of it. Put a `.catch` " +
				"after the `finally`, or catch it inside the function.",
		},
		"nothing hears of it": {`load().catch(show).finally(() => save().catch(() => {}));`, promiseUnheard},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := maps.Clone(libraryCallsFiles)
			files["file.ts"] = libraryCallsDeclarations + row.source
			result := rule_testing.RunTypedFilesGuardedWithOptions(test, typescript.NoMisusedPromises, files, "file.ts",
				rule.Given[typescript.NoMisusedPromisesOptions]{},
				rule_testing.Guards{floatingRuleName: rule_testing.GuardOnEverywhere},
				rule_testing.GuardOptions{floatingRuleName: rule.Bind(
					typescript.NoFloatingPromises, rule.Given[typescript.NoFloatingPromisesOptions]{})})
			rule_testing.ExpectFindings(test, result, "voidReturnArgument")
			if len(result.Diagnostics) == 1 && result.Diagnostics[0].Message.Description != row.want {
				test.Errorf("said %q, want %q", result.Diagnostics[0].Message.Description, row.want)
			}
		})
	}
}

// TestAFinallyTheRuleCannotAskAbout: options of no-floating-promises that can't be read say nothing of what it reports.
func TestAFinallyTheRuleCannotAskAbout(test *testing.T) {
	test.Parallel()
	files := maps.Clone(libraryCallsFiles)
	files["file.ts"] = libraryCallsDeclarations + `load().finally(save);`
	result := rule_testing.RunTypedFilesGuardedWithOptions(test, typescript.NoMisusedPromises, files, "file.ts",
		rule.Given[typescript.NoMisusedPromisesOptions]{},
		rule_testing.Guards{floatingRuleName: rule_testing.GuardOnEverywhere},
		rule_testing.GuardOptions{floatingRuleName: rule.Bound{}})
	rule_testing.ExpectFindings(test, result, "voidReturnArgument")
}
