package program

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/directives"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/suppression"
)

// reportDeadDirectives runs after suppression has seen every finding. Only a rule offered this file
// can prove its name dead, or the config turning the name off for this file; an unselected name stays
// in the comment, including on a filtered run. Report directly, so a blanket disable cannot silence a
// finding about itself. These findings are rebuilt even on a findings-cache hit, after its withheld
// findings have been marked by rule.
func reportDeadDirectives(sourceFile *ast.SourceFile, index *suppression.Index, ran []rule.Entry,
	measureOnly map[string]bool, crashes []RuleCrash, resolution settings.Resolved, spelling suppression.Spelling,
	verdictsElsewhere bool, parted *PartedCode, report func(rule.Diagnostic)) {
	if len(index.Directives()) == 0 {
		return
	}
	eligible := make([]string, 0, len(ran))
	applicable := make([]string, 0, len(ran))
	complete := directivesComplete(ran, measureOnly, crashes)
	for _, subject := range ran {
		applicable = append(applicable, subject.Name)
		if measureOnly[subject.Name] {
			continue
		}
		crashed := false
		for _, crash := range crashes {
			if crash.RuleName == subject.Name {
				crashed = true
				break
			}
		}
		if !crashed {
			eligible = append(eligible, subject.Name)
		}
	}
	turnedOff := TurnedOffFor(resolution, applicable, spelling)
	if verdictsElsewhere {
		// A runtime's walk ran only its own rules, so what it can prove dead is the names of rules it ran. A blanket
		// may be used by a rule it didn't run, and a name the config turns off is the same in every program, so the
		// walk that holds the rest of the rules reports both once.
		complete = false
		turnedOff = func(string) bool { return false }
	}
	ReportDeadDirectives(sourceFile, index, eligible, complete, turnedOff, parted, report)
}

// directivesComplete reports whether every rule that ran on a file completed and measured nothing only: a blanket
// directive is dead only then, since a rule that crashed or was only measured may be the one it silences.
func directivesComplete(ran []rule.Entry, measureOnly map[string]bool, crashes []RuleCrash) bool {
	if len(crashes) > 0 {
		return false
	}
	for _, subject := range ran {
		if measureOnly[subject.Name] {
			return false
		}
	}
	return true
}

// UnusedBlanketDisableDescription is the message of an unused-disable finding on a directive that names no rule,
// which a caller combining walks tells apart from one naming rules.
const UnusedBlanketDisableDescription = "Unused disable directive (no findings were suppressed)."

// TurnedOffFor answers, for a name a directive wrote, whether the config turns it off for the file resolution
// describes, so the name can never silence anything there: a rule that is off cannot report (#4a6bg51).
//
// Looked up by the name the directive wrote, which is the name the config is keyed by, so a rule cohere does
// not port and the config turns off reads off too, as ESLint reads it. A name a rule applicable to this file
// answers to is never off, whatever its own key says: under a twin spelling keyed apart from the rule it
// names (`nexus/x` off, `x` on), that rule may run, or have crashed or been measured only, and the directive
// may be live for it. applicable is every rule the file's resolution runs, whether or not it completed, and
// spelling is the file's index's (RuleSpelling).
func TurnedOffFor(
	resolution settings.Resolved,
	applicable []string,
	spelling suppression.Spelling,
) func(name string) bool {
	return func(name string) bool {
		if status, _ := resolution.StatusOf(name); status != settings.StatusScopedOff {
			return false
		}
		for _, subject := range applicable {
			if suppression.NamesRule(spelling, name, subject) {
				return false
			}
		}
		return true
	}
}

// ReportDeadDirectives reports and fixes unused names after a caller has run the given rules and
// filtered their findings through index. ran contains only rules that completed on these bytes;
// skipped type-aware rules, unselected rules and crashed rules cannot prove a directive dead.
// complete says every selected rule completed: without it a blanket may still be live for a
// skipped rule. turnedOff says whether the config turns a name off for this file (TurnedOffFor),
// which proves it dead with no rule run. The fix relint path uses this too, so dead names settle in
// one invocation.
//
// A name whose code parted holds stays in the comment, and the finding says where that code is. parted may be nil.
func ReportDeadDirectives(
	sourceFile *ast.SourceFile,
	index *suppression.Index,
	ran []string,
	complete bool,
	turnedOff func(name string) bool,
	parted *PartedCode,
	report func(rule.Diagnostic),
) {
	removal := deadDirectiveRemoval{sourceFile: sourceFile, index: index, wholeLinesFrom: map[int]int{}}
	for directiveIndex, directive := range index.Directives() {
		kept := make([]string, 0, len(directive.Rules))
		dead := make([]string, 0, len(directive.Rules))
		off := make([]string, 0, len(directive.Rules))
		partedLines := parted.linesOf(directiveIndex, "")
		for _, name := range directive.Rules {
			selected := false
			for _, subject := range ran {
				if directive.Spells(name, subject) {
					selected = true
					break
				}
			}
			switch {
			case directive.AppliedTo(name):
				kept = append(kept, name)
			case selected:
				dead = append(dead, name)
				if lines := parted.linesOf(directiveIndex, name); len(lines) > 0 {
					partedLines = append(partedLines, lines...)
					kept = append(kept, name)
				}
			case turnedOff(name):
				dead = append(dead, name)
				off = append(off, name)
			default:
				kept = append(kept, name)
			}
		}
		if len(directive.Rules) == 0 {
			// A blanket is dead only when something ran on the file and every rule that ran completed.
			if len(ran) == 0 || !complete || index.AppliedCount(directiveIndex) != 0 {
				continue
			}
		} else if len(dead) == 0 {
			continue
		}

		description := UnusedBlanketDisableDescription
		if len(dead) > 0 {
			description = "Unused disable directive for " +
				strings.Join(dead, ", ") +
				" (no findings from these rules were suppressed)."
		}
		if len(off) > 0 {
			description += " The config turns " + strings.Join(off, ", ") +
				" off for this file, and a rule that is off can never report."
		}
		words := ""
		if len(partedLines) > 0 {
			words = partedDescription(directive, partedLines)
		}
		var fixes []rule.Fix
		switch {
		case len(partedLines) > 0 && len(kept) == len(directive.Rules):
			// Every name stays, so there is nothing to take out.
		case len(kept) == 0:
			var blockedBy string
			fixes, blockedBy = removal.fixOf(directiveIndex)
			if blockedBy != "" {
				description += " It has no fix, since without it the `" + blockedBy +
					"` above would silence type errors in the code below."
			}
		default:
			place := core.NewTextRange(directive.Position, directive.End)
			comment := sourceFile.Text()[directive.Position:directive.End]
			fixes = []rule.Fix{{Range: place, Text: withoutDeadNames(comment, kept)}}
		}
		report(rule.Diagnostic{
			RuleName: "unused-disable", SourceFile: sourceFile,
			Range:   core.NewTextRange(directive.Position, directive.End),
			Message: rule.Message{Id: "unusedDisable", Description: description},
			Fixes:   fixes,
			Parted:  words,
		})
	}
}

// reportLineCommentRanges reports each range directive written as a line comment under unused-disable, since it
// silences or closes nothing: a range opens and closes only in a block comment, which is ESLint's grammar too
// (directives.isLineComment). Left unreported, `// cohere-disable no-var` reads to its author as a range of
// silenced findings, and the findings it was written for come back with nothing saying why (#4yvrfnk).
//
// It carries no fix, since either repair changes what the author wrote for: a block comment silences a range
// no run has shown silenced, and deleting it drops the intent the finding asks them to settle. Reported
// directly, as reportDeadDirectives does, so no directive can silence a finding about a directive.
func reportLineCommentRanges(sourceFile *ast.SourceFile, index *suppression.Index, report func(rule.Diagnostic)) {
	for _, lineRange := range index.LineCommentRanges() {
		report(rule.Diagnostic{
			RuleName:   "unused-disable",
			SourceFile: sourceFile,
			Range:      core.NewTextRange(lineRange.Position, lineRange.End),
			Message:    rule.Message{Id: "lineCommentRange", Description: lineCommentRangeDescription(lineRange)},
		})
	}
}

// lineCommentRangeDescription says what a range directive written as a line comment does, which is nothing,
// and the forms that do what it was written for, in the spelling and with the names its author wrote.
func lineCommentRangeDescription(lineRange suppression.LineCommentRange) string {
	names := ""
	if len(lineRange.Rules) > 0 {
		names = " " + strings.Join(lineRange.Rules, ", ")
	}
	if lineRange.Enable {
		return "`// " + lineRange.Word + names + "` is a line comment, so it closes nothing: a range opens " +
			"and closes only in a block comment. Write `/* " + lineRange.Word + names + " */`."
	}
	enable := strings.TrimSuffix(lineRange.Word, "-disable") + "-enable"
	return "`// " + lineRange.Word + names + "` is a line comment, so it silences nothing: a range opens " +
		"and closes only in a block comment. Write `/* " + lineRange.Word + names + " */` and close it with `/* " +
		enable + names + " */`, or write `// " + lineRange.Word + "-next-line" + names + "` for the next line alone."
}

// withoutDeadNames is comment with the names in kept alone, its directive word and its reason as they were. With none
// kept it is what stays where the comment can't take its line along (deadDirectiveRemoval): the comment's line breaks,
// since another directive may silence a line by its place, or a space for a one-line block, which may be all that
// separates two tokens.
func withoutDeadNames(comment string, kept []string) string {
	if len(kept) == 0 {
		if strings.HasPrefix(comment, "//") {
			return ""
		}
		breaks := commentLineBreaks(comment)
		if breaks == "" {
			return " "
		}
		return breaks
	}
	start, end, found := directives.NamesSpan(comment)
	if !found {
		// Unreachable for a directive that keeps a name, which has one to find.
		return comment
	}
	return comment[:start] + strings.Join(kept, ", ") + namesLineBreaks(comment[start:end]) + comment[end:]
}

// namesLineBreaks is the line breaks among a directive's names, each with the star that opens the line after it, so a
// star-continued comment keeps its shape and every comment keeps its lines.
func namesLineBreaks(names string) string {
	lines := strings.SplitAfter(names, "\n")
	kept := strings.Builder{}
	kept.WriteString(commentLineBreaks(lines[0]))
	for _, line := range lines[1:] {
		afterStar, hasStar := strings.CutPrefix(strings.TrimLeftFunc(line, text.IsWhitespace), "*")
		if hasStar {
			kept.WriteString(line[:len(line)-len(afterStar)])
			line = afterStar
		}
		kept.WriteString(commentLineBreaks(line))
	}
	return kept.String()
}

func commentLineBreaks(comment string) string {
	return strings.Map(func(character rune) rune {
		switch character {
		case '\r', '\n', '\u2028', '\u2029':
			return character
		}
		return -1
	}, comment)
}
