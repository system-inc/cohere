package nexus

import (
	"slices"
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/directives"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// Four or fewer double-slash lines read fine as a stack; the block delimiters would be noise.
const defaultMaximumLineCount = 4

// prefixesReadElsewhere begin the comments whose reader a rule can't ask: other tools', and the one cohere's formatter
// honors, since a rule package that imported the formatter would be rebuilt with it. Every other comment a tool reads
// is asked of its reader (isDirectiveComment).
//
// Editors fold code between a `#region` and an `#endregion` in line comments alone, and TSLint reads its word only at a
// comment's start, where a block has a star. Two are not here. A `biome-ignore` goes on working in a block, because
// Biome reads every line of one. A `prettier-ignore` is an ordinary comment to cohere's formatter (#ft27ahs).
var prefixesReadElsewhere = []string{
	"cohere-format-ignore", "istanbul ", "c8 ", "v8 ", "#__PURE__", "global ", "globals ", "exported ",
	"#region", "#endregion", "tslint:",
}

const consistencyNoLongLineCommentId = "longLineComment"

// consistencyNoLongLineCommentText is the rule's message, whose wording lives in
// `policy/messages/typescript/consistency-no-long-line-comment.json`.
var consistencyNoLongLineCommentText = policy.MessageOf(
	"nexus/consistency-no-long-line-comment",
	consistencyNoLongLineCommentId,
)

// ConsistencyNoLongLineComment requires a block comment for a long run of line comments.
//
//	valid:   four consecutive // lines
//	invalid: five consecutive // lines
//
// A comment a tool reads, such as `// cohere-disable-next-line no-eval`, is never folded: inside a block it stops
// working. It ends the run above it and begins another below it, and each is counted and folded by itself, which
// leaves the directive right above the code it is for (#s0ywd50).
//
// The fix preserves each line's text verbatim and changes only the delimiters, which is what makes
// it safe to apply unattended. It is withheld in the three places where the delimiters matter (isSafeToFold).
var ConsistencyNoLongLineComment = rule.Rule[ConsistencyNoLongLineCommentOptions]{
	Name: "nexus/consistency-no-long-line-comment",
	Run: func(ruleContext rule.Context, options rule.Given[ConsistencyNoLongLineCommentOptions]) rule.Listeners {
		if ruleContext.SourceFile == nil {
			return nil
		}

		maximumLineCount := defaultMaximumLineCount
		if settings, hasSettings := options.Read(); hasSettings && settings.MaximumLineCount > 0 {
			maximumLineCount = settings.MaximumLineCount
		}

		return rule.Listeners{
			ast.KindSourceFile: func(node *ast.Node) {
				sourceLines := strings.Split(ruleContext.SourceFile.Text(), "\n")

				// A stack no longer than the maximum holds no longer run, so its comments are never read.
				var stack []comments.Comment
				flush := func() {
					if len(stack) > maximumLineCount {
						for _, run := range runsBetweenDirectives(ruleContext.SourceFile, stack) {
							reportLineCommentRun(ruleContext, sourceLines, run, maximumLineCount)
						}
					}
					stack = nil
				}

				for _, comment := range comments.ForFile(ruleContext) {
					if !isFoldableLineComment(comment, sourceLines) {
						flush()
						continue
					}
					if len(stack) > 0 && !isConsecutiveComment(stack[len(stack)-1], comment) {
						flush()
					}
					stack = append(stack, comment)
				}
				flush()
			},
		}
	},
}

// ConsistencyNoLongLineCommentOptions lets a project pick its own threshold.
type ConsistencyNoLongLineCommentOptions struct {
	// MaximumLineCount is the longest run of line comments left alone. Zero means the default.
	MaximumLineCount int `json:"maximumLineCount"`
}

// isFoldableLineComment reports whether a comment can join a stack at all.
func isFoldableLineComment(comment comments.Comment, sourceLines []string) bool {
	if comment.IsBlock {
		return false
	}
	// Only a comment alone on its line can be folded. One trailing real code shares the line, so
	// replacing it with a block would swallow the code before it.
	if comment.StartLine < 0 || comment.StartLine >= len(sourceLines) {
		return false
	}
	line := sourceLines[comment.StartLine]
	if comment.StartColumn > len(line) {
		return false
	}
	return text.TrimWhitespace(line[:comment.StartColumn]) == ""
}

// runsBetweenDirectives splits a stack of line comments at each directive in it, and leaves the directives out.
func runsBetweenDirectives(sourceFile *ast.SourceFile, stack []comments.Comment) [][]comments.Comment {
	runs := [][]comments.Comment{nil}
	for _, comment := range stack {
		if isDirectiveComment(sourceFile, comment) {
			runs = append(runs, nil)
			continue
		}
		runs[len(runs)-1] = append(runs[len(runs)-1], comment)
	}
	return runs
}

// isDirectiveComment reports whether a line comment is one a tool reads rather than prose. Each kind is asked of the
// reader that makes it work, so a spelling that reader learns is spared here too:
//
//	a disable, by the suppression index's own parse
//	a disable or an enable for a range, which does nothing in a line comment and is reported as such where it stands
//	a `@ts-ignore` or `@ts-expect-error`, by the list the compiler kept of the file
//	a `@ts-nocheck` or a `/// <reference>`, by the compiler too
//	any other, by how it begins (prefixesReadElsewhere)
func isDirectiveComment(sourceFile *ast.SourceFile, comment comments.Comment) bool {
	if _, isHonored := directives.Recognize(comment.Text); isHonored {
		return true
	}
	if _, isRange := directives.ParseLineCommentRange(comment.Text); isRange {
		return true
	}
	isRead := slices.ContainsFunc(sourceFile.CommentDirectives, func(directive ast.CommentDirective) bool {
		return directive.Loc.Pos() == comment.Range.Pos()
	})
	if isRead || directives.IsReadForTheWholeFile(comment.Text) {
		return true
	}
	body := text.TrimWhitespace(strings.TrimPrefix(comment.Text, "//"))
	return slices.ContainsFunc(prefixesReadElsewhere, func(prefix string) bool {
		return strings.HasPrefix(body, prefix)
	})
}

// isConsecutiveComment reports whether two comments stack.
//
// Adjacent lines are not enough: the columns must match too, so a trailing comment sitting at the
// end of a code line never joins the passage above it.
func isConsecutiveComment(previous comments.Comment, current comments.Comment) bool {
	if previous.EndLine+1 != current.StartLine {
		return false
	}
	return previous.StartColumn == current.StartColumn
}

// reportLineCommentRun reports a run that is too long, with a fix when one is safe.
func reportLineCommentRun(
	ruleContext rule.Context,
	sourceLines []string,
	run []comments.Comment,
	maximumLineCount int,
) {
	if len(run) <= maximumLineCount {
		return
	}

	first, last := run[0], run[len(run)-1]
	runRange := core.NewTextRange(first.Range.Pos(), last.Range.End())

	message := rule.Message{
		Id:          consistencyNoLongLineCommentId,
		Description: consistencyNoLongLineCommentText.Render(map[string]string{"lineCount": strconv.Itoa(len(run))}),
	}

	block := blockCommentFromRun(run)
	if !isSafeToFold(ruleContext.SourceFile, sourceLines, run, block) {
		ruleContext.ReportRange(runRange, message)
		return
	}

	takesOut := make([]core.TextRange, 0, len(run))
	for _, comment := range run {
		takesOut = append(takesOut, comment.Range)
	}
	ruleContext.Report(rule.Diagnostic{
		Range:      runRange,
		Message:    message,
		SourceFile: ruleContext.SourceFile,
		Fixes:      []rule.Fix{rule.ReplaceRange(runRange, block)},
		TakesOut:   takesOut,
	})
}

// isSafeToFold reports whether a run can become the block without changing what anything means. Three can't, and are
// left for a person to rephrase or move:
//
//	one with a star-slash in it, which would close the block early
//	one that says in a block what it doesn't in line comments: `// eslint-disable no-eval, or so we thought` is a
//	sentence, and `// @jsx h` is nothing, but a block that holds either silences a rule or changes how JSX compiles
//	one under a `@ts-ignore`, which reaches the code below over line comments and not over a block
func isSafeToFold(sourceFile *ast.SourceFile, sourceLines []string, run []comments.Comment, block string) bool {
	for _, comment := range run {
		if strings.Contains(comment.Text, "*/") {
			return false
		}
	}
	if _, isHonored := directives.Recognize(block); isHonored || directives.IsReadForTheWholeFile(block) {
		return false
	}
	return !isUnderATypeScriptDirective(sourceFile, sourceLines, run[0].StartLine)
}

// isUnderATypeScriptDirective reports whether a `@ts-ignore` or `@ts-expect-error` above a line reaches past it.
// TypeScript looks for one upward from an error, over blank lines and line comments, and stops at any other line, a
// block comment's among them.
func isUnderATypeScriptDirective(sourceFile *ast.SourceFile, sourceLines []string, line int) bool {
	directiveLines := map[int]bool{}
	for _, directive := range sourceFile.CommentDirectives {
		directiveLines[strings.Count(sourceFile.Text()[:directive.Loc.Pos()], "\n")] = true
	}
	for above := line - 1; above >= 0; above-- {
		if directiveLines[above] {
			return true
		}
		content := text.TrimWhitespace(sourceLines[above])
		if content != "" && !strings.HasPrefix(content, "//") {
			return false
		}
	}
	return false
}

// blockCommentFromRun rewrites a run as a block, keeping each line's text and the run's indentation.
//
// The double-slash and its single following space are stripped so the prose lands flush against the
// star gutter, which is the only reflowing the fix does.
func blockCommentFromRun(run []comments.Comment) string {
	indent := strings.Repeat(" ", run[0].StartColumn)

	var builder strings.Builder
	builder.WriteString("/*\n")
	for _, comment := range run {
		body := strings.TrimPrefix(comment.Text, "//")
		body = strings.TrimPrefix(body, " ")
		if text.TrimWhitespace(body) == "" {
			builder.WriteString(indent + " *\n")
			continue
		}
		builder.WriteString(indent + " * " + body + "\n")
	}
	builder.WriteString(indent + " */")
	return builder.String()
}
