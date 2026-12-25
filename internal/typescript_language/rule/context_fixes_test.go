package rule

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// composeContext parses source into a Context holding nothing but the file, which is all the fix
// helpers read.
func composeContext(test *testing.T, source string) Context {
	test.Helper()
	fileName := tspath.NormalizePath("/Fixture.ts")
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: tspath.RootedFilePath(fileName), PathKey: tspath.PathKey(fileName),
	}, source, core.ScriptKindTS)
	if sourceFile == nil {
		test.Fatalf("could not parse %q", source)
	}
	return Context{SourceFile: sourceFile}
}

// applyOne writes one fix into the source it was measured against.
func applyOne(source string, fix Fix) string {
	return source[:fix.Range.Pos()] + fix.Text + source[fix.Range.End():]
}

// The four edits logical-assignment-operators writes for an `if` repair, handed over out of order: the
// merge is the same text as applying all four, as one range the fix pass cannot split. The semicolon
// inserted where the last removal ends is the edit the pass used to refuse alone.
func TestMergeFixesJoinsARepairIntoOneFix(test *testing.T) {
	test.Parallel()
	source := "if (total) { total = limit }"
	context := composeContext(test, source)

	merged, ok := context.MergeFixes([]Fix{
		RemoveRange(core.NewTextRange(26, 28)),
		ReplaceRange(core.NewTextRange(19, 19), "&&"),
		RemoveRange(core.NewTextRange(0, 13)),
		ReplaceRange(core.NewTextRange(28, 28), ";"),
	})
	if !ok {
		test.Fatal("four edits that do not overlap were refused")
	}
	if merged.Range.Pos() != 0 || merged.Range.End() != 28 {
		test.Fatalf("the merged range is %d-%d, want 0-28", merged.Range.Pos(), merged.Range.End())
	}
	if got := applyOne(source, merged); got != "total &&= limit;" {
		test.Fatalf("the merged fix writes %q, want %q", got, "total &&= limit;")
	}
}

// Two words written side by side read as one, so a space parts them, and nothing else gets one.
func TestReplaceApartKeepsTwoWordsApart(test *testing.T) {
	test.Parallel()
	for _, row := range []struct{ source, text, want string }{
		{"return[one]in two", "three", "return three in two"},
		{"return[one]in two", "(three)", "return(three)in two"},
		{"return[one]in two", "three()", "return three()in two"},
		{"return [one] in two", "three", "return three in two"},
		{"([one])", "three", "(three)"},
		{"[one]", "three", "three"},
	} {
		context := composeContext(test, row.source)
		var list *ast.Node
		var visit func(node *ast.Node) bool
		visit = func(node *ast.Node) bool {
			if node.Kind == ast.KindArrayLiteralExpression {
				list = node
			}
			return node.ForEachChild(visit)
		}
		context.SourceFile.AsNode().ForEachChild(visit)
		if got := applyOne(row.source, context.ReplaceApart(list, row.text)); got != row.want {
			test.Errorf("%q with %q in it is %q, want %q", row.source, row.text, got, row.want)
		}
	}
}

// One edit is its own merge, no edits are no repair, and edits that overlap or reach past the file cannot
// be written as one text, so each of those declines.
func TestMergeFixesDeclinesWhatNoTextWrites(test *testing.T) {
	test.Parallel()
	source := "if (total) { total = limit }"
	context := composeContext(test, source)

	only := ReplaceRange(core.NewTextRange(4, 9), "count")
	if merged, ok := context.MergeFixes([]Fix{only}); !ok || merged != only {
		test.Errorf("one edit merged to %+v, %v; want it unchanged", merged, ok)
	}
	if _, ok := context.MergeFixes(nil); ok {
		test.Error("no edits merged into a repair")
	}
	if _, ok := context.MergeFixes([]Fix{
		RemoveRange(core.NewTextRange(0, 13)),
		ReplaceRange(core.NewTextRange(4, 9), "count"),
	}); ok {
		test.Error("two edits over the same bytes were merged, and no text writes both")
	}
	// One byte of overlap is still an overlap: the second edit starts inside the first, so no text
	// writes both, and joining them would cut the source between them backwards.
	if _, ok := context.MergeFixes([]Fix{
		RemoveRange(core.NewTextRange(0, 5)),
		ReplaceRange(core.NewTextRange(4, 9), "count"),
	}); ok {
		test.Error("two edits sharing one byte were merged, and no text writes both")
	}
	if _, ok := context.MergeFixes([]Fix{
		RemoveRange(core.NewTextRange(0, 3)),
		ReplaceRange(core.NewTextRange(28, 40), ";"),
	}); ok {
		test.Error("an edit past the end of the file was merged")
	}
}

// Edits that only touch are not an overlap, as ESLint's assertion allows one to start where the last
// ended. Two insertions at one offset both land, in the order the rule gave them, since ESLint's sort is
// stable and so is this one.
func TestMergeFixesKeepsTouchingEditsInOrder(test *testing.T) {
	test.Parallel()
	source := "if (total) { total = limit }"
	context := composeContext(test, source)

	merged, ok := context.MergeFixes([]Fix{
		ReplaceRange(core.NewTextRange(4, 4), "("),
		ReplaceRange(core.NewTextRange(4, 4), "!"),
		ReplaceRange(core.NewTextRange(4, 9), "count"),
		ReplaceRange(core.NewTextRange(9, 9), ")"),
	})
	if !ok {
		test.Fatal("edits that only touch were refused")
	}
	if got := applyOne(source, merged); got != "if ((!count)) { total = limit }" {
		test.Fatalf("the merged fix writes %q, want %q", got, "if ((!count)) { total = limit }")
	}
}

// A retained fix keeps its edit and writes back everything else in its range, so it changes the same
// bytes and claims the whole range against other fixes.
func TestRetainRangeWidensAFixWithoutChangingIt(test *testing.T) {
	test.Parallel()
	source := "let total = undefined;"
	context := composeContext(test, source)

	// An edit at the start of the range, as prefer-const's keyword is, and one inside it, with source
	// on both sides to write back.
	for _, edit := range []Fix{
		ReplaceRange(core.NewTextRange(0, 3), "const"),
		RemoveRange(core.NewTextRange(9, 21)),
	} {
		retained := context.RetainRange(core.NewTextRange(0, 22), edit)
		if retained.Range.Pos() != 0 || retained.Range.End() != 22 {
			test.Errorf("the retained range is %d-%d, want 0-22", retained.Range.Pos(), retained.Range.End())
		}
		if applyOne(source, retained) != applyOne(source, edit) {
			test.Errorf("retaining changed the edit: %q against %q", applyOne(source, retained), applyOne(source, edit))
		}
	}
}

// The enclosing function is the nearest one, and outside every function the whole file is retained.
func TestRetainEnclosingFunctionReachesTheNearestFunction(test *testing.T) {
	test.Parallel()
	source := "a();\nfunction outer() { const inner = () => { return; }; }\n"
	context := composeContext(test, source)

	var returnStatement *ast.Node
	var topCall *ast.Node
	var walk func(*ast.Node) bool
	walk = func(node *ast.Node) bool {
		switch node.Kind {
		case ast.KindReturnStatement:
			returnStatement = node
		case ast.KindExpressionStatement:
			if topCall == nil {
				topCall = node
			}
		}
		node.ForEachChild(walk)
		return false
	}
	context.SourceFile.AsNode().ForEachChild(walk)

	removal := context.RemoveNode(returnStatement)
	inArrow := context.RetainEnclosingFunction(returnStatement, removal)
	arrowStart := len("a();\nfunction outer() { const inner = ")
	arrowEnd := len("a();\nfunction outer() { const inner = () => { return; }")
	if inArrow.Range.Pos() != arrowStart || inArrow.Range.End() != arrowEnd {
		test.Fatalf("retained %d-%d, want the arrow function's %d-%d",
			inArrow.Range.Pos(), inArrow.Range.End(), arrowStart, arrowEnd)
	}
	if applyOne(source, inArrow) != applyOne(source, removal) {
		test.Fatalf("retaining changed the edit: %q", applyOne(source, inArrow))
	}

	atTop := context.RetainEnclosingFunction(topCall, context.RemoveNode(topCall))
	if atTop.Range.Pos() != 0 || atTop.Range.End() != len(source) {
		test.Fatalf("outside any function retained %d-%d, want the whole file 0-%d",
			atTop.Range.Pos(), atTop.Range.End(), len(source))
	}
}
