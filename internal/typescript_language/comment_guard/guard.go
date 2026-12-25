// Package comment_guard keeps a fix from deleting a comment somebody wrote.
//
// Every finding passes through a Guard between the rule that reports it and everything that reads it. A fix that would
// delete a comment, or pull code up behind a `//` one, is dropped and the finding stays, naming the comment
// (rule.Diagnostic's WouldDelete). A suggestion that deletes a comment is still offered, since only a person applies
// one, and names what it deletes (rule.Suggestion's Deletes). One that would hide code behind a `//` comment isn't
// offered. A rule whose work is to take a comment out names that comment (TakesOut).
package comment_guard

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// Guard judges the findings of one source file. It takes the file's comments the first time a finding brings an edit,
// and keeps them. Not safe for concurrent use, as a file's rules run on one goroutine. The zero Guard holds none.
type Guard struct {
	sourceFile *ast.SourceFile
	fileCache  *rule.FileCache
	comments   []comments.Comment
	isRead     bool
}

// For is the guard of sourceFile. fileCache is the one the file's rules share, so its comments are found once for all.
func For(sourceFile *ast.SourceFile, fileCache *rule.FileCache) Guard {
	return Guard{sourceFile: sourceFile, fileCache: fileCache}
}

// Judge is diagnostic as everything after its rule may see it: without its fix where that would delete a comment, and
// with each suggestion saying which comments it deletes, but for one that would hide code.
func (guard *Guard) Judge(diagnostic rule.Diagnostic) rule.Diagnostic {
	if len(diagnostic.Fixes) == 0 && len(diagnostic.Suggestions) == 0 {
		return diagnostic
	}
	if diagnostic.SourceFile != nil && diagnostic.SourceFile != guard.sourceFile {
		// A finding about another file is judged by that file's comments.
		other := For(diagnostic.SourceFile, nil)
		return other.Judge(diagnostic)
	}
	judged := diagnostic
	if deleted, _ := guard.deletedBy(diagnostic.Fixes, diagnostic); len(deleted) > 0 {
		judged.Fixes, judged.WouldDelete = nil, deleted
	}
	// A slice of its own, so the rule's stays as the rule made it.
	judged.Suggestions = nil
	for _, suggestion := range diagnostic.Suggestions {
		deleted, hidesCode := guard.deletedBy(suggestion.Fixes, diagnostic)
		if hidesCode {
			continue
		}
		suggestion.Deletes = deleted
		judged.Suggestions = append(judged.Suggestions, suggestion)
	}
	return judged
}

// deletedBy is the text of each comment that fixes touch and don't write back, but for the ones diagnostic takes out
// on purpose, and whether code would stand behind a `//` one of them, which is then a comment too. Edits that overlap
// or reach past the file name none, since such a fix is refused where it is applied.
//
// A comment written back into a string counts as kept, since only a parse of the result could tell. The rules' tests
// parse it (rule_testing).
func (guard *Guard) deletedBy(fixes []rule.Fix, diagnostic rule.Diagnostic) ([]string, bool) {
	if len(fixes) == 0 || len(guard.read()) == 0 {
		return nil, false
	}
	source := guard.sourceFile.Text()
	rewrites, isApplicable := rewritesOf(source, fixes)
	if !isApplicable {
		return nil, false
	}
	var touched []comments.Comment
	for index := range rewrites {
		if len(guard.touchedBy(rewrites[index])) == 0 {
			// Nothing to compare the old and new text for, which costs their length.
			continue
		}
		rewrites[index] = rewrites[index].narrowed(source)
		if within := guard.touchedBy(rewrites[index]); len(within) > 0 {
			rewrites[index] = rewrites[index].widened(source, within)
			touched = append(touched, within...)
		}
	}
	touched = slices.DeleteFunc(touched, func(comment comments.Comment) bool {
		return slices.Contains(diagnostic.TakesOut, comment.Range)
	})
	if len(touched) == 0 {
		return nil, false
	}

	needed := make(map[string]int, len(touched))
	for _, comment := range touched {
		needed[withoutSpacing(comment.Text)]++
	}
	written, lengthened := map[string]int{}, map[string]bool{}
	for _, rewrite := range rewrites {
		rewrite.countComments(source, needed, written, lengthened)
	}
	var deleted []string
	hidesCode := false
	for _, comment := range touched {
		if key := withoutSpacing(comment.Text); written[key] > 0 {
			written[key]--
			continue
		} else if lengthened[key] {
			hidesCode = true
		}
		deleted = append(deleted, comment.Text)
	}
	return deleted, hidesCode
}

// read is the file's comments in source order, from the list its rules share.
func (guard *Guard) read() []comments.Comment {
	if !guard.isRead && guard.sourceFile != nil {
		guard.isRead = true
		if source := guard.sourceFile.Text(); strings.Contains(source, "//") || strings.Contains(source, "/*") {
			guard.comments = comments.ForFile(rule.Context{SourceFile: guard.sourceFile, FileCache: guard.fileCache})
		}
	}
	return guard.comments
}

// touchedBy is the comments changed may change: each it shares a byte with, and one that ends where it starts. The
// line ending behind a `//` comment is what keeps the code below out of it.
func (guard *Guard) touchedBy(changed rewrite) []comments.Comment {
	first, _ := slices.BinarySearchFunc(guard.comments, changed.start,
		func(comment comments.Comment, start int) int { return comment.Range.End() - start })
	last := first
	for last < len(guard.comments) && guard.comments[last].Range.Pos() < changed.end {
		last++
	}
	return guard.comments[first:last]
}
