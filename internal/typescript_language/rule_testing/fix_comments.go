package rule_testing

import (
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comment_ranges"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// commentLeftOut is one comment a repair leaves out of the source it writes.
type commentLeftOut struct {
	Text       string
	Start, End int
}

// commentsLeftOut is each comment of sourceFile that is no comment of the source fixes write, and that source. The two
// sources are parsed and their comments compared, spacing aside, so a comment written into a string counts as left out.
// Of equal comments, the last ones are named when the rewritten source holds fewer. False where either source doesn't
// parse, or an edit is out of range or overlaps another, which are other checks' to say.
func commentsLeftOut(sourceFile *ast.SourceFile, fixes []rule.Fix) ([]commentLeftOut, string, bool) {
	source := sourceFile.Text()
	rewritten, isApplied := withFixes(source, fixes)
	if !isApplied || len(sourceFile.Diagnostics()) > 0 {
		return nil, "", false
	}
	if parses, _ := edit.Parses(sourceFile.FileName().AsString(), rewritten); !parses {
		return nil, rewritten, false
	}
	after := parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: sourceFile.FileName(),
		PathKey:  sourceFile.PathKey(),
	}, rewritten, sourceFile.ScriptKind)
	if after == nil || len(after.Diagnostics()) > 0 {
		return nil, rewritten, false
	}

	kept := map[string]int{}
	for _, comment := range comment_ranges.Of(after) {
		kept[withoutSpacing(rewritten[comment.Start:comment.End])]++
	}
	var leftOut []commentLeftOut
	for _, comment := range comment_ranges.Of(sourceFile) {
		words := withoutSpacing(source[comment.Start:comment.End])
		if kept[words] > 0 {
			kept[words]--
			continue
		}
		leftOut = append(leftOut, commentLeftOut{
			Text:  source[comment.Start:comment.End],
			Start: comment.Start,
			End:   comment.End,
		})
	}
	return leftOut, rewritten, true
}

// withFixes is source with every one of fixes applied, and false where one is out of range or two overlap.
func withFixes(source string, fixes []rule.Fix) (string, bool) {
	ordered := slices.Clone(fixes)
	slices.SortStableFunc(ordered, func(left rule.Fix, right rule.Fix) int {
		if left.Range.Pos() != right.Range.Pos() {
			return left.Range.Pos() - right.Range.Pos()
		}
		return left.Range.End() - right.Range.End()
	})
	rewritten, limit := source, len(source)
	for _, fix := range slices.Backward(ordered) {
		if fix.Range.Pos() < 0 || fix.Range.Pos() > fix.Range.End() || fix.Range.End() > limit {
			return "", false
		}
		rewritten = rewritten[:fix.Range.Pos()] + fix.Text + rewritten[fix.Range.End():]
		limit = fix.Range.Pos()
	}
	return rewritten, true
}

// withoutSpacing is text with every whitespace character taken out.
func withoutSpacing(text string) string {
	return strings.Map(func(character rune) rune {
		if unicode.IsSpace(character) {
			return -1
		}
		return character
	}, text)
}

// expectNoCommentIsDeletedUnsaid fails the test for a fix that deletes a comment its rule doesn't say it takes out
// (rule.Diagnostic's TakesOut), and for a suggestion that deletes one without saying so (rule.Suggestion's Deletes).
// It checks comment_guard by a way of its own: it parses what each repair writes, where the guard reads only its text.
func expectNoCommentIsDeletedUnsaid(test *testing.T, subject *ast.SourceFile, diagnostics []rule.Diagnostic) {
	test.Helper()
	for _, diagnostic := range diagnostics {
		sourceFile := subject
		if diagnostic.SourceFile != nil {
			sourceFile = diagnostic.SourceFile
		}
		if source := sourceFile.Text(); !strings.Contains(source, "//") && !strings.Contains(source, "/*") {
			continue
		}
		for _, comment := range commentsDeletedUnsaid(sourceFile, diagnostic, diagnostic.Fixes, nil) {
			test.Errorf("the fix of %s deletes the comment %q, which its rule doesn't say it takes out",
				diagnostic.Message.Id, comment)
		}
		for _, suggestion := range diagnostic.Suggestions {
			unsaid := commentsDeletedUnsaid(sourceFile, diagnostic, suggestion.Fixes, suggestion.Deletes)
			for _, comment := range unsaid {
				test.Errorf("the suggestion %s deletes the comment %q and doesn't say so",
					suggestion.Message.Id, comment)
			}
		}
	}
}

// commentsDeletedUnsaid is each comment fixes delete that is neither one diagnostic takes out nor one of said. A repair
// that can't be judged deletes none.
func commentsDeletedUnsaid(
	sourceFile *ast.SourceFile,
	diagnostic rule.Diagnostic,
	fixes []rule.Fix,
	said []string,
) []string {
	if len(fixes) == 0 {
		return nil
	}
	leftOut, _, _ := commentsLeftOut(sourceFile, fixes)
	unsaid := []string{}
	waiting := slices.Clone(said)
	for _, comment := range leftOut {
		if slices.Contains(diagnostic.TakesOut, core.NewTextRange(comment.Start, comment.End)) {
			continue
		}
		if index := slices.Index(waiting, comment.Text); index >= 0 {
			waiting = slices.Delete(waiting, index, index+1)
			continue
		}
		unsaid = append(unsaid, comment.Text)
	}
	return unsaid
}
