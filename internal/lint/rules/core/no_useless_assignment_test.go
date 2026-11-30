package core

import (
	"fmt"
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

// noUselessAssignmentFile is where the fixtures pretend to live. The .tsx extension matters: the
// last nine upstream fail inputs are JSX and do not parse as .ts.
const noUselessAssignmentFile = "/repository/source/Component.tsx"

// TestNoUselessAssignmentSurvey measures this port against the whole imported corpus and prints the
// gap rather than hiding it.
//
// This is deliberately a report and not an assertion, because this port covers a stated subset of
// what upstream reports and pinning the full corpus green would mean either claiming coverage it
// does not have or deleting the cases that show the boundary. The two assertions that follow are
// the contract; this one is the map. It fails only on a false positive, which is the direction that
// costs a reader trust.
func TestNoUselessAssignmentSurvey(test *testing.T) {
	test.Parallel()

	falsePositives := 0
	for index, source := range noUselessAssignmentUpstreamPass {
		result := rule_testing.RunTyped(test, NoUselessAssignment, noUselessAssignmentFile, source)
		if len(result.Diagnostics) != 0 {
			falsePositives++
			test.Errorf("clean upstream case %d reported %d findings; upstream reports none\n%s",
				index, len(result.Diagnostics), source)
		}
	}

	caught, expected := 0, 0
	for _, entry := range noUselessAssignmentUpstreamFail {
		result := rule_testing.RunTyped(test, NoUselessAssignment, noUselessAssignmentFile, entry.source)
		expected += entry.count
		if len(result.Diagnostics) > entry.count {
			test.Errorf("failing upstream case reported %d findings against upstream's %d, which is a "+
				"false positive on an input upstream already bounds\n%s",
				len(result.Diagnostics), entry.count, entry.source)
		}
		caught += len(result.Diagnostics)
	}
	test.Logf("upstream corpus: %d/%d diagnostics reproduced, %d false positives on %d clean cases",
		caught, expected, falsePositives, len(noUselessAssignmentUpstreamPass))
}

// TestNoUselessAssignmentFires pins every one of upstream's 43 failing inputs, at upstream's own
// per-input diagnostic count.
//
// It used to carry a hand-listed subset of 27 indices, because the inverted implementation matched
// only those. The liveness pass matches all of them, so the list is gone and the loop runs the whole
// corpus: an exception list that is empty is better deleted than kept at zero length, and a later
// regression now fails on the input it broke rather than slipping through an index nobody updated.
//
// Read from the imported corpus rather than retyped, so the assertion and the survey cannot drift,
// and the expected count is the same snapshot-derived number the survey uses. This is stronger than
// the survey's "does not exceed": it is a claim of exact agreement on every input.
func TestNoUselessAssignmentFires(test *testing.T) {
	test.Parallel()

	for index := range noUselessAssignmentUpstreamFail {
		entry := noUselessAssignmentUpstreamFail[index]
		test.Run(fmt.Sprintf("upstream fail %d", index), func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, NoUselessAssignment, noUselessAssignmentFile, entry.source)
			wantIds := make([]string, entry.count)
			for position := range wantIds {
				wantIds[position] = "noUselessAssignment"
			}
			rule_testing.ExpectFindings(test, result, wantIds...)
		})
	}
}

// TestNoUselessAssignmentStaysSilent pins every clean case upstream carries.
//
// These are the cases that catch this port rather than confirm it. Four exist only to pin the
// captured-read guard, three only to pin the try-block guard, three only the self-referential
// right-hand side, and several the exported-binding guard, and every one of them reported a finding
// at some point while this was being written.
func TestNoUselessAssignmentStaysSilent(test *testing.T) {
	test.Parallel()

	for index, source := range noUselessAssignmentUpstreamPass {
		test.Run(fmt.Sprintf("upstream pass %d", index), func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test,
				rule_testing.RunTyped(test, NoUselessAssignment, noUselessAssignmentFile, source))
		})
	}
}

// TestNoUselessAssignmentPointsAtTheIdentifier asserts where the finding lands and what it says.
//
// Message ids and counts cannot see either. Upstream underlines the assignment target alone, one
// character wide in its snapshot, not the statement and not the right-hand side, and a rule pointing
// at the whole statement passes every assertion above while being wrong about the only thing a
// reader looks at. Asserted for a declarator, a plain assignment, and a compound assignment,
// because the three take different paths through `writeTargetOf`.
func TestNoUselessAssignmentPointsAtTheIdentifier(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantText   []string
	}{
		{
			name:       "a plain reassignment underlines the target",
			sourceText: "function f() {\n\tlet value = 1;\n\tuse(value);\n\tvalue = 2;\n}",
			wantText:   []string{"value"},
		},
		{
			name:       "a declarator underlines the name and not the initializer",
			sourceText: "function f() {\n\tlet value = 1;\n\tvalue = 2;\n\tuse(value);\n}",
			wantText:   []string{"value"},
		},
		{
			// Written wrong the first time and corrected by the rule rather than the other way
			// round: with a `use(value)` at the end only `value = 2` is dead, because `value = 3`
			// is the one that gets read. Both writes are dead only when nothing reads after them,
			// which is what this case now says.
			name:       "two dead writes each underline their own target",
			sourceText: "function f() {\n\tlet value = 1;\n\tuse(value);\n\tvalue = 2;\n\tvalue = 3;\n}",
			wantText:   []string{"value", "value"},
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, NoUselessAssignment, noUselessAssignmentFile, testCase.sourceText)
			if len(result.Diagnostics) != len(testCase.wantText) {
				test.Fatalf("got %d findings, want %d", len(result.Diagnostics), len(testCase.wantText))
			}
			for position, diagnostic := range result.Diagnostics {
				reported := testCase.sourceText[diagnostic.Range.Pos():diagnostic.Range.End()]
				if reported != testCase.wantText[position] {
					test.Errorf("finding %d underlines %q, want %q", position, reported, testCase.wantText[position])
				}
				// Asserted by equality rather than by containment. A predicate weaker than the
				// property it guards is not a guard, and a substring check on an interpolated
				// message has shipped a doubled character in this tree before.
				if diagnostic.Message.Id != messageNoUselessAssignment.Id {
					test.Errorf("finding %d has id %q, want %q",
						position, diagnostic.Message.Id, messageNoUselessAssignment.Id)
				}
				if diagnostic.Message.Description != messageNoUselessAssignment.Description {
					test.Errorf("finding %d renders a description this rule does not define", position)
				}
			}
		})
	}
}

// TestNoUselessAssignmentNeedsTheTypedHarness makes a revert to the plain harness fail loudly.
//
// This rule declares NeedsTypeChecker, and the untyped harness hands it a nil checker. The rule
// returns early on that, so every clean case above would pass vacuously and every firing case would
// fail in a way that reads like a rule bug rather than a harness one. Asserting the difference
// directly means the two failure modes cannot be confused.
func TestNoUselessAssignmentNeedsTheTypedHarness(test *testing.T) {
	test.Parallel()

	source := "function f() {\n\tlet value = 1;\n\tuse(value);\n\tvalue = 2;\n}"

	if !NoUselessAssignment.NeedsTypeChecker {
		test.Fatal("the rule no longer declares NeedsTypeChecker, so the fixtures below assert nothing")
	}
	if findings := len(
		rule_testing.RunTyped(test, NoUselessAssignment, noUselessAssignmentFile, source).Diagnostics,
	); findings != 1 {
		test.Fatalf("the typed harness produced %d findings, want 1", findings)
	}
	if findings := len(
		rule_testing.Run(test, NoUselessAssignment, noUselessAssignmentFile, source).Diagnostics,
	); findings != 0 {
		test.Errorf("the untyped harness produced %d findings; it hands a nil checker, so this rule "+
			"is silent there and a fixture using it would pass vacuously", findings)
	}
}

// TestNoUselessAssignmentBoundary states in executable form what this port does not cover.
//
// Upstream reports every case below and this port does not. They are here so the boundary is a
// measured, failing-loudly-if-it-moves fact rather than a sentence in a doc comment, and so that a
// later porter extending the rule sees immediately which of these they have picked up. Each is a
// silent miss, never a wrong report, which is the direction a partial port should miss in.
func TestNoUselessAssignmentBoundary(test *testing.T) {
	test.Parallel()

	recovered := []struct {
		name  string
		why   string
		index int
	}{
		{
			"an update expression",
			"the graph emits a real store for the increment, judged before the load half puts the bit back",
			15,
		},
		{
			"a destructuring assignment target",
			"the graph places a pattern element's write where it happens, so no flow node has to line up",
			17,
		},
		{
			"a write inside a try block",
			"still never reported itself, but it now kills the earlier write it overwrites",
			26,
		},
		{
			"a self-referential write chain",
			"the graph emits the right-hand read before the store, so no reordering is needed",
			30,
		},
		{"a destructuring declarator", "the declarator is reached by walking up through the binding pattern", 33},
	}

	for _, entry := range recovered {
		test.Run(entry.name, func(test *testing.T) {
			test.Parallel()
			imported := noUselessAssignmentUpstreamFail[entry.index]
			result := rule_testing.RunTyped(test, NoUselessAssignment, noUselessAssignmentFile, imported.source)
			if len(result.Diagnostics) != imported.count {
				test.Fatalf("got %d findings, want upstream's %d; this shape was declined by the "+
					"inverted implementation and is recovered because %s",
					len(result.Diagnostics), imported.count, entry.why)
			}
		})
	}
}

// TestNoUselessAssignmentConditionalWritesDoNotKill is the regression for the false positive the
// inverted implementation shipped, and it is the most important test in this file.
//
// A write inside an `if` with no `else` does not run on every path, so it cannot kill an earlier
// write: on the path where the branch is skipped, the earlier value is what a later read observes.
// The inversion expressed the kill as a barrier in the flow graph rather than as a per-path bit, and
// a barrier stops the backward walk regardless of which path it sits on, so the earlier write looked
// dead.
//
// Measured rather than reasoned. Against the real tree this cost 34 findings at 34 locations, every
// one of them wrong, and the shape is the commonest one there is: an accumulator seeded before a
// search. Variables named closestDistance, minimumDistance, bestDistanceSquared, sign and task were
// all condemned at their initializers. The release binary reports nothing on any of the twenty three
// files involved, with a control case in the same invocation firing to prove the rule was running.
//
// No imported case could see it: upstream's corpus writes the shape only with an else arm present,
// where the kill is real and both implementations agree.
func TestNoUselessAssignmentConditionalWritesDoNotKill(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantCount  int
	}{
		{
			// The exact shape from ColorConverter.ts, which the inverted implementation reported at
			// the initializer. Both arms write, but neither is guaranteed, so the initializer is
			// live on the path where the chain falls through.
			name:       "an if/else-if chain with no final else keeps the initializer live",
			sourceText: "function f(sector: number, chroma: number, mid: number) {\n\tlet red = 0;\n\tif (sector < 1) { red = chroma; }\n\telse if (sector < 2) { red = mid; }\n\treturn red;\n}",
			wantCount:  0,
		},
		{
			// The accumulator shape, seeded then conditionally improved inside a loop.
			name:       "a loop accumulator seeded before a conditional update stays live",
			sourceText: "function f(points: number[], target: number) {\n\tlet best = Infinity;\n\tfor (const point of points) {\n\t\tconst d = Math.abs(point - target);\n\t\tif (d < best) { best = d; }\n\t}\n\treturn best;\n}",
			wantCount:  0,
		},
		{
			// A single guarded write, the smallest form of the same mistake.
			name:       "a single guarded write does not kill the initializer",
			sourceText: "function f(c: boolean) {\n\tlet v = 1;\n\tif (c) { v = 2; }\n\treturn v;\n}",
			wantCount:  0,
		},
		{
			// An update loads before it stores, so the load keeps the earlier write live. Measured
			// against the release binary, which is silent on this input while a control in the same
			// invocation fires. The mutation that clears the bit here instead of setting it survived
			// the whole imported corpus and every other fixture in this file, because no upstream
			// case writes a compound assignment whose target was written before it.
			name:       "a compound assignment keeps the earlier write live",
			sourceText: "function f() {\n\tlet v = 1;\n\tv += 1;\n\tg(v);\n}",
			wantCount:  0,
		},
		{
			// The same property through the other update spelling, which reaches the same arm by a
			// different branch of occurrenceKindOf.
			name:       "an increment keeps the earlier write live",
			sourceText: "function f() {\n\tlet v = 1;\n\tv++;\n\tg(v);\n}",
			wantCount:  0,
		},
		{
			// The other half of the same arm: an update's store is a candidate, so a trailing
			// compound assignment nothing reads is reported. Without this the two cases above would
			// also pass a rule that had stopped judging updates entirely.
			name:       "a trailing compound assignment nothing reads is reported",
			sourceText: "function f() {\n\tlet v = 1;\n\tg(v);\n\tv += 1;\n}",
			wantCount:  1,
		},
		{
			// The control: with both arms writing, the initializer really is dead on every path and
			// upstream reports it. Without this case the three above would also pass a rule that had
			// simply stopped reporting initializers at all.
			name:       "a write on every arm does kill the initializer",
			sourceText: "function f(c: boolean) {\n\tlet v = 1;\n\tif (c) { v = 2; } else { v = 3; }\n\treturn v;\n}",
			wantCount:  1,
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, NoUselessAssignment, noUselessAssignmentFile, testCase.sourceText)
			if len(result.Diagnostics) != testCase.wantCount {
				test.Fatalf("got %d findings, want %d", len(result.Diagnostics), testCase.wantCount)
			}
		})
	}
}

// TestNoUselessAssignmentSelfReferentialWritesStayLive covers the interaction between the two
// mechanisms that decide liveness, which no upstream case exercises together.
//
// A write blocks the backward walk, and a read on a write's own right-hand side is exempt from that
// write's block because it evaluates first. Those two rules meet whenever a self-referential write
// follows other writes, and the cases below are the ones that separate a correct implementation from
// three plausible wrong ones. Every input here was constructed while hunting a surviving mutant, and
// the second one is the reason the mutant mattered: an attempted simplification that started the
// walk one step back instead of copying the blocker set passed the entire imported corpus, passed
// six of these seven, and reported two false positives on this one.
func TestNoUselessAssignmentSelfReferentialWritesStayLive(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantCount  int
	}{
		{
			// `v = 1` is read on the path where the branch does not run, and `v = 9` is read on the
			// path where it does, so both are live. A walk that lifts every barrier rather than the
			// one on the read's own assignment reports both.
			name:       "a branch write and a self-referential write both stay live",
			sourceText: "function f() {\n\tlet v = 0;\n\tuse(v);\n\tv = 1;\n\tif (c) { v = 9; }\n\tv = v + 1;\n\tuse(v);\n}",
			wantCount:  0,
		},
		{
			// `v = 1` is killed by `v = 2` before the self-referential read can observe it, so the
			// exemption must not rescue it. One finding, on `v = 1`.
			name:       "a write killed before a self-referential read is still dead",
			sourceText: "function f() {\n\tlet v = 0;\n\tuse(v);\n\tv = 1;\n\tv = 2;\n\tv = v + v;\n\tuse(v);\n}",
			wantCount:  1,
		},
		{
			// Chained self-references each read the previous value, so nothing here is dead.
			name:       "chained self-referential writes are all live",
			sourceText: "function f() {\n\tlet v = 0;\n\tuse(v);\n\tv = 1;\n\tv = v + 1;\n\tv = v + 2;\n\tuse(v);\n}",
			wantCount:  0,
		},
		{
			// The value is copied out before being overwritten, so the copy keeps the write live
			// even though the later self-referential write does not read it directly.
			name:       "a value copied out before being overwritten stays live",
			sourceText: "function f() {\n\tlet v = 0;\n\tuse(v);\n\tv = 1;\n\tlet t = v;\n\tv = 2;\n\tv = v + t;\n\tuse(v);\n}",
			wantCount:  0,
		},
		{
			// The self-referential read sits inside a conditional expression, so it carries a flow
			// node distinct from the assignment's own. Two attempted simplifications of the
			// exemption both passed the entire imported corpus and both over-reported here, one by
			// starting the walk a step back and one by matching the read's flow node against the
			// assignment's for equality. This case is the cheapest thing in the file that can see
			// either mistake.
			name:       "a self-referential read inside a conditional keeps the write live",
			sourceText: "function f() {\n\tlet v = 0;\n\tuse(v);\n\tv = 1;\n\tv = c ? v : 0;\n\tuse(v);\n}",
			wantCount:  0,
		},
		{
			// The same shape with a branch in between, which is where the first simplification
			// produced two findings against zero.
			name:       "a conditional self-reference after a branch write keeps both live",
			sourceText: "function f() {\n\tlet v = 0;\n\tuse(v);\n\tv = 1;\n\tif (c) { v = 2; }\n\tv = c ? v : 0;\n\tuse(v);\n}",
			wantCount:  0,
		},
		{
			// A loop body may run zero times, so a write inside it never kills a write before it.
			// The inverted implementation answered one here and this test asserted that answer;
			// both were wrong. Measured against the release binary, which reports nothing on this
			// input while a control case in the same invocation fires, so the silence is the rule
			// declining rather than the rule being absent. The corrected expectation is what the
			// liveness pass produces, because the loop-exit edge carries the pre-loop value to
			// `use(v)` untouched.
			name:       "a write before a loop that may not run stays live",
			sourceText: "function f() {\n\tlet v = 0;\n\tuse(v);\n\tv = 1;\n\tfor (let i = 0; i < 2; i++) {\n\t\tv = 5;\n\t\tv = v + 1;\n\t}\n\tuse(v);\n}",
			wantCount:  0,
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, NoUselessAssignment, noUselessAssignmentFile, testCase.sourceText)
			if len(result.Diagnostics) != testCase.wantCount {
				test.Fatalf("got %d findings, want %d", len(result.Diagnostics), testCase.wantCount)
			}
		})
	}
}

// TestNoUselessAssignmentShorthandPropertyIsARead covers the defect the imported corpus could not
// see and the dry run found immediately.
//
// A shorthand property (`return { v }`) resolves through GetSymbolAtLocation to the property's own
// symbol rather than to the variable it reads, so the read lands under a symbol nothing else
// touches and every write to the variable looks dead. Upstream's corpus contains no shorthand at
// all, so all 71 clean cases stayed green while the rule produced 223 false positives against the
// real tree, 50 of them in a single file. The findings count went from 257 to 34 when this was
// fixed, which is the ratio that makes this the most valuable test in the file.
func TestNoUselessAssignmentShorthandPropertyIsARead(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantCount  int
	}{
		{
			name:       "a shorthand property in a returned object reads the variable",
			sourceText: "function f(k) {\n\tlet v;\n\tif (k) { v = 1; } else { v = 2; }\n\treturn { v };\n}",
			wantCount:  0,
		},
		{
			// The shape found in the tree: an uninitialized declaration, writes in every switch
			// branch, and a shorthand read after. Fifty findings in one file came from this.
			name:       "switch branches feeding a shorthand property are all live",
			sourceText: "function f(k) {\n\tlet v;\n\tswitch (k) {\n\t\tcase 1: v = 1; break;\n\t\tdefault: v = 2; break;\n\t}\n\treturn { v };\n}",
			wantCount:  0,
		},
		{
			// The control: the same code with a plain read was already correct, which is why the
			// defect was invisible to everything except a shorthand.
			name:       "the same shape with a plain read was never affected",
			sourceText: "function f(k) {\n\tlet v;\n\tif (k) { v = 1; } else { v = 2; }\n\treturn v;\n}",
			wantCount:  0,
		},
		{
			// A shorthand does not make every write live: this one is still overwritten before the
			// shorthand read, so treating shorthand as a read must not become a blanket amnesty.
			name:       "a write killed before a shorthand read is still dead",
			sourceText: "function f() {\n\tlet v = 0;\n\tuse(v);\n\tv = 1;\n\tv = 2;\n\treturn { v };\n}",
			wantCount:  1,
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, NoUselessAssignment, noUselessAssignmentFile, testCase.sourceText)
			if len(result.Diagnostics) != testCase.wantCount {
				test.Fatalf("got %d findings, want %d", len(result.Diagnostics), testCase.wantCount)
			}
		})
	}
}

// TestNoUselessAssignmentSwitchFlow pins the control flow shapes a switch produces, which the
// imported corpus does not cover at all and which the real tree is full of.
func TestNoUselessAssignmentSwitchFlow(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantCount  int
	}{
		{
			name:       "every case breaking to a later read keeps its write live",
			sourceText: "function f(k) {\n\tlet v = 0;\n\tuse(v);\n\tswitch (k) {\n\t\tcase 1:\n\t\t\tv = 1;\n\t\t\tbreak;\n\t\tcase 2:\n\t\t\tv = 2;\n\t\t\tbreak;\n\t}\n\tuse(v);\n}",
			wantCount:  0,
		},
		{
			// Falling through means the first case's write is overwritten by the second before
			// anything reads it, so it is genuinely dead. One finding, and the shape that proves
			// the switch handling is doing real work rather than declining to look.
			name:       "a fallthrough write overwritten by the next case is dead",
			sourceText: "function f(k) {\n\tlet v = 0;\n\tuse(v);\n\tswitch (k) {\n\t\tcase 1:\n\t\t\tv = 1;\n\t\tcase 2:\n\t\t\tv = 2;\n\t}\n\tuse(v);\n}",
			wantCount:  1,
		},
		{
			name:       "a branch nested inside a case keeps both arms live",
			sourceText: "function f(k) {\n\tlet v = 0;\n\tuse(v);\n\tswitch (k) {\n\t\tcase 1:\n\t\t\tif (c) { v = 1; } else { v = 9; }\n\t\t\tbreak;\n\t}\n\tuse(v);\n}",
			wantCount:  0,
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, NoUselessAssignment, noUselessAssignmentFile, testCase.sourceText)
			if len(result.Diagnostics) != testCase.wantCount {
				test.Fatalf("got %d findings, want %d", len(result.Diagnostics), testCase.wantCount)
			}
		})
	}
}

// TestNoUselessAssignmentLeavesANeverReadBindingToNoUnusedVariables pins upstream's `is_used` guard on
// the shape that slipped past it.
//
// ESLint's rule says it "will not report variables that are never read", leaving them to
// `no-unused-vars`, so a binding nothing reads gets one finding there and none here. cohere carried
// the same guard and still reported every write to `let provenance: string;` in
// `modules/finance/FinancePositionCommandLineInterface.ts` (three writes, beside the one
// `no-unused-vars` finding), because a declarator with no initializer is classified as a read for
// the liveness pass's sake and that classification was reused to decide whether the binding is
// read at all. It is not a read; it only errs safe inside the dataflow.
//
// Both directions: the uninitialized never-read binding is silent, and the same binding read once
// after a dead write still reports that write, so the guard cannot be swallowing the rule.
func TestNoUselessAssignmentLeavesANeverReadBindingToNoUnusedVariables(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantCount  int
	}{
		{
			name:       "an uninitialized binding written on every branch and never read",
			sourceText: "function accountLine(valued: boolean): string {\n\tlet provenance: string;\n\tif (valued) {\n\t\tprovenance = 'valued';\n\t} else {\n\t\tprovenance = 'unvalued';\n\t}\n\treturn 'line';\n}",
			wantCount:  0,
		},
		{
			name:       "an uninitialized binding written twice and never read",
			sourceText: "function f(): void {\n\tlet v: number;\n\tv = 1;\n\tv = 2;\n}",
			wantCount:  0,
		},
		{
			name:       "the control: the same binding read once still reports the dead write",
			sourceText: "function f(): number {\n\tlet v: number;\n\tv = 1;\n\tv = 2;\n\treturn v;\n}",
			wantCount:  1,
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, NoUselessAssignment, noUselessAssignmentFile, testCase.sourceText)
			if len(result.Diagnostics) != testCase.wantCount {
				test.Errorf("got %d findings, want %d", len(result.Diagnostics), testCase.wantCount)
			}
		})
	}
}
