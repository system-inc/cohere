package edit

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// editAt is one edit of a repair: the span it replaces and the text it writes.
func editAt(start int, end int, text string) rule.Fix {
	return rule.Fix{Range: core.NewTextRange(start, end), Text: text}
}

// repairOf is one finding's whole repair.
func repairOf(ruleName string, fixes ...rule.Fix) Proposal {
	return Proposal{RuleName: ruleName, Fixes: fixes}
}

// Every edit of a repair lands or none does, whichever of them another rule's fix takes and in whatever order the
// repair lists them, and the bytes a refused repair asked for stay free (#q9r5b28).
func TestARepairLandsWholeOrNotAtAll(test *testing.T) {
	test.Parallel()
	const source = "0123456789"
	for _, testCase := range []struct {
		name      string
		proposals []Proposal
		want      string
		applied   []string
		// refused is the losing rule and the winner it conflicts with, or empty for a pass that refuses nothing.
		refused [2]string
	}{
		{
			"far apart, nobody in the way",
			[]Proposal{repairOf("wide", editAt(1, 2, "a"), editAt(8, 9, "b")), proposal("other", 4, 5, "x")},
			"0a23x567b9", []string{"wide", "other"}, [2]string{},
		},
		{
			"its second edit is taken by a fix that starts later",
			[]Proposal{proposal("other", 7, 9, "x"), repairOf("wide", editAt(1, 2, "a"), editAt(8, 9, "b"))},
			"0a234567b9", []string{"wide"}, [2]string{"other", "wide"},
		},
		{
			"its second edit is taken by a fix that starts first",
			[]Proposal{repairOf("wide", editAt(1, 2, "a"), editAt(8, 9, "b")), proposal("other", 0, 9, "x")},
			"x9", []string{"other"}, [2]string{"wide", "other"},
		},
		{
			"its last edit is taken by a repair around it",
			[]Proposal{
				repairOf("outer", editAt(0, 1, "a"), editAt(6, 8, "b")),
				repairOf("blocked", editAt(3, 4, "c"), editAt(7, 8, "d")),
				proposal("free", 3, 4, "x"),
			},
			"a12x45b89", []string{"outer", "free"}, [2]string{"blocked", "outer"},
		},
		{
			"its edits are listed back to front",
			[]Proposal{repairOf("wide", editAt(8, 9, "b"), editAt(1, 2, "a"))},
			"0a234567b9", []string{"wide"}, [2]string{},
		},
		{
			"it inserts where its own removal ends",
			[]Proposal{repairOf("touching", editAt(2, 5, ""), editAt(5, 5, ";"))},
			"01;56789", []string{"touching"}, [2]string{},
		},
		{
			"it inserts twice at one point, in the order it says",
			[]Proposal{repairOf("twice", editAt(5, 5, "a"), editAt(5, 5, "b"))},
			"01234ab56789", []string{"twice"}, [2]string{},
		},
		{
			"another rule inserts where its removal ends",
			[]Proposal{repairOf("wide", editAt(2, 5, ""), editAt(8, 9, "b")), proposal("other", 5, 5, ";")},
			"01567b9", []string{"wide"}, [2]string{"other", "wide"},
		},
		{
			"its own edits overlap",
			[]Proposal{repairOf("tangled", editAt(1, 5, "a"), editAt(3, 7, "b"), editAt(8, 9, "c"))},
			source, nil, [2]string{"tangled", "tangled"},
		},
		{
			"one of its edits changes nothing",
			[]Proposal{repairOf("wide", editAt(1, 2, "1"), editAt(8, 9, "b"))},
			"01234567b9", []string{"wide"}, [2]string{},
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			text, plan := Apply(source, testCase.proposals)
			if text != testCase.want {
				test.Errorf("the text is %q, want %q", text, testCase.want)
			}
			expectSame(test, "applied", appliedRules(plan), testCase.applied)
			if testCase.refused[0] == "" {
				if len(plan.Rejected) != 0 {
					test.Errorf("refused %+v, want nothing refused", plan.Rejected)
				}
				return
			}
			if len(plan.Rejected) != 1 || plan.Rejected[0].Reason != ReasonOverlap ||
				plan.Rejected[0].Proposal.RuleName != testCase.refused[0] ||
				plan.Rejected[0].ConflictsWith != testCase.refused[1] {
				test.Errorf("refused %+v, want %s alone, for %s",
					plan.Rejected, testCase.refused[0], testCase.refused[1])
			}
		})
	}
}

// A repair with one edit outside the file writes none of them.
func TestARepairWithOneEditOutsideTheFileIsRefusedWhole(test *testing.T) {
	test.Parallel()
	const source = "const a = 1;"
	text, plan := Apply(source, []Proposal{repairOf("wide", editAt(0, 5, "let"), editAt(8, 500, "x"))})
	if text != source || len(plan.Applied) != 0 {
		test.Errorf("the text is %q with %v applied, want it untouched", text, appliedRules(plan))
	}
	if len(plan.Rejected) != 1 || plan.Rejected[0].Reason != ReasonInvalidRange {
		test.Errorf("refused %+v, want one repair out of range", plan.Rejected)
	}
}

// A repair that loses one of its edits waits for the next pass and lands there, so the file ends with both rules'
// fixes: `open` rewrites a word and a mark far from it, and `rename` takes the mark first.
func TestARepairThatLosesAnEditLandsInTheNextPass(test *testing.T) {
	test.Parallel()
	seen := []string{}
	propose := func(_ string, text string) ([]Proposal, error) {
		seen = append(seen, text)
		var proposals []Proposal
		if start := strings.Index(text, "first"); start >= 0 {
			proposals = append(proposals, repairOf("rename", editAt(start, start+len("first"), "one"),
				editAt(strings.Index(text, "last"), strings.Index(text, "last")+len("last"), "end")))
		}
		if start := strings.Index(text, "middle"); start >= 0 {
			mark := strings.LastIndex(text, "= ") + len("= ")
			proposals = append(proposals, repairOf("open", editAt(start, start+len("middle"), "half"),
				editAt(mark, strings.LastIndex(text, ";"), "'open'")))
		}
		return proposals, nil
	}
	const source = "let first = 1;\nlet middle = 2;\nlet z = last;\n"
	result, fixError := FixText("/a.ts", source, propose, DefaultMaximumPasses)
	if fixError != nil {
		test.Fatal(fixError)
	}
	if want := "let one = 1;\nlet half = 2;\nlet z = 'open';\n"; result.Text != want {
		test.Errorf("the file ends as %q, want %q", result.Text, want)
	}
	if len(seen) < 2 || seen[1] != "let one = 1;\nlet middle = 2;\nlet z = end;\n" {
		test.Errorf("the second pass was asked about %q, want the first repair whole and none of the second", seen)
	}
}

// A repair whose rule can't be asked again lands before one whose rule can, wherever each starts, since the loser's
// rule must be asked again for its repair to land at all (#etfvdq9).
func TestARepairThatCannotBeAskedForAgainGoesFirst(test *testing.T) {
	test.Parallel()
	once := func(asked Proposal) Proposal {
		asked.AskedOnce = true
		return asked
	}
	for _, testCase := range []struct {
		name      string
		proposals []Proposal
		want      string
		applied   []string
	}{
		{
			"one inside a wider repair that starts first",
			[]Proposal{proposal("wide", 0, 9, "x"), once(proposal("typed", 4, 5, "y"))},
			"0123y56789", []string{"typed"},
		},
		{
			"two of them are still told apart by position",
			[]Proposal{once(proposal("later", 3, 6, "x")), once(proposal("earlier", 2, 4, "y"))},
			"01y456789", []string{"earlier"},
		},
		{
			"one apart from the rest changes nothing, and what lands is listed in the order of the text",
			[]Proposal{once(proposal("typed", 8, 9, "y")), proposal("first", 1, 2, "x")},
			"0x234567y9", []string{"first", "typed"},
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			got, plan := Apply("0123456789", testCase.proposals)
			if got != testCase.want {
				test.Errorf("wrote %q, want %q", got, testCase.want)
			}
			if applied := ruleNamesOf(plan.Applied); !slices.Equal(applied, testCase.applied) {
				test.Errorf("landed %q, want %q", applied, testCase.applied)
			}
		})
	}
}
