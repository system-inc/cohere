package driver

import (
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// repairedText lays each edit of a repair where it lands in the text it makes, so a type error on any of them is laid
// on the repair, and a repair another one overlaps has no span at all.
func TestRepairedTextSaysWhereEveryEditOfARepairLanded(test *testing.T) {
	test.Parallel()
	candidate := func(ruleName string, fixes ...rule.Fix) repairCandidate {
		return repairCandidate{fileName: "/a.ts", diagnostic: rule.Diagnostic{RuleName: ruleName, Fixes: fixes}}
	}
	edit := func(start int, end int, text string) rule.Fix {
		return rule.Fix{Range: core.NewTextRange(start, end), Text: text}
	}
	candidates := []repairCandidate{
		candidate("skipped", edit(0, 9, "x")),
		candidate("wide", edit(8, 9, "B"), edit(1, 2, "AAA")),
		candidate("between", edit(4, 6, "")),
		candidate("blocked", edit(5, 7, "C"), edit(9, 10, "D")),
	}
	text, spans := repairedText("0123456789", candidates, []int{1, 2, 3})
	if text != "0AAA2367B9" {
		test.Errorf("the text is %q", text)
	}
	want := []repairSpan{{index: 1, start: 1, end: 4}, {index: 2, start: 6, end: 6}, {index: 1, start: 8, end: 9}}
	if !slices.Equal(spans, want) {
		test.Errorf("the spans are %+v, want %+v", spans, want)
	}
}

// Of two repairs of one rule that open with the same edit, the one that lands is the one its spans name, though the
// other was given first: another rule's fix takes the first one's last edit.
func TestRepairedTextTellsTwoRepairsThatOpenAlikeApart(test *testing.T) {
	test.Parallel()
	edit := func(start int, end int, text string) rule.Fix {
		return rule.Fix{Range: core.NewTextRange(start, end), Text: text}
	}
	candidates := []repairCandidate{
		{diagnostic: rule.Diagnostic{RuleName: "same", Fixes: []rule.Fix{edit(1, 2, "a"), edit(8, 9, "b")}}},
		{diagnostic: rule.Diagnostic{RuleName: "same", Fixes: []rule.Fix{edit(1, 2, "a"), edit(5, 6, "c")}}},
		{diagnostic: rule.Diagnostic{RuleName: "other", Fixes: []rule.Fix{edit(0, 1, "x"), edit(8, 9, "y")}}},
	}
	text, spans := repairedText("0123456789", candidates, []int{0, 1, 2})
	if text != "xa234c67y9" {
		test.Errorf("the text is %q", text)
	}
	want := []repairSpan{
		{index: 2, start: 0, end: 1}, {index: 1, start: 1, end: 2},
		{index: 1, start: 5, end: 6}, {index: 2, start: 8, end: 9},
	}
	if !slices.Equal(spans, want) {
		test.Errorf("the spans are %+v, want %+v", spans, want)
	}
}
