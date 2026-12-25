package rule_testing

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// Result is what one rule saw in one file.
type Result struct {
	Diagnostics []rule.Diagnostic
	SourceFile  *ast.SourceFile
	// ByteOrderMark is the mark the fixture opened with, which SourceFile's text doesn't hold.
	ByteOrderMark rule.ByteOrderMark
	// Notes is every note the rule recorded on the file, counted by key, as the walk counts them: a skip, a
	// pattern that timed out, a fact the rule counts rather than reports. Empty when it recorded none.
	Notes map[string]int

	// capture is the case the docs capture records when an assertion passes on this result; see
	// documentation_capture.go. Nil unless COHERE_DOCS_CAPTURE is set.
	capture *capturedRun

	// reported is Diagnostics as the rule handed them over, before comment_guard judged them.
	reported []rule.Diagnostic
}

// Contents is the fixture as its file holds it: its text, behind the UTF-8 byte order mark it opened with, if any.
func (result Result) Contents() string {
	if result.ByteOrderMark == rule.ByteOrderMarkUtf8 {
		return rule.ByteOrderMarkText + result.SourceFile.Text()
	}
	return result.SourceFile.Text()
}

// MessageIds returns the ids of every finding, in the order they were reported.
func (result Result) MessageIds() []string {
	ids := make([]string, 0, len(result.Diagnostics))
	for _, diagnostic := range result.Diagnostics {
		ids = append(ids, diagnostic.Message.Id)
	}
	return ids
}
