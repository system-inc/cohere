package rule

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
)

// Diagnostic is one finding: a range, what is wrong there, and optionally how to repair it.
type Diagnostic struct {
	RuleName    string
	Range       core.TextRange
	Message     Message
	SourceFile  *ast.SourceFile
	Fixes       []Fix
	Suggestions []Suggestion

	// TakesOut is the exact range of each comment that Fixes or a suggestion deletes or rewrites on purpose, for a rule
	// whose work that is. A fix that deletes any other comment is held (comment_guard).
	TakesOut []core.TextRange
	// WouldDelete is the text of each comment a held fix would have deleted. Fixes is then empty. A rule leaves it
	// unset.
	WouldDelete []string
	// WouldPart is why a fix was held that would take code off the line its disable comment covers
	// (program.HoldFixesThatMoveSilencedCode). Fixes is then empty. A rule leaves it unset.
	WouldPart string

	// Parted is what a walk adds after the message where a disable comment and the code it may be meant for stand on
	// different lines (program.PartedCode), empty for every other finding. It is apart from the message because the
	// message is part of what makes two programs' findings one, and whether the two are parted is one program's view.
	Parted string
}

// Words is what a person reads of a finding: its message, and what a walk added to it as sentences of their own.
func (diagnostic Diagnostic) Words() string {
	if diagnostic.Parted == "" {
		return diagnostic.Message.Description
	}
	// A rule may end its message with no full stop, and then the two would run together.
	return strings.TrimSuffix(diagnostic.Message.Description, ".") + ". " + diagnostic.Parted
}

// Location is where a finding is, as every view of it names the place: the file's name, and the 1-based
// line and column of the range's start, the column in UTF-16 units as tsc counts it. Empty and zero for a finding
// with no file. cohere's own printers and the in-process runner (rule_runner) both read it, so the two name one
// place one way.
func (diagnostic Diagnostic) Location() (fileName string, line int, column int) {
	if diagnostic.SourceFile == nil {
		return "", 0, 0
	}
	line, character := scanner.GetLineAndCharacterOfPosition(diagnostic.SourceFile, diagnostic.Range.Pos())
	return diagnostic.SourceFile.FileName().AsString(), line + 1, character + 1
}
