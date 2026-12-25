package typescript

import (
	"sort"
	"strconv"
	"testing"

	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// preferEnumInitializersFile names the fixture file. The rule reads no path and gates on no
// extension: upstream registers a bare TSEnumDeclaration visitor with no source-type test.
const preferEnumInitializersFile = "/repository/source/Direction.ts"

// preferEnumInitializersCaseName numbers a row so a failure names which one.
func preferEnumInitializersCaseName(index int) string {
	return "case" + strconv.Itoa(index)
}

// preferEnumInitializersSuggestion is one offered repair: what it says, and what it writes.
//
// Both halves are asserted because they can disagree. The description is interpolated text and the
// applied source is a range plus a replacement, so a suggestion can name the right value and write
// it over the wrong span, which reads as correct in every message assertion.
type preferEnumInitializersSuggestion struct {
	desc    string
	applied string
}

type preferEnumInitializersFinding struct {
	wantSpan        string
	wantMessage     string
	wantSuggestions []preferEnumInitializersSuggestion
}

// applyPreferEnumInitializersSuggestion rewrites source with one suggestion's fixes.
//
// The harness has no suggestion support at all: ExpectFixedSource covers fixes, and a rule shipping
// only suggestions has nothing that applies them. So this is hand-rolled rather than skipped, since
// asserting the message id of a rule whose entire repair surface is three suggestions would leave
// every one of them unchecked.
//
// Back to front so an earlier edit cannot move a later one's offsets, matching what the fix pass
// does. Each suggestion here carries exactly one fix, so the ordering is not load-bearing today; it
// is written correctly anyway rather than relying on that staying true.
func applyPreferEnumInitializersSuggestion(test *testing.T, source string, suggestion rule.Suggestion) string {
	test.Helper()
	fixes := append([]rule.Fix(nil), suggestion.Fixes...)
	sort.Slice(fixes, func(first, second int) bool { return fixes[first].Range.Pos() > fixes[second].Range.Pos() })
	edited := source
	for _, fix := range fixes {
		start, end := fix.Range.Pos(), fix.Range.End()
		if start < 0 || end > len(edited) || start > end {
			test.Fatalf("the suggestion proposes an out-of-range edit [%d,%d) over %d bytes", start, end, len(edited))
		}
		edited = edited[:start] + fix.Text + edited[end:]
	}
	return edited
}

// TestPreferEnumInitializersStaysSilentOnUpstreamPassCases is the imported clean corpus, verbatim.
//
// All four of upstream's passing inputs, extracted from the clone's test file by parsing it with the
// TypeScript compiler rather than by reading it. Every one was additionally run through the
// installed 8.x build, which reported nothing and produced no parse error on any of them.
func TestPreferEnumInitializersStaysSilentOnUpstreamPassCases(test *testing.T) {
	test.Parallel()

	cases := []string{
		"\nenum Direction {}\n    ",
		"\nenum Direction {\n  Up = 1,\n}\n    ",
		"\nenum Direction {\n  Up = 1,\n  Down = 2,\n}\n    ",
		"\nenum Direction {\n  Up = 'Up',\n  Down = 'Down',\n}\n    ",
	}
	for index, sourceText := range cases {
		test.Run(preferEnumInitializersCaseName(index), func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.Run(test, PreferEnumInitializers,
				preferEnumInitializersFile, sourceText))
		})
	}
}

// TestPreferEnumInitializersFiresOnUpstreamFailCases is the imported reporting corpus, verbatim.
//
// Four inputs carrying five findings and fifteen suggestion outputs between them. Every field is
// measured rather than transcribed: the span is upstream's reported line and column range converted
// to an offset slice of the same input, the message is what the installed build rendered, and each
// suggestion's applied source is that build's own fix range and text replayed against the input.
//
// The fifteen applied results were separately confirmed equal to the `output` fields the corpus
// records, so the running rule and the checked-in corpus agree and there is no drift to record.
//
// All three assertion layers run on every row. A finding at the right span carrying a suggestion
// that writes the wrong text passes a message-id check, and a suggestion naming the right value
// while replacing the wrong range passes a description check.
func TestPreferEnumInitializersFiresOnUpstreamFailCases(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText   string
		wantFindings []preferEnumInitializersFinding
	}{
		{
			sourceText: "\nenum Direction {\n  Up,\n}\n      ",
			wantFindings: []preferEnumInitializersFinding{
				{
					wantSpan:    "Up",
					wantMessage: "The value of the member 'Up' should be explicitly defined.",
					wantSuggestions: []preferEnumInitializersSuggestion{
						{desc: "Write `Up = 0`.", applied: "\nenum Direction {\n  Up = 0,\n}\n      "},
						{desc: "Write `Up = 1`.", applied: "\nenum Direction {\n  Up = 1,\n}\n      "},
						{desc: "Write `Up = 'Up'`.", applied: "\nenum Direction {\n  Up = 'Up',\n}\n      "},
					},
				},
			},
		},
		{
			sourceText: "\nenum Direction {\n  Up,\n  Down,\n}\n      ",
			wantFindings: []preferEnumInitializersFinding{
				{
					wantSpan:    "Up",
					wantMessage: "The value of the member 'Up' should be explicitly defined.",
					wantSuggestions: []preferEnumInitializersSuggestion{
						{desc: "Write `Up = 0`.", applied: "\nenum Direction {\n  Up = 0,\n  Down,\n}\n      "},
						{desc: "Write `Up = 1`.", applied: "\nenum Direction {\n  Up = 1,\n  Down,\n}\n      "},
						{
							desc:    "Write `Up = 'Up'`.",
							applied: "\nenum Direction {\n  Up = 'Up',\n  Down,\n}\n      ",
						},
					},
				},
				{
					wantSpan:    "Down",
					wantMessage: "The value of the member 'Down' should be explicitly defined.",
					wantSuggestions: []preferEnumInitializersSuggestion{
						{
							desc:    "Write `Down = 1`.",
							applied: "\nenum Direction {\n  Up,\n  Down = 1,\n}\n      ",
						},
						{
							desc:    "Write `Down = 2`.",
							applied: "\nenum Direction {\n  Up,\n  Down = 2,\n}\n      ",
						},
						{
							desc:    "Write `Down = 'Down'`.",
							applied: "\nenum Direction {\n  Up,\n  Down = 'Down',\n}\n      ",
						},
					},
				},
			},
		},
		{
			sourceText: "\nenum Direction {\n  Up = 'Up',\n  Down,\n}\n      ",
			wantFindings: []preferEnumInitializersFinding{
				{
					wantSpan:    "Down",
					wantMessage: "The value of the member 'Down' should be explicitly defined.",
					wantSuggestions: []preferEnumInitializersSuggestion{
						{
							desc:    "Write `Down = 1`.",
							applied: "\nenum Direction {\n  Up = 'Up',\n  Down = 1,\n}\n      ",
						},
						{
							desc:    "Write `Down = 2`.",
							applied: "\nenum Direction {\n  Up = 'Up',\n  Down = 2,\n}\n      ",
						},
						{
							desc:    "Write `Down = 'Down'`.",
							applied: "\nenum Direction {\n  Up = 'Up',\n  Down = 'Down',\n}\n      ",
						},
					},
				},
			},
		},
		{
			sourceText: "\nenum Direction {\n  Up,\n  Down = 'Down',\n}\n      ",
			wantFindings: []preferEnumInitializersFinding{
				{
					wantSpan:    "Up",
					wantMessage: "The value of the member 'Up' should be explicitly defined.",
					wantSuggestions: []preferEnumInitializersSuggestion{
						{
							desc:    "Write `Up = 0`.",
							applied: "\nenum Direction {\n  Up = 0,\n  Down = 'Down',\n}\n      ",
						},
						{
							desc:    "Write `Up = 1`.",
							applied: "\nenum Direction {\n  Up = 1,\n  Down = 'Down',\n}\n      ",
						},
						{
							desc:    "Write `Up = 'Up'`.",
							applied: "\nenum Direction {\n  Up = 'Up',\n  Down = 'Down',\n}\n      ",
						},
					},
				},
			},
		},
	}
	for index, testCase := range cases {
		test.Run(preferEnumInitializersCaseName(index), func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, PreferEnumInitializers, preferEnumInitializersFile, testCase.sourceText)

			wantIds := make([]string, len(testCase.wantFindings))
			for position := range wantIds {
				wantIds[position] = "defineInitializer"
			}
			rule_testing.ExpectFindings(test, result, wantIds...)

			for position, want := range testCase.wantFindings {
				diagnostic := result.Diagnostics[position]

				gotSpan := testCase.sourceText[diagnostic.Range.Pos():diagnostic.Range.End()]
				if gotSpan != want.wantSpan {
					test.Fatalf("finding %d span: expected %q, got %q", position, want.wantSpan, gotSpan)
				}
				if diagnostic.Message.Description != want.wantMessage {
					test.Fatalf(
						"finding %d message: expected %q, got %q",
						position,
						want.wantMessage,
						diagnostic.Message.Description,
					)
				}
				if diagnostic.Message.Id != "defineInitializer" {
					test.Fatalf("finding %d message id: got %q", position, diagnostic.Message.Id)
				}

				// The repair is offered, never applied. A rule shipping this as a fix would rewrite
				// an enum value unattended, which is the one thing this rule exists to say nobody
				// can guess.
				if len(diagnostic.Fixes) != 0 {
					test.Fatalf("finding %d proposes %d fixes; the repair must be suggestions only",
						position, len(diagnostic.Fixes))
				}
				if len(diagnostic.Suggestions) != len(want.wantSuggestions) {
					test.Fatalf("finding %d: expected %d suggestions, got %d",
						position, len(want.wantSuggestions), len(diagnostic.Suggestions))
				}
				for order, wantSuggestion := range want.wantSuggestions {
					got := diagnostic.Suggestions[order]
					if got.Message.Description != wantSuggestion.desc {
						test.Fatalf("finding %d suggestion %d: expected %q, got %q",
							position, order, wantSuggestion.desc, got.Message.Description)
					}
					if got.Message.Id != "defineInitializerSuggestion" {
						test.Fatalf("finding %d suggestion %d id: got %q", position, order, got.Message.Id)
					}
					applied := applyPreferEnumInitializersSuggestion(test, testCase.sourceText, got)
					if applied != wantSuggestion.applied {
						test.Fatalf("finding %d suggestion %d applied: expected %q, got %q",
							position, order, wantSuggestion.applied, applied)
					}
				}
			}
		})
	}
}

// TestPreferEnumInitializersStaysSilentOnShapesTheCorpusDoesNotWrite covers clean divergences.
//
// Upstream's corpus has four passing inputs and none of them carries a computed initializer, so
// nothing in it establishes that the rule tests only whether an initializer is present rather than
// what it evaluates to. Both verdicts below were measured against the installed 8.x build.
func TestPreferEnumInitializersStaysSilentOnShapesTheCorpusDoesNotWrite(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
	}{
		{
			// Fully initialized, so silent.
			sourceText: "enum D {\n  Up = 'Up',\n  Down = 'Down',\n}",
		},
		{
			// A computed initializer is still an initializer.
			sourceText: "enum D {\n  A = 1 << 0,\n}",
		},
		{
			// So is a call-bearing one; the rule tests presence, never the shape of the value.
			sourceText: "enum D {\n  A = 'a'.length,\n}",
		},
	}
	for index, testCase := range cases {
		test.Run(preferEnumInitializersCaseName(index), func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.Run(test, PreferEnumInitializers,
				preferEnumInitializersFile, testCase.sourceText))
		})
	}
}

// TestPreferEnumInitializersFiresOnShapesTheCorpusDoesNotWrite covers reporting divergences.
//
// The corpus writes only plain identifier members inside a plain enum, so it cannot see three
// things this rule has to get right: that the suggested number is the member's position rather than
// the value TypeScript computes for it, that a quoted key renders its quotes twice, and that const,
// ambient, exported and nested enums are all reached.
//
// The position case is the one worth naming. In `enum D { A = 1, B, C }` the member B evaluates to
// 2, and upstream offers `B = 1`. A port that reached for the real value would pass every message-id
// fixture and write a different edit than the corpus asserts.
//
// Every span, message and applied suggestion below was measured against the installed build, but for the third
// suggestion of the quoted key, which differs on purpose.
func TestPreferEnumInitializersFiresOnShapesTheCorpusDoesNotWrite(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText   string
		wantFindings []preferEnumInitializersFinding
	}{
		{
			// A quoted key: `getText(member)` includes the quotes, so the message renders them twice, as upstream's
			// does. The third suggestion differs from upstream's `''quoted''`, which doesn't parse.
			sourceText: "enum D {\n  'quoted',\n}",
			wantFindings: []preferEnumInitializersFinding{
				{
					wantSpan:    "'quoted'",
					wantMessage: "The value of the member ''quoted'' should be explicitly defined.",
					wantSuggestions: []preferEnumInitializersSuggestion{
						{desc: "Write `'quoted' = 0`.", applied: "enum D {\n  'quoted' = 0,\n}"},
						{desc: "Write `'quoted' = 1`.", applied: "enum D {\n  'quoted' = 1,\n}"},
						{
							desc:    "Write `'quoted' = 'quoted'`.",
							applied: "enum D {\n  'quoted' = 'quoted',\n}",
						},
					},
				},
			},
		},
		{
			// A const enum reports like any other.
			sourceText: "const enum D {\n  Up,\n}",
			wantFindings: []preferEnumInitializersFinding{
				{
					wantSpan:    "Up",
					wantMessage: "The value of the member 'Up' should be explicitly defined.",
					wantSuggestions: []preferEnumInitializersSuggestion{
						{desc: "Write `Up = 0`.", applied: "const enum D {\n  Up = 0,\n}"},
						{desc: "Write `Up = 1`.", applied: "const enum D {\n  Up = 1,\n}"},
						{desc: "Write `Up = 'Up'`.", applied: "const enum D {\n  Up = 'Up',\n}"},
					},
				},
			},
		},
		{
			// An ambient enum reports too, even though it declares rather than defines.
			sourceText: "declare enum D {\n  Up,\n}",
			wantFindings: []preferEnumInitializersFinding{
				{
					wantSpan:    "Up",
					wantMessage: "The value of the member 'Up' should be explicitly defined.",
					wantSuggestions: []preferEnumInitializersSuggestion{
						{desc: "Write `Up = 0`.", applied: "declare enum D {\n  Up = 0,\n}"},
						{desc: "Write `Up = 1`.", applied: "declare enum D {\n  Up = 1,\n}"},
						{desc: "Write `Up = 'Up'`.", applied: "declare enum D {\n  Up = 'Up',\n}"},
					},
				},
			},
		},
		{
			// A nested enum is reached: the listener anchors on the declaration wherever it sits.
			sourceText: "namespace N {\n  enum D {\n    Up,\n  }\n}",
			wantFindings: []preferEnumInitializersFinding{
				{
					wantSpan:    "Up",
					wantMessage: "The value of the member 'Up' should be explicitly defined.",
					wantSuggestions: []preferEnumInitializersSuggestion{
						{desc: "Write `Up = 0`.", applied: "namespace N {\n  enum D {\n    Up = 0,\n  }\n}"},
						{desc: "Write `Up = 1`.", applied: "namespace N {\n  enum D {\n    Up = 1,\n  }\n}"},
						{
							desc:    "Write `Up = 'Up'`.",
							applied: "namespace N {\n  enum D {\n    Up = 'Up',\n  }\n}",
						},
					},
				},
			},
		},
		{
			// The suggested numbers are positions, not computed values. C is offered 2 and 3.
			sourceText: "enum D {\n  A,\n  B = 1,\n  C,\n}",
			wantFindings: []preferEnumInitializersFinding{
				{
					wantSpan:    "A",
					wantMessage: "The value of the member 'A' should be explicitly defined.",
					wantSuggestions: []preferEnumInitializersSuggestion{
						{desc: "Write `A = 0`.", applied: "enum D {\n  A = 0,\n  B = 1,\n  C,\n}"},
						{desc: "Write `A = 1`.", applied: "enum D {\n  A = 1,\n  B = 1,\n  C,\n}"},
						{desc: "Write `A = 'A'`.", applied: "enum D {\n  A = 'A',\n  B = 1,\n  C,\n}"},
					},
				},
				{
					wantSpan:    "C",
					wantMessage: "The value of the member 'C' should be explicitly defined.",
					wantSuggestions: []preferEnumInitializersSuggestion{
						{desc: "Write `C = 2`.", applied: "enum D {\n  A,\n  B = 1,\n  C = 2,\n}"},
						{desc: "Write `C = 3`.", applied: "enum D {\n  A,\n  B = 1,\n  C = 3,\n}"},
						{desc: "Write `C = 'C'`.", applied: "enum D {\n  A,\n  B = 1,\n  C = 'C',\n}"},
					},
				},
			},
		},
		{
			// The case that separates position from value: B's computed value is 2 and upstream offers 1, because index
			// is the member's place in the list.
			sourceText: "enum D {\n  A = 1,\n  B,\n  C,\n}",
			wantFindings: []preferEnumInitializersFinding{
				{
					wantSpan:    "B",
					wantMessage: "The value of the member 'B' should be explicitly defined.",
					wantSuggestions: []preferEnumInitializersSuggestion{
						{desc: "Write `B = 1`.", applied: "enum D {\n  A = 1,\n  B = 1,\n  C,\n}"},
						{desc: "Write `B = 2`.", applied: "enum D {\n  A = 1,\n  B = 2,\n  C,\n}"},
						{desc: "Write `B = 'B'`.", applied: "enum D {\n  A = 1,\n  B = 'B',\n  C,\n}"},
					},
				},
				{
					wantSpan:    "C",
					wantMessage: "The value of the member 'C' should be explicitly defined.",
					wantSuggestions: []preferEnumInitializersSuggestion{
						{desc: "Write `C = 2`.", applied: "enum D {\n  A = 1,\n  B,\n  C = 2,\n}"},
						{desc: "Write `C = 3`.", applied: "enum D {\n  A = 1,\n  B,\n  C = 3,\n}"},
						{desc: "Write `C = 'C'`.", applied: "enum D {\n  A = 1,\n  B,\n  C = 'C',\n}"},
					},
				},
			},
		},
		{
			// A single-line enum with no trailing comma.
			sourceText: "enum D { Up }",
			wantFindings: []preferEnumInitializersFinding{
				{
					wantSpan:    "Up",
					wantMessage: "The value of the member 'Up' should be explicitly defined.",
					wantSuggestions: []preferEnumInitializersSuggestion{
						{desc: "Write `Up = 0`.", applied: "enum D { Up = 0 }"},
						{desc: "Write `Up = 1`.", applied: "enum D { Up = 1 }"},
						{desc: "Write `Up = 'Up'`.", applied: "enum D { Up = 'Up' }"},
					},
				},
			},
		},
		{
			// An exported enum reports.
			sourceText: "export enum D {\n  Up,\n}",
			wantFindings: []preferEnumInitializersFinding{
				{
					wantSpan:    "Up",
					wantMessage: "The value of the member 'Up' should be explicitly defined.",
					wantSuggestions: []preferEnumInitializersSuggestion{
						{desc: "Write `Up = 0`.", applied: "export enum D {\n  Up = 0,\n}"},
						{desc: "Write `Up = 1`.", applied: "export enum D {\n  Up = 1,\n}"},
						{desc: "Write `Up = 'Up'`.", applied: "export enum D {\n  Up = 'Up',\n}"},
					},
				},
			},
		},
		{
			// Four members in one enum, so four findings in source order, each with its own index.
			sourceText: "enum D {\n  A,\n  B,\n  C,\n  D2,\n}",
			wantFindings: []preferEnumInitializersFinding{
				{
					wantSpan:    "A",
					wantMessage: "The value of the member 'A' should be explicitly defined.",
					wantSuggestions: []preferEnumInitializersSuggestion{
						{desc: "Write `A = 0`.", applied: "enum D {\n  A = 0,\n  B,\n  C,\n  D2,\n}"},
						{desc: "Write `A = 1`.", applied: "enum D {\n  A = 1,\n  B,\n  C,\n  D2,\n}"},
						{desc: "Write `A = 'A'`.", applied: "enum D {\n  A = 'A',\n  B,\n  C,\n  D2,\n}"},
					},
				},
				{
					wantSpan:    "B",
					wantMessage: "The value of the member 'B' should be explicitly defined.",
					wantSuggestions: []preferEnumInitializersSuggestion{
						{desc: "Write `B = 1`.", applied: "enum D {\n  A,\n  B = 1,\n  C,\n  D2,\n}"},
						{desc: "Write `B = 2`.", applied: "enum D {\n  A,\n  B = 2,\n  C,\n  D2,\n}"},
						{desc: "Write `B = 'B'`.", applied: "enum D {\n  A,\n  B = 'B',\n  C,\n  D2,\n}"},
					},
				},
				{
					wantSpan:    "C",
					wantMessage: "The value of the member 'C' should be explicitly defined.",
					wantSuggestions: []preferEnumInitializersSuggestion{
						{desc: "Write `C = 2`.", applied: "enum D {\n  A,\n  B,\n  C = 2,\n  D2,\n}"},
						{desc: "Write `C = 3`.", applied: "enum D {\n  A,\n  B,\n  C = 3,\n  D2,\n}"},
						{desc: "Write `C = 'C'`.", applied: "enum D {\n  A,\n  B,\n  C = 'C',\n  D2,\n}"},
					},
				},
				{
					wantSpan:    "D2",
					wantMessage: "The value of the member 'D2' should be explicitly defined.",
					wantSuggestions: []preferEnumInitializersSuggestion{
						{desc: "Write `D2 = 3`.", applied: "enum D {\n  A,\n  B,\n  C,\n  D2 = 3,\n}"},
						{desc: "Write `D2 = 4`.", applied: "enum D {\n  A,\n  B,\n  C,\n  D2 = 4,\n}"},
						{desc: "Write `D2 = 'D2'`.", applied: "enum D {\n  A,\n  B,\n  C,\n  D2 = 'D2',\n}"},
					},
				},
			},
		},
	}
	for index, testCase := range cases {
		test.Run(preferEnumInitializersCaseName(index), func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, PreferEnumInitializers, preferEnumInitializersFile, testCase.sourceText)

			wantIds := make([]string, len(testCase.wantFindings))
			for position := range wantIds {
				wantIds[position] = "defineInitializer"
			}
			rule_testing.ExpectFindings(test, result, wantIds...)

			for position, want := range testCase.wantFindings {
				diagnostic := result.Diagnostics[position]
				gotSpan := testCase.sourceText[diagnostic.Range.Pos():diagnostic.Range.End()]
				if gotSpan != want.wantSpan {
					test.Fatalf("finding %d span: expected %q, got %q", position, want.wantSpan, gotSpan)
				}
				if diagnostic.Message.Description != want.wantMessage {
					test.Fatalf(
						"finding %d message: expected %q, got %q",
						position,
						want.wantMessage,
						diagnostic.Message.Description,
					)
				}
				if len(diagnostic.Suggestions) != len(want.wantSuggestions) {
					test.Fatalf(
						"finding %d: expected %d suggestions, got %d",
						position,
						len(want.wantSuggestions),
						len(diagnostic.Suggestions),
					)
				}
				for order, wantSuggestion := range want.wantSuggestions {
					got := diagnostic.Suggestions[order]
					if got.Message.Description != wantSuggestion.desc {
						test.Fatalf(
							"finding %d suggestion %d: expected %q, got %q",
							position,
							order,
							wantSuggestion.desc,
							got.Message.Description,
						)
					}
					applied := applyPreferEnumInitializersSuggestion(test, testCase.sourceText, got)
					if applied != wantSuggestion.applied {
						test.Fatalf(
							"finding %d suggestion %d applied: expected %q, got %q",
							position,
							order,
							wantSuggestion.applied,
							applied,
						)
					}
				}
			}
		})
	}
}

// TestPreferEnumInitializersReportsAComputedKeyUpstreamCannotParse pins a stated divergence.
//
// Upstream's parser refuses a file with a computed enum key outright, with "Computed property names
// are not allowed in enums", so the rule never runs and reports nothing.
// That silence is a fact about the parser rather than about the rule, and the tell is that every
// other diagnostic disappears with it.
//
// Our parser hands back a real enum member, so this port reports it and interpolates the member's
// whole text as the name. The divergence is recorded here rather than papered over with a computed-key
// skip, because a skip would be a judgment upstream never made, and TypeScript compiles a computed key
// that is a literal.
func TestPreferEnumInitializersReportsAComputedKeyUpstreamCannotParse(test *testing.T) {
	test.Parallel()

	result := rule_testing.Run(test, PreferEnumInitializers, preferEnumInitializersFile,
		"enum D {\n  ['computed'],\n}")
	rule_testing.ExpectFindings(test, result, "defineInitializer")
	if got := result.Diagnostics[0].Message.Description; got != "The value of the member '['computed']' "+
		"should be explicitly defined." {
		test.Fatalf("message: got %q", got)
	}
}

// TestPreferEnumInitializersNamesAMemberInCodeThatParses holds the value the third suggestion gives a member, and that
// the code each of the three leaves parses. Upstream puts quotes around any key, and so breaks a quoted one.
func TestPreferEnumInitializersNamesAMemberInCodeThatParses(test *testing.T) {
	test.Parallel()

	for _, row := range []struct{ name, key, value string }{
		{"a plain name", "Large", "'Large'"},
		{"a name in single quotes", "'extra-large'", "'extra-large'"},
		{"a name in double quotes", `"extra-large"`, `"extra-large"`},
		{"a single quote in double quotes", `"it's"`, `"it's"`},
		{"a double quote in single quotes", `'5"'`, `'5"'`},
		{"an escaped quote", `'it\'s'`, `'it\'s'`},
		{"a backslash", `'a\\'`, `'a\\'`},
		{"an empty name", "''", "''"},
		{"a number", "10", "'10'"},
		{"a computed string", "['extra-large']", "'extra-large'"},
		{"a computed template", "[`extra-large`]", "`extra-large`"},
		{"a computed string beside a comment", "[/* wide */ 'extra-large']", "'extra-large'"},
		{"a computed read", "[sizes['large']]", "sizes['large']"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			enumOf := func(member string) string { return "export enum SizeOfAThing {\n    " + member + ",\n}\n" }
			result := rule_testing.Run(test, PreferEnumInitializers, preferEnumInitializersFile, enumOf(row.key))
			rule_testing.ExpectFindings(test, result, "defineInitializer")
			suggestions := result.Diagnostics[0].Suggestions
			if len(suggestions) != 3 {
				test.Fatalf("%d suggestions, want 3", len(suggestions))
			}
			for order, value := range []string{"0", "1", row.value} {
				member := row.key + " = " + value
				if got := suggestions[order].Message.Description; got != "Write `"+member+"`." {
					test.Errorf("suggestion %d says %q, want it to write %s", order, got, member)
				}
				applied := applyPreferEnumInitializersSuggestion(test, enumOf(row.key), suggestions[order])
				if applied != enumOf(member) {
					test.Errorf("suggestion %d leaves %q, want %q", order, applied, enumOf(member))
				}
				if parses, reason := edit.Parses(preferEnumInitializersFile, applied); !parses {
					test.Errorf("suggestion %d leaves code that doesn't parse: %s", order, reason)
				}
			}
		})
	}
}
