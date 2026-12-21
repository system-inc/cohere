// Package comment_text is a Go file's comments as cohere-go's comment rules read them: which comments are prose, and
// the one text a comment group makes, so every rule that judges a comment's words reads the same text.
// cohere-go/consistency-no-shouting reads it. It is Swift's CommentText and the TypeScript rules' comment runs, held
// to one verdict by the text rules corpus.
//
// Go writes its doc comments as a run of // lines where TypeScript writes one block comment, so a comment group is one
// text, each // line's slashes and the one space after them set aside the way a block comment's gutter is. A fence,
// an indented code block, or a quote or backtick pair that wraps across a group's lines is then code here as it is
// inside a block comment. Go's own notations are not prose: a directive, a go/doc note's marker, an example's output,
// and the marker a generated file opens with.
package comment_text

import (
	"go/ast"
	"go/token"
	"regexp"
	"strings"

	"github.com/system-inc/cohere/internal/go_language/rules/declared_ownership"
	"github.com/system-inc/cohere/internal/text_rules/shouting"
)

var (
	// directive is go/doc's own definition of a directive comment, from go.dev/doc/comment: a line starting
	// //line, //extern or //export and a space, or a tool's //name:directive with no space after the slashes. It
	// is an instruction to a tool, //go:generate or //lint:ignore, and its arguments are the tool's words.
	directive = regexp.MustCompile(`^//(line |extern |export |[a-z0-9]+:[a-z0-9])`)

	// noteMarker is go/doc's note, `MARKER(uid)`, where it opens a comment: two or more capitals naming the kind
	// of note, `BUG(who)` the one go doc lists, and the uid in parentheses. go/doc collects these into their own
	// section, so the marker is notation; the note's body after it is prose and is read.
	noteMarker = regexp.MustCompile(`^/[/*][ \t]*([A-Z][A-Z]+\([^)]+\))`)

	// exampleOutput is go/doc's test for the comment that holds an example's expected output, which is whatever
	// the example prints, capitals and all.
	exampleOutput = regexp.MustCompile(`(?i)^[[:space:]]*(unordered )?output:`)
)

// IsDirective reports whether a comment's text, its slashes included, is a directive, which go/doc leaves out of the
// comment's text, so it is neither read nor a line between its neighbours.
func IsDirective(commentText string) bool {
	return directive.MatchString(commentText)
}

// GeneratedMarker is the first comment before file's package clause that is the generated-code marker, where
// go/ast.IsGenerated looks for it, or nil when file has none. The convention counts the line only there, so the same
// words after the package clause are a comment like any other and are read. What the marker is, its capitals the
// convention's and no writer's, is shouting.IsGeneratedMarker's one judgment, which the TypeScript rules read too.
func GeneratedMarker(file *ast.File) *ast.Comment {
	for _, group := range file.Comments {
		for _, comment := range group.List {
			if comment.Pos() > file.Package {
				return nil
			}
			if shouting.IsGeneratedMarker(comment.Text) {
				return comment
			}
		}
	}
	return nil
}

// IsRead reports whether a comment of a group is prose a rule reads: neither the file's generated-code marker, nil
// when it has none, nor a directive.
func IsRead(comment *ast.Comment, marker *ast.Comment) bool {
	return comment != marker && !IsDirective(comment.Text)
}

// Text is one comment group's read comments as one text, each body on its own line, and where each body sits in it.
type Text struct {
	Text  string
	Spans []Span
}

// Join is the text of a comment group's read comments (IsRead), each comment's body (BodyOf) joined by a newline, so a
// line of the text is a line of the source. marker is the file's generated-code marker, or nil.
func Join(group *ast.CommentGroup, marker *ast.Comment) Text {
	var joined strings.Builder
	spans := []Span{}
	for _, comment := range group.List {
		if !IsRead(comment, marker) {
			continue
		}
		if len(spans) > 0 {
			joined.WriteByte('\n')
		}
		start := joined.Len()
		body, bodyStart := BodyOf(comment)
		joined.WriteString(body)
		spans = append(spans, Span{Comment: comment, Start: start, End: joined.Len(), BodyStart: bodyStart})
	}
	return Text{Text: joined.String(), Spans: spans}
}

// BodyOf is the text of comment the masks read, and where it starts in the comment's text, so a word maps back to the
// file. A // line is shouting.GoCommentBody, which the warning-comment rule reads too, so the rules measure a code
// block's indentation alike. A block comment loses its `/*` and `*/` (#0n6zmqq), as the TypeScript rules and ESLint's
// comment value read one: the command patterns anchor at a line's start, so a `/* git commit --amend */` read whole
// opens on its delimiter and is never masked. The delimiters are cut, not blanked, since two spaces before a line's
// text would make it an indented code block. A go/doc note marker opening the comment is blanked, keeping every
// offset.
func BodyOf(comment *ast.Comment) (string, int) {
	body := shouting.GoCommentBody(comment.Text)
	// A // line's body is a suffix of its text, so what it lost from the front is where it starts.
	start := len(comment.Text) - len(body)
	if afterOpening, isBlock := strings.CutPrefix(comment.Text, "/*"); isBlock {
		// go/scanner reports an unterminated block comment as an error and the load stops, but the cut is safe
		// without its closer anyway.
		body = strings.TrimSuffix(afterOpening, "*/")
		start = len("/*")
	}
	location := noteMarker.FindStringSubmatchIndex(comment.Text)
	if location == nil {
		return body, start
	}
	// The marker follows the delimiter and any spaces or tabs after it, so it never starts before the body does.
	markerStart, markerEnd := location[2]-start, location[3]-start
	return body[:markerStart] + strings.Repeat(" ", markerEnd-markerStart) + body[markerEnd:], start
}

// ExampleOutputGroups is the comment group holding each example's expected output in file, found as go/doc finds it:
// the last comment group inside an example function's body, when its text opens with Output: or Unordered output:.
// An output comment anywhere else is only a comment, and go test does not compare against it.
func ExampleOutputGroups(fileSet *token.FileSet, file *ast.File) map[*ast.CommentGroup]bool {
	outputs := map[*ast.CommentGroup]bool{}
	// The file's own name, not one a //line directive gives it, since only a _test.go file holds examples.
	if !strings.HasSuffix(fileSet.PositionFor(file.Package, false).Filename, "_test.go") {
		return outputs
	}
	for _, declaration := range file.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction || !isExample(function) {
			continue
		}
		var last *ast.CommentGroup
		for _, group := range file.Comments {
			if group.Pos() < function.Body.Pos() {
				continue
			}
			if group.End() > function.Body.End() {
				break
			}
			last = group
		}
		if last != nil && exampleOutput.MatchString(last.Text()) {
			outputs[last] = true
		}
	}
	return outputs
}

// isExample is go/doc's reading of an example function: no receiver, a body, no parameters, and an example's name
// (declared_ownership.IsExampleName).
func isExample(function *ast.FuncDecl) bool {
	return function.Recv == nil && function.Body != nil && function.Type.Params.NumFields() == 0 &&
		declared_ownership.IsExampleName(function.Name.Name)
}
