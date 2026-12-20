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
		{name: "a Date against an InstantType",
			source: instantMembersImport +
				"export const judge = (left: Date, right: InstantType): boolean => left < right;\n",
			wantIds: []string{instantOrderId}},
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
		{name: "two Dates joined by plus", source: instantOperatorSource("Date", "left + right")},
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
		instantMembersWithout(instantEqualsMember))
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
