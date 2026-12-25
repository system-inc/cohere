package program

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comment_ranges"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/directives"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/suppression"
)

// PartedCode is the findings of a file that a one-line disable comment may have been written for and doesn't cover:
// the comment names their rule and silences nothing of it, and they stand in the code it stands on, a line or more
// away (statementReach).
//
// That is what formatting leaves when it breaks up the line a comment covered. Neither is fixed: the rule's fix would
// change code somebody chose to keep, and the comment's would take out what says so. Only the text at hand is read, so
// it holds whoever formatted the file, and when.
type PartedCode struct {
	index  *suppression.Index
	parted []partedFinding
}

// partedFinding is one such finding by its place among the file's, with its rule and its zero-based line, and the
// comment by its place in the index.
type partedFinding struct {
	directive int
	finding   int
	ruleName  string
	line      int
}

// FindPartedCode finds the parted code among a file's findings, once index has seen every one of them. isShare says the
// rules that ran are only some of the file's, whose others are judged elsewhere, so a comment that names no rule may
// silence one of theirs and is left out.
func FindPartedCode(
	sourceFile *ast.SourceFile,
	index *suppression.Index,
	findings []rule.Diagnostic,
	isShare bool,
) *PartedCode {
	found := &PartedCode{index: index}
	isOneLine := func(directive *suppression.Directive) bool { return directive.Kind != suppression.KindFile }
	if len(findings) == 0 || !slices.ContainsFunc(index.Directives(), isOneLine) {
		return found
	}
	var ruleNames []string
	byRule := map[string][]int{}
	for place, finding := range findings {
		if finding.SourceFile != sourceFile || finding.RuleName == settings.UnusedDisable ||
			directives.IsSubject(finding.RuleName) {
			continue
		}
		if byRule[finding.RuleName] == nil {
			ruleNames = append(ruleNames, finding.RuleName)
		}
		byRule[finding.RuleName] = append(byRule[finding.RuleName], place)
	}
	comments := sync.OnceValue(func() []comment_ranges.Range { return comment_ranges.Of(sourceFile) })
	for directiveIndex, directive := range index.Directives() {
		if !isOneLine(directive) || isShare && len(directive.Rules) == 0 {
			continue
		}
		var reach *statementReach
		for _, ruleName := range ruleNames {
			if !directive.Names(ruleName) || directive.Withheld(ruleName) {
				continue
			}
			if reach == nil {
				reach = newStatementReach(sourceFile, index, directive, comments)
			}
			for _, place := range byRule[ruleName] {
				if position := findings[place].Range.Pos(); reach.holds(position) {
					found.parted = append(found.parted, partedFinding{
						directive: directiveIndex, finding: place, ruleName: ruleName, line: index.LineOf(position),
					})
				}
			}
		}
	}
	return found
}

// Hold takes the fix from each parted finding, and says in its message which comment holds it and what to do.
//
// Mutates: findings the file's findings, as FindPartedCode was given them, lose those fixes and gain those words
func (code *PartedCode) Hold(findings []rule.Diagnostic) {
	if code == nil {
		return
	}
	held := map[int]bool{}
	for _, parted := range code.parted {
		if held[parted.finding] {
			continue
		}
		held[parted.finding] = true
		directive := code.index.Directives()[parted.directive]
		place := "to the line above it"
		if directive.Kind == suppression.KindSameLine {
			place = "to the end of its line"
		}
		finding := &findings[parted.finding]
		finding.Fixes = nil
		finding.Message.Description += fmt.Sprintf(" The disable comment on line %d may be meant for this code, but "+
			"it covers only line %d. To keep the code as it is, move the comment %s. If the comment is stale, delete "+
			"it. Until then, --fix changes neither.", directive.Line+1, directive.StartLine+1, place)
	}
}

// linesOf is the lines, counted from one, of the code parted from the directive at an index, that of the rule it names
// as name, or of every rule for a directive that names none.
func (code *PartedCode) linesOf(directiveIndex int, name string) []int {
	if code == nil {
		return nil
	}
	directive := code.index.Directives()[directiveIndex]
	var lines []int
	for _, parted := range code.parted {
		if parted.directive == directiveIndex &&
			(len(directive.Rules) == 0 || directive.Spells(name, parted.ruleName)) {
			lines = append(lines, parted.line+1)
		}
	}
	return lines
}

// partedDescription is what a dead directive's finding says of the code parted from it, on lines counted from one.
func partedDescription(directive *suppression.Directive, partedLines []int) string {
	lines := slices.Clone(partedLines)
	slices.Sort(lines)
	lines = slices.Compact(lines)
	place, eachPlace := "to the line above it", "above each of them"
	if directive.Kind == suppression.KindSameLine {
		place, eachPlace = "to the end of its line", "at the end of each of them"
	}
	covers := fmt.Sprintf(" It covers only line %d, ", directive.StartLine+1)
	if len(lines) == 1 {
		return covers + fmt.Sprintf("and line %d has a finding it may be meant for. To keep that code as it is, "+
			"move the comment %s. If the comment is stale, delete it. Until then, --fix changes neither.",
			lines[0], place)
	}
	numbers := make([]string, len(lines))
	for index, line := range lines {
		numbers[index] = strconv.Itoa(line)
	}
	last := len(numbers) - 1
	return covers + fmt.Sprintf("and lines %s and %s have findings it may be meant for. To keep that code as it is, "+
		"write the comment %s instead. If the comment is stale, delete it. Until then, --fix changes none of them.",
		strings.Join(numbers[:last], ", "), numbers[last], eachPlace)
}
