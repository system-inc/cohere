package rules

import (
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// promiseHandedOnRow is a function a library calls, that hands another one on, and what each rule reports.
type promiseHandedOnRow struct {
	source   string
	promises []string
	voids    []string
}

// runPromiseHandedOnRows holds, whole and in order, what each rule reports in rows, with no-misused-promises set as
// setting and options say.
func runPromiseHandedOnRows(
	test *testing.T,
	setting rule_testing.GuardSetting,
	options string,
	rows map[string]promiseHandedOnRow,
) {
	test.Helper()
	for name, row := range rows {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			promises, voids, text := promiseNobodyWaitsForFindings(
				test, promiseCaughtDeclarations+row.source, setting, options)
			if got := reportedTexts(promises, text); !slices.Equal(got, row.promises) {
				test.Errorf("no-misused-promises reported %q, want %q", got, row.promises)
			}
			if got := reportedTexts(voids, text); !slices.Equal(got, row.voids) {
				test.Errorf("strict-void-return reported %q, want %q", got, row.voids)
			}
		})
	}
}

// TestAFunctionHandedOnIsReportedOnce: a function that catches everything but what the one it hands on lets out is left
// alone where no-misused-promises reports that one. The mistake is there, and the function around it has its `try`
// already (#x2ds211).
func TestAFunctionHandedOnIsReportedOnce(test *testing.T) {
	test.Parallel()
	runPromiseHandedOnRows(test, rule_testing.GuardOnEverywhere, "", map[string]promiseHandedOnRow{
		"to forEach": {
			source: `setInterval(async () => {
	try { names.forEach(async (name) => { await upload(name); }); await load(); } catch { names.pop(); }
}, 20);`,
			promises: []string{"async (name) => { await upload(name); }"},
		},
		"to forEach, by name": {
			source:   `setInterval(async () => { try { names.forEach(risky); } catch { names.pop(); } }, 20);`,
			promises: []string{"risky"},
		},
		"to an emitter, in a server": {
			source: `createServer(async (path, reply) => {
	try { reply(await load()); emitter.on('end', async () => { await upload(path); }); } catch { reply(path); }
});`,
			promises: []string{"async () => { await upload(path); }"},
		},
		"to a function of ours": {
			source:   `button.onpress = async () => { try { later(risky); await load(); } catch { names.pop(); } };`,
			promises: []string{"risky"},
		},
		"to a new promise": {
			source: `button.onpress = async () => {
	try { await new Promise<void>(async (done) => { await load(); done(); }); } catch { names.pop(); }
};`,
			promises: []string{"async (done) => { await load(); done(); }"},
		},
		"two of them": {
			source:   `setInterval(async () => { try { names.forEach(risky); later(risky); } catch { names.pop(); } }, 20);`,
			promises: []string{"risky", "risky"},
		},
		"in one handed on, which catches the rest": {
			source: `setInterval(async () => {
	try { emitter.on('a', async () => { try { later(risky); } catch { names.pop(); } }); } catch { names.pop(); }
}, 20);`,
			promises: []string{"risky"},
		},
		"in a function called there": {
			source: `const sendAll = async () => { try { names.forEach(risky); await load(); } catch { names.pop(); } };
setInterval(() => sendAll(), 20);`,
			promises: []string{"risky"},
		},
	})
}

// TestAFunctionIsReportedForMoreThanWhatItHandsOn: anything else that may get out is the function's own, and is said
// of it.
func TestAFunctionIsReportedForMoreThanWhatItHandsOn(test *testing.T) {
	test.Parallel()
	runPromiseHandedOnRows(test, rule_testing.GuardOnEverywhere, "", map[string]promiseHandedOnRow{
		"a wait beside it": {
			source: `button.onpress = async () => { try { names.forEach(risky); } catch { names.pop(); } await load(); };`,
			promises: []string{
				"async () => { try { names.forEach(risky); } catch { names.pop(); } await load(); }", "risky",
			},
		},
		"an answer": {
			source: `button.onpress = async () => { try { names.forEach(risky); return true; } catch { return false; } };`,
			promises: []string{
				"async () => { try { names.forEach(risky); return true; } catch { return false; } }", "risky",
			},
		},
		"to a timer that takes any Function": {
			source: `declare function after(run: string | Function, time: number): number;
button.onpress = async () => { try { after(risky, 20); } catch { names.pop(); } };`,
			promises: []string{"async () => { try { after(risky, 20); } catch { names.pop(); } }"},
		},
		"one it reports and one it doesn't": {
			source: `button.onpress = async () => { try { later(risky); later(risky as () => void); } catch { names.pop(); } };`,
			promises: []string{
				"async () => { try { later(risky); later(risky as () => void); } catch { names.pop(); } }", "risky",
			},
		},
		"asserted to give nothing back": {
			source:   `button.onpress = async () => { try { later(risky as () => void); } catch { names.pop(); } };`,
			promises: []string{"async () => { try { later(risky as () => void); } catch { names.pop(); } }"},
		},
	})
}

// TestAFunctionHandedOnInAFinally: a `finally` whose promise nobody takes is judged by the failures of its function
// alone, and a function that one hands on is asked about in the same way.
func TestAFunctionHandedOnInAFinally(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		source   string
		promises []string
	}{
		"the rule speaks at it": {
			`load().catch(show).finally(async () => { try { names.forEach(save); } catch { show(''); } });`,
			[]string{"save"},
		},
		"the rule doesn't": {
			`declare function after(run: string | Function, time: number): number;
load().catch(show).finally(async () => { try { after(save, 20); } catch { show(''); } });`,
			[]string{"async () => { try { after(save, 20); } catch { show(''); } }"},
		},
		"and more gets out": {
			`load().catch(show).finally(async () => { try { names.forEach(save); } catch { show(''); } await save(); });`,
			[]string{"async () => { try { names.forEach(save); } catch { show(''); } await save(); }", "save"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			runLibraryCallsRow(test, row.source, libraryCallsSettings{}, libraryCallsReported{promises: row.promises})
		})
	}
}

// TestAFunctionHandedOnWhereTheRuleDoesNotLook: told not to look at arguments, no-misused-promises says nothing at the
// function handed on. So it says it of the one around it, and strict-void-return speaks at the argument.
func TestAFunctionHandedOnWhereTheRuleDoesNotLook(test *testing.T) {
	test.Parallel()
	const source = `button.onpress = async () => { try { names.forEach(risky); } catch { names.pop(); } };`
	const outer = "async () => { try { names.forEach(risky); } catch { names.pop(); } }"
	runPromiseHandedOnRows(test, rule_testing.GuardOnEverywhere, `{"checksVoidReturn": {"arguments": false}}`,
		map[string]promiseHandedOnRow{
			"arguments": {source: source, promises: []string{outer}, voids: []string{"risky"}},
		})
	runPromiseHandedOnRows(test, rule_testing.GuardOnEverywhere, `{"checksVoidReturn": {"variables": false}}`,
		map[string]promiseHandedOnRow{
			// That rule points at the head of a function.
			"variables": {source: source, promises: []string{"risky"}, voids: []string{"async ()"}},
		})
}

// TestAFunctionHandedToACallThatNeverRunsIt: taking a listener away or looking for one starts nothing, so nothing gets
// out by it, and the function around the call is left alone even where no-misused-promises is told not to look at
// arguments. A call that may run it is held against that function there, whatever its name.
func TestAFunctionHandedToACallThatNeverRunsIt(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		call string
		runs bool
	}{
		"Node's off": {`emitter.off('end', save);`, false},
		// For an event the DOM knows by name, a listener's type gives back `any`, and nothing is handed on there.
		"the DOM's removeEventListener": {`button.removeEventListener('other', save);`, false},
		"a set's delete":                {`new Set<() => void>().delete(save);`, false},
		"Node's on":                     {`emitter.on('end', save);`, true},
		"an off of ours":                {`own.off('end', save);`, true},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			outer := `async () => { try { ` + row.call + ` await load(); } catch (error) { show(error); } }`
			source := `import { doorbell } from 'doorbell'; doorbell.onpress = ` + outer + `;`
			var told libraryCallsReported
			var untold libraryCallsReported
			if row.runs {
				told = libraryCallsReported{promises: []string{"save"}}
				untold = libraryCallsReported{promises: []string{outer}, voids: []string{"save"}}
			}
			runLibraryCallsRow(test, source, libraryCallsSettings{}, told)
			runLibraryCallsRow(test, source,
				libraryCallsSettings{promisesOptions: `{"checksVoidReturn": {"arguments": false}}`}, untold)
		})
	}
}

// TestAnAssertedFunctionHandedToACall: asserted to give nothing back, a function handed on is no place
// no-misused-promises looks at, whatever its options. So the function around the call answers for it where the call may
// run it, and nobody has to where the call never does.
func TestAnAssertedFunctionHandedToACall(test *testing.T) {
	test.Parallel()
	for method, isReported := range map[string]bool{"off": false, "on": true} {
		test.Run(method, func(test *testing.T) {
			test.Parallel()
			outer := `async () => { try { emitter.` + method + `('end', save as () => void); await load(); } ` +
				`catch (error) { show(error); } }`
			var want libraryCallsReported
			if isReported {
				want.promises = []string{outer}
			}
			runLibraryCallsRow(test, `import { doorbell } from 'doorbell'; doorbell.onpress = `+outer+`;`,
				libraryCallsSettings{}, want)
		})
	}
}

// TestAFunctionHandedOnWithNoPromiseRule: with no-misused-promises off, strict-void-return speaks of each function that
// gives back what nobody wants. It doesn't ask whether anything is lost, so both are its own to report.
func TestAFunctionHandedOnWithNoPromiseRule(test *testing.T) {
	test.Parallel()
	runPromiseHandedOnRows(test, rule_testing.GuardOffHere, "", map[string]promiseHandedOnRow{
		"both": {
			source: `button.onpress = async () => { try { names.forEach(risky); } catch { names.pop(); } };`,
			voids:  []string{"async ()", "risky"},
		},
	})
}
