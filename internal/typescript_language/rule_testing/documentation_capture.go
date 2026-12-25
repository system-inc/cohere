package rule_testing

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/documentation_data/capture"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// capturedRun is what a Run hands the docs capture, kept on its Result so the assertion that passes on
// it can record the case. Nil unless COHERE_DOCS_CAPTURE is set, which is every ordinary run.
//
// The website's examples are the cases these tests assert, rather than examples written for the site,
// so an example can only show what a passing test has shown (internal/documentation_data).
type capturedRun struct {
	rule       string
	file       string
	otherFiles int

	// options is the options the case was run with, as JSON, nil for a rule run unconfigured. optionsError is
	// why they did not encode, reported when the case is recorded.
	options      []byte
	optionsError error
}

// newCapturedRun starts a record for a Run, or returns nil when capture is off.
func newCapturedRun[Options any](
	ruleName string,
	fileName string,
	otherFiles int,
	options rule.Given[Options],
) *capturedRun {
	if capture.Directory() == "" {
		return nil
	}
	captured := &capturedRun{rule: ruleName, file: fileName, otherFiles: otherFiles}
	// Encoded here, while the options' type is known, so the record holds bytes rather than an untyped value.
	// Read uncounted: recording what the run was handed is not the rule reaching its options.
	if value, configured := options.ForDisplay(); configured {
		captured.options, captured.optionsError = json.Marshal(value)
	}
	return captured
}

// RecordAssertedCase records a case a test has just asserted by its own comparison rather than through
// an Expect helper: a replayed upstream corpus that checks each finding's span, text and message, which
// ExpectFindings cannot express. Call it only after that comparison passed. Without it the docs capture
// never sees the case, and rules.json never learns a message id only such a corpus asserts.
func RecordAssertedCase(test *testing.T, result Result) {
	test.Helper()
	outcome := capture.OutcomeFindings
	if len(result.Diagnostics) == 0 {
		outcome = capture.OutcomeClean
	}
	recordCase(test, result, outcome, "")
}

// recordCase writes the case an assertion just passed on. Called at the end of each Expect, after every
// check, so only an asserted outcome is ever recorded.
func recordCase(test *testing.T, result Result, outcome string, fixedSource string) {
	test.Helper()
	if result.capture == nil || result.SourceFile == nil {
		return
	}
	record := capture.Record{
		Rule:        result.capture.rule,
		File:        result.capture.file,
		Source:      result.SourceFile.Text(),
		OtherFiles:  result.capture.otherFiles,
		Outcome:     outcome,
		FixedSource: fixedSource,
	}
	record.Unparsed = !ParsesAsShown(record.File, record.Source) || !ParsesAsShown(record.File, record.FixedSource)
	if result.capture.optionsError != nil {
		// A case whose options cannot be shown cannot be an example either; the test itself passed.
		test.Logf("docs capture: skipping a case whose options do not encode: %v", result.capture.optionsError)
		return
	}
	if result.capture.options != nil {
		record.Options = result.capture.options
	}
	for _, diagnostic := range result.Diagnostics {
		sourceFile := result.SourceFile
		if diagnostic.SourceFile != nil {
			sourceFile = diagnostic.SourceFile
		}
		// Positioned as cohere prints a finding: one-based, the column a byte offset into the line.
		line, column := scanner.GetECMALineAndByteOffsetOfPosition(sourceFile, diagnostic.Range.Pos())
		endLine, endColumn := scanner.GetECMALineAndByteOffsetOfPosition(sourceFile, diagnostic.Range.End())
		record.Findings = append(record.Findings, capture.Finding{
			Line:        line + 1,
			Column:      column + 1,
			EndLine:     endLine + 1,
			EndColumn:   endColumn + 1,
			MessageId:   diagnostic.Message.Id,
			Message:     strings.ReplaceAll(diagnostic.Message.Description, "\n", " "),
			Fix:         len(diagnostic.Fixes) > 0,
			Suggestions: len(diagnostic.Suggestions),
		})
	}
	if writeError := capture.Write(record); writeError != nil {
		test.Fatalf("docs capture: %v", writeError)
	}
}

// ParsesAsShown reports whether source is code that parses under fileName, as a reader who copies an example from a
// rule's page needs. The parser takes any expression where a module's name goes, `import Head from next/head;`, and
// leaves it to the type check to say a string belongs there, so that is asked here too. A file the parser doesn't
// take by its name, `pages/_document` with no extension, is never TypeScript to a reader's tools, so it says no.
func ParsesAsShown(fileName string, source string) bool {
	// No tree comes back for text that doesn't parse, or for a file the parser doesn't take.
	_, _, sourceFile := edit.ParsesWithTree(fileName, source)
	return sourceFile != nil && !namesAModuleUnquoted(sourceFile.AsNode())
}

// namesAModuleUnquoted is whether an import or export at node or under it names its module with anything but a string.
func namesAModuleUnquoted(node *ast.Node) bool {
	var module *ast.Node
	switch node.Kind {
	case ast.KindImportDeclaration:
		module = node.AsImportDeclaration().ModuleSpecifier
	case ast.KindExportDeclaration:
		module = node.AsExportDeclaration().ModuleSpecifier
	case ast.KindExternalModuleReference:
		module = node.AsExternalModuleReference().Expression
	}
	return module != nil && !ast.IsStringLiteral(module) || node.ForEachChild(namesAModuleUnquoted)
}
