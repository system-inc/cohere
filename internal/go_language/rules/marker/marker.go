// Package marker reads the reasoned marker comments that excuse a finding of our own rules, `// Not parallel:
// <reason>`, `// Ignored: <reason>`, `// Invariant: <reason>` and their kin, the one way every rule that accepts one
// reads it, save the two named below.
//
// A marker counts only where it opens a comment line, so a sentence that merely mentions it excuses nothing, and a
// marker with nothing after its colon is told apart from one that gives a reason, since it tells the next reader
// nothing. A comment speaks for a node from directly above it, on lines of its own, or from the end of the node's
// last line. A comment trailing the code on the line above a node belongs to that line, not to the node below it.
//
// Every rule's marker is a constant of this package, listed in All, whether or not the rule reads it through Read.
//
// Two rules keep a reading of their own on purpose, though their markers live here with the rest:
// concurrency-no-buffered-wait-delay's `// WaitDelay:` and correctness-require-declared-walk's `// Reads:`. Each is a
// port of an Adamic rule, and keeps Adamic's line reading, in which a marker covers its own line and the line after
// its group, so `work() // WaitDelay: why` still excuses the line below. Their ports are held to excuse exactly what
// Adamic's rules excuse, and a `Reads:` glob feeds a planner that reads it the same way, so that reading is not drift
// for this package to absorb.
package marker

import (
	"go/ast"
	"go/token"
	"strings"
	"sync"

	"github.com/system-inc/cohere/internal/go_language/cgo_translation"
	"github.com/system-inc/cohere/internal/go_language/rules/positions"
)

// Excuse is what a comment says about why a finding is excused. The values are ordered so a stronger excuse compares
// greater, and the excuse several comments give together is the max of theirs.
type Excuse int

const (
	// None is a comment, or no comment, that holds no marker.
	None Excuse = iota
	// WithoutReason is a marker with nothing after its colon. It excuses nothing, and a rule names the missing reason
	// in a message of its own.
	WithoutReason
	// WithReason is a marker followed by a reason, which excuses the finding.
	WithReason
)

// Read is the excuse group gives under marker, the marker's text up to and including its colon, matched as written.
// The marker counts where it opens any line of any comment in the group, after the comment's own slashes, stars and
// spaces, and the text after it on that line, less the */ that closes a block comment, is the reason. A nil group
// says nothing.
func Read(group *ast.CommentGroup, marker string) Excuse {
	if group == nil {
		return None
	}
	found := None
	for _, comment := range group.List {
		for _, line := range strings.Split(comment.Text, "\n") {
			// A starred continuation line of a block comment opens with its star, which is the comment's and not the
			// text's, as the slashes of a line comment are.
			opening := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "/*"))
			reason, hasMarker := strings.CutPrefix(opening, marker)
			if !hasMarker {
				continue
			}
			if strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(reason), "*/")) != "" {
				return WithReason
			}
			found = WithoutReason
		}
	}
	return found
}

// codeOnLine is where code sits on one line: the earliest place it begins or ends there and the latest, each no
// position on a line without code.
type codeOnLine struct {
	first token.Pos
	last  token.Pos
}

// NewIndex is the index of file's comment groups, reading each position's line from table, which finds them on its
// first question. Finding them then and not now cannot change an answer: they are found from the same file and table,
// which no rule changes, and sync.OnceValue finds them once and hands every question, on any goroutine, that result.
func NewIndex(table *positions.Table, file *ast.File) *Index {
	index := &Index{table: table}
	index.groups = sync.OnceValue(func() *commentLines {
		index.built.Store(true)
		return findCommentLines(table, file)
	})
	return index
}

// findCommentLines finds file's comment groups by line, reading each position's line from table. Where code sits on a
// line is read from where the file's nodes begin and end in the AST, never from the source text.
func findCommentLines(table *positions.Table, file *ast.File) *commentLines {
	found := &commentLines{
		ownLinesEndingOn: map[int]*ast.CommentGroup{},
		startingOn:       map[int][]*ast.CommentGroup{},
	}
	// The walk reads its lines from the file's own, trying first the line the last node started on: the walk meets
	// nodes in the order they start, so the next one mostly starts on it too, and a node mostly ends on the line it
	// starts on.
	lines := table.Lines(file)
	// The earliest and latest place code begins or ends on each line, by line. A token of code that is no node of its
	// own, a closing brace or a keyword, opens or closes a node on its line, the brace its block's end and the keyword
	// its statement's start, so these bound the code on a line. One slice for the file's lines rather than a map that
	// grows with them, and longer when a file the table does not hold puts code on a line past it.
	code := make([]codeOnLine, lines.LineCount()+1)
	startLine := 0
	ast.Inspect(file, func(node ast.Node) bool {
		switch node.(type) {
		case nil:
			return true
		case *ast.Comment, *ast.CommentGroup:
			return false
		}
		for each, position := range []token.Pos{node.Pos(), node.End()} {
			// An empty field list or another implicit part of the tree has no position, and stands on no line.
			if !position.IsValid() {
				continue
			}
			line := lines.LineNear(position, startLine)
			if each == 0 {
				startLine = line
			}
			if line >= len(code) {
				code = append(code, make([]codeOnLine, line+1-len(code))...)
			}
			// No position is a line without code yet, since every position recorded is a valid one, after it.
			if code[line].first == token.NoPos || position < code[line].first {
				code[line].first = position
			}
			if position > code[line].last {
				code[line].last = position
			}
		}
		// What the cgo tool made of a name of C's ends where the name does, and the identifier inside it past that.
		return !cgo_translation.IsNameOfC(node)
	})
	for _, group := range file.Comments {
		startLine := table.Line(group.Pos())
		endLine := table.Line(group.End())
		found.startingOn[startLine] = append(found.startingOn[startLine], group)
		// A node ending where the comment starts, `work()// note`, is code before it as much as one ending earlier,
		// and one starting where it ends, `/* note */work()`, is code after it.
		if startLine < len(code) && code[startLine].first != token.NoPos && code[startLine].first <= group.Pos() {
			continue
		}
		if endLine < len(code) && code[endLine].last >= group.End() {
			continue
		}
		found.ownLinesEndingOn[endLine] = group
	}
	return found
}
