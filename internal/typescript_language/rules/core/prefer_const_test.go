package core

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// preferConstFile is where the fixtures pretend to live.
const preferConstFile = "/repository/source/PreferConst.ts"

// ESLint's prefer-const corpus is vendored whole in internal/typescript_language/registry's ESLint corpus, and
// TestCohereAgreesWithEsLintsCoreCorpus replays it with place, message id and fixed source.
// TestPreferConstAgreesWithEsLint holds the edges this port's own reading raised, with ESLint's
// verdict on each.
//
// The Fires and StaysSilent tables began as oxc's corpus, the plain and block 5 Tester blocks of
// `oxc/crates/oxc_linter/src/rules/eslint/prefer_const.rs` (its svelte, vue and astro blocks are not
// portable: this linter never sees those files). They now hold only the inputs neither of those
// carries, beside the write categories this port added on its own.

// TestPreferConstFires covers the one reporting input of oxc's that ESLint's corpus does not hold.
func TestPreferConstFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		findings   int
	}{
		{"an initializer that is undefined", "let foo = undefined;", 1},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, PreferConst, preferConstFile, testCase.sourceText)
			wantIds := make([]string, testCase.findings)
			for index := range wantIds {
				wantIds[index] = "preferConst"
			}
			rule_testing.ExpectFindings(test, result, wantIds...)
		})
	}
}

// TestPreferConstStaysSilent is where this rule earns its keep.
//
// The inversion note on PreferConst applies to every case here: this rule reports the absence of a
// write, so each of these is a write category that, if the rule fails to see it, becomes a false
// positive on correct code carrying a fix that breaks the file. They are not "cases upstream also
// declines"; they are the rule's entire safety margin.
func TestPreferConstStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		// Declared and never written: there is nothing to convert to, since `const` needs a value.
		{"a bare let with no write", "let x;"},

		// A write that reads the binding cannot be the one that initializes it.
		{"a compound assignment after the write", "let x; x = 0; x += 1;"},
		{"a self-referential reassignment", "let x; x = 0; x = x + 1;"},

		// Block 5: shapes upstream added as regressions.
		{
			"a write in a logical expression the return depends on",
			"function example() {\n  let value;\n  return someCheck() && (value = getValue());\n}\n",
		},
		{
			"a write inside an array literal argument",
			"let t;\nconst r = await Promise.race([ a(), (t = b()) ]);\nt.cancel();\n",
		},
		{
			"a write in a for condition with no initializer",
			"for (let match; (match = REGEX.exec(line)); ) {\n  handle(match);\n}",
		},
		{
			"the same with a type annotation",
			"for (let match: string[]; (match = REGEX.exec(line)); ) {\n  handle(match);\n}",
		},

		// Ours, not upstream's. Each covers a write category the task named and the imported corpus
		// does not separate, because upstream's semantic layer classifies them all as is_write()
		// and so never has to enumerate them.
		//
		// A rest element in a destructuring assignment target. Each carries an initializer, so seeing the
		// write is the only thing standing between correct code and a finding that rewrites it into a
		// const it then writes to. Without an initializer the same write is the one that initializes, and
		// ESLint reports it: those shapes are in TestPreferConstReportsADestructuringWrite.
		{"an initialized array rest target", "let w = 1; [...w] = [];"},
		{"an initialized object rest target", "let w = 1; ({...w} = {});"},
		{"an initialized rest after another element", "let w = 1; [a, ...w] = [];"},
		{"an initialized rest nested in a property value", "let w = 1; ({ x: [...w] } = {});"},

		// A parenthesis directly around the identifier, which is the shape the rule's own write
		// detector missed until the detector was lifted onto the shelf. Both are real writes: node
		// reports `w` holding [1,2] after `[...(w)] = [1,2]`, and the const form throws
		// `TypeError: Assignment to constant variable`. So the rule reporting these as convertible
		// proposed a fix that produces code which cannot run.
		//
		// The unparenthesized siblings just above were always correct, which is what made
		// this invisible: every fixture anyone thought to write used the bare form.
		{"an initialized parenthesized array rest target", "let w = 1; [...(w)] = [];"},
		{"an initialized parenthesized object rest target", "let w = 1; ({...(w)} = {});"},

		// A name written through a wrapper TypeScript erases, where the fix would make a `const` that throws when it
		// is written. ESLint with typescript-eslint's parser unwraps one `as`, `<T>` or `!`. It misses `satisfies` and
		// a cast inside a cast, and its own fix breaks those two programs, so they are departures.
		{"a write through a cast", "let count: unknown = 1; (count as unknown) = 2;"},
		{"a write through an angle-bracket cast", "let count: unknown = 1; (<unknown>count) = 2;"},
		{"a write through a non-null assertion", "let count: unknown = 1; count! = 2;"},
		{"a write through satisfies", "let count: unknown = 1; (count satisfies unknown) = 2;"},
		{"a write through a cast inside a cast", "let count: unknown = 1; ((count as unknown) as number) = 2;"},
		{"an increment through a cast", "let count: unknown = 1; (count as number)++;"},
		// A `let` with no initializer, whose one write is through a cast: ESLint is silent too, since the cast target
		// can't become a declaration's name.
		{"a first write through a cast", "let count: unknown; (count as unknown) = 2;"},

		// Departures from ESLint, which reads only the pattern's top level and lets a same-scope `var`,
		// function or import through, and an outer `let` nested below that level. Each fails toward
		// silence, since the declaration ESLint's finding invites would redeclare the name.
		{"a pattern writing a var too", "var v; let a; [a, v] = foo();"},
		{"a pattern writing a function too", "function g() {} let a; [a, g] = foo();"},
		{"a pattern writing an import too", "import { i } from 'm'; let a; [a, i] = foo();"},
		{"a nested pattern writing an outer let", "let o; { let a; [[o, a]] = foo(); }"},

		// A departure: ESLint's member test does not descend into an array's rest element, so it
		// reports `a` here and invites `const [a, ...o.p] = xs`, which does not parse.
		{"a pattern whose array rest is a property", "let a; [a, ...o.p] = xs;"},

		// A postfix update, the shape no_ex_assign was missing entirely until today.
		{"a postfix increment", "let w = 1; w++;"},
		{"a postfix decrement", "let w = 1; w--;"},
		{"a prefix decrement", "let w = 1; --w;"},

		// Logical assignment operators, which are writes and are newer than most corpora.
		{"a nullish assignment", "let w = 1; w ??= 2;"},
		{"a logical or assignment", "let w = 1; w ||= 2;"},
		{"a logical and assignment", "let w = 1; w &&= 2;"},

		// Writes from every nesting shape a callback can take.
		{"a write from an arrow function", "let w = 1; foo(() => { w = 2; });"},
		{"a write from a nested arrow", "let w = 1; foo(() => bar(() => { w = 2; }));"},
		{"a write from a method", "let w = 1; const o = { m() { w = 2; } };"},
		{"a write from a getter", "let w = 1; const o = { get g() { w = 2; return w; } };"},
		{"a write from a class method", "let w = 1; class C { m() { w = 2; } }"},
		{"a write from a catch block", "let w = 1; try {} catch (e) { w = 2; }"},
		{"a write from a finally block", "let w = 1; try {} finally { w = 2; }"},
		{"a write from a labeled block", "let w = 1; outer: { w = 2; }"},
		{"a write from a nested destructuring pattern", "let w = 1; ({a: {b: w}} = obj);"},
		{"a write from a doubly nested array pattern", "let w = 1; [[w]] = [[2]];"},
		{"a write with a default in a shorthand target", "let w = 1; ({w = 3} = obj);"},

		// An ambient declaration introduces no storage.
		{"an ambient let", "declare let w: number;"},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test,
				rule_testing.RunTyped(test, PreferConst, preferConstFile, testCase.sourceText))
		})
	}
}

// TestPreferConstIgnoreReadBeforeAssignOption covers the second option.
//
// Upstream's block 5 exists almost entirely for this option and carries both polarities of the same
// nine inputs, which is the strongest possible fixture shape: the same source must report with the
// option off and stay silent with it on, so a rule ignoring the option fails one half whichever way
// it errs.
func TestPreferConstIgnoreReadBeforeAssignOption(test *testing.T) {
	test.Parallel()

	ignoring := PreferConstOptions{IgnoreReadBeforeAssign: true}
	notIgnoring := PreferConstOptions{IgnoreReadBeforeAssign: false}

	// Both polarities of the same input, verbatim from block 5.
	bothWays := []struct {
		name       string
		sourceText string
		findings   int
	}{
		{"a read from a function declared earlier",
			"function square(n) { x * x }\nlet x = 5;\nconsole.log(square(4));", 1},
		{"a read from an arrow assigned earlier", "const fn = () => x;\nlet x = 5;", 1},
		{
			"a read from an inner function",
			"function outer() {\n  function inner() { return x; }\n  let x = 5;\n  return inner();\n}",
			1,
		},
		{"a read from a class method", "class C {\n  method() { return x; }\n}\nlet x = 5;", 1},
		{"a read from an async function", "async function fetchData() { return x; }\nlet x = 5;", 1},
		{"a read from a generator", "function* gen() { yield x; }\nlet x = 5;", 1},
		{
			"a read from the first of two functions",
			"function reader() { return x; }\nfunction setup() { console.log('setup'); }\nlet x = 5;",
			1,
		},
		{
			"a read from an arrow inside a static block",
			"class C {\n  static {\n    const fn = () => a;\n    let a = 1;\n  }\n}",
			1,
		},
	}

	for _, testCase := range bothWays {
		test.Run(testCase.name+", ignoring", func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.RunTypedWithOptions(test, PreferConst, preferConstFile,
				testCase.sourceText, ignoring))
		})
		test.Run(testCase.name+", not ignoring", func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedWithOptions(test, PreferConst, preferConstFile,
				testCase.sourceText, notIgnoring)
			wantIds := make([]string, testCase.findings)
			for index := range wantIds {
				wantIds[index] = "preferConst"
			}
			rule_testing.ExpectFindings(test, result, wantIds...)
		})
	}

	// A read after the declaration is not a read before assignment, so the option must not
	// suppress it. Upstream lists this one only under `ignoreReadBeforeAssign: false`, and it is
	// the case that stops the option from being implemented as "never report anything that is
	// read".
	test.Run("a read after the declaration reports either way", func(test *testing.T) {
		test.Parallel()
		source := "let x = 0; function foo() { bar(x); }"
		rule_testing.ExpectFindings(test, rule_testing.RunTypedWithOptions(test, PreferConst, preferConstFile,
			source, ignoring), "preferConst")
		rule_testing.ExpectFindings(test, rule_testing.RunTypedWithOptions(test, PreferConst, preferConstFile,
			source, notIgnoring), "preferConst")
	})

	// The uninitialized shape. Upstream declines this under the option because the read in `foo`
	// precedes the write, and reports it otherwise.
	test.Run("an uninitialized binding read before its write", func(test *testing.T) {
		test.Parallel()
		source := "let x; function foo() { bar(x); } x = 0;"
		rule_testing.ExpectClean(test, rule_testing.RunTypedWithOptions(test, PreferConst, preferConstFile,
			source, ignoring))
		rule_testing.ExpectFindings(test, rule_testing.RunTyped(test, PreferConst, preferConstFile, source),
			"preferConst")
	})

	// Upstream's static-block pair, both polarities.
	test.Run("a static block reading a later declaration", func(test *testing.T) {
		test.Parallel()
		source := "class C { static { a; } } let a = 1;"
		rule_testing.ExpectClean(test, rule_testing.RunTypedWithOptions(test, PreferConst, preferConstFile,
			source, ignoring))
		rule_testing.ExpectFindings(test, rule_testing.RunTyped(test, PreferConst, preferConstFile, source),
			"preferConst")
	})
}

// The Nexus tier runs prefer-const with ignoreReadBeforeAssign because of two values that reference
// each other: a timer whose callback settles a promise, and a settle function that clears the timer.
// Every spelling of that pair breaks one of prefer-const and no-use-before-define at their defaults.
// These are the two sites in ahra that held a disable for it (CodexAppServerClient.ts), reduced, so
// the tier's option is shown to clear exactly them while a plain never-reassigned let still reports.
func TestPreferConstIgnoreReadBeforeAssignClearsMutuallyReferencingTimers(test *testing.T) {
	test.Parallel()

	ignoring := PreferConstOptions{IgnoreReadBeforeAssign: true}
	sites := []struct {
		name       string
		sourceText string
	}{
		{"a finish function that clears the timer declared above it",
			"declare function connect(): Promise<void>;\n" +
				"export function open(milliseconds: number): Promise<void> {\n" +
				"    return new Promise((resolve, reject) => {\n" +
				"        let settled = false;\n" +
				"        let timeout: ReturnType<typeof setTimeout>;\n" +
				"        function finish(error?: Error): void {\n" +
				"            if(settled) return;\n" +
				"            settled = true;\n" +
				"            clearTimeout(timeout);\n" +
				"            if(error) reject(error);\n" +
				"            else resolve();\n" +
				"        }\n" +
				"        connect().then(() => finish(), finish);\n" +
				"        timeout = setTimeout(() => finish(new Error('timed out')), milliseconds);\n" +
				"    });\n" +
				"}\n"},
		{"a waiter whose methods clear the timer that filters it out",
			"export function waitFor(waiters: object[], milliseconds: number): Promise<string> {\n" +
				"    return new Promise((resolve, reject) => {\n" +
				"        let timeout: ReturnType<typeof setTimeout>;\n" +
				"        const waiter = {\n" +
				"            resolve(value: string) {\n" +
				"                clearTimeout(timeout);\n" +
				"                resolve(value);\n" +
				"            },\n" +
				"        };\n" +
				"        timeout = setTimeout(() => {\n" +
				"            waiters.splice(waiters.indexOf(waiter), 1);\n" +
				"            reject(new Error('timed out'));\n" +
				"        }, milliseconds);\n" +
				"        waiters.push(waiter);\n" +
				"    });\n" +
				"}\n"},
	}
	for _, site := range sites {
		test.Run(site.name+", ignoring", func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.RunTypedWithOptions(test, PreferConst, preferConstFile,
				site.sourceText, ignoring))
		})
		test.Run(site.name+", not ignoring", func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, PreferConst, preferConstFile, site.sourceText)
			rule_testing.ExpectFindings(test, result, "preferConst")
			if reported := reportedTextOf(test, result, 0); reported != "timeout" {
				test.Errorf("reported %q, want the timer binding", reported)
			}
		})
	}

	// The option clears a read before the first write, not every let a closure reads.
	test.Run("a never-reassigned let still reports", func(test *testing.T) {
		test.Parallel()
		source := "export function delay(milliseconds: number): Promise<void> {\n" +
			"    let timeout = milliseconds * 2;\n" +
			"    return new Promise((resolve) => { setTimeout(resolve, timeout); });\n" +
			"}\n"
		rule_testing.ExpectFindings(test, rule_testing.RunTypedWithOptions(test, PreferConst, preferConstFile,
			source, ignoring), "preferConst")
	})
}

// reportedTextOf slices the source with a finding's own range.
//
// Brief step 8: ExpectFindings asserts message ids and count and nothing else, so a rule whose
// defect is where it points passes a complete fixture pair while being wrong. A clone shipped 187
// green fixtures over a rule whose findings all pointed at the wrong place.
func reportedTextOf(test *testing.T, result rule_testing.Result, index int) string {
	test.Helper()
	if index >= len(result.Diagnostics) {
		test.Fatalf("wanted diagnostic %d, got %d", index, len(result.Diagnostics))
	}
	finding := result.Diagnostics[index]
	return finding.SourceFile.Text()[finding.Range.Pos():finding.Range.End()]
}

// TestPreferConstReportsAtTheBinding asserts the span of a finding.
//
// The finding points at the bound identifier rather than at the `let` keyword or the whole
// declaration, which is what makes an `eslint-disable-next-line` above the declaration work and
// what makes a multi-binding pattern's findings distinguishable from each other. The corpus asserts
// the span of every shape ESLint writes; the comment row is one it does not.
func TestPreferConstReportsAtTheBinding(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		want       []string
	}{
		{"a plain binding", "let x = 1; foo(x);", []string{"x"}},
		// A declaration preceded by a comment. The finding must land on the identifier, not on the
		// comment: ReportNode anchors on the token rather than on Loc.Pos, and this is the shape
		// that would otherwise produce an unsuppressable finding.
		{"a binding under a comment", "/* note */ let x = 1; foo(x);", []string{"x"}},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, PreferConst, preferConstFile, testCase.sourceText)
			if len(result.Diagnostics) != len(testCase.want) {
				test.Fatalf("got %d findings, want %d", len(result.Diagnostics), len(testCase.want))
			}
			for index, want := range testCase.want {
				if got := reportedTextOf(test, result, index); got != want {
					test.Errorf("finding %d reported %q, want %q", index, got, want)
				}
			}
		})
	}
}

// TestPreferConstReportsAtTheWrite pins where an uninitialized binding's finding points in the one
// place the rule departs from ESLint on it.
//
// ESLint names the single write, since that is the line that becomes the declaration, and names the
// declaration instead when something reads the binding before the write. The corpus and the edge rows
// of TestPreferConstAgreesWithEsLint assert those offsets. The one shape they leave out is this
// departure, so it is asserted here, by offset counted off the literal.
func TestPreferConstReportsAtTheWrite(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		options    PreferConstOptions
		want       []int
	}{
		// A departure: ESLint leaves this, since a namespace body is not a block it knows, and reports
		// the initialized `let` in the same place. The write converts here as in any block.
		{"the write in a namespace", "namespace N { let x; x = 0; }", PreferConstOptions{}, []int{21}},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedWithOptions(test, PreferConst, preferConstFile, testCase.sourceText,
				testCase.options)
			if len(result.Diagnostics) != len(testCase.want) {
				test.Fatalf("got %d findings, want %d", len(result.Diagnostics), len(testCase.want))
			}
			for index, want := range testCase.want {
				if got := result.Diagnostics[index].Range.Pos(); got != want {
					test.Errorf("finding %d is at %d, want %d", index, got, want)
				}
			}
		})
	}
}

// TestPreferConstReportsADestructuringWrite covers a binding whose only write is a destructuring
// assignment that could become its declaration: `let a; ({a} = obj);` is `const {a} = obj;`.
//
// Each finding names the target inside the pattern, by offset. A pattern holding a name nothing
// declares is still convertible, as ESLint has it: `returnType` below would be declared by the new
// pattern, and a TypeScript file that writes an undeclared name already has a compile error to fix.
func TestPreferConstReportsADestructuringWrite(test *testing.T) {
	test.Parallel()

	allMode := PreferConstOptions{Destructuring: PreferConstDestructuringAll}
	cases := []struct {
		name       string
		sourceText string
		options    PreferConstOptions
		want       []int
	}{
		{"an object pattern", "let a; ({a} = obj);", PreferConstOptions{}, []int{9}},
		{"an array pattern", "let a; [a] = xs;", PreferConstOptions{}, []int{8}},
		{"an array default", "let a; [a = 0] = xs;", PreferConstOptions{}, []int{8}},
		{"a property value with a default", "let a; ({k: a = 0} = o);", PreferConstOptions{}, []int{12}},
		{"a shorthand with a default", "let a; ({a = 1} = o);", PreferConstOptions{}, []int{9}},
		{"two lets in one pattern", "let a, b; ({a, b} = obj);", PreferConstOptions{}, []int{12, 15}},
		{"two let statements in one pattern", "let a; let b; [a, b] = xs;", PreferConstOptions{}, []int{15, 18}},
		{"a nested pattern", "let a, b; [a, [b]] = xs;", PreferConstOptions{}, []int{11, 15}},
		{
			"a pattern holding an undeclared name",
			"let predicate; [, {foo:returnType, predicate}] = foo();",
			PreferConstOptions{},
			[]int{35},
		},
		{"a pattern inside a for-of body", "for (const b of c) { let a; ({a} = b); }", PreferConstOptions{}, []int{30}},

		// The rest shapes, which are writes the shelf's accessor once missed. Without an initializer
		// the rest write is the initializing one.
		{"an array rest target", "let w; [...w] = [];", PreferConstOptions{}, []int{11}},
		{"an object rest target", "let w; ({...w} = {});", PreferConstOptions{}, []int{12}},
		{"an array rest after an undeclared element", "let w; [a, ...w] = [];", PreferConstOptions{}, []int{14}},
		{"an object rest after an undeclared property", "let w; ({a, ...w} = {});", PreferConstOptions{}, []int{15}},
		{"a rest nested inside a property value", "let w; ({ x: [...w] } = {});", PreferConstOptions{}, []int{17}},
		{"a parenthesized array rest target", "let w; [...(w)] = [];", PreferConstOptions{}, []int{12}},
		{"a parenthesized object rest target", "let w; ({...(w)} = {});", PreferConstOptions{}, []int{13}},
		{"a rest after a hole", "let w; [, [...w]] = [];", PreferConstOptions{}, []int{14}},

		// Under "any" a pattern answers per binding, so the one written again stays a `let` and the
		// other reports. Under "all" the pattern moves into one declaration whole, or not at all.
		{"one binding written again, any", "let a, b; ({a, b} = obj); b = 0;", PreferConstOptions{}, []int{12}},
		{"one binding written again, all", "let a, b; ({a, b} = obj); b = 0;", allMode, nil},
		{"one binding initialized elsewhere, all", "let a; let b = 1; [a, b] = xs;", allMode, nil},
		{"every binding converts, all", "let a, b; ({a, b} = obj);", allMode, []int{12, 15}},
		{"a nested pattern where every binding converts, all", "let a, b; [a, [b]] = xs;", allMode, []int{11, 15}},
		{"an undeclared name beside the binding, all", "let a; [a, u] = xs;", allMode, []int{8}},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedWithOptions(test, PreferConst, preferConstFile, testCase.sourceText,
				testCase.options)
			if len(result.Diagnostics) != len(testCase.want) {
				test.Fatalf("got %d findings, want %d", len(result.Diagnostics), len(testCase.want))
			}
			for index, want := range testCase.want {
				if got := result.Diagnostics[index].Range.Pos(); got != want {
					test.Errorf("finding %d is at %d, want %d", index, got, want)
				}
				if len(result.Diagnostics[index].Fixes) != 0 {
					test.Errorf("finding %d offered a fix, and `const` cannot be spelled at a write", index)
				}
			}
		})
	}
}

// TestPreferConstFixesTheKeyword applies the repair and compares the resulting source.
//
// Brief step 8 again: never by comparing the fix's text, because a fix writing the right string
// over the wrong span passes a text comparison and is a real defect this tree has shipped.
//
// The repair is a fix rather than a suggestion because it preserves what the code means: the rule
// only fires where nothing reassigns the binding, so `const` is a strictly more accurate spelling
// of the same program. It stays a fix, not a suggestion, because there is exactly one valid answer.
func TestPreferConstFixesTheKeyword(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		want       string
	}{
		{"a plain binding", "let x = 1; foo(x);", "const x = 1; foo(x);\n"},
		// The keyword is located by skipping leading trivia rather than by taking the list's Pos,
		// which sits before the comment. Taking Pos would rewrite "/* note */" into "const note */",
		// and the span was checked directly rather than inferred from this passing: the fix lands on
		// [11,14) here and [8,11) under the line comment, which are the `let` in each.
		{"a binding under a comment", "/* note */ let x = 1; foo(x);", "/* note */ const x = 1; foo(x);\n"},
		{"a binding under a line comment", "// note\nlet x = 1; foo(x);", "// note\nconst x = 1; foo(x);\n"},
	}

	// The expectations carry a trailing newline because the harness normalizes what it writes to
	// disk before parsing it, appending one and trimming leading whitespace. That is a property of
	// the fixture harness rather than of the repair, and it is stated here because the first
	// execution of these fixtures read as nine fix defects and was none. An "extra spacing before
	// the keyword" case was dropped for the same reason: the harness trims the spacing away, so the
	// case asserted the harness rather than the rule.

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, PreferConst, preferConstFile, testCase.sourceText)
			rule_testing.ExpectFixedSource(test, result, testCase.want)
		})
	}
}

// TestPreferConstWithholdsTheFix covers the two conditions upstream puts on the repair.
//
// The finding is still reported in both; only the fix is withheld. That is the honest split: the
// diagnosis is correct and the repair needs a human to split the declaration.
func TestPreferConstWithholdsTheFix(test *testing.T) {
	test.Parallel()

	// A list where one declarator is reassigned. Rewriting the shared keyword would make the
	// reassigned one a const that is then written to, which is source that parses and does not
	// compile: the one failure the fix pass structurally cannot refuse.
	test.Run("a list where another declarator is written", func(test *testing.T) {
		test.Parallel()
		source := "let x = 'x', y = 'y'; x = 1"
		result := rule_testing.RunTyped(test, PreferConst, preferConstFile, source)
		rule_testing.ExpectFindings(test, result, "preferConst")
		if len(result.Diagnostics[0].Fixes) != 0 {
			test.Fatalf("offered a fix that would rewrite `x` into a const it then writes to")
		}
	})

	// The same list, its other declarator written through a cast, which the shared keyword would break as surely.
	test.Run("a list where another declarator is written through a cast", func(test *testing.T) {
		test.Parallel()
		source := "let x: unknown = 'x', y = 'y'; (x as unknown) = 1"
		result := rule_testing.RunTyped(test, PreferConst, preferConstFile, source)
		rule_testing.ExpectFindings(test, result, "preferConst")
		if reported := reportedTextOf(test, result, 0); reported != "y" {
			test.Fatalf("reported %q, want `y`, the one nothing writes", reported)
		}
		if len(result.Diagnostics[0].Fixes) != 0 {
			test.Fatalf("offered a fix that would rewrite `x` into a const a cast then writes to")
		}
	})

	// A list holding a declarator with no initializer. `const d;` does not parse.
	test.Run("a list holding an uninitialized declarator", func(test *testing.T) {
		test.Parallel()
		source := "let {a, b} = c, d;"
		result := rule_testing.RunTyped(test, PreferConst, preferConstFile, source)
		rule_testing.ExpectFindings(test, result, "preferConst", "preferConst")
		for index, finding := range result.Diagnostics {
			if len(finding.Fixes) != 0 {
				test.Fatalf("finding %d offered a fix producing `const ..., d;` which does not parse", index)
			}
		}
	})

	// An uninitialized declarator whose single write stands in for the initializer. `const x;` does
	// not parse and the write is a separate statement, so there is a finding and no fix.
	test.Run("an uninitialized binding written separately", func(test *testing.T) {
		test.Parallel()
		source := "let x; x = 0;"
		result := rule_testing.RunTyped(test, PreferConst, preferConstFile, source)
		rule_testing.ExpectFindings(test, result, "preferConst")
		if len(result.Diagnostics[0].Fixes) != 0 {
			test.Fatalf("offered a fix producing `const x;` which does not parse")
		}
	})
}

// The `let` rewrite retains its whole declaration, so the declaration takes one fix per pass, through
// the fix pass. A narrow keyword edit overlapped nothing: a declaration nested in another's initializer
// was rewritten with it in one pass where ESLint's one pass leaves it, and no-undef-init's removal of
// ` = undefined` beside it left `const total;`, which parses and does not compile (eslint/eslint#13899,
// #sxkq7wk). Two declarations side by side still go in one pass. Every expectation is ESLint's installed
// Linter's, one pass of its SourceCodeFixer and its verifyAndFix.
func TestPreferConstRetainsTheDeclaration(test *testing.T) {
	test.Parallel()
	preferConst := rule.Bind(PreferConst, rule.Given[PreferConstOptions]{})

	cases := []struct {
		name         string
		source       string
		rules        []rule.Bound
		wantOnePass  string
		wantFixpoint string
	}{
		{"a declaration nested in another's initializer",
			"let make = () => { let left = 1, right = 2; use(left, right) }\n",
			[]rule.Bound{preferConst},
			"const make = () => { let left = 1, right = 2; use(left, right) }\n",
			"const make = () => { const left = 1, right = 2; use(left, right) }\n"},
		{"beside no-undef-init on the same declaration",
			"let total = undefined;\nuse(total);\n",
			[]rule.Bound{preferConst, rule.Bind(NoUndefInit, rule.Given[rule.NoOptions]{})},
			"const total = undefined;\nuse(total);\n",
			"const total = undefined;\nuse(total);\n"},
		{"two declarations side by side",
			"let left = 1;\nlet right = 2;\nuse(left, right);\n",
			[]rule.Bound{preferConst},
			"const left = 1;\nconst right = 2;\nuse(left, right);\n",
			"const left = 1;\nconst right = 2;\nuse(left, right);\n"},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := fixedInOnePass(test, testCase.source, testCase.rules...); got != testCase.wantOnePass {
				test.Errorf("one pass left\n  %q\nwant\n  %q", got, testCase.wantOnePass)
			}
			if got := fixedThroughTheFixPass(test, testCase.source, testCase.rules...); got != testCase.wantFixpoint {
				test.Errorf("the fixpoint is\n  %q\nwant\n  %q", got, testCase.wantFixpoint)
			}
		})
	}
}

// TestPreferConstNeedsTheTypedHarness makes a revert to rule_testing.Run fail loudly.
//
// Brief step 9: a rule declaring NeedsTypeChecker gets a nil checker from the plain harness, goes
// completely silent, and every StaysSilent case then passes vacuously while every Fires case fails
// in a way that reads like a rule bug. This asserts the silence directly, so the failure names its
// own cause.
func TestPreferConstNeedsTheTypedHarness(test *testing.T) {
	test.Parallel()

	if !PreferConst.NeedsTypeChecker {
		test.Fatal("PreferConst stopped declaring NeedsTypeChecker; the fixtures below assume it")
	}
	rule_testing.ExpectClean(test, rule_testing.Run(test, PreferConst, preferConstFile, "let x = 1; foo(x);"))
	rule_testing.ExpectFindings(test,
		rule_testing.RunTyped(test, PreferConst, preferConstFile, "let x = 1; foo(x);"), "preferConst")
}

// TestPreferConstUsesNodeIdentityNotDeclarationKind is the trap from brief step 8b.
//
// Both anchors here are KindVariableDeclaration, so comparing the resolved declaration's kind
// instead of its identity cannot separate them at all. Under a kind comparison the inner write is
// seen as a write to the outer binding too, so the outer `a` is silenced and the finding count
// drops. Nothing in the imported corpus catches this, because upstream's shadow cases resolve to
// declarations that exit through a different path.
func TestPreferConstUsesNodeIdentityNotDeclarationKind(test *testing.T) {
	test.Parallel()

	// The outer `a` is never written and must report; the inner `a` is written and must not.
	result := rule_testing.RunTyped(test, PreferConst, preferConstFile, "let a = 1; { let a = 1; a = 2; }")
	rule_testing.ExpectFindings(test, result, "preferConst")
	if got := reportedTextOf(test, result, 0); got != "a" {
		test.Fatalf("reported %q, want the outer binding", got)
	}
	// The span pins which `a`: the outer one is at offset 4, the inner at offset 17.
	if position := result.Diagnostics[0].Range.Pos(); position != 4 {
		test.Fatalf("reported the `a` at offset %d, want the outer one at 4", position)
	}

	// The mirror image, so a rule that simply reports the first of two matching names fails one of
	// the pair whichever way it errs.
	mirror := rule_testing.RunTyped(test, PreferConst, preferConstFile, "let a = 1; a = 2; { let a = 1; foo(a); }")
	rule_testing.ExpectFindings(test, mirror, "preferConst")
	// Offset 24, counted off the literal rather than read back off the rule: `let a = 1; a = 2; { `
	// is twenty characters and `let ` is four more.
	if position := mirror.Diagnostics[0].Range.Pos(); position != 24 {
		test.Fatalf("reported the `a` at offset %d, want the inner one at 24", position)
	}
}

// TestPreferConstSeesRestTargets: a rest element in a destructuring assignment target is a write, which
// `ast.IsWriteAccess` reads as none. Missed, the fix would rewrite correct code into a const that is then
// written to.
func TestPreferConstSeesRestTargets(test *testing.T) {
	test.Parallel()

	// Initialized, so any write at all keeps the binding a `let`. Without an initializer the rest
	// write would be the one that initializes it, which is a conversion ESLint reports.
	written := []string{
		"let w = []; [...w] = [];",
		"let w = {}; ({...w} = {});",
		"let w = []; [a, ...w] = [];",
		"let w = {}; ({a, ...w} = {});",
		"let w = []; ({ x: [...w] } = {});",
		"let w = []; [, [...w]] = [];",
		"let w = []; for ([...w] of pairs) {}",
	}
	for _, source := range written {
		test.Run("written "+source, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.RunTyped(test, PreferConst, preferConstFile, source))
		})
	}

	// The control. A spread that is not an assignment target is a read, so these must still report:
	// without it, "treat every spread as a write" would pass the block above while silencing real
	// findings.
	notWritten := []struct {
		name       string
		sourceText string
	}{
		{"a spread argument", "let w = [1]; foo(...w);"},
		{"a spread into an array literal", "let w = [1]; const o = [...w];"},
		{"a spread into an object literal", "let w = {}; const o = {...w};"},
		{"a spread in a new expression", "let w = [1]; new Foo(...w);"},
	}
	for _, testCase := range notWritten {
		test.Run("read "+testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test,
				rule_testing.RunTyped(test, PreferConst, preferConstFile, testCase.sourceText), "preferConst")
		})
	}
}

// TestPreferConstDecodesItsOptions covers the path between a configuration file and the struct.
//
// The registration decodes with a plain json.Unmarshal, and `destructuring` arrives as the JSON
// string "any" or "all" against an int-backed field. Without an UnmarshalJSON the whole option
// object fails to decode and the rule falls back to its zero value, which happens to be "any": a
// project asking for "all" would silently get the other judgment with nothing reported anywhere.
// This asserts the decode directly so that a revert fails here rather than in a user's tree.
func TestPreferConstDecodesItsOptions(test *testing.T) {
	test.Parallel()

	decode := rule.DecodeOptionsInto[PreferConstOptions]()

	for _, testCase := range []struct {
		raw  string
		want PreferConstDestructuring
	}{
		{`{"destructuring":"any"}`, PreferConstDestructuringAny},
		{`{"destructuring":"all"}`, PreferConstDestructuringAll},
	} {
		decoded, decodeError := decode([]byte(testCase.raw))
		if decodeError != nil {
			test.Fatalf("decoding %s: %v", testCase.raw, decodeError)
		}
		if decoded.Destructuring != testCase.want {
			test.Fatalf("decoding %s gave destructuring %d, want %d", testCase.raw, decoded.Destructuring,
				testCase.want)
		}
	}

	decoded, decodeError := decode([]byte(`{"ignoreReadBeforeAssign":true}`))
	if decodeError != nil {
		test.Fatalf("decoding the boolean option: %v", decodeError)
	}
	if !decoded.IgnoreReadBeforeAssign {
		test.Fatal("ignoreReadBeforeAssign decoded as false")
	}

	// A typo is an error rather than a silent fallback to the default, which is the whole reason
	// the decoder exists.
	if _, decodeError := decode([]byte(`{"destructuring":"al"}`)); decodeError == nil {
		test.Fatal("a misspelled destructuring value decoded without complaint")
	}
}
