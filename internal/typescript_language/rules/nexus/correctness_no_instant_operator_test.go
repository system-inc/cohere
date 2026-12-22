package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// instantOperatorSource is a function comparing two values of a type by an expression.
func instantOperatorSource(valueType string, expression string) string {
	return "export const judge = (left: " + valueType + ", right: " + valueType + "): unknown => " + expression + ";\n"
}

// instantOperatorCases are each operator the rule reports between two instants, each kind of instant and file, and
// each comparison it leaves alone.
func instantOperatorCases() []instantValueCase {
	cases := []instantValueCase{}
	for operator, id := range map[string]string{
		"<": instantOrderId, ">": instantOrderId, "<=": instantOrderId, ">=": instantOrderId,
		"-": instantDifferenceId, "===": instantIdentityId, "!==": instantIdentityId, "==": instantIdentityId,
		"!=": instantIdentityId,
	} {
		cases = append(cases,
			instantValueCase{name: "two Dates by " + operator,
				source: instantOperatorSource("Date", "left "+operator+" right"), wantIds: []string{id}},
			instantValueCase{name: "two InstantTypes by " + operator,
				source:  instantMembersImport + instantOperatorSource("InstantType", "left "+operator+" right"),
				wantIds: []string{id}},
		)
	}
	return append(cases, []instantValueCase{
		{name: "a sort comparator subtracting two Dates",
			source:  "export const sorted = (dates: Date[]): Date[] => dates.sort((a, b) => a - b);\n",
			wantIds: []string{instantDifferenceId}},
		{name: "a sort comparator subtracting two Dates a property holds",
			source: "export const sorted = (events: { time: Date }[]): { time: Date }[] =>\n" +
				"    events.sort((left, right) => left.time - right.time);\n",
			wantIds: []string{instantDifferenceId}},
		{name: "a Date or null against a Date",
			source:  "export const judge = (left: Date | null, right: Date): boolean => left === right;\n",
			wantIds: []string{instantIdentityId}},
		{name: "a subclass of Date against a Date",
			source: "class Stamp extends Date {}\n" +
				"export const judge = (left: Stamp, right: Date): boolean => left > right;\n",
			wantIds: []string{instantOrderId}},
		{name: "two Dates in parentheses",
			source:  instantOperatorSource("Date", "(left) <= (right)"),
			wantIds: []string{instantOrderId}},
		{name: "two Dates in a test", subject: "source/orders/Orders.Test.ts",
			source: instantOperatorSource("Date", "left < right"), wantIds: []string{instantOrderId}},
		{name: "two Dates in a sibling whose name begins with Instant's",
			subject: "libraries/nexus/source/time/InstantFormat.ts",
			source:  instantOperatorSource("Date", "left < right"), wantIds: []string{instantOrderId}},

		{name: "two numbers", source: instantOperatorSource("number", "left < right")},
		{name: "two numbers read off Dates by hand",
			source: instantOperatorSource("Date", "left.getTime() - right.getTime()")},
		{name: "a Date against a number",
			source: "export const judge = (left: Date, right: number): boolean => left < right;\n"},
		{name: "a Date against null", source: "export const judge = (left: Date | null): boolean => left === null;\n"},
		{name: "a Date against undefined",
			source: "export const judge = (left: Date | undefined): boolean => left !== undefined;\n"},
		{name: "a Date against an InstantType, which TypeScript refuses", source: instantMembersImport +
			"export const judge = (left: Date, right: InstantType): boolean => left < right;\n"},
		{name: "two Dates joined by plus", source: instantOperatorSource("Date", "left + right")},
		{name: "two InstantTypes joined by plus, which the unitless rule reports",
			source: instantMembersImport + instantOperatorSource("InstantType", "left + right")},
		{name: "two Dates by a member", source: instantMembersImport +
			instantOperatorSource("InstantType", "Instant.isBefore(left, right)")},
		{name: "two values of a local class named Date",
			source: "class Date {\n    valueOf(): number {\n        return 1;\n    }\n}\n" +
				instantOperatorSource("Date", "[left < right, left - right, left === right]")},
		{name: "a Date or a number against a Date",
			source: "export const judge = (left: Date | number, right: Date): boolean => left < right;\n"},
	}...)
}

// TestCorrectnessNoInstantOperatorJudgesEachOperator: each operator between two instants is reported with no fix, under
// its message, and numbers, an instant against a number or null, and a local Date are left alone.
func TestCorrectnessNoInstantOperatorJudgesEachOperator(test *testing.T) {
	test.Parallel()
	runInstantValueCases(test, CorrectnessNoInstantOperator, instantOperatorCases())
}

// TestCorrectnessNoInstantOperatorNamesTheMembers: each message names its operator and the members for it, and equality
// names `Instant.equals` where the program's Instant has it, and `Instant.compare` where it doesn't.
func TestCorrectnessNoInstantOperatorNamesTheMembers(test *testing.T) {
	test.Parallel()
	source := instantOperatorSource("Date", "[left >= right, left - right, left !== right]")
	files := instantMembersFiles(instantSubject, source, instantMembersFixture)
	result := rule_testing.RunTypedFiles(test, CorrectnessNoInstantOperator, files, instantSubject)
	rule_testing.ExpectFindings(test, result, instantOrderId, instantDifferenceId, instantIdentityId)
	wants := [][]string{
		{"`>=`", "`Instant.isBefore(left, right)`", "`Instant.isAfter(left, right)`", "`Instant.compare(left, right)`"},
		{"`-`", "`Instant.compare(left, right)`"},
		{"`!==`", "`Instant.equals(left, right)`"},
	}
	for index, parts := range wants {
		description := result.Diagnostics[index].Message.Description
		for _, part := range append(parts, instantCapabilityModule) {
			if !strings.Contains(description, part) {
				test.Fatalf("the message %q doesn't name %q", description, part)
			}
		}
	}

	withoutEquals := instantMembersFiles(instantSubject, instantOperatorSource("Date", "left === right"),
		instantMembersWithout(timeMemberEquals))
	comparing := rule_testing.RunTypedFiles(test, CorrectnessNoInstantOperator, withoutEquals, instantSubject)
	rule_testing.ExpectFindings(test, comparing, instantIdentityId)
	description := comparing.Diagnostics[0].Message.Description
	if !strings.Contains(description, "`Instant.compare(left, right) === 0`") ||
		strings.Contains(description, "Instant.equals") {
		test.Fatalf("without equals, the message %q should name Instant.compare alone", description)
	}
}

// TestCorrectnessNoInstantOperatorJudgesAnyProgramWithInstant: a program whose Instant module exports `Instant` and
// `InstantType` is judged whatever Instant's members are named, and one that exports either alone is not.
func TestCorrectnessNoInstantOperatorJudgesAnyProgramWithInstant(test *testing.T) {
	test.Parallel()
	source := instantOperatorSource("Date", "[left < right, left - right, left === right]")
	runInstantValueCases(test, CorrectnessNoInstantOperator, instantGateCases(source,
		[]string{instantOrderId, instantDifferenceId, instantIdentityId}))
}

// TestCorrectnessNoInstantOperatorFindsItsHomeByModuleName: Instant's own module is told by the name the program's
// `paths` give its file, never by its folder.
func TestCorrectnessNoInstantOperatorFindsItsHomeByModuleName(test *testing.T) {
	test.Parallel()
	home, sibling, unreached := instantHomeResults(test, CorrectnessNoInstantOperator,
		"export const judge = (left: Date, right: Date): boolean => left < right;\n")
	rule_testing.ExpectClean(test, home)
	rule_testing.ExpectFindings(test, sibling, instantOrderId)
	rule_testing.ExpectFindings(test, unreached, instantOrderId)
}

// timeClassNames are nexus's six time classes, by the names code writes.
var timeClassNames = []string{
	"Instant", "Duration", "CalendarDate", "CalendarMonth", "CalendarDateTime", "CalendarTimeOfDay",
}

// timeOperators are the operators the rule reports between two values of one class, each by its message.
var timeOperators = map[string]string{
	"<": instantOrderId, ">": instantOrderId, "<=": instantOrderId, ">=": instantOrderId,
	"-": instantDifferenceId, "+": instantDifferenceId,
	"===": instantIdentityId, "!==": instantIdentityId, "==": instantIdentityId, "!=": instantIdentityId,
}

// TestCorrectnessNoInstantOperatorJudgesEachTimeClass: each operator between two values of any of the six classes is
// reported on every shape of nexus, and so is a Date there. Two classes against each other, a value against `null`, a
// class itself, and a program's own class of the same name are left alone.
func TestCorrectnessNoInstantOperatorJudgesEachTimeClass(test *testing.T) {
	test.Parallel()
	cases := []timeClassCase{}
	for _, name := range append([]string{"Date"}, timeClassNames...) {
		for operator, id := range timeOperators {
			wantIds := []string{id}
			if name == "Date" && operator == "+" {
				wantIds = nil
			}
			cases = append(cases, timeClassCase{name: "two " + name + " values by " + operator,
				source: instantOperatorSource(name, "left "+operator+" right"), wantIds: wantIds})
		}
	}
	everyOperator := "[left < right, left >= right, left - right, left + right, left === right, left != right]"
	runTimeClassCases(test, CorrectnessNoInstantOperator, append(cases, []timeClassCase{
		{name: "a sort comparator subtracting two Instants",
			source:  "export const sorted = (at: Instant[]): Instant[] => at.sort((a, b) => a - b);\n",
			wantIds: []string{instantDifferenceId}},
		{name: "an Instant or null against an Instant",
			source:  "export const judge = (left: Instant | null, right: Instant): boolean => left === right;\n",
			wantIds: []string{instantIdentityId}},
		{name: "an Instant or a Duration against an Instant",
			source:  "export const judge = (left: Instant | Duration, right: Instant): boolean => left < right;\n",
			wantIds: []string{instantOrderId}},
		{name: "a type parameter bound by Duration",
			source:  "export const judge = <Held extends Duration>(left: Held, right: Held): boolean => left === right;\n",
			wantIds: []string{instantIdentityId}},
		{name: "an alias of the class",
			source:  "type Moment = Instant;\n" + instantOperatorSource("Moment", "left > right"),
			wantIds: []string{instantOrderId}},

		{name: "an Instant against a Duration", source: "export const judge = (left: Instant, right: Duration): " +
			"unknown =>\n    " + everyOperator + ";\n"},
		{name: "a CalendarDate against a CalendarDateTime", source: "export const judge = (left: CalendarDate, " +
			"right: CalendarDateTime): unknown =>\n    " + everyOperator + ";\n"},
		{name: "a Date against an Instant", source: "export const judge = (left: Date, right: Instant): " +
			"unknown =>\n    " + everyOperator + ";\n"},
		{name: "an Instant against null", source: "export const judge = (left: Instant | null): boolean[] =>\n" +
			"    [left === null, left != null, null == left];\n"},
		{name: "an Instant against undefined", source: "export const judge = (left: Instant | undefined): boolean[] " +
			"=>\n    [left === undefined, left !== undefined];\n"},
		{name: "an Instant or a number against an Instant",
			source: "export const judge = (left: Instant | number, right: Instant): boolean => left === right;\n"},
		{name: "the class itself", source: "export const judge = (left: typeof Instant, right: typeof Instant): " +
			"boolean =>\n    left === right;\n"},
		{name: "a class extending Date itself", source: "class Stamp extends Date {}\n" +
			"export const judge = (left: typeof Stamp, right: typeof Stamp): boolean => left === right;\n"},
		{name: "two Instants by a member",
			source: instantOperatorSource("Instant", "[left.isBefore(right), left.equals(right)]")},
		{name: "a program's own class named Instant", source: "export function own(): unknown {\n" +
			"    class Instant {\n        readonly at = 0;\n    }\n    const left = new Instant();\n" +
			"    const right = new Instant();\n    return [left < right, left === right];\n}\n"},
	}...))
}

// TestCorrectnessNoInstantOperatorLeavesTwoClassesToTypeScript: every operator between two different classes, and
// between a Date and an Instant, is a type error, so the rule's silence there leaves no form unreported.
func TestCorrectnessNoInstantOperatorLeavesTwoClassesToTypeScript(test *testing.T) {
	test.Parallel()
	shape := timeClassShapes()[1]
	statements := []string{}
	for operator := range timeOperators {
		for _, pair := range [][2]string{{"instant", "duration"}, {"calendarDate", "calendarDateTime"},
			{"calendarDate", "calendarMonth"}, {"calendarTimeOfDay", "calendarDateTime"}, {"date", "instant"}} {
			statements = append(statements, "export const answer = "+pair[0]+" "+operator+" "+pair[1])
		}
	}
	header := shape.timeClassImports() + "declare const instant: Instant;\ndeclare const duration: Duration;\n" +
		"declare const calendarDate: CalendarDate;\ndeclare const calendarDateTime: CalendarDateTime;\n" +
		"declare const calendarMonth: CalendarMonth;\ndeclare const date: Date;\n" +
		"declare const calendarTimeOfDay: CalendarTimeOfDay;\n"
	refused := refusedStatements(test, shape, header, statements)
	for _, statement := range statements {
		if !refused[statement] {
			test.Errorf("TypeScript lets %q through, and the rule is silent on it", statement)
		}
	}
}

// TestCorrectnessNoInstantOperatorNamesTheClassesMembers: a message names the members the class has, called on the
// value, and the module this program has it in, and never one the class lacks.
func TestCorrectnessNoInstantOperatorNamesTheClassesMembers(test *testing.T) {
	test.Parallel()
	order := []string{"`left.isBefore(right)`", "`left.isAfter(right)`", "`left.compare(right)`"}
	for _, shape := range timeClassShapes() {
		for _, messageCase := range []struct {
			name       string
			valueType  string
			expression string
			edits      map[string]string
			says       []string
			neverSays  []string
		}{
			{"Instants ordered", "Instant", "left < right", nil,
				append([]string{"`Instant` values", "`[object Object]`", shape.module}, order...),
				[]string{"fromDate"}},
			{"Instants subtracted", "Instant", "left - right", nil, append([]string{"answers NaN"}, order...), nil},
			{"Instants added", "Instant", "left + right", nil, []string{"answers the text"}, nil},
			{"Instants compared", "Instant", "left === right", nil,
				[]string{"whether they are one object", "`left.equals(right)`"}, []string{"compare", "isBefore"}},
			{"Durations ordered", "Duration", "left < right", nil,
				[]string{"`Duration` values", "`left.compare(right)`", durationModule},
				[]string{"isBefore", "isAfter"}},
			{"Durations subtracted", "Duration", "left - right", nil, []string{"`left.subtract(right)`"},
				[]string{"compare"}},
			{"Durations added", "Duration", "left + right", nil, []string{"`left.add(right)`"}, []string{"compare"}},
			{"Durations compared", "Duration", "left === right", nil,
				[]string{"Use `left.compare(right) === 0` from '" + durationModule + "'",
					"whether they are as long as each other", "or `left.equals(right)` to ask whether every field"},
				[]string{"whether they are the same."}},
			{"CalendarTimesOfDay ordered", "CalendarTimeOfDay", "left < right", nil,
				append([]string{"`CalendarTimeOfDay` values", "@nexus/source/time/CalendarTimeOfDay"}, order...), nil},
			{"Durations with no equals", "Duration", "left === right",
				map[string]string{durationClassFile: withoutMember(durationClassFixture, "equals")},
				[]string{"`left.compare(right) === 0`"}, []string{"equals"}},
			{"Durations with no member to name", "Duration", "left === right",
				map[string]string{durationClassFile: withoutMember(withoutMember(durationClassFixture, "equals"),
					"compare")}, []string{"a member of `Duration`"}, []string{"equals", "compare"}},
			{"CalendarMonths ordered", "CalendarMonth", "left < right", nil,
				append([]string{"`CalendarMonth` values", "@nexus/source/time/CalendarMonth"}, order...), nil},
			{"Dates ordered", "Date", "left < right", nil,
				append([]string{"two Dates", "`Instant.fromDate(...)`", shape.module}, order...),
				[]string{"object Object"}},
			{"Dates compared", "Date", "left === right", nil,
				[]string{"two Dates", "`Instant.fromDate(...)`", "`left.equals(right)`"}, nil},
		} {
			test.Run(shape.name+"/"+messageCase.name, func(test *testing.T) {
				test.Parallel()
				files := shape.program(instantSubject, shape.timeClassImports()+
					instantOperatorSource(messageCase.valueType, messageCase.expression))
				for name, contents := range messageCase.edits {
					files[name] = contents
				}
				result := rule_testing.RunTypedFiles(test, CorrectnessNoInstantOperator, files, instantSubject)
				if len(result.Diagnostics) != 1 {
					test.Fatalf("want one finding, got %d", len(result.Diagnostics))
				}
				expectMessage(test, result.Diagnostics[0].Message.Description, messageCase.says, messageCase.neverSays)
			})
		}
	}
}

// TestCorrectnessNoInstantOperatorLeavesAClassesOwnModule: a class's module compares its own values as the members'
// work, and judges every other class's; Instant's modules are left alone whole.
func TestCorrectnessNoInstantOperatorLeavesAClassesOwnModule(test *testing.T) {
	test.Parallel()
	shape := timeClassShapes()[1]
	own := "export const same = (left: Duration, right: Duration): boolean => left === right;\n"
	files := shape.program(durationClassFile, durationClassFixture+own)
	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, CorrectnessNoInstantOperator, files,
		durationClassFile))

	other := "import { CalendarDate } from './CalendarDate';\n" + durationClassFixture + own +
		"export const day = (left: CalendarDate, right: CalendarDate): boolean => left === right;\n"
	files = shape.program(durationClassFile, other)
	rule_testing.ExpectFindings(test, rule_testing.RunTypedFiles(test, CorrectnessNoInstantOperator, files,
		durationClassFile), instantIdentityId)

	for _, instantShape := range timeClassShapes() {
		home := instantClassFile
		if instantShape.module == instantCapabilityModule {
			home = instantCapabilityFile
		}
		files = instantShape.program(home, instantClassFixture+
			"export const same = (left: Instant, right: Instant): boolean => left === right;\n"+
			"export const first = (left: Date, right: Date): boolean => left < right;\n")
		rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, CorrectnessNoInstantOperator, files, home))
	}
}

// TestCorrectnessNoInstantOperatorReadsNothingWithoutNexusTime: a program with no nexus time module, one whose own
// `class Instant` lives elsewhere, and one whose module exports a type of the name, are not judged.
func TestCorrectnessNoInstantOperatorReadsNothingWithoutNexusTime(test *testing.T) {
	test.Parallel()
	source := "import { Instant } from '../world/Instant';\n" +
		instantOperatorSource("Instant", "[left < right, left === right]") +
		"export const dates = (left: Date, right: Date): boolean => left < right;\n"
	files := map[string]string{"tsconfig.json": instantTsconfig, "source/world/Instant.ts": instantClassFixture,
		instantSubject: source}
	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, CorrectnessNoInstantOperator, files,
		instantSubject))

	files["libraries/nexus/source/time/value/Instant.ts"] = "export interface Instant {\n    readonly at: number;\n}\n"
	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, CorrectnessNoInstantOperator, files,
		instantSubject))
}
