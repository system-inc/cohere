package nexus

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// askedDateCase is one source both rules judge: what nexus/correctness-no-date reports of it, in order, and how many
// numbers nexus/correctness-no-unitless-instant-number says are read off an instant, none where it is silent.
type askedDateCase struct {
	name         string
	source       string
	wantDates    []string
	wantUnitless int
}

// runAskedDateCases runs each case under both rules, over the program nexus/correctness-no-date's own tests judge.
//
// The shortest source a rule is silent on is its published example, so one that only nexus/correctness-no-date reports
// is written longer than the unitless rule's own `+count` row, or the docs would call clean what its sister refuses.
func runAskedDateCases(test *testing.T, cases []askedDateCase) {
	test.Helper()
	for _, row := range cases {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := noDateFiles(noDateSubject, row.source, nil)
			dates := rule_testing.RunTypedFiles(test, CorrectnessNoDate, files, noDateSubject)
			if len(row.wantDates) == 0 {
				rule_testing.ExpectClean(test, dates)
			} else {
				rule_testing.ExpectFindings(test, dates, row.wantDates...)
			}
			unitless := rule_testing.RunTypedFiles(test, CorrectnessNoUnitlessInstantNumber, files, noDateSubject)
			if row.wantUnitless == 0 {
				rule_testing.ExpectClean(test, unitless)
				return
			}
			rule_testing.ExpectFindings(test, unitless,
				slices.Repeat([]string{unitlessInstantNumberId}, row.wantUnitless)...)
		})
	}
}

// askedDateUpload imports a library's upload, whose `uploaded` is a Date and whose class Moment extends it.
const askedDateUpload = "import { Moment, readDays, readUpload } from 'calendarish';\n"

// askedDateReader is a function that takes `value` typed declared and runs body, whose lines are the function's.
func askedDateReader(declared string, body string) string {
	return "export function read(value: " + declared + "): unknown {\n    " +
		strings.ReplaceAll(strings.TrimSuffix(body, "\n"), "\n", "\n    ") + "\n    return undefined;\n}\n"
}

// Asking a value that could be anything whether it is a Date is left alone, however the value and Date are written.
func TestAskingWhetherAValueIsADateIsLeftAlone(test *testing.T) {
	test.Parallel()
	runAskedDateCases(test, []askedDateCase{
		{name: "unknown", source: "export const isDate = (value: unknown): boolean => value instanceof Date;\n"},
		{name: "any", source: "export const isDate = (value: any): boolean => value instanceof Date;\n"},
		{name: "object", source: "export const isDate = (value: object): boolean => value instanceof Date;\n"},
		{name: "a type parameter", source: "export const isDate = <Value>(value: Value): boolean => " +
			"value instanceof Date;\n"},
		{name: "a type parameter that is no Date", source: "export const isDate = " +
			"<Value extends string | object>(value: Value): boolean => value instanceof Date;\n"},
		{name: "kept in a const", source: "export function isDate(value: unknown): boolean {\n" +
			"    const isDate = value instanceof Date;\n    return isDate;\n}\n"},
		{name: "through globalThis, in parentheses and asserted", source: "export const isDate = " +
			"(value: unknown): boolean => (value)! instanceof (globalThis.Date);\n"},
		{name: "a property, a private field and a member of any", source: "export class Holder {\n" +
			"    readonly #held: unknown = 0;\n    ask(row: { readonly at?: unknown }, given: any): boolean[] {\n" +
			"        return [this.#held instanceof Date, row.at instanceof Date, given.at instanceof Date];\n" +
			"    }\n}\n"},
		{name: "an element", source: "export const isDate = (values: readonly unknown[]): boolean => " +
			"values[0] instanceof Date;\n"},
		{name: "what a call returns", source: "export const isDate = (held: object): boolean => " +
			"Reflect.get(held, 'at') instanceof Date;\n"},
	})
}

// A member read or called on the value asked is left alone wherever the question stands on every way to it, answered
// yes.
func TestReadingADateThatWasAskedIsLeftAlone(test *testing.T) {
	test.Parallel()
	runAskedDateCases(test, []askedDateCase{
		{name: "in an if", source: askedDateReader("unknown",
			"if(value instanceof Date) {\n    return [value.getTime(), value.toISOString()];\n}\n")},
		{name: "in the else of its opposite", source: askedDateReader("object",
			"if(!(value instanceof Date)) {\n    return 0;\n}\nelse {\n    return value.getTime();\n}\n")},
		{name: "after an if that returns", source: askedDateReader("unknown",
			"if(!(value instanceof Date)) {\n    return 0;\n}\nreturn value.getTime();\n")},
		{name: "after an if that returns, with an else", source: askedDateReader("unknown",
			"let count = 0;\nif(!(value instanceof Date)) {\n    return 0;\n}\nelse {\n    count = 1;\n}\n"+
				"return value.getTime() + count;\n")},
		{name: "after an if at the top of a module", source: "declare const held: unknown;\n" +
			"if(!(held instanceof Date)) {\n    throw new Error('no');\n}\nexport const read = held.getTime();\n"},
		{name: "while another function writes a name spelled the same", source: askedDateReader("unknown",
			"if(value instanceof Date) {\n    return value.getTime();\n}\n") +
			"export function count(value: number): number {\n    value = value + 1;\n    return value;\n}\n"},
		{name: "after an if that throws, with no braces", source: askedDateReader("any",
			"if(!(value instanceof Date)) throw new Error('no');\nreturn value.getTime();\n")},
		{name: "after an if that continues", source: "export function read(values: readonly unknown[]): number {\n" +
			"    let total = 0;\n    for(const value of values) {\n        if(!(value instanceof Date)) {\n" +
			"            continue;\n        }\n        total += value.getTime();\n    }\n    return total;\n}\n"},
		{name: "after an if that breaks, in a case", source: "export function read(kind: string, value: unknown): " +
			"number {\n    switch(kind) {\n        case 'Date':\n            if(!(value instanceof Date)) {\n" +
			"                break;\n            }\n            return value.getTime();\n        default:\n" +
			"            if(!(value instanceof Date)) {\n                break;\n            }\n" +
			"            return value.getTime();\n    }\n    return 0;\n}\n"},
		{name: "on the right of &&", source: "export const read = (value: unknown): unknown => " +
			"value instanceof Date && value.getTime();\n"},
		{name: "on the right of ||", source: "export const read = (value: unknown): unknown => " +
			"!(value instanceof Date) || value.getTime();\n"},
		{name: "either side of a choice", source: "export const read = (value: unknown): unknown[] => [\n" +
			"    value instanceof Date ? value.getTime() : 0,\n" +
			"    !(value instanceof Date) ? 0 : value.getTime(),\n];\n"},
		{name: "asked among other things", source: "export const read = (value: unknown, flag: boolean): " +
			"unknown => {\n    if(flag && (value instanceof Date && flag)) {\n        return value.getTime();\n" +
			"    }\n" +
			"    if(!flag || !(value instanceof Date)) {\n        return 0;\n    }\n    return value.getTime();\n};\n"},
		{name: "the answer kept in a const", source: askedDateReader("unknown",
			"const isDate = value instanceof Date;\nreturn isDate ? value.getTime() : 0;\n")},
		{name: "a type parameter", source: "export const read = <Value>(value: Value): number => " +
			"value instanceof Date ? value.getTime() : 0;\n"},
		{name: "a const, a let nothing writes and a name taken out", source: "declare const row: " +
			"{ readonly at: any };\nconst held: unknown = row.at;\nlet kept: unknown = row.at;\nconst { at } = row;\n" +
			"export const read = [held instanceof Date && held.getTime(), kept instanceof Date && kept.getTime(),\n" +
			"    at instanceof Date && at.getTime()];\n"},
		{name: "a closure that runs later over a value nothing writes", source: "export const later = " +
			"(value: unknown): (() => number) | undefined => {\n    if(value instanceof Date) {\n" +
			"        return () => value.getTime();\n    }\n    return undefined;\n};\n"},
		{name: "by an element, in parentheses, asserted, and uncalled", source: askedDateReader("unknown",
			"if(value instanceof Date) {\n"+
				"    return [value['getTime'](), (value)!.getTime(), value.getTime.name];\n}\n")},
		{name: "asked again", source: askedDateReader("unknown",
			"if(value instanceof Date) {\n    return value instanceof Date;\n}\n")},
	})
}

// The shapes nexus has them in: a chain of kinds, two values asked in one condition, and a header printed.
func TestCodeThatHandlesAnyValueAsksWithoutHolding(test *testing.T) {
	test.Parallel()
	runAskedDateCases(test, []askedDateCase{
		{name: "a chain of kinds", source: "export function isWhole(held: object): boolean {\n    return (\n" +
			"        held instanceof Date ||\n        held instanceof RegExp ||\n        held instanceof Map\n" +
			"    );\n}\n"},
		{name: "a kind named", source: "export function kindOf(held: object): string {\n" +
			"    if(held instanceof Map) {\n        return 'Map';\n    }\n    if(held instanceof Date) {\n" +
			"        return 'Date';\n    }\n    if(held instanceof RegExp) {\n        return 'RegExp';\n    }\n" +
			"    return 'Keyed';\n}\n"},
		{name: "two values asked at once", source: "export class Comparison {\n" +
			"    #innerEqual(first: object, second: object): boolean {\n" +
			"        if(Array.isArray(first) && Array.isArray(second)) {\n            return true;\n        }\n" +
			"        if(first instanceof Date && second instanceof Date) {\n" +
			"            return Object.is(first.getTime(), second.getTime());\n        }\n" +
			"        return false;\n    }\n    equal(first: object, second: object): boolean {\n" +
			"        return this.#innerEqual(first, second);\n" +
			"    }\n}\n"},
		{name: "a header printed", source: "export function headerOf(held: object): string {\n" +
			"    if(held instanceof Date) {\n" +
			"        return Number.isNaN(held.getTime()) ? 'Invalid Date' : held.toISOString();\n    }\n" +
			"    if(held instanceof RegExp) {\n        return held.source;\n    }\n    return '';\n}\n"},
	})
}

// A value declared a Date, or a union with one, is reported however it is asked, and so is a Date cast to be asked, one
// a library's class makes of the question, and one asked of another class.
func TestAskingAValueDeclaredADateIsReported(test *testing.T) {
	test.Parallel()
	runAskedDateCases(test, []askedDateCase{
		{name: "a union with Date", source: askedDateReader("Date | string",
			"if(value instanceof Date) {\n    return value.getTime();\n}\n"),
			wantDates: []string{noDateType, noDateHeld, noDateValue, noDateHeld}, wantUnitless: 1},
		{name: "a Date beside object, narrowed to object", source: "export const read = " +
			"(row: { at: Date | object }): unknown =>\n    row.at instanceof Date ? 0 : row.at instanceof Date;\n",
			wantDates: []string{noDateType, noDateHeld, noDateValue, noDateValue}},
		{name: "a parameter beside object, narrowed to object", source: "export const read = " +
			"(value: Date | object): unknown =>\n    value instanceof Date ? 0 : value instanceof Date;\n",
			wantDates: []string{noDateType, noDateHeld, noDateValue, noDateValue}},
		{name: "a type parameter that may be a Date", source: "export const read = <Value extends Date | string>(" +
			"value: Value): unknown => value instanceof Date && value.getTime();\n",
			wantDates: []string{noDateType, noDateValue, noDateHeld}, wantUnitless: 1},
		{name: "a type of its own", source: askedDateReader("string | number | object",
			"if(value instanceof Date) {\n    return value.getTime();\n}\n"),
			wantDates: []string{noDateValue, noDateHeld}, wantUnitless: 1},
		{name: "a cast to unknown", source: askedDateReader("Date | string",
			"return (value as unknown) instanceof Date;\n"),
			wantDates: []string{noDateType, noDateHeld, noDateValue}},
		{name: "an element that may be a Date", source: "export const read = (values: readonly (Date | object)[]): " +
			"unknown =>\n    values[0] instanceof Date ? 0 : values[0] instanceof Date;\n",
			wantDates: []string{noDateType, noDateHeld, noDateValue, noDateValue}},
		{name: "a call that may return a Date", source: "declare function find(): Date | object;\n" +
			"export const isDate = find() instanceof Date;\n",
			wantDates: []string{noDateType, noDateHeld, noDateValue}},
		{name: "a choice", source: "export const read = (value: unknown, flag: boolean): unknown => " +
			"(flag ? value : 0) instanceof Date;\n", wantDates: []string{noDateValue}},
		{name: "a type that doesn't resolve", source: askedDateReader("MissingType",
			"return value instanceof Date;\n"), wantDates: []string{noDateValue}},
		{name: "Date on the left", source: "export const isDateAFunction: boolean = Date instanceof Function;\n",
			wantDates: []string{noDateValue}},
		{name: "a key asked of Date", source: "export const isKeyOfDate = (key: any): boolean => key in Date;\n",
			wantDates: []string{noDateValue}},
	})
}

// A value asked is reported once it is more than read: kept, returned, handed on, taken apart, or changed.
func TestKeepingADateThatWasAskedIsReported(test *testing.T) {
	test.Parallel()
	inAsked := func(statement string) string {
		return askedDateReader("any", "if(value instanceof Date) {\n    "+statement+"\n}\n")
	}
	held := []string{noDateHeld}
	runAskedDateCases(test, []askedDateCase{
		{name: "kept", source: inAsked("const kept = value;"), wantDates: held},
		{name: "returned", source: inAsked("return value;"), wantDates: held},
		{name: "handed on", source: inAsked("return String(value);"), wantDates: held},
		{name: "kept in an object", source: inAsked("return { value };"), wantDates: held},
		{name: "taken apart", source: inAsked("const { getTime } = value;"), wantDates: held},
		{name: "as a number", source: inAsked("return [Number(value), +value];"),
			wantDates: []string{noDateHeld, noDateHeld}, wantUnitless: 2},
		{name: "as a key", source: inAsked("return ({} as any)[value];"), wantDates: held},
		{name: "a member written", source: inAsked("(value as any).lap = 1;\n    value.getTime = () => 0;"),
			wantDates: []string{noDateHeld, noDateHeld}},
		{name: "a member written through a cast", source: inAsked("(value.getTime as unknown) = 0;"), wantDates: held},
		{name: "a member deleted", source: inAsked("delete (value as any).lap;\n    delete value.getTime;"),
			wantDates: []string{noDateHeld, noDateHeld}, wantUnitless: 1},
		{name: "kept from the condition", source: "export const read = (value: unknown): unknown => " +
			"value instanceof Date && value;\n", wantDates: held},
	})
}

// A value whose way to being a Date can't be followed to a question is reported, whatever the checker says of it.
func TestADateNobodyAskedIsReported(test *testing.T) {
	test.Parallel()
	question := "if(value instanceof Date) {\n"
	runAskedDateCases(test, []askedDateCase{
		{name: "a predicate of the project's own", source: askedDateUpload +
			"declare function isDay(value: unknown): value is Moment;\n" +
			askedDateReader("unknown", "if(isDay(value)) {\n    return value.getTime();\n}\n"),
			wantDates: []string{noDateHeld}, wantUnitless: 1},
		{name: "a predicate, then the question", source: askedDateUpload +
			"declare function isDay(value: unknown): value is Moment;\n" +
			askedDateReader("unknown", "if(isDay(value)) {\n    return value instanceof Date;\n}\n"),
			wantDates: []string{noDateHeld}},
		{name: "a let given a Date, then asked", source: askedDateUpload + "export function read(): boolean {\n" +
			"    let value;\n    value = readUpload().uploaded;\n    return value instanceof Date;\n}\n",
			wantDates: []string{noDateHeld, noDateHeld}},
		{name: "a predicate or the question", source: "declare function isDay(value: unknown): value is Moment;\n" +
			askedDateUpload + askedDateReader("unknown",
			"if(value instanceof Date || isDay(value)) {\n    return value.getTime();\n}\n"),
			wantDates: []string{noDateHeld}, wantUnitless: 1},
		{name: "a class that extends Date", source: askedDateUpload + askedDateReader("unknown",
			"if(value instanceof Moment) {\n    return value.getTime();\n}\n"),
			wantDates: []string{noDateHeld}, wantUnitless: 1},
		{name: "another value's question", source: askedDateUpload +
			"declare function isDay(value: unknown): value is Moment;\n" +
			"export const read = (value: unknown, other: unknown): unknown =>\n" +
			"    other instanceof Date && isDay(value) && value.getTime();\n",
			wantDates: []string{noDateHeld}, wantUnitless: 1},
		{name: "the question's other answer", source: askedDateUpload +
			"declare function isDay(value: unknown): value is Moment;\n" +
			"export const read = (value: any): unknown =>\n" +
			"    value instanceof Date ? 0 : isDay(value) && value.getTime();\n",
			wantDates: []string{noDateHeld}, wantUnitless: 1},
		{name: "the answer no, in a choice", source: askedDateUpload +
			"declare function isDay(value: unknown): value is Moment;\n" +
			"export const read = (value: any): unknown =>\n" +
			"    !(value instanceof Date) ? isDay(value) && value.getTime() : 0;\n",
			wantDates: []string{noDateHeld}, wantUnitless: 1},
		{name: "the answer no, in an else", source: askedDateUpload +
			"declare function isDay(value: unknown): value is Moment;\n" + askedDateReader("any",
			"if(value instanceof Date) {\n    return 0;\n}\nelse {\n    return isDay(value) && value.getTime();\n}\n"),
			wantDates: []string{noDateHeld}, wantUnitless: 1},
		{name: "the answer no, in an if", source: askedDateUpload +
			"declare function isDay(value: unknown): value is Moment;\n" + askedDateReader("any",
			"if(!(value instanceof Date)) {\n    return isDay(value) && value.getTime();\n}\n"+
				"else {\n    return 0;\n}\n"),
			wantDates: []string{noDateHeld}, wantUnitless: 1},
		{name: "the question or another thing, answered no", source: askedDateUpload +
			"declare function isDay(value: unknown): value is Moment;\n" +
			"export const read = (value: any, flag: boolean): unknown =>\n" +
			"    !(value instanceof Date) && flag ? 0 : isDay(value) && value.getTime();\n",
			wantDates: []string{noDateHeld}, wantUnitless: 1},
		{name: "the answer turned into a number", source: askedDateUpload +
			"declare function isDay(value: unknown): value is Moment;\n" +
			"export const read = (value: any): unknown =>\n" +
			"    +(value instanceof Date) ? 0 : isDay(value) && value.getTime();\n",
			wantDates: []string{noDateHeld}, wantUnitless: 1},
		{name: "before the question, in one condition", source: askedDateUpload +
			"declare function isDay(value: unknown): value is Moment;\n" +
			"export const read = (value: unknown): unknown =>\n" +
			"    isDay(value) && value.getTime() > 0 && value instanceof Date && 1;\n",
			wantDates: []string{noDateHeld, noDateHeld}, wantUnitless: 1},
		{name: "after an if that runs on", source: askedDateUpload +
			"declare function assertDay(value: unknown): asserts value is Moment;\n" + askedDateReader("unknown",
			"if(!(value instanceof Date)) {\n    assertDay(value);\n}\nreturn value.getTime();\n"),
			wantDates: []string{noDateHeld}, wantUnitless: 1},
		{name: "after an empty if", source: askedDateUpload +
			"declare function assertDay(value: unknown): asserts value is Moment;\n" + askedDateReader("unknown",
			"if(!(value instanceof Date)) {\n}\nassertDay(value);\nreturn value.getTime();\n"),
			wantDates: []string{noDateHeld}, wantUnitless: 1},
		{name: "before the question", source: askedDateUpload +
			"declare function isDay(value: unknown): value is Moment;\n" + askedDateReader("unknown",
			"if(isDay(value)) {\n    value.getTime();\n"+
				"    if(!(value instanceof Date)) {\n        return 0;\n    }\n}\n"),
			wantDates: []string{noDateHeld, noDateHeld}, wantUnitless: 1},
		{name: "a case's own expression", source: askedDateUpload +
			"declare function isDay(value: unknown): value is Moment;\n" + askedDateReader("unknown",
			"if(isDay(value)) {\n    switch(0) {\n        case value.getTime():\n"+
				"            if(!(value instanceof Date)) {\n                return 0;\n            }\n    }\n}\n"),
			wantDates: []string{noDateHeld, noDateHeld}, wantUnitless: 1},
		{name: "a parameter written", source: askedDateReader("unknown",
			question+"    value.getTime();\n}\nvalue = 0;\n"), wantDates: []string{noDateHeld}, wantUnitless: 1},
		{name: "a let written", source: "declare function next(): unknown;\nexport function read(): void {\n" +
			"    let value: unknown = next();\n    while(value instanceof Date && value.getTime() > 0) {\n" +
			"        value = next();\n    }\n}\n", wantDates: []string{noDateHeld}, wantUnitless: 1},
		{name: "a parameter written through a cast", source: askedDateReader("unknown",
			question+"    (value as unknown) = Reflect.get({}, 'at');\n    return value.getTime();\n}\n"),
			wantDates: []string{noDateHeld, noDateHeld}, wantUnitless: 1},
		{name: "a parameter written in a pattern", source: askedDateReader("unknown",
			question+"    value.getTime();\n}\n({ value } = { value: 0 });\n"),
			wantDates: []string{noDateHeld}, wantUnitless: 1},
		{name: "a var", source: "declare function next(): unknown;\nexport function read(): unknown {\n" +
			"    var value: unknown = next();\n    return value instanceof Date && value.getTime();\n}\n",
			wantDates: []string{noDateHeld}, wantUnitless: 1},
		{name: "a parameter declared again", source: "export function read(value: unknown): unknown {\n" +
			"    if(value instanceof Date) {\n        var value: unknown = Reflect.get({}, 'at');\n" +
			"        return value instanceof Date && value.getTime();\n    }\n    return 0;\n}\n",
			wantDates: []string{noDateHeld}, wantUnitless: 1},
		{name: "a property's value", source: "export const read = (row: { at: unknown }, change: () => void): " +
			"unknown => {\n    if(row.at instanceof Date) {\n        change();\n        return row.at.getTime();\n" +
			"    }\n    return 0;\n};\n", wantDates: []string{noDateHeld}, wantUnitless: 1},
		{name: "an answer kept in a let", source: askedDateUpload +
			"declare function isDay(value: unknown): value is Moment;\n" + askedDateReader("unknown",
			"let isDate = value instanceof Date;\nisDate = true;\n"+
				"return isDate && isDay(value) && value.getTime();\n"),
			wantDates: []string{noDateHeld}, wantUnitless: 1},
		{name: "an answer kept twice", source: askedDateReader("unknown",
			"const isDate = value instanceof Date;\nconst isKept = isDate;\nreturn isKept && value.getTime();\n"),
			wantDates: []string{noDateHeld}, wantUnitless: 1},
		{name: "an answer taken out, with the question its default", source: askedDateUpload +
			"declare function isDay(value: unknown): value is Moment;\n" + askedDateReader("unknown",
			"const { isDate = value instanceof Date } = {} as { isDate?: boolean };\n"+
				"return isDate && isDay(value) && value.getTime();\n"),
			wantDates: []string{noDateHeld}, wantUnitless: 1},
		{name: "an answer nothing says the question of", source: askedDateUpload +
			"declare const isDate: boolean;\ndeclare function isDay(value: unknown): value is Moment;\n" +
			askedDateReader("unknown", "return isDate && isDay(value) && value.getTime();\n"),
			wantDates: []string{noDateHeld}, wantUnitless: 1},
		{name: "a catch's error", source: "export function read(work: () => void): unknown {\n    try {\n" +
			"        work();\n    }\n    catch(error) {\n        return error instanceof Date && error.getTime();\n" +
			"    }\n    return 0;\n}\n", wantDates: []string{noDateHeld}, wantUnitless: 1},
		{name: "a library's Date", source: askedDateUpload + "export const read = readUpload().uploaded.getTime();\n" +
			"export const first = readDays()[0];\n", wantDates: []string{noDateHeld, noDateHeld}, wantUnitless: 1},
	})
}

// A class of the project's own named Date is someone else's, so asking of it says nothing of the global's.
func TestAskingOfAClassNamedDateSaysNothingOfTheGlobal(test *testing.T) {
	test.Parallel()
	runAskedDateCases(test, []askedDateCase{
		{name: "alone", source: "class Date {\n    getTime(): number {\n        return 0;\n    }\n}\n" +
			"export const read = (value: unknown): unknown => value instanceof Date && value.getTime();\n"},
		{name: "beside a Date nobody asked", source: askedDateUpload +
			"declare function isDay(value: unknown): value is Moment;\nclass Date {}\n" +
			"export const read = (value: unknown): unknown =>\n" +
			"    value instanceof Date && isDay(value) && value.getTime();\n",
			wantDates: []string{noDateHeld}, wantUnitless: 1},
	})
}

// A type asked whether it extends Date holds none, alone or in a union, or through an alias a module uses for nothing
// else. The type asked about, the branches and Date inside another type are judged as any type is.
func TestAskingWhetherATypeExtendsDate(test *testing.T) {
	test.Parallel()
	alias := "type WholeType = string | (Date | RegExp);\n"
	asks := "export type PathType<Value> = Value extends WholeType ? 'Whole' : keyof Value;\n"
	reported := []string{noDateType}
	runAskedDateCases(test, []askedDateCase{
		{name: "alone", source: "export type KeyType<Value> = Value extends Date ? 'Whole' : keyof Value;\n"},
		{name: "in a union", source: "export type ReadonlyType<Value> = Value extends Date | RegExp | ArrayBuffer\n" +
			"    ? Value\n    : { readonly [Key in keyof Value]: Value[Key] };\n"},
		{name: "in a union in parentheses, through globalThis", source: "export type KeyType<Value> = " +
			"Value extends (RegExp | (globalThis.Date)) ? 'Whole' : keyof Value;\n"},
		{name: "in a branch's own question", source: "export type KeyType<Value> = Value extends readonly unknown[]\n" +
			"    ? 'List'\n    : Value extends\n          | Date\n          | RegExp\n" +
			"      ? never\n      : keyof Value;\n"},
		{name: "the type asked about", source: "export type KeyType = Date extends object ? 'Whole' : 'Keyed';\n",
			wantDates: reported},
		{name: "a branch", source: "export type HeldType<Value> = Value extends string ? Date : Value;\n",
			wantDates: reported},
		{name: "the other branch", source: "export type HeldType<Value> = Value extends string ? Value : Date;\n",
			wantDates: reported},
		{name: "inside another type", source: "export type ListType<Value> = Value extends Date[] ? 1 : 2;\n" +
			"export type PairType<Value> = Value extends { readonly at: Date } ? 1 : 2;\n",
			wantDates: []string{noDateType, noDateType}},
		{name: "in an intersection", source: "export type BrandType<Value> = " +
			"Value extends Date & { lap: 1 } ? 1 : 2;\n", wantDates: reported},
		{name: "typeof Date", source: "export type MakerType<Value> = Value extends typeof Date ? 1 : 2;\n",
			wantDates: reported},
		{name: "a type parameter's bound", source: "export type BoundType<Value extends Date> = readonly Value[];\n",
			wantDates: reported},
		{name: "through an alias", source: alias + asks},
		{name: "through an alias in a union, twice", source: alias + asks +
			"export type OtherType<Value> = Value extends (WholeType | null) ? 1 : 2;\n"},
		{name: "an alias used as a type too", source: alias + asks +
			"export const held: WholeType[] = [];\n", wantDates: reported},
		{name: "an alias asked about", source: alias + "export type KeyType = WholeType extends object ? 1 : 2;\n",
			wantDates: reported},
		{name: "an alias used in no question", source: alias + "export const name = 'WholeType';\n",
			wantDates: reported},
		{name: "an alias exported where it is declared", source: "export " + alias + asks, wantDates: reported},
		{name: "an alias exported in a list", source: alias + asks + "export type { WholeType };\n",
			wantDates: reported},
		{name: "an alias in another alias", source: alias + asks + "type MoreType = WholeType | null;\n" +
			"export type OtherType<Value> = Value extends MoreType ? 1 : 2;\n", wantDates: reported},
		{name: "an alias that holds a list of Dates", source: "type WholeType = Date[];\n" + asks, wantDates: reported},
		{name: "an alias in a namespace", source: "export namespace Paths {\n    " + alias +
			"    export type PathType<Value> = Value extends WholeType ? 1 : 2;\n}\n", wantDates: reported},
		{name: "another type of the alias's name", source: alias + asks +
			"export const keep = <WholeType>(value: WholeType): WholeType => value;\n"},
	})
	for name, subject := range map[string]string{
		"a script's alias": "source/orders/Script.ts", "a declaration file's alias": "source/orders/Paths.d.ts",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := "declare " + alias + strings.Replace(asks, "export ", "declare ", 1)
			if strings.HasSuffix(subject, ".d.ts") {
				source = alias + asks
			}
			files := noDateFiles(subject, source, nil)
			files["tsconfig.json"] = strings.Replace(noDateTsconfig, "\"moduleDetection\": \"force\",", "", 1)
			result := rule_testing.RunTypedFiles(test, CorrectnessNoDate, files, subject)
			rule_testing.ExpectFindings(test, result, noDateType)
		})
	}
}

// A binding another file declares may be written there, which this file can't say, so what is read of it is reported:
// one imported, and one a script gives every file.
func TestAskingAValueAnotherFileDeclaresIsReported(test *testing.T) {
	test.Parallel()
	read := "export const read = value instanceof Date && value.getTime();\n"
	change := "const change = (next: unknown): void => {\n    value = next;\n};\n"
	for _, row := range []struct {
		name   string
		source string
		world  string
	}{
		{"imported", "import { value } from './World';\n" + read, "export let value: unknown = 0;\nexport " + change},
		{"a script's", read, "let value: unknown = 0;\n" + change},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := noDateFiles(noDateSubject, row.source, map[string]string{"source/orders/World.ts": row.world})
			files["tsconfig.json"] = strings.Replace(noDateTsconfig, "\"moduleDetection\": \"force\",", "", 1)
			rule_testing.ExpectFindings(test, rule_testing.RunTypedFiles(test, CorrectnessNoDate, files,
				noDateSubject), noDateHeld)
			rule_testing.ExpectFindings(test, rule_testing.RunTypedFiles(test, CorrectnessNoUnitlessInstantNumber,
				files, noDateSubject), unitlessInstantNumberId)
		})
	}
}
