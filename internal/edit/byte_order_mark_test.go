package edit

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// The proposals count from after the mark, whatever the file opens with, and the mark changes only by a fix of its own.
func TestAPassLeavesTheMarkToItsOwnFix(test *testing.T) {
	test.Parallel()
	const mark = rule.ByteOrderMarkText
	text := func(start int, end int, written string) Proposal {
		return Proposal{
			RuleName: "text", MeasuredOn: DigestOf("var a = 1;\n"),
			Fixes: []rule.Fix{rule.ReplaceRange(core.NewTextRange(start, end), written)},
		}
	}
	insert := Proposal{RuleName: "mark", Fixes: []rule.Fix{rule.InsertByteOrderMark()}}
	remove := Proposal{RuleName: "mark", Fixes: []rule.Fix{rule.RemoveByteOrderMark()}}
	for _, testCase := range []struct {
		name, contents, want string
		proposals            []Proposal
		refusals             []string
	}{
		{"a text fix, no mark", "var a = 1;\n", "let a = 1;\n", []Proposal{text(0, 3, "let")}, nil},
		{
			"a text fix behind the mark", mark + "var a = 1;\n", mark + "let a = 1;\n",
			[]Proposal{text(0, 3, "let")}, nil,
		},
		{
			"an insertion at the start, and the mark put in", "var a = 1;\n", mark + "// A\nvar a = 1;\n",
			[]Proposal{text(0, 0, "// A\n"), insert}, nil,
		},
		{
			"an insertion at the start, and the mark taken out", mark + "var a = 1;\n", "// A\nvar a = 1;\n",
			[]Proposal{text(0, 0, "// A\n"), remove}, nil,
		},
		{
			"the mark put in where it is", mark + "var a = 1;\n", mark + "var a = 1;\n", []Proposal{insert},
			[]string{ReasonNoProgress},
		},
		{
			"the mark taken out where it isn't", "var a = 1;\n", "var a = 1;\n", []Proposal{remove},
			[]string{ReasonNoProgress},
		},
		{
			"two rules that disagree about the mark", mark + "var a = 1;\n", "var a = 1;\n",
			[]Proposal{remove, {RuleName: "other", Fixes: insert.Fixes}}, []string{ReasonOverlap},
		},
		{
			"a fix past the text's end, in reach of the mark's bytes", mark + "var a = 1;\n", mark + "var a = 1;\n",
			[]Proposal{text(0, 13, "")}, []string{ReasonInvalidRange},
		},
		{
			"a fix measured on other text", mark + "var b = 1;\n", mark + "var b = 1;\n", []Proposal{text(0, 3, "let")},
			[]string{ReasonChangedSinceMeasured},
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			asked := false
			result, fixError := FixText("/A.ts", testCase.contents, func(string, string) ([]Proposal, error) {
				if asked {
					return nil, nil
				}
				asked = true
				return testCase.proposals, nil
			}, 3)
			if fixError != nil {
				test.Fatal(fixError)
			}
			var refusals []string
			for _, rejection := range Resolve(testCase.proposals).Rejected {
				refusals = append(refusals, rejection.Reason)
			}
			for _, rejection := range result.Rejected {
				refusals = append(refusals, rejection.Reason)
			}
			if result.Text != testCase.want {
				test.Errorf("left %q, want %q", result.Text, testCase.want)
			}
			if len(refusals) != len(testCase.refusals) || len(refusals) > 0 && refusals[0] != testCase.refusals[0] {
				test.Errorf("refused %q, want %q", refusals, testCase.refusals)
			}
		})
	}
}

// A program's copy of a file holds no mark, so one its text opens with is the second of two, and counts.
func TestApplyCountsAMarkInAProgramsText(test *testing.T) {
	test.Parallel()
	text := rule.ByteOrderMarkText + "var a = 1;\n"
	fixed, plan := Apply(text, []Proposal{{
		RuleName: "text", Fixes: []rule.Fix{rule.ReplaceRange(core.NewTextRange(3, 6), "let")},
	}})
	if want := rule.ByteOrderMarkText + "let a = 1;\n"; fixed != want || len(plan.Rejected) != 0 {
		test.Errorf("left %q with %d refused, want %q", fixed, len(plan.Rejected), want)
	}
}
