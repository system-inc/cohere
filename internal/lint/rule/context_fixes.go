package rule

import (
	"sort"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
)

// The fix pass applies every rule's fixes in one pass wherever their ranges do not overlap, and that is
// right only while each fix means the same thing beside the others as it did alone. Two kinds of fix
// break that, and ESLint answers both: a repair written as several edits, which the pass judges one edit
// at a time, and a repair that is sound only while the code around it holds still. The helpers here are
// ESLint's answers to each, ported so a rule can state them (#sxkq7wk).
//
// They are helpers a rule calls and nothing else. The fix pass is unchanged by them: it still sees one
// proposal per Fix, and a rule that calls none of these proposes exactly what it did before.

// MergeFixes joins one repair's edits into a single fix, so the fix pass applies all of it or none.
//
// ProposalsFrom flattens a diagnostic's fixes into independent proposals, so a repair spelled as several
// edits can land in part: logical-assignment-operators wrote `if (a) { a = b }` as four edits, the fix pass
// refused the semicolon it inserts where its own last removal ends, and the rest landed as `a &&= b` with
// nothing to stop a next line's `(fn)()` joining it as a call. ESLint merges every report's fixes into one
// before its fixer sees them (mergeFixes, lib/linter/file-report.js:241 at 10.8.1), and this is that merge:
// one range from the first edit's start to the last edit's end, its text the edits with the source between
// them carried through.
//
// The edits are sorted by start, then end, as ESLint sorts them. Two that overlap cannot be joined into
// one text, which ESLint asserts never happens, so here the repair is declined instead, as is an edit
// outside the file.
func (ruleContext Context) MergeFixes(fixes []Fix) (Fix, bool) {
	if len(fixes) == 0 {
		return Fix{}, false
	}
	if len(fixes) == 1 {
		return fixes[0], true
	}
	ordered := make([]Fix, len(fixes))
	copy(ordered, fixes)
	sort.SliceStable(ordered, func(first int, second int) bool {
		if ordered[first].Range.Pos() != ordered[second].Range.Pos() {
			return ordered[first].Range.Pos() < ordered[second].Range.Pos()
		}
		return ordered[first].Range.End() < ordered[second].Range.End()
	})

	text := ruleContext.SourceFile.Text()
	start, end := ordered[0].Range.Pos(), ordered[len(ordered)-1].Range.End()
	merged := []byte{}
	position := start
	for _, fix := range ordered {
		if fix.Range.Pos() < position || fix.Range.End() < fix.Range.Pos() || fix.Range.End() > len(text) {
			return Fix{}, false
		}
		merged = append(merged, text[position:fix.Range.Pos()]...)
		merged = append(merged, fix.Text...)
		position = fix.Range.End()
	}
	merged = append(merged, text[position:end]...)
	return Fix{Range: core.NewTextRange(start, end), Text: string(merged)}, true
}

// RetainRange widens a fix to cover a range it leaves as it was, so no other fix lands inside that range
// in the same pass.
//
// ESLint's FixTracker (lib/rules/utils/fix-tracker.js:94 at 10.8.1): the fix's text is unchanged where it
// edits, and the source on either side of the edit, out to the retained range, is written back as it was.
// The wider fix overlaps any other fix inside the range, so the fix pass applies one of them and the next
// pass asks the rest again against the text that landed. That is the point: a repair that is sound only
// while what surrounds it stays put is judged again rather than composed with a change it never saw.
func (ruleContext Context) RetainRange(retained core.TextRange, fix Fix) Fix {
	text := ruleContext.SourceFile.Text()
	start, end := min(retained.Pos(), fix.Range.Pos()), max(retained.End(), fix.Range.End())
	return Fix{
		Range: core.NewTextRange(start, end),
		Text:  text[start:fix.Range.Pos()] + fix.Text + text[fix.Range.End():end],
	}
}

// RetainEnclosingFunction widens a fix to the whole function holding the node, or the whole file where no
// function holds it.
//
// ESLint's FixTracker.retainEnclosingFunction, which no-else-return and no-useless-return use for a fix
// that changes control flow: two such fixes in one function, each sound alone, can together change what
// the function does, and the widened range lets only one land per pass. A method's range here starts at
// its name where ESLint's starts at its parameters, which only retains a few bytes more.
func (ruleContext Context) RetainEnclosingFunction(node *ast.Node, fix Fix) Fix {
	for ancestor := node.Parent; ancestor != nil; ancestor = ancestor.Parent {
		if ast.IsFunctionLikeDeclaration(ancestor) {
			return ruleContext.RetainRange(TokenRange(ruleContext.SourceFile, ancestor), fix)
		}
	}
	return ruleContext.RetainRange(core.NewTextRange(0, len(ruleContext.SourceFile.Text())), fix)
}
