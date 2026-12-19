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
			source:  instantDoorsImport + "export const read = (instant: InstantType): bigint => instant.valueOf();\n",
			wantIds: reported},
		{name: "Number of an InstantType",
			source:  instantDoorsImport + "export const read = (instant: InstantType): number => Number(instant);\n",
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
		{name: "unary minus on a Date",
			source: "export const read = (date: Date): number => -date;\n"},
		{name: "Number of text", source: "export const read = (text: string): number => Number(text);\n"},
		{name: "a local function named Number",
			source: "const Number = (value: unknown): number => (value === null ? 0 : 1);\n" +
				"export const read = (date: Date): number => Number(date);\n"},
		{name: "unary plus on a Date or a number",
			source: "export const read = (value: Date | number): number => +value;\n"},
		{name: "an InstantType the module doesn't export",
			instant: strings.Replace(instantDoorsFixture, "export type InstantType", "type InstantType", 1) +
				"export const made = (): InstantType => 0n as InstantType;\n",
			source: "import { made } from '@nexus/source/time/Instant';\n" +
				"export const read = (): bigint => made().valueOf();\n"},
		{name: "the door itself", source: instantDoorsImport +
			"export const read = (instant: InstantType): number => Instant.toMillisecondsSinceUnixEpoch(instant);\n"},
	}
}

// TestCorrectnessNoUnitlessInstantNumberJudgesEachRead: each read of a number off an instant is reported with no fix,
// in every file outside Instant's own module, and a number, a string, our own class and a local Date are left alone.
func TestCorrectnessNoUnitlessInstantNumberJudgesEachRead(test *testing.T) {
	test.Parallel()
	runInstantValueCases(test, CorrectnessNoUnitlessInstantNumber, unitlessNumberCases())
}

// TestCorrectnessNoUnitlessInstantNumberNamesTheDoors: the message names how the number was read, both doors and
// Instant's module.
func TestCorrectnessNoUnitlessInstantNumberNamesTheDoors(test *testing.T) {
	test.Parallel()
	source := "export const read = (date: Date): number[] => [date.getTime(), +date];\n"
	files := instantDoorsFiles(instantSubject, source, instantDoorsFixture)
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

// TestCorrectnessNoUnitlessInstantNumberJudgesOnlyAProgramWithTheDoors: a program whose Instant lacks either door has
// none to send a read through, so none of its files is judged.
func TestCorrectnessNoUnitlessInstantNumberJudgesOnlyAProgramWithTheDoors(test *testing.T) {
	test.Parallel()
	source := "export const read = (date: Date): number[] => [date.getTime(), date.valueOf(), +date, Number(date)];\n"
	runInstantValueCases(test, CorrectnessNoUnitlessInstantNumber,
		instantGateCases(source, unitlessInstantNumberDoors))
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
