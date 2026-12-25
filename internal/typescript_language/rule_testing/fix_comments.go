package rule_testing

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/text"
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

// withoutSpacing is words with every whitespace character taken out.
func withoutSpacing(words string) string {
	return strings.Map(func(character rune) rune {
		if text.IsWhitespace(character) {
			return -1
		}
		return character
	}, words)
}

// expectTheGuardIsRight fails the test for each repair comment_guard judged wrongly: a fix it let through that deletes
// a comment, one it held that deletes none, and a suggestion that names other comments than the ones it deletes.
// reported is what the rule reported, and judged the same findings as the guard left them.
//
// It asks another way than the guard does. It parses what the repair writes, where the guard reads the text alone, so
// it sees a comment that landed in a string or a template.
func expectTheGuardIsRight(
	test *testing.T,
	subject *ast.SourceFile,
	reported []rule.Diagnostic,
	judged []rule.Diagnostic,
) {
	test.Helper()
	for index := range reported {
		if disagreement := guardDisagreement(subject, reported[index], judged[index]); disagreement != "" {
			test.Error(disagreement)
		}
	}
}

// guardDisagreement says how the guard misjudged a finding (expectTheGuardIsRight), empty where it judged it right.
func guardDisagreement(subject *ast.SourceFile, reported rule.Diagnostic, judged rule.Diagnostic) string {
	sourceFile := subject
	if reported.SourceFile != nil {
		sourceFile = reported.SourceFile
	}
	if source := sourceFile.Text(); !strings.Contains(source, "//") && !strings.Contains(source, "/*") {
		return ""
	}
	deleted, isJudged := deletedBeside(sourceFile, reported.Fixes, reported.TakesOut)
	if isJudged && !isJudgedRight(deleted, judged.WouldDelete) {
		return fmt.Sprintf("beside the comments its rule takes out, the fix of %s deletes %q, and the guard says %q",
			reported.Message.Id, deleted, judged.WouldDelete)
	}
	for index, suggestion := range reported.Suggestions {
		deleted, isJudged := deletedBeside(sourceFile, suggestion.Fixes, reported.TakesOut)
		if says := judged.Suggestions[index].Deletes; isJudged && !isJudgedRight(deleted, says) {
			return fmt.Sprintf("beside the comments its rule takes out, the suggestion %s deletes %q, and the guard "+
				"says %q", suggestion.Message.Id, deleted, says)
		}
	}
	return ""
}

// deletedBeside is the text of each comment fixes delete, but for one for each of takesOut, and false for a repair that
// can't be judged. It goes by the comments' words, since of equal comments nothing says which of them went.
func deletedBeside(sourceFile *ast.SourceFile, fixes []rule.Fix, takesOut []core.TextRange) ([]string, bool) {
	if len(fixes) == 0 {
		return nil, true
	}
	leftOut, _, isJudged := commentsLeftOut(sourceFile, fixes)
	onPurpose := map[string]int{}
	for _, taken := range takesOut {
		onPurpose[sourceFile.Text()[taken.Pos():taken.End()]]++
	}
	var deleted []string
	for _, comment := range leftOut {
		if onPurpose[comment.Text] > 0 {
			onPurpose[comment.Text]--
			continue
		}
		deleted = append(deleted, comment.Text)
	}
	return deleted, isJudged
}

// isJudgedRight is whether said, the comments the guard names, fits deleted, the ones a parse finds gone: each it names
// is gone, and it names one where any is. It may name fewer, since a comment behind a `//` one that lost its line is
// part of that comment now, and the guard names the first.
func isJudgedRight(deleted []string, said []string) bool {
	waiting := slices.Clone(deleted)
	for _, comment := range said {
		index := slices.Index(waiting, comment)
		if index < 0 {
			return false
		}
		waiting = slices.Delete(waiting, index, index+1)
	}
	return len(deleted) == 0 || len(said) > 0
}
