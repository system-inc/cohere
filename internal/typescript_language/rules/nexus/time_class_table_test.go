package nexus

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// timeFolder is where the fixtures' `paths` map nexus's time modules.
const timeFolder = "libraries/nexus/source/time/"

// timeFolderFiles are every module of nexus's time folder that declares a class: the six time classes, and the three
// that are none, an interval, which has `equals` and no order, and two that hold the time rather than being one.
func timeFolderFiles() map[string]string {
	files := timeClassShapes()[1].program(instantSubject, "export {};\n")
	maps.Copy(files, map[string]string{
		timeFolder + "TimeInterval.ts": "export declare class TimeInterval {\n    private readonly start: bigint;\n" +
			"    equals(other: unknown): boolean;\n    contains(other: TimeInterval): boolean;\n}\n",
		timeFolder + "StopWatch.ts": "export declare class StopWatch {\n    private readonly started: bigint;\n" +
			"    static start(): StopWatch;\n    stop(): void;\n}\n",
		timeFolder + "Deadline.ts": "export declare class Deadline {\n    private readonly at: bigint;\n" +
			"    hasPassed(): boolean;\n}\n",
	})
	return files
}

// orderedTimeClasses are the classes a program's time folder exports whose values have both `equals` and `compare`, by
// name, read off its files through the checker.
func orderedTimeClasses(test *testing.T, files map[string]string) []string {
	test.Helper()
	found := []string{}
	probe := rule.Rule[rule.NoOptions]{
		Name:             "nexus/time-folder-probe",
		NeedsTypeChecker: true,
		ProgramReads: rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles |
			rule.ReadsDefaultLibrary,
		ProgramFingerprint: timeClassFingerprint,
		Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
			typeChecker := ruleContext.TypeChecker
			for _, sourceFile := range ruleContext.Program.SourceFiles() {
				module := typeChecker.GetSymbolOfDeclaration(sourceFile.AsNode())
				if module == nil || !strings.Contains(sourceFile.FileName().AsString(), timeFolder) {
					continue
				}
				for _, exported := range typeChecker.GetExportsOfModule(module) {
					if exported.Flags()&ast.SymbolFlagsClass == 0 {
						continue
					}
					instance := typeChecker.GetDeclaredTypeOfSymbol(exported)
					if typeChecker.GetPropertyOfType(instance, timeMemberEquals) != nil &&
						typeChecker.GetPropertyOfType(instance, timeMemberCompare) != nil {
						found = append(found, exported.Name())
					}
				}
			}
			return nil
		},
	}
	rule_testing.RunTypedFiles(test, probe, files, instantSubject)
	slices.Sort(found)
	return found
}

// TestTheTimeClassesAreEachOneNexusOrders: timeClasses names every class of nexus's time folder, as the fixtures have
// it, whose values have both `equals` and `compare`, and no other, TimeOfDay by its older name too. The fixtures are
// written from nexus, so this holds the table to what they say, and can't tell of a class nexus has gained since.
func TestTheTimeClassesAreEachOneNexusOrders(test *testing.T) {
	test.Parallel()
	named := []string{}
	for _, class := range timeClasses {
		named = append(named, class.name)
	}
	slices.Sort(named)
	files := timeFolderFiles()
	files[timeFolder+"CalendarTimeOfDay.ts"] = calendarClassFixture("CalendarTimeOfDay")
	if found := orderedTimeClasses(test, files); !slices.Equal(found, named) {
		test.Fatalf("the time folder's ordered classes are %q, and timeClasses names %q", found, named)
	}
}

// TestCorrectnessNoInstantOperatorJudgesTheClassesItNames: which class a value is of decides what is reported. The
// table's limit is written here: a seventh class nexus may add, with everything the six have, is left alone until it
// has an entry. So are a class of the folder with no order, and a project's own class with both members.
func TestCorrectnessNoInstantOperatorJudgesTheClassesItNames(test *testing.T) {
	test.Parallel()
	own := "libraries/project/OrderStep.ts"
	for _, row := range []struct {
		name    string
		class   string
		file    string
		module  string
		wantIds []string
	}{
		{"a TimeOfDay", "TimeOfDay", "", "@nexus/source/time/TimeOfDay",
			[]string{instantOrderId, instantIdentityId}},
		{"a seventh class", "CalendarWeek", timeFolder + "CalendarWeek.ts", "@nexus/source/time/CalendarWeek", nil},
		{"a TimeInterval, which has no order", "TimeInterval", "", "@nexus/source/time/TimeInterval", nil},
		{"a project's own class", "OrderStep", own, "../../libraries/project/OrderStep", nil},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := timeFolderFiles()
			if row.file != "" {
				files[row.file] = calendarClassFixture(row.class)
			}
			files[instantSubject] = "import type { " + row.class + " } from '" + row.module + "';\n" +
				"export const judge = (left: " + row.class + ", right: " + row.class + "): unknown[] =>\n" +
				"    [left < right, left === right];\n"
			result := rule_testing.RunTypedFiles(test, CorrectnessNoInstantOperator, files, instantSubject)
			if len(row.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
			} else {
				rule_testing.ExpectFindings(test, result, row.wantIds...)
			}
			if row.name == "a seventh class" && !slices.Contains(orderedTimeClasses(test, files), row.class) {
				test.Fatal("the seventh class has not what the six have, so its silence says nothing of the table")
			}
		})
	}
}

// TestCorrectnessNoInstantOperatorJudgesATimeOfDayByEitherName: a nexus has TimeOfDay or, an older one,
// CalendarTimeOfDay. Each is judged where it's the only one, the message says that name and its module and never the
// other's, and the class's own module is left alone.
func TestCorrectnessNoInstantOperatorJudgesATimeOfDayByEitherName(test *testing.T) {
	test.Parallel()
	for class, otherClass := range map[string]string{
		"TimeOfDay": "CalendarTimeOfDay", "CalendarTimeOfDay": "TimeOfDay",
	} {
		test.Run(class, func(test *testing.T) {
			test.Parallel()
			judge := "export const judge = (left: " + class + ", right: " + class + "): boolean => left < right;\n"
			module := "@nexus/source/time/" + class
			classFile := timeFolder + class + ".ts"
			files := timeFolderFiles()
			delete(files, timeOfDayFile)
			files[classFile] = calendarClassFixture(class)
			files[instantSubject] = "import type { " + class + " } from '" + module + "';\n" + judge
			result := rule_testing.RunTypedFiles(test, CorrectnessNoInstantOperator, files, instantSubject)
			rule_testing.ExpectFindings(test, result, instantOrderId)
			if len(result.Diagnostics) == 1 {
				expectMessage(test, result.Diagnostics[0].Message.Description,
					[]string{"`" + class + "` values", "'" + module + "'"},
					[]string{"`" + otherClass + "`", "time/" + otherClass})
			}
			files[classFile] += judge
			own := rule_testing.RunTypedFiles(test, CorrectnessNoInstantOperator, files, classFile)
			rule_testing.ExpectClean(test, own)
		})
	}
}
