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
	// isInBraces is whether the comment is a child of a JSX element, in braces, and isAmongElements whether one above
	// the finding's line would have to be.
	isInBraces, isAmongElements bool
}

// FindPartedCode finds the parted code among findings, a file's own, once index has seen every one of them.
func FindPartedCode(
	sourceFile *ast.SourceFile,
	index *suppression.Index,
	findings []rule.Diagnostic,
) *PartedCode {
	found := &PartedCode{index: index}
	isOneLine := func(directive *suppression.Directive) bool { return directive.Kind != suppression.KindFile }
	if len(findings) == 0 || !slices.ContainsFunc(index.Directives(), isOneLine) {
		return found
	}
	var ruleNames []string
	byRule := map[string][]int{}
	for place, finding := range findings {
		// No comment silences a finding about a disable comment, so none was written for one.
		if finding.RuleName == settings.UnusedDisable {
			continue
		}
		if byRule[finding.RuleName] == nil {
			ruleNames = append(ruleNames, finding.RuleName)
		}
		byRule[finding.RuleName] = append(byRule[finding.RuleName], place)
	}
	comments := sync.OnceValue(func() []comment_ranges.Range { return comment_ranges.Of(sourceFile) })
	for directiveIndex, directive := range index.Directives() {
		if !isOneLine(directive) {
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
						isInBraces:      emptyJsxChildAround(sourceFile.AsNode(), directive.Position) != nil,
						isAmongElements: isAmongElements(sourceFile, position),
					})
				}
			}
		}
	}
	return found
}

// Hold takes the fix from each parted finding, and says beside its message which comment holds it and what to do.
//
// Mutates: findings the file's findings, as FindPartedCode was given them, lose those fixes and gain those words
func (code *PartedCode) Hold(findings []rule.Diagnostic) {
	if code == nil {
		return
	}
	for _, parted := range code.parted {
		directive := code.index.Directives()[parted.directive]
		finding := &findings[parted.finding]
		finding.Fixes = nil
		finding.Parted = fmt.Sprintf("The disable comment on line %d may be meant for this code, but it covers only "+
			"line %d. %s", directive.Line+1, directive.StartLine+1, code.whatToDo(parted.directive))
	}
}

// holds is whether some code is parted from the directive at an index, that of the rule it names as name.
func (code *PartedCode) holds(directiveIndex int, name string) bool {
	return code != nil && slices.ContainsFunc(code.parted, func(parted partedFinding) bool {
		return parted.directive == directiveIndex &&
			code.index.Directives()[directiveIndex].Spells(name, parted.ruleName)
	})
}

// ofDirective is the code parted from the directive at an index, and the lines it is on, counted from one, in order and
// each once.
func (code *PartedCode) ofDirective(directiveIndex int) (found []partedFinding, lines []int) {
	if code == nil {
		return nil, nil
	}
	for _, parted := range code.parted {
		if parted.directive == directiveIndex {
			found, lines = append(found, parted), append(lines, parted.line+1)
		}
	}
	slices.Sort(lines)
	return found, slices.Compact(lines)
}

// describe is what a dead directive's finding says of the code parted from the directive at an index, or nothing where
// there is none.
func (code *PartedCode) describe(directiveIndex int) string {
	_, lines := code.ofDirective(directiveIndex)
	if len(lines) == 0 {
		return ""
	}
	where := fmt.Sprintf("line %d has a finding", lines[0])
	if len(lines) > 1 {
		where = listOfLines(lines) + " have findings"
	}
	return fmt.Sprintf("It covers only line %d, and %s it may be meant for. %s",
		code.index.Directives()[directiveIndex].StartLine+1, where, code.whatToDo(directiveIndex))
}

// whatToDo is what a person can do about the directive at an index and the code parted from it. The comment and each of
// its findings say it in the same words, and a person who does it has a file the next run leaves alone.
//
// A comment for its own line is told to go above the code instead, because formatting would move it again from behind
// an element, or from the end of a line it makes too long.
func (code *PartedCode) whatToDo(directiveIndex int) string {
	directive := code.index.Directives()[directiveIndex]
	found, lines := code.ofDirective(directiveIndex)
	var ruleNames []string
	amongElements := 0
	for _, parted := range found {
		if !slices.Contains(ruleNames, parted.ruleName) {
			ruleNames = append(ruleNames, parted.ruleName)
		}
		if parted.isAmongElements {
			amongElements++
		}
	}
	names := strings.Join(ruleNames, ", ")

	form := ""
	if directive.Kind == suppression.KindSameLine {
		form = ", as a disable-next-line comment"
	}
	switch isInBraces := found[0].isInBraces; {
	case !isInBraces && amongElements == len(found):
		form += ", written as `{/* ... */}`"
	case !isInBraces && amongElements > 0:
		form += ", written as `{/* ... */}` where it stands among elements"
	case isInBraces && amongElements == 0:
		form += ", without braces"
	case isInBraces && amongElements < len(found):
		form += ", without braces where it stands in code"
	}

	// A comment that silences something else has to stay where it is.
	isInUse := code.index.AppliedCount(directiveIndex) > 0
	stale := "If the comment is stale, delete it."
	if isInUse {
		stale = "If the comment isn't meant for it, take " + names + " out of the comment."
	}
	changes := "neither"
	if len(lines) > 1 {
		changes = "none of them"
	}
	var place string
	switch isOne := len(lines) == 1; {
	case isOne && isInUse:
		place = "write another for " + names + " on the line above it"
	case isOne:
		place = "move the comment to the line above it"
	case isInUse:
		place = "write another for " + names + " above each of " + listOfLines(lines)
	default:
		place = "write the comment above each of " + listOfLines(lines) + " instead"
	}
	return fmt.Sprintf("To keep the code as it is, %s%s. %s Until then, --fix changes %s.",
		place, form, stale, changes)
}

// listOfLines is lines, two or more, as a person reads them: `lines 3, 4 and 6`.
func listOfLines(lines []int) string {
	numbers := make([]string, len(lines))
	for index, line := range lines {
		numbers[index] = strconv.Itoa(line)
	}
	last := len(numbers) - 1
	return "lines " + strings.Join(numbers[:last], ", ") + " and " + numbers[last]
}
