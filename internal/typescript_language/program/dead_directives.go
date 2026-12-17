package program

import (
	"strings"
	"unicode/utf8"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/directives"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/suppression"
)

// DirectiveShare is which of a directive's verdicts one walk makes when the walks of several programs each run a
// share of the rules: the zero value, every verdict; DirectiveShareRuntime, only a name whose rule the walk ran, found
// dead; DirectiveShareBase, those and the rest, a blanket directive, a name the config turns off, a name no rule
// answers to, a range written as a line comment. The combining caller (driver.mergeLint) keeps a blanket verdict of the
// base only when every runtime that linted the file agrees.
type DirectiveShare string

const (
	DirectiveShareRuntime DirectiveShare = "Runtime"
	DirectiveShareBase    DirectiveShare = "Base"
)

// reportDeadDirectives runs after suppression has seen every finding. Only a rule offered this file
// can prove its name dead, or the config turning the name off for this file; an unselected name stays
// in the comment, including on a filtered run. Report directly, so a blanket disable cannot silence a
// finding about itself. These findings are rebuilt even on a findings-cache hit, after its withheld
// findings have been marked by rule.
func reportDeadDirectives(sourceFile *ast.SourceFile, index *suppression.Index, ran []rule.Entry,
	measureOnly map[string]bool, crashes []RuleCrash, resolution settings.Resolved, spelling suppression.Spelling,
	share DirectiveShare, report func(rule.Diagnostic)) {
	if len(index.Directives()) == 0 {
		return
	}
	eligible := make([]string, 0, len(ran))
	applicable := make([]string, 0, len(ran))
	complete := len(crashes) == 0
	for _, subject := range ran {
		applicable = append(applicable, subject.Name)
		if measureOnly[subject.Name] {
			complete = false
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
	if share == DirectiveShareRuntime {
		// A runtime's walk ran only its own rules, so what it can prove dead is the names of rules it ran. A blanket
		// may be used by a rule it didn't run, and a name the config turns off is the same in every program, so the
		// walk that holds the rest of the rules reports both once.
		complete = false
		turnedOff = func(string) bool { return false }
	}
	ReportDeadDirectives(sourceFile, index, eligible, complete, turnedOff, report)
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
func ReportDeadDirectives(
	sourceFile *ast.SourceFile,
	index *suppression.Index,
	ran []string,
	complete bool,
	turnedOff func(name string) bool,
	report func(rule.Diagnostic),
) {
	for directiveIndex, directive := range index.Directives() {
		kept := make([]string, 0, len(directive.Rules))
		dead := make([]string, 0, len(directive.Rules))
		off := make([]string, 0, len(directive.Rules))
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
		comment := sourceFile.Text()[directive.Position:directive.End]
		report(rule.Diagnostic{
			RuleName: "unused-disable", SourceFile: sourceFile,
			Range:   core.NewTextRange(directive.Position, directive.End),
			Message: rule.Message{Id: "unusedDisable", Description: description},
			Fixes: []rule.Fix{
				{Range: core.NewTextRange(directive.Position, directive.End), Text: withoutDeadNames(comment, kept)},
			},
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

// withoutDeadNames preserves the directive spelling, remaining names, and reason. Removing the
// whole comment keeps line terminators (other next-line directives must still target the same line)
// and leaves a space for a one-line block comment that may separate two tokens.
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
	bodyEnd := len(comment)
	if strings.HasSuffix(comment, "*/") {
		bodyEnd -= 2
	}
	// Walk over the comment marker, leading whitespace and directive word. JavaScript whitespace
	// includes a byte order mark (BOM) and no-break space, which strings.Fields and ASCII-only trimming disagree on.
	position := 2
	skipSpace := func() {
		for position < bodyEnd {
			character, size := utf8.DecodeRuneInString(comment[position:bodyEnd])
			if !text.IsWhitespace(character) {
				break
			}
			position += size
		}
	}
	skipSpace()
	for position < bodyEnd {
		character, size := utf8.DecodeRuneInString(comment[position:bodyEnd])
		if text.IsWhitespace(character) {
			break
		}
		position += size
	}
	skipSpace()
	start := position
	// The reason starts where the parser's does, found in the text the parser reads, a star-continued
	// block joined into one line, and mapped back here. A first `--` anywhere would cut
	// `no-console --why`, one name, into a name and a reason, and keeping `no-debugger` would then write
	// `no-debugger --why`, a name that silences nothing; a search of the raw comment would miss the
	// reason in `a\n *-- why` and drop it. A separator before start would mean the parser read no
	// names, which a fix keeping names never meets, so max only keeps the slice below in order.
	if separator, found := directives.ReasonOffset(comment); found {
		bodyEnd = max(start, separator)
	}
	end := start + len(text.TrimWhitespace(comment[start:bodyEnd]))
	return comment[:start] + strings.Join(kept, ", ") + commentLineBreaks(comment[start:end]) + comment[end:]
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
