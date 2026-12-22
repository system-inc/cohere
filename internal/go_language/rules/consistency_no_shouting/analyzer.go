// Package consistency_no_shouting is cohere-go's rule that a comment speaks in a normal voice.
//
// All-caps reads as aggression, and it spreads: a reader mirrors the register of what they are answering, so one
// shouted comment ratchets a file's comments into block capitals until emphasis means nothing. The judgment of what
// counts as shouting, the acronym safe list and the masks that hide code, lives in internal/text_rules/shouting, which
// the TypeScript rule nexus/consistency-no-shouting reads too, so the two rules agree on what an acronym is.
//
// Go writes its doc comments as a run of // lines where TypeScript writes one block comment, so a comment group is
// masked as one text, each // line's slashes and the one space after them set aside the way a block comment's
// gutter is. A fence, an indented code block, or a quote or backtick pair that wraps across a group's lines is then
// code here as it is inside a block comment, and a command line on a // line is masked. Each comment still reports
// only its own words, each at the word. Go's own notations are not prose and are not read: directives, go/doc notes,
// an example's output, the C above an import of "C", and the marker a generated file opens with. Which comments are
// prose, and the text a group makes, are internal/go_language/rules/comment_text's, the one reading cohere-go's comment
// rules share.
package consistency_no_shouting

import (
	"go/ast"
	"go/token"
	"slices"

	"golang.org/x/tools/go/analysis"

	"github.com/system-inc/cohere/internal/go_language/cgo_translation"
	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules/comment_text"
	"github.com/system-inc/cohere/internal/text_rules/shouting"
	"github.com/system-inc/cohere/policy"
)

// Name is what a finding of this rule prints.
const Name = "cohere-go/consistency-no-shouting"

// Analyzer runs the rule over one package.
var Analyzer = &analysis.Analyzer{
	Name: "consistency_no_shouting",
	Doc: "Flags a comment holding an all-caps word that is not an acronym on the shared safe list, because shouting " +
		"spreads to the next reader's comments. Code in backticks or quotes, directives, go/doc notes, an " +
		"example's output, the C above an import of \"C\" and a generated file's " +
		"`// Code generated ... DO NOT EDIT.` marker are not read.",
	Run: run,
}

// Rule is this rule's entry in cohere-go's registry.
var Rule = rule.Rule{Name: Name, Origin: rule.OriginOwn, TypeAware: false, Analyzer: Analyzer}

var shoutingInCommentMessage = policy.MessageOf(Name, "shoutingInComment")

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		outputs := comment_text.ExampleOutputGroups(pass.Fset, file)
		marker := comment_text.GeneratedMarker(file)
		preambles := cgo_translation.Preambles(file)
		for _, group := range file.Comments {
			if outputs[group] || slices.Contains(preambles, group) {
				continue
			}
			judgeGroup(pass, group, marker)
		}
	}
	return nil, nil
}

// judgeGroup masks a comment group as one text, then reports each shout left in each comment's own span of it, one
// finding per word covering the word's bytes, so a fix lands on what shouted rather than the whole comment. marker is
// the file's generated-code marker, or nil.
func judgeGroup(pass *analysis.Pass, group *ast.CommentGroup, marker *ast.Comment) {
	if !anyReadCommentShouts(group, marker) {
		return
	}
	joined := comment_text.Join(group, marker)
	text := joined.Text
	// Asked again of the joined text, since a comment the gate admitted for its go/doc note marker alone holds no
	// shout once the marker is blanked, and masking costs more than the asking.
	if !shouting.HasShoutedToken(text) {
		return
	}
	masked, definedAcronyms := shouting.MaskAndFindDefinedAcronyms(text)
	for _, span := range joined.Spans {
		for _, shouted := range shouting.ShoutedTokensInMasked(masked[span.Start:span.End], definedAcronyms) {
			start := span.Position(shouted.Offset)
			pass.Report(analysis.Diagnostic{
				Pos:      start,
				End:      start + token.Pos(len(shouted.Text)),
				Category: shoutingInCommentMessage.Id,
				Message: shoutingInCommentMessage.Render(map[string]string{
					"tokens": shouting.QuotedTokenList([]string{shouted.Text}),
				}),
			})
		}
	}
}

// anyReadCommentShouts is the gate asked of each comment's own text before judgeGroup joins the group, so a group
// whose capitals are all acronyms, or sit only in a directive or the generated-code marker, allocates nothing. Two
// capitals in a row are asked first, being the cheaper scan, and the directive and the marker are passed over as
// judgeGroup passes over them.
//
// It cannot skip a finding. A finding is a shouted token of the masked joined text, so by shouting.HasShoutedToken's
// argument a shouted token of the joined text, and a token holds no newline, so it lies in one comment's body. That
// body is the comment's text with only its delimiters cut and a go/doc note marker blanked, and every byte beside
// what was cut or blanked, a slash, a star, a space or the marker's closing parenthesis, is neither a word character
// nor a hyphen or ampersand that joins a run. So a token, and the run it is judged in, reads the same in the text as
// in the body, and the comment's text holds it. The marker's own capitals can only admit a group, never hide one.
func anyReadCommentShouts(group *ast.CommentGroup, marker *ast.Comment) bool {
	for _, comment := range group.List {
		if comment == marker || !shouting.HasAdjacentUppercaseLetters(comment.Text) {
			continue
		}
		if !comment_text.IsDirective(comment.Text) && shouting.HasShoutedToken(comment.Text) {
			return true
		}
	}
	return false
}
