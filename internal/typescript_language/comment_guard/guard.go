// Package comment_guard keeps a fix from deleting a comment somebody wrote.
//
// Every finding passes through a Guard between the rule that reports it and everything that reads it. A fix that would
// delete a comment, or pull code up behind a `//` one, is dropped and the finding stays, naming the comment
// (rule.Diagnostic's WouldDelete). A suggestion is still offered, since only a person applies one, and names what it
// deletes (rule.Suggestion's Deletes). A rule whose work is to take a comment out names that comment (TakesOut).
package comment_guard

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comment_ranges"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// Guard judges the findings of one source file. It finds the file's comments the first time a finding brings an edit,
// and keeps them. Not safe for concurrent use, as a file's rules run on one goroutine. The zero Guard holds none.
type Guard struct {
	sourceFile *ast.SourceFile
	comments   []comment_ranges.Range
	isRead     bool
}

// For is the guard of sourceFile.
func For(sourceFile *ast.SourceFile) Guard {
	return Guard{sourceFile: sourceFile}
}

// Judge is diagnostic as everything after its rule may see it: without its fix where that would delete a comment, and
// with each suggestion saying which comments it deletes.
func (guard *Guard) Judge(diagnostic rule.Diagnostic) rule.Diagnostic {
	if len(diagnostic.Fixes) == 0 && len(diagnostic.Suggestions) == 0 {
		return diagnostic
	}
	if diagnostic.SourceFile != nil && diagnostic.SourceFile != guard.sourceFile {
		// A finding about another file is judged by that file's comments.
		other := For(diagnostic.SourceFile)
		return other.Judge(diagnostic)
	}
	judged := diagnostic
	if deleted := guard.deletedBy(diagnostic.Fixes, diagnostic); len(deleted) > 0 {
		judged.Fixes, judged.WouldDelete = nil, deleted
	}
	for index, suggestion := range diagnostic.Suggestions {
		deleted := guard.deletedBy(suggestion.Fixes, diagnostic)
		if len(deleted) == 0 {
			continue
		}
		if len(judged.Suggestions) > 0 && &judged.Suggestions[0] == &diagnostic.Suggestions[0] {
			// The rule's own slice stays as the rule made it.
			judged.Suggestions = slices.Clone(diagnostic.Suggestions)
		}
		judged.Suggestions[index].Deletes = deleted
	}
	return judged
}

// deletedBy is the text of each comment that fixes touch and don't write back, but for the ones diagnostic takes out
// on purpose. Edits that overlap or reach past the file name none, since such a fix is refused where it is applied.
//
// A comment written back into a string counts as kept, since only a parse of the result could tell. The rules' tests
// parse it (rule_testing).
func (guard *Guard) deletedBy(fixes []rule.Fix, diagnostic rule.Diagnostic) []string {
	if len(fixes) == 0 || len(guard.read()) == 0 {
		return nil
	}
	source := guard.sourceFile.Text()
	rewrites, isApplicable := rewritesOf(source, fixes)
	if !isApplicable {
		return nil
	}
	var touched []comment_ranges.Range
	for index := range rewrites {
		var within []comment_ranges.Range
		rewrites[index], within = guard.touchedBy(rewrites[index].narrowed(source))
		touched = append(touched, within...)
	}
	touched = slices.DeleteFunc(touched, func(comment comment_ranges.Range) bool {
		return slices.ContainsFunc(diagnostic.TakesOut, func(taken core.TextRange) bool {
			return taken.Pos() == comment.Start && taken.End() == comment.End
		})
	})
	if len(touched) == 0 {
		return nil
	}

	needed := make(map[string]int, len(touched))
	for _, comment := range touched {
		needed[withoutSpacing(source[comment.Start:comment.End])]++
	}
	written := map[string]int{}
	for _, rewrite := range rewrites {
		rewrite.countComments(source, needed, written)
	}
	var deleted []string
	for _, comment := range touched {
		words := source[comment.Start:comment.End]
		if key := withoutSpacing(words); written[key] > 0 {
			written[key]--
			continue
		}
		deleted = append(deleted, words)
	}
	return deleted
}

// read is the file's comments in source order. They are found from its tree at every gap between two tokens, since the
// list the rules share (comments.ForFile) looks beside nodes alone in a file without JSX, and misses some.
func (guard *Guard) read() []comment_ranges.Range {
	if !guard.isRead && guard.sourceFile != nil {
		guard.isRead = true
		if source := guard.sourceFile.Text(); strings.Contains(source, "//") || strings.Contains(source, "/*") {
			guard.comments = comment_ranges.Of(guard.sourceFile)
		}
	}
	return guard.comments
}

// touchedBy is the comments changed changes, and changed widened to hold each of them whole.
//
// It touches one it shares a byte with. It touches a `//` comment that ends where it starts as well, because the line
// ending behind such a comment is what keeps the code below out of it.
func (guard *Guard) touchedBy(changed rewrite) (rewrite, []comment_ranges.Range) {
	first, _ := slices.BinarySearchFunc(guard.comments, changed.start,
		func(comment comment_ranges.Range, start int) int { return comment.End - start })
	last := first
	for last < len(guard.comments) && guard.comments[last].Start < changed.end {
		last++
	}
	within := guard.comments[first:last]
	if len(within) > 0 && within[0].IsBlock && within[0].End == changed.start {
		within = within[1:]
	}
	if len(within) == 0 {
		return changed, nil
	}
	source := guard.sourceFile.Text()
	start, end := min(changed.start, within[0].Start), max(changed.end, within[len(within)-1].End)
	return rewrite{
		start: start,
		end:   end,
		text:  source[start:changed.start] + changed.text + source[changed.end:end],
	}, within
}
