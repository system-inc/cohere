package driver

import (
	"path/filepath"
	"slices"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/moved_code"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// partedReason is why a file isn't formatted when that would part a comment from code it covers.
const partedReason = "formatting would part a disable comment from its code"

// silencedCode keeps formatting from parting a comment for one line from the code it silences a rule for. It has what
// the walk found, and what the rules that need no types found in each text a repair made since (relinter).
type silencedCode struct {
	walked map[string]program.SilencedCode
	typed  map[string]bool

	mutex sync.Mutex
	// asked is what the relinters found, by file and text.
	asked map[[2]string][]program.SilencedFinding
}

func newSilencedCode(walked map[string]program.SilencedCode, typed map[string]bool) *silencedCode {
	silenced := &silencedCode{
		walked: make(map[string]program.SilencedCode, len(walked)),
		typed:  typed,
		asked:  map[[2]string][]program.SilencedFinding{},
	}
	for fileName, code := range walked {
		silenced.walked[filepath.Clean(fileName)] = code
	}
	return silenced
}

// has is whether a comment for one line silenced anything in a file. One that silenced nothing is taken out
// before the file is formatted, so no repair makes code for it.
func (silenced *silencedCode) has(fileName string) bool {
	if silenced == nil {
		return false
	}
	_, isSilenced := silenced.walked[filepath.Clean(fileName)]
	return isSilenced
}

// keep takes what a relinter found silenced in a text of a file.
func (silenced *silencedCode) keep(fileName string, text string, found []program.SilencedFinding) {
	if silenced.has(fileName) {
		silenced.mutex.Lock()
		defer silenced.mutex.Unlock()
		silenced.asked[[2]string{filepath.Clean(fileName), text}] = found
	}
}

// covered is what is silenced in a text of a file where asked is what a relinter found there: that, and where the walk
// found rules that need types silenced, their code as in has it.
func (silenced *silencedCode) covered(
	fileName string, sourceFile *ast.SourceFile, asked []program.SilencedFinding,
) []program.SilencedFinding {
	if !silenced.has(fileName) || !slices.ContainsFunc(silenced.walked[filepath.Clean(fileName)].Findings,
		func(finding program.SilencedFinding) bool { return silenced.typed[finding.RuleName] }) {
		return asked
	}
	return silenced.in(fileName, sourceFile, moved_code.LayoutOf(sourceFile))
}

// in is what is silenced in a text of a file. No relinter asks a rule that needs types, so what the walk found of those
// is looked for on the line its comment covers now.
func (silenced *silencedCode) in(
	fileName string, sourceFile *ast.SourceFile, layout *moved_code.Layout,
) []program.SilencedFinding {
	walked := silenced.walked[filepath.Clean(fileName)]
	silenced.mutex.Lock()
	asked, isAsked := silenced.asked[[2]string{filepath.Clean(fileName), sourceFile.Text()}]
	silenced.mutex.Unlock()
	found := slices.Clone(asked)
	var before *moved_code.Layout
	for _, finding := range walked.Findings {
		if isAsked && !silenced.typed[finding.RuleName] {
			continue
		}
		if before == nil {
			before = moved_code.LayoutOf(parsedAsProgram(fileName, walked.Text))
		}
		for _, carried := range before.Carry(layout, finding.Comment, finding.Position) {
			for _, position := range carried.Positions {
				found = append(found, program.SilencedFinding{
					RuleName: finding.RuleName, Position: position, Comment: carried.Comment,
				})
			}
		}
	}
	return found
}

// holding is transform, declining a file it would part a comment from code in.
func (silenced *silencedCode) holding(transform edit.Transform) edit.Transform {
	if transform == nil {
		return nil
	}
	return func(fileName string, text string, parsed *ast.SourceFile) (string, error) {
		formatted, transformError := transform(fileName, text, parsed)
		if transformError != nil || formatted == text || !silenced.has(fileName) {
			return formatted, transformError
		}
		sourceFile, formattedFile := parsedAsProgram(fileName, text), parsedAsProgram(fileName, formatted)
		if len(formattedFile.Diagnostics()) > 0 {
			// The fix pass refuses it.
			return formatted, nil
		}
		layout := moved_code.LayoutOf(sourceFile)
		covered := silenced.in(fileName, sourceFile, layout)
		parted := program.PartedByFormatting(layout, moved_code.LayoutOf(formattedFile), covered)
		if len(parted) == 0 {
			return formatted, nil
		}
		held := &edit.HeldError{Reason: partedReason}
		for _, comment := range program.DescribeParted(layout, parted, covered) {
			line, column := scanner.GetECMALineAndByteOffsetOfPosition(sourceFile, comment.Position)
			held.Holds = append(held.Holds, edit.TransformHold{
				Line: line + 1, Column: column + 1, Words: comment.Words,
			})
		}
		return "", held
	}
}
