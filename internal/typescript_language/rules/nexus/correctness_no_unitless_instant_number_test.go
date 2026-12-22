package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// unitlessNumberCases are each read of a number off an instant the rule reports, in each kind of file it judges, and
// each value it leaves alone.
func unitlessNumberCases() []instantValueCase {
	reported := []string{unitlessInstantNumberId}
	return []instantValueCase{
		{name: "getTime on a Date",
			source: "export const read = (date: Date): number => date.getTime();\n", wantIds: reported},
		{name: "valueOf on a Date",
			source: "export const read = (date: Date): number => date.valueOf();\n", wantIds: reported},
		{name: "unary plus on a Date",
			source: "export const read = (date: Date): number => +date;\n", wantIds: reported},
		{name: "Number of a Date",
			source: "export const read = (date: Date): number => Number(date);\n", wantIds: reported},
		{name: "globalThis.Number of a Date",
			source: "export const read = (date: Date): number => globalThis.Number(date);\n", wantIds: reported},
		{name: "getTime through an optional chain",
			source:  "export const read = (date: Date | undefined): number | undefined => date?.getTime();\n",
			wantIds: reported},
		{name: "getTime on a Date in parentheses",
			source: "export const read = (date: Date): number => (date).getTime();\n", wantIds: reported},
		{name: "getTime on a property holding a Date",
			source:  "export const read = (order: { placedAt: Date }): number => order.placedAt.getTime();\n",
			wantIds: reported},
		{name: "getTime on a Date a call answers",
			source: "export const read = (): number => new Date().getTime();\n", wantIds: reported},
		{name: "valueOf on an InstantType",
			source: instantMembersImport +
				"export const read = (instant: InstantType): bigint => instant.valueOf();\n",
			wantIds: reported},
		{name: "Number of an InstantType",
			source:  instantMembersImport + "export const read = (instant: InstantType): number => Number(instant);\n",
			wantIds: reported},
		{name: "getTime on a subclass of Date",
			source:  "class Stamp extends Date {}\nexport const read = (stamp: Stamp): number => stamp.getTime();\n",
			wantIds: reported},
		{name: "getTime on a type parameter bound by Date",
			source:  "export const read = <Stamp extends Date>(stamp: Stamp): number => stamp.getTime();\n",
			wantIds: reported},
		{name: "getTime on a Date with a brand",
			source:  "export const read = (date: Date & { readonly brand: true }): number => date.getTime();\n",
			wantIds: reported},
		{name: "getTime in a test", subject: "source/orders/Orders.Test.ts",
			source: "export const read = (date: Date): number => date.getTime();\n", wantIds: reported},
		{name: "getTime in nexus's time folder", subject: "libraries/nexus/source/time/Cron.ts",
			source: "export const read = (date: Date): number => date.getTime();\n", wantIds: reported},
		{name: "getTime in a sibling whose name begins with Instant's",
			subject: "libraries/nexus/source/time/InstantFormat.ts",
			source:  "export const read = (date: Date): number => date.getTime();\n", wantIds: reported},
		{name: "each read in one file",
			source: "export const read = (date: Date): number[] => " +
				"[date.getTime(), date.valueOf(), +date, Number(date)];\n",
			wantIds: []string{unitlessInstantNumberId, unitlessInstantNumberId, unitlessInstantNumberId,
				unitlessInstantNumberId}},
		{name: "getTime through an element access",
			source: "export const read = (date: Date): number => date['getTime']();\n", wantIds: reported},
		{name: "valueOf through an element access with a template key",
			source: "export const read = (date: Date): number => date[`valueOf`]();\n", wantIds: reported},
		{name: "getTime taken uncalled",
			source: "export const read = (date: Date): (() => number) => date.getTime;\n", wantIds: reported},
		{name: "getTime taken uncalled through an element access",
			source: "export const read = (date: Date): (() => number) => date['getTime'];\n", wantIds: reported},
		{name: "getTime bound to call later",
			source:  "export const read = (date: Date): (() => number) => date.getTime.bind(date);\n",
			wantIds: reported},

		{name: "a write to getTime",
			source: "export const patch = (date: Date): void => {\n    date.getTime = (): number => 0;\n};\n"},
		{name: "an element access whose key isn't a literal",
			source: "export const read = (date: Date, key: 'getTime'): number => date[key]();\n"},
		{name: "getTime through an element access on our own class",
			source: "class Stopwatch {\n    getTime(): number {\n        return 1;\n    }\n}\n" +
				"export const read = (stopwatch: Stopwatch): number => stopwatch['getTime']();\n"},
		{name: "getTime on a class of our own",
			source: "class Stopwatch {\n    getTime(): number {\n        return 1;\n    }\n}\n" +
				"export const read = (stopwatch: Stopwatch): number => stopwatch.getTime();\n"},
		{name: "a local class named Date",
			source: "class Date {\n    getTime(): number {\n        return 1;\n    }\n}\n" +
				"export const read = (date: Date): number[] => [date.getTime(), date.valueOf(), +date, Number(date)];\n"},
		{name: "valueOf on a number",
			source: "export const read = (count: number): number => count.valueOf();\n"},
		{name: "valueOf on a string",
			source: "export const read = (text: string): string => text.valueOf();\n"},
		{name: "valueOf on the clock's number",
			source: "export const read = (): number => Date.now().valueOf();\n"},
		{name: "unary plus on a number",
			source: "export const read = (count: number): number => +count;\n"},
		{name: "a Date under arithmetic, which TypeScript refuses, so no Date reaches the raw-number arm",
			source: "export const read = (date: Date): number[] => [-date, date / 1000, date * 2, ~date];\n"},
		{name: "Number of text", source: "export const read = (text: string): number => Number(text);\n"},
		{name: "a local function named Number",
			source: "const Number = (value: unknown): number => (value === null ? 0 : 1);\n" +
				"export const read = (date: Date): number => Number(date);\n"},
		{name: "unary plus on a Date or a number",
			source: "export const read = (value: Date | number): number => +value;\n"},
		{name: "an InstantType the module doesn't export",
			instant: strings.Replace(instantMembersFixture, "export type InstantType", "type InstantType", 1) +
				"export const made = (): InstantType => 0n as InstantType;\n",
			source: "import { made } from '@nexus/source/time/Instant';\n" +
				"export const read = (): bigint => made().valueOf();\n"},
		{name: "the member itself", source: instantMembersImport +
			"export const read = (instant: InstantType): number => Instant.toMillisecondsSinceUnixEpoch(instant);\n"},
	}
}

// TestCorrectnessNoUnitlessInstantNumberJudgesEachRead: each read of a number off an instant is reported with no fix,
// in every file outside Instant's own module, and a number, a string, our own class and a local Date are left alone.
func TestCorrectnessNoUnitlessInstantNumberJudgesEachRead(test *testing.T) {
	test.Parallel()
	runInstantValueCases(test, CorrectnessNoUnitlessInstantNumber, unitlessNumberCases())
}

// TestCorrectnessNoUnitlessInstantNumberNamesTheMembers: the message names how the number was read, both members and
// Instant's module.
func TestCorrectnessNoUnitlessInstantNumberNamesTheMembers(test *testing.T) {
	test.Parallel()
	source := "export const read = (date: Date): number[] => [date.getTime(), +date];\n"
	files := instantMembersFiles(instantSubject, source, instantMembersFixture)
	result := rule_testing.RunTypedFiles(test, CorrectnessNoUnitlessInstantNumber, files, instantSubject)
	rule_testing.ExpectFindings(test, result, unitlessInstantNumberId, unitlessInstantNumberId)
	wants := [][]string{{"`getTime()` reads"}, {"Unary `+` reads"}}
	for index, parts := range wants {
		parts = append(parts, "`Instant.toMillisecondsSinceUnixEpoch(instant)`",
			"`Instant.toSecondsSinceUnixEpoch(instant)`", instantCapabilityModule)
		description := result.Diagnostics[index].Message.Description
		for _, part := range parts {
			if !strings.Contains(description, part) {
				test.Fatalf("the message %q doesn't name %q", description, part)
			}
		}
	}
}

// TestCorrectnessNoUnitlessInstantNumberJudgesAnyProgramWithInstant: a program whose Instant module exports `Instant`
// and `InstantType` is judged whatever Instant's members are named, and one that exports either alone is not.
func TestCorrectnessNoUnitlessInstantNumberJudgesAnyProgramWithInstant(test *testing.T) {
	test.Parallel()
	source := "export const read = (date: Date): number[] => [date.getTime(), date.valueOf(), +date, Number(date)];\n"
	runInstantValueCases(test, CorrectnessNoUnitlessInstantNumber, instantGateCases(source, []string{
		unitlessInstantNumberId, unitlessInstantNumberId, unitlessInstantNumberId, unitlessInstantNumberId}))
}

// TestCorrectnessNoUnitlessInstantNumberFindsItsHomeByModuleName: Instant's own module is told by the name the
// program's `paths` give its file, never by its folder.
func TestCorrectnessNoUnitlessInstantNumberFindsItsHomeByModuleName(test *testing.T) {
	test.Parallel()
	home, sibling, unreached := instantHomeResults(test, CorrectnessNoUnitlessInstantNumber,
		"export const read = (date: Date): number => date.getTime();\n")
	rule_testing.ExpectClean(test, home)
	rule_testing.ExpectFindings(test, sibling, unitlessInstantNumberId)
	rule_testing.ExpectFindings(test, unreached, unitlessInstantNumberId)
}

// instantArithmeticSource is a function taking an InstantType, `instant`, and a bigint, `count`, whose body is
// statements.
func instantArithmeticSource(statements string) string {
	return instantMembersImport + "export const work = (instant: InstantType, count: bigint): unknown => {\n" +
		"    let held: InstantType = instant;\n    let total: bigint = count;\n" + statements +
		"    return [held, total];\n};\n"
}

// instantArithmeticCases are each operator the raw-number arm reports on an InstantType, alone, compounded and
// unary, whatever the other operand is, and each it leaves alone.
func instantArithmeticCases() []instantValueCase {
	arithmetic := []string{unitlessInstantArithmeticId}
	cases := []instantValueCase{}
	for _, operator := range []string{"+", "-", "*", "/", "%", "**", "&", "|", "^", "<<", ">>", ">>>"} {
		cases = append(cases,
			instantValueCase{name: "an InstantType by " + operator,
				source: instantArithmeticSource("    total = held " + operator + " count;\n"), wantIds: arithmetic},
			instantValueCase{name: "an InstantType by " + operator + "=",
				source: instantArithmeticSource("    total " + operator + "= held;\n"), wantIds: arithmetic},
		)
	}
	for _, statement := range []string{"total = -held;\n", "total = +held;\n", "total = ~held;\n", "held++;\n",
		"held--;\n", "++held;\n", "--held;\n"} {
		cases = append(cases, instantValueCase{name: "an InstantType by " + strings.TrimSuffix(statement, ";\n"),
			source: instantArithmeticSource("    " + statement), wantIds: arithmetic})
	}
	return append(cases, []instantValueCase{
		{name: "an InstantType under a bigint divisor",
			source: instantArithmeticSource("    total = held / 1_000_000n;\n"), wantIds: arithmetic},
		{name: "an InstantType joined to text",
			source:  instantArithmeticSource("    const text = 'at ' + held;\n    total = BigInt(text.length);\n"),
			wantIds: arithmetic},
		{name: "a bigint less an InstantType",
			source: instantArithmeticSource("    total = count - held;\n"), wantIds: arithmetic},

		{name: "two InstantTypes subtracted, which the operator rule reports",
			source: instantMembersImport +
				"export const work = (left: InstantType, right: InstantType): bigint => left - right;\n"},
		{name: "a bigint with no instant", source: instantArithmeticSource("    total = count / 2n + -count;\n")},
		{name: "an InstantType or a bigint",
			source: instantMembersImport +
				"export const work = (value: InstantType | bigint): bigint => value / 2n;\n"},
		{name: "an InstantType compared, which the operator rule reports",
			source: instantArithmeticSource("    total = held < count ? 1n : 0n;\n")},
		{name: "an InstantType through the member",
			source: instantArithmeticSource("    total = BigInt(Instant.toMillisecondsSinceUnixEpoch(held));\n")},
	}...)
}

// TestCorrectnessNoUnitlessInstantNumberJudgesAnInstantTypeAsARawNumber: every arithmetic or bitwise operator given an
// InstantType operand is reported under its own message, and a bigint, a union, two InstantTypes subtracted and the
// member are left alone.
func TestCorrectnessNoUnitlessInstantNumberJudgesAnInstantTypeAsARawNumber(test *testing.T) {
	test.Parallel()
	runInstantValueCases(test, CorrectnessNoUnitlessInstantNumber, instantArithmeticCases())

	files := instantMembersFiles(instantSubject, instantArithmeticSource("    total = held >> count;\n"),
		instantMembersFixture)
	result := rule_testing.RunTypedFiles(test, CorrectnessNoUnitlessInstantNumber, files, instantSubject)
	rule_testing.ExpectFindings(test, result, unitlessInstantArithmeticId)
	description := result.Diagnostics[0].Message.Description
	for _, part := range []string{"`>>` takes an `InstantType`", "`Instant.toMillisecondsSinceUnixEpoch(instant)`",
		"`Instant.toSecondsSinceUnixEpoch(instant)`", instantCapabilityModule} {
		if !strings.Contains(description, part) {
			test.Fatalf("the message %q doesn't name %q", description, part)
		}
	}

	runInstantValueCases(test, CorrectnessNoUnitlessInstantNumber,
		instantGateCases(instantArithmeticSource("    total = held / count + -held;\n"),
			[]string{unitlessInstantArithmeticId, unitlessInstantArithmeticId}))
}

// TestCorrectnessNoUnitlessInstantNumberJudgesTheInstantClass: the four forms that make a number of an Instant of
// nexus's class and that TypeScript lets through are reported on every shape of nexus, and so is a number read off a
// Date there. `valueOf`, an Instant joined to text, another class and a program's own Instant are left alone.
func TestCorrectnessNoUnitlessInstantNumberJudgesTheInstantClass(test *testing.T) {
	test.Parallel()
	reads := func(valueType string, expression string) string {
		return "export const read = (value: " + valueType + "): unknown => " + expression + ";\n"
	}
	notANumber := []string{unitlessInstantNaNId}
	runTimeClassCases(test, CorrectnessNoUnitlessInstantNumber, []timeClassCase{
		{name: "Number of an Instant", source: reads("Instant", "Number(value)"), wantIds: notANumber},
		{name: "globalThis.Number of an Instant", source: reads("Instant", "globalThis.Number(value)"),
			wantIds: notANumber},
		{name: "unary plus on an Instant", source: reads("Instant", "+value"), wantIds: notANumber},
		{name: "unary minus on an Instant", source: reads("Instant", "-value"), wantIds: notANumber},
		{name: "a bitwise not of an Instant", source: reads("Instant", "~value"), wantIds: notANumber},
		{name: "Number of an Instant or null", source: reads("Instant | null", "Number(value)"),
			wantIds: notANumber},
		{name: "Number of an Instant or a Date", source: reads("Instant | Date", "Number(value)"),
			wantIds: notANumber},
		{name: "each number read off a Date",
			source: reads("Date", "[value.getTime(), value.valueOf(), +value, Number(value)]"),
			wantIds: []string{unitlessInstantNumberId, unitlessInstantNumberId, unitlessInstantNumberId,
				unitlessInstantNumberId}},

		{name: "valueOf on an Instant", source: reads("Instant", "value.valueOf()")},
		{name: "an Instant joined to text", source: reads("Instant", "'at ' + value")},
		{name: "an Instant or a number", source: reads("Instant | number", "Number(value)")},
		{name: "a Duration", source: reads("Duration", "[Number(value), +value]")},
		{name: "the class itself", source: reads("typeof Instant", "Number(value)")},
		{name: "an Instant's members",
			source: reads("Instant", "[value.toMillisecondsSinceUnixEpoch(), value.toSecondsSinceUnixEpoch()]")},
		{name: "a program's own class named Instant", source: "export function own(): unknown {\n" +
			"    class Instant {\n        readonly at = 0;\n    }\n    return [Number(new Instant()), +new Instant()];\n}\n"},
	})
}

// TestCorrectnessNoUnitlessInstantNumberLeavesTheRestToTypeScript: every other arithmetic or bitwise operator given an
// Instant of nexus's class is a type error and is left to it, and the forms the rule reports are none, so each form is
// said once.
func TestCorrectnessNoUnitlessInstantNumberLeavesTheRestToTypeScript(test *testing.T) {
	test.Parallel()
	shape := timeClassShapes()[1]
	header := shape.timeClassImports() + "declare let instant: Instant;\ndeclare let count: number;\n"
	refusedForms := []string{"instant++", "instant--", "++instant", "--instant", "count + instant", "count += instant"}
	for _, operator := range []string{"-", "*", "/", "%", "**", "&", "|", "^", "<<", ">>", ">>>"} {
		refusedForms = append(refusedForms, "instant "+operator+" count", "count "+operator+" instant",
			"count "+operator+"= instant")
	}
	reportedForms := []string{"Number(instant)", "+instant", "-instant", "~instant"}
	refused := refusedStatements(test, shape, header, append(append([]string{}, refusedForms...), reportedForms...))
	for _, form := range refusedForms {
		if !refused[form] {
			test.Errorf("TypeScript lets %q through, and the rule is silent on it", form)
		}
		result := rule_testing.RunTypedFiles(test, CorrectnessNoUnitlessInstantNumber,
			shape.program(instantSubject, header+form+";\n"), instantSubject)
		if len(result.Diagnostics) != 0 {
			test.Errorf("%q is a type error and is reported again", form)
		}
	}
	for _, form := range reportedForms {
		if refused[form] {
			test.Errorf("TypeScript refuses %q, so the rule says it a second time", form)
		}
	}
}

// TestCorrectnessNoUnitlessInstantNumberNamesTheClassesMembers: the message says an Instant turns into NaN and names
// the members the class has, called on the instant, with the module this program has it in.
func TestCorrectnessNoUnitlessInstantNumberNamesTheClassesMembers(test *testing.T) {
	test.Parallel()
	for _, shape := range timeClassShapes() {
		home := instantClassFile
		if shape.module == instantCapabilityModule {
			home = instantCapabilityFile
		}
		source := shape.timeClassImports() +
			"export const read = (at: Instant, date: Date): number[] => [~at, date.getTime()];\n"
		files := shape.program(instantSubject, source)
		result := rule_testing.RunTypedFiles(test, CorrectnessNoUnitlessInstantNumber, files, instantSubject)
		rule_testing.ExpectFindings(test, result, unitlessInstantNaNId, unitlessInstantNumberId)
		members := []string{"`instant.toMillisecondsSinceUnixEpoch()`", "`instant.toSecondsSinceUnixEpoch()`",
			"'" + shape.module + "'"}
		expectMessage(test, result.Diagnostics[0].Message.Description,
			append([]string{"Unary `~`", "NaN"}, members...), nil)
		expectMessage(test, result.Diagnostics[1].Message.Description,
			append([]string{"`getTime()` reads"}, members...), []string{"NaN"})

		files[home] = withoutMember(instantClassFixture, "toSecondsSinceUnixEpoch")
		result = rule_testing.RunTypedFiles(test, CorrectnessNoUnitlessInstantNumber, files, instantSubject)
		rule_testing.ExpectFindings(test, result, unitlessInstantNaNId, unitlessInstantNumberId)
		expectMessage(test, result.Diagnostics[0].Message.Description, members[:1],
			[]string{"toSecondsSinceUnixEpoch"})
	}
}

// TestCorrectnessNoUnitlessInstantNumberReadsNothingWithoutNexusTime: a program with no nexus time module is not
// judged, whatever class of its own it calls Instant, and Instant's modules are left alone.
func TestCorrectnessNoUnitlessInstantNumberReadsNothingWithoutNexusTime(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"tsconfig.json":           instantTsconfig,
		"source/world/Instant.ts": instantClassFixture,
		instantSubject: "import { Instant } from '../world/Instant';\n" +
			"export const read = (at: Instant, date: Date): number[] => [Number(at), +at, date.getTime()];\n",
	}
	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, CorrectnessNoUnitlessInstantNumber, files,
		instantSubject))
	for _, home := range []string{instantClassFile, instantCapabilityFile} {
		files = timeClassShapes()[0].program(home,
			instantClassFixture+"export const read = (at: Instant, date: Date): number[] => [+at, date.getTime()];\n")
		rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, CorrectnessNoUnitlessInstantNumber, files,
			home))
	}
}
