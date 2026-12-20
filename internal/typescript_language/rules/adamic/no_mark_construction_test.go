package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// markedCaseImports is what a module making marked values imports: both time formats, their fields, lib's
// structuredClone, which es2024's library lacks, declared as the host gives it, a generic identity, and a function
// taking plain fields.
const markedCaseImports = `import type { CalendarDateFieldsInterface, CalendarDateType } from './CalendarDate.ts';
import type { DurationType } from './Duration.ts';
declare function structuredClone<Value>(value: Value): Value;
declare function identity<Value>(value: Value): Value;
export const fromFields = (fields: CalendarDateFieldsInterface): number => fields.day;
export const keep = (other: DurationType): unknown => other;
`

// TestEveryConstructionOfAMarkedValueIsReported: a value carrying a mark is made only by its mint, so a construction
// whose result carries one is reported wherever its value keeps it: where no contextual type says what it becomes,
// where that type is a type parameter, and where it carries a mark itself, a union member counting. That covers an
// object literal with a spread overriding a field or with none, lib's Object.assign, lib's Object.create from a marked
// prototype or where a marked value is expected, a literal writing an exported key, and a class whose instance
// carries the mark through a key read out with keyof, in another module and in the format's own (Adamic's rulings on
// #dbm1b37).
func TestEveryConstructionOfAMarkedValueIsReported(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		others map[string]string
		file   string
		source string
		span   string
		id     string
	}{
		"a spread overriding a field, returned as the format": {
			source: "export const forged = (real: CalendarDateType): CalendarDateType => ({ ...real, month: 13 });\n",
			span:   "{ ...real, month: 13 }", id: "markConstructedByLiteral",
		},
		"a spread overriding a field, kept with no contextual type": {
			source: "export const forged = (real: CalendarDateType) => {\n" +
				"\tconst later = { ...real, month: 13 };\n\treturn later;\n};\n",
			span: "{ ...real, month: 13 }", id: "markConstructedByLiteral",
		},
		"a spread alone": {
			source: "export const copied = (real: CalendarDateType): CalendarDateType => ({ ...real });\n",
			span:   "{ ...real }", id: "markConstructedByLiteral",
		},
		"a spread handed to a type parameter": {
			source: "export const kept = (real: CalendarDateType) => identity({ ...real, day: 99 });\n",
			span:   "{ ...real, day: 99 }", id: "markConstructedByLiteral",
		},
		// Inside a generic body the contextual type stays the type parameter, whose constraint carries no mark.
		"a spread kept as a type parameter": {
			source: "export function kept<Value extends CalendarDateFieldsInterface>(\n" +
				"\treal: CalendarDateType & Value,\n): Value {\n\tconst value: Value = { ...real };\n\treturn value;\n}\n",
			span: "{ ...real }", id: "markConstructedByLiteral",
		},
		"a spread into a union with a marked member": {
			source: "export const either = (real: CalendarDateType) => {\n" +
				"\tconst value: CalendarDateFieldsInterface | DurationType = { ...real, day: 99 };\n\treturn value;\n};\n",
			span: "{ ...real, day: 99 }", id: "markConstructedByLiteral",
		},
		"Object.assign onto a fresh object": {
			source: "export const forged = (real: CalendarDateType): CalendarDateType =>\n" +
				"\tObject.assign({}, real, { day: 99 });\n",
			span: "Object.assign({}, real, { day: 99 })", id: "markConstructedByCall",
		},
		"Object.assign from either of two marked values": {
			source: "export const forged = (real: CalendarDateType | DurationType) =>\n" +
				"\tObject.assign({}, real, { day: 99 });\n",
			span: "Object.assign({}, real, { day: 99 })", id: "markConstructedByCall",
		},
		"Object.create from a marked prototype": {
			source: "export const forged = (real: CalendarDateType) => Object.create(real);\n",
			span:   "Object.create(real)", id: "markConstructedByCall",
		},
		"Object.create where a marked value is expected": {
			source: "export const forged: CalendarDateType = Object.create(null);\n",
			span:   "Object.create(null)", id: "markConstructedByCall",
		},
		"a literal writing an exported key": {
			others: map[string]string{"Validated.ts": markedValidatedModule + "export { validated };\n"},
			source: "import { validated } from './Validated.ts';\n" +
				"export const forged = (fields: CalendarDateFieldsInterface): CalendarDateType =>\n" +
				"\t({ ...fields, [validated]: { CalendarDate: undefined } });\n",
			span: "{ ...fields, [validated]: { CalendarDate: undefined } }", id: "markConstructedByLiteral",
		},
		"a class carrying a key read out with keyof": {
			source: "type MarkKey = Exclude<keyof CalendarDateType, keyof CalendarDateFieldsInterface>;\n" +
				"declare const key: MarkKey;\n" +
				"class Forge {\n" +
				"\treadonly year = 1;\n" +
				"\treadonly month = 13;\n" +
				"\treadonly day = 99;\n" +
				"\tdeclare readonly [key]: { readonly CalendarDate: undefined };\n" +
				"}\n" +
				"export const forged: CalendarDateType = new Forge();\n",
			span: "new Forge()", id: "markConstructedByNew",
		},
		"a spread in the format's own module": {
			file: "CalendarDate.ts",
			source: markedCalendarDateModule +
				"export const later = (real: CalendarDateType): CalendarDateType => ({ ...real, day: 99 });\n",
			span: "{ ...real, day: 99 }", id: "markConstructedByLiteral",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			file, source := "Case.ts", markedCaseImports+fixture.source
			if fixture.file != "" {
				file, source = fixture.file, fixture.source
			}
			others := map[string]string{file: source}
			for name, other := range fixture.others {
				others[name] = other
			}
			result := runAdamicIn(test, NoMarkConstruction, markedFiles(others), file)
			rule_testing.ExpectFindings(test, result, fixture.id)
			expectSpans(test, source, result, fixture.span)
		})
	}
}

// TestAConstructionWhoseValueLosesItsMarkIsQuiet: where a contextual type exists and carries no mark, the mark doesn't
// survive the place the value goes, so a spread handed to a fields parameter, kept as the fields, or assigned into them
// is no construction of a marked value, and nor is lib's Object.assign or Object.create there.
func TestAConstructionWhoseValueLosesItsMarkIsQuiet(test *testing.T) {
	test.Parallel()
	source := markedCaseImports + `export const handed = (real: CalendarDateType) => fromFields({ ...real, month: 13 });
export const kept = (real: CalendarDateType) => {
	const fields: CalendarDateFieldsInterface = { ...real };
	return fields;
};
export const assigned = (real: CalendarDateType): CalendarDateFieldsInterface => Object.assign({}, real, { day: 2 });
export const created = (real: CalendarDateType): CalendarDateFieldsInterface => Object.create(real);
`
	result := runAdamicIn(test, NoMarkConstruction, markedFiles(map[string]string{"Case.ts": source}), "Case.ts")
	rule_testing.ExpectClean(test, result)
}

// TestAWholeMarkedValueCopiedOrPassedIsNoConstruction: a whole value holds the fields its mint checked, so passing it,
// keeping it, or copying it with structuredClone is admitted, as is each maker's own mint, and a literal that carries
// no mark: one spreading the plain fields, one holding a marked value as a field, and one keyed by a symbol with a
// value at run time, which is no mark whatever it holds. Lib's Object.assign of plain fields is no construction of a
// marked value either.
func TestAWholeMarkedValueCopiedOrPassedIsNoConstruction(test *testing.T) {
	test.Parallel()
	source := markedCaseImports + `const tag: unique symbol = Symbol('tag');
const loose = Symbol('loose');
declare const declared: unique symbol;
export const valued = { [declared]: 1 };
export const passed = (real: CalendarDateType): CalendarDateType => real;
export const cloned = (real: CalendarDateType): CalendarDateType => structuredClone(real);
export const edited = (fields: CalendarDateFieldsInterface) => ({ ...fields, day: 2 });
export const held = (real: CalendarDateType) => ({ date: real, label: 'today' });
export const tagged = { [tag]: 1 };
export const runtimeKeyed = { [tag]: undefined };
export const runtimeMarked = { [loose]: { CalendarDate: undefined } };
export const assigned = (fields: CalendarDateFieldsInterface) => Object.assign({}, fields, { day: 2 });
`
	files := markedFiles(map[string]string{"Case.ts": source})
	for _, file := range []string{"Case.ts", "CalendarDate.ts", "Duration.ts"} {
		result := runAdamicIn(test, NoMarkConstruction, files, file)
		rule_testing.ExpectClean(test, result)
	}
}
