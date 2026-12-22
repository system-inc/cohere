package nexus

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// timeRuleReach is one of the four rules that judge an instant, with a file that holds a Date it reports wherever the
// program's nexus has one it can read.
type timeRuleReach struct {
	rule   rule.Rule[rule.NoOptions]
	source string
	wantId string
}

// timeRuleReaches are the four, each with its Date.
func timeRuleReaches() []timeRuleReach {
	return []timeRuleReach{
		{CorrectnessNoDate, "export type Stamp = Date;\n", noDateType},
		{CorrectnessNoInstantOperator, "export const first = (a: Date, b: Date): boolean => a < b;\n",
			"orderByOperator"},
		{CorrectnessNoUnitlessInstantNumber, "export const read = (date: Date): number => date.getTime();\n",
			"unitlessNumber"},
		{CorrectnessRequireInstant, "export const made = new Date(0);\n", "instant"},
	}
}

// skippedNotes are the notes of a result that count a file a rule couldn't judge.
func skippedNotes(result rule_testing.Result) []string {
	skipped := []string{}
	for note := range result.Notes {
		if strings.HasPrefix(note, rule.SkippedNotePrefix) {
			skipped = append(skipped, note)
		}
	}
	return skipped
}

// TestTimeRulesSayWhenTheyJudgeNoInstant: a nexus whose Instant module exports nothing a rule can read is one the rule
// doesn't know, so the file is counted as skipped, with why, and the run's 0 is never read as a clean one. A program
// with no Instant module is one the rule isn't about, which records nothing, and one it can read is judged and skips
// nothing.
func TestTimeRulesSayWhenTheyJudgeNoInstant(test *testing.T) {
	test.Parallel()
	for _, reach := range timeRuleReaches() {
		readsFunctionsAlone := reach.rule.Name == CorrectnessRequireInstant.Name
		for _, program := range []struct {
			name     string
			instant  string
			isJudged bool
			isSaid   bool
		}{
			{"a module that exports neither", "export const version = 1;\n", false, true},
			{"a module whose Instant is a type alone", "export interface Instant {\n    readonly at: number;\n}\n",
				false, true},
			{"a module with InstantType and no Instant", "export type InstantType = bigint;\n", false, true},
			{"functions with no InstantType", strings.Replace(instantMembersFixture, "export type InstantType",
				"type InstantType", 1), readsFunctionsAlone, !readsFunctionsAlone},
			{"no Instant module", "", false, false},
			{"functions with InstantType", instantMembersFixture, true, false},
			{"the class", instantClassFixture, true, false},
		} {
			test.Run(reach.rule.Name+"/"+program.name, func(test *testing.T) {
				test.Parallel()
				files := instantMembersFiles(instantSubject, reach.source, program.instant)
				result := rule_testing.RunTypedFiles(test, reach.rule, files, instantSubject)
				if program.isJudged {
					rule_testing.ExpectFindings(test, result, reach.wantId)
				} else {
					rule_testing.ExpectClean(test, result)
				}
				skipped := skippedNotes(result)
				if (len(skipped) == 1) != program.isSaid {
					test.Fatalf("want the file counted as skipped %t, got the notes %v", program.isSaid, result.Notes)
				}
				if program.isSaid && !strings.Contains(skipped[0], "nexus's Instant module exports n") {
					test.Fatalf("the skip %q doesn't say what the module lacks", skipped[0])
				}
			})
		}
	}
}

// TestCorrectnessNoInstantOperatorJudgesTheClassesLeftWithoutInstant: beside an Instant module it can't read, the rule
// still judges the other classes, so the file isn't counted as skipped, and a note says Instant isn't judged.
func TestCorrectnessNoInstantOperatorJudgesTheClassesLeftWithoutInstant(test *testing.T) {
	test.Parallel()
	source := "import type { Duration } from '@nexus/source/time/Duration';\n" +
		"export const longer = (left: Duration, right: Duration): boolean => left > right;\n" +
		"export const later = (left: Date, right: Date): boolean => left > right;\n"
	files := instantMembersFiles(instantSubject, source, "export const version = 1;\n")
	files[durationClassFile] = durationClassFixture
	result := rule_testing.RunTypedFiles(test, CorrectnessNoInstantOperator, files, instantSubject)
	rule_testing.ExpectFindings(test, result, "orderByOperator")
	note := "Instant not judged: its module exports neither the class nor an Instant with InstantType"
	if skipped := skippedNotes(result); len(skipped) != 0 || result.Notes[note] != 1 {
		test.Fatalf("want a note that Instant isn't judged and no skip, got %v", result.Notes)
	}
}

// TestATimeJudgmentReadsAClassAtHomeWhenAsked: in a class's own module its values are no time values, since a member
// compares them as its own work, unless the rule asks for that class at home. Another class is read there either way.
func TestATimeJudgmentReadsAClassAtHomeWhenAsked(test *testing.T) {
	test.Parallel()
	source := durationClassFixture + "import type { Instant } from './Instant';\n" +
		"export declare const length: Duration;\nexport declare const moment: Instant;\n"
	files := instantMembersFiles(durationClassFile, source, instantClassFixture)
	for name, askedAtHome := range map[string]timeKinds{"left out": 0, "asked": timeKindDuration} {
		read := map[string]timeKinds{}
		probe := rule.Rule[rule.NoOptions]{
			Name:             "nexus/time-judgment-probe",
			NeedsTypeChecker: true,
			ProgramReads: rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles |
				rule.ReadsDefaultLibrary,
			ProgramFingerprint: timeClassFingerprint,
			Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
				judgment := newTimeValueJudgment(ruleContext, ruleContext.Program, timeKindsOfClasses)
				judgment.askedAtHome = askedAtHome
				return rule.Listeners{ast.KindVariableDeclaration: func(node *ast.Node) {
					read[node.Name().Text()] = judgment.kindsOf(node.Name())
				}}
			},
		}
		rule_testing.RunTypedFiles(test, probe, files, durationClassFile)
		if read["length"] != askedAtHome || read["moment"] != timeKindInstant {
			test.Errorf("%s: a Duration in its own module reads as %d and an Instant there as %d, want %d and %d", name,
				read["length"], read["moment"], askedAtHome, timeKindInstant)
		}
	}
}
