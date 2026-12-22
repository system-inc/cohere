package driver

import (
	"bufio"
	"fmt"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/locale"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// The printers of one finding: TypeScript's own and a rule's, in the one shape tsc uses.

// printCompilerDiagnostic prints one of TypeScript's own findings, in the shape tsc uses so an
// editor's problem matcher recognizes it, with the runtimes whose programs found it after the message, so the
// position, code and message lead as tsc's do.
func printCompilerDiagnostic(invocation *cohereInvocation, diagnostic *ast.Diagnostic, runtimes []string) {
	sourceFile := diagnostic.File()
	if sourceFile == nil {
		printFinding(
			invocation,
			invocation.streams.output,
			compilerFinding(diagnostic, runtimes),
			fmt.Sprintf(
				"error TS%d: %s%s\n",
				diagnostic.Code(), diagnosticMessage(diagnostic), runtimesClause(runtimes),
			),
		)
		return
	}

	line, character := scanner.GetECMALineAndByteOffsetOfPosition(sourceFile, diagnostic.Loc().Pos())
	printFinding(invocation, invocation.streams.output, compilerFinding(diagnostic, runtimes), fmt.Sprintf(
		"%s:%d:%d - error TS%d: %s%s\n",
		sourceFile.FileName(), line+1, character+1, diagnostic.Code(), diagnosticMessage(diagnostic),
		runtimesClause(runtimes),
	))
}

// diagnosticMessage renders a compiler diagnostic's text.
//
// `MessageText()` is the wrong accessor and returns the empty string for every diagnostic the
// checker produces. A compiler diagnostic carries a message template and its arguments separately,
// and `messageText` is only populated for external diagnostics that arrive pre-localized. So a real
// type error printed as `error TS2322: ` with nothing after the colon, which is worse than not
// printing it: the reader is told a file is broken and not told how.
//
// `Localize` is what the compiler's own diagnostic writer uses. It renders the template with its
// arguments, and falls back to `messageText` for the external case, so it is correct for both rather
// than for the one that happened to be tested.
//
// The zero Locale selects the built-in English text, which is what this tool prints everywhere else.
func diagnosticMessage(diagnostic *ast.Diagnostic) string {
	return diagnostic.Localize(locale.Locale{})
}

// singleLineDescription collapses a message's internal newlines so one finding prints as one line.
//
// Named rather than inlined so a test can hold it. A test asserting `strings.ReplaceAll` on its own
// input passes whatever the printer does, which is a test of the standard library rather than of
// this program.
func singleLineDescription(description string) string {
	return strings.ReplaceAll(description, "\n", " ")
}

// printRuleDiagnostic prints one rule finding in the same shape, with the rule name where the error
// code goes, since a reader should not have to learn two formats. The settings give it its severity, and runtimes
// are the runtimes whose programs made it, none for the project's own program's, said after the rule, so the
// position, message and rule lead as they always have. held is why the fix phase did not make its repair, the zero
// fixHeld when it did not hold one, said last. What the rule offers and no run applies comes under the line.
func printRuleDiagnostic(
	invocation *cohereInvocation,
	out *bufio.Writer,
	diagnostic rule.Diagnostic,
	lintConfiguration *settings.Configuration,
	runtimes []string,
	held fixHeld,
) {
	finding := ruleFinding(diagnostic, lintConfiguration)
	finding.Runtimes = runtimeNamesOf(runtimes)
	finding.FixHeld = held
	sourceFile := diagnostic.SourceFile
	if sourceFile == nil {
		printFindingOffering(
			invocation,
			out,
			finding,
			ruleSuggestions(diagnostic),
			fmt.Sprintf("error %s: %s%s%s\n", diagnostic.RuleName, diagnostic.Message.Description,
				runtimesClause(runtimes), fixHeldClause(held)),
		)
		return
	}

	line, character := scanner.GetECMALineAndByteOffsetOfPosition(sourceFile, diagnostic.Range.Pos())

	// One finding is one line, whatever the message does internally.
	//
	// Two rules write a second paragraph into their description with an embedded newline, which put
	// the rule tag on a line carrying no position. Any reader keyed on `position ... [rule]` then
	// drops those findings silently, and it drops the longest messages, which are the ones carrying
	// advice. Four of 5,312 findings on the ahra tree wrapped that way, and an extractor that missed
	// them sent me four hours into a rule that was working correctly.
	//
	// Joining rather than forbidding the newline, because the rules are not wrong to want a second
	// paragraph: the message is the rule's to write and the line discipline is the printer's to keep.
	description := singleLineDescription(diagnostic.Message.Description)

	printFindingOffering(invocation, out, finding, ruleSuggestions(diagnostic), fmt.Sprintf(
		"%s:%d:%d - %s [%s/%s]%s%s\n",
		sourceFile.FileName(), line+1, character+1,
		description, diagnostic.RuleName, diagnostic.Message.Id, runtimesClause(runtimes), fixHeldClause(held),
	))
}
