package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// exactTarget declares the marker's home, Facts, whose shape is marked ExactType, a value of it, a holder whose own
// keys are unmarked beside it, and a shape to write.
const exactTarget = `export type ExactType<T> = T;
type NameShape = { readonly name: string };
export interface Facts {
	readonly shape: ExactType<NameShape>;
	readonly exact: boolean;
}
declare const facts: Facts;
declare const labeled: Facts & { label: string };
declare const wide: NameShape;
`

// TestNoHiddenKeyWriteReportsAMarkedKeyWrittenByEachCall: each of lib's five key-writing calls writing the marked key
// onto a target typed by the interface, through a generic constraint too, and a key the rule can't read onto one, is
// reported: each passes `readonly`, and the key is declared, so no hidden key is what they write.
func TestNoHiddenKeyWriteReportsAMarkedKeyWrittenByEachCall(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		id     string
		span   string
	}{
		"Object.assign": {
			source: "Object.assign(facts, { shape: wide });",
			id:     "exactKeyWrite", span: "Object.assign(facts, { shape: wide })",
		},
		"Object.assign of a source of the interface": {
			source: "declare const other: Facts;\nObject.assign(facts, other);",
			id:     "exactKeyWrite", span: "Object.assign(facts, other)",
		},
		"Object.defineProperty": {
			source: "Object.defineProperty(facts, 'shape', { value: wide });",
			id:     "exactKeyWrite", span: "Object.defineProperty(facts, 'shape', { value: wide })",
		},
		"Object.defineProperties": {
			source: "Object.defineProperties(facts, { shape: { value: wide } });",
			id:     "exactKeyWrite", span: "Object.defineProperties(facts, { shape: { value: wide } })",
		},
		"Reflect.set": {
			source: "Reflect.set(facts, 'shape', wide);",
			id:     "exactKeyWrite", span: "Reflect.set(facts, 'shape', wide)",
		},
		"Reflect.defineProperty": {
			source: "Reflect.defineProperty(facts, 'shape', { value: wide });",
			id:     "exactKeyWrite", span: "Reflect.defineProperty(facts, 'shape', { value: wide })",
		},
		"onto an intersection holding it": {
			source: "Reflect.set(labeled, 'shape', wide);",
			id:     "exactKeyWrite", span: "Reflect.set(labeled, 'shape', wide)",
		},
		"onto a value of a type parameter constrained to it": {
			source: "export function write<Written extends Facts>(value: Written): void {\n" +
				"    Reflect.set(value, 'shape', wide);\n}",
			id: "exactKeyWrite", span: "Reflect.set(value, 'shape', wide)",
		},
		"a key the rule can't read": {
			source: "export function write(key: string): void {\n    Reflect.set(facts, key, wide);\n}",
			id:     "unknownKeyOntoExact", span: "Reflect.set(facts, key, wide)",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := exactTarget + fixture.source
			result := runAdamic(test, NoHiddenKeyWrite, source)
			rule_testing.ExpectFindings(test, result, fixture.id)
			expectSpans(test, source, result, fixture.span)
		})
	}
}

// resultTarget declares the marker's home, a class whose method and getter declare their results exact behind a
// `#private` field, an instance of it, a subclass, and a value nothing checked to write in their place.
const resultTarget = `export type ExactType<T> = T;
declare const hidden: unique symbol;
const loose = { [hidden]: 1, a: 1 };
class Maker {
	#seal = 0;
	other = 0;
	make(): ExactType<{ a: number }> { return { a: 1 }; }
	get shape(): ExactType<{ a: number }> { return { a: 2 }; }
}
class Child extends Maker {}
const maker = new Maker();
declare const child: Child;
`

// TestNoHiddenKeyWriteReportsAnExactResultReplaced (#3b0v08n, Adamic's ruling on form 2's receiver): a call of a
// method declaring its result exact through a class-typed receiver is trusted to run the body the contract holds, so
// every write of its name through a type holding it is reported: an assignment on an instance, on a subclass's, or
// on the prototype, a compound one, a destructuring target, each of lib's five calls, and a key the rule can't name.
func TestNoHiddenKeyWriteReportsAnExactResultReplaced(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		id     string
		span   string
	}{
		"an instance's method assigned": {source: "maker.make = () => loose;",
			id: "exactResultWrite", span: "maker.make"},
		"the prototype's method assigned": {source: "Maker.prototype.make = () => loose;",
			id: "exactResultWrite", span: "Maker.prototype.make"},
		"a subclass instance's method assigned": {source: "child.make = () => loose;",
			id: "exactResultWrite", span: "child.make"},
		"by element access": {source: "maker['make'] = () => loose;",
			id: "exactResultWrite", span: "maker['make']"},
		"through a cast": {source: "(maker.make as unknown) = () => loose;",
			id: "exactResultWrite", span: "maker.make"},
		"by element access, through a cast": {source: "(maker['make'] as unknown) = () => loose;",
			id: "exactResultWrite", span: "maker['make']"},
		"a compound assignment": {source: "maker.make ||= () => loose;",
			id: "exactResultWrite", span: "maker.make"},
		"a destructuring target": {source: "[maker.make] = [() => loose];",
			id: "exactResultWrite", span: "maker.make"},
		"Object.assign": {source: "Object.assign(maker, { make: () => loose });",
			id: "exactResultWrite", span: "Object.assign(maker, { make: () => loose })"},
		"Object.defineProperty of the getter": {
			source: "Object.defineProperty(Maker.prototype, 'shape', { get: () => loose });",
			id:     "exactResultWrite", span: "Object.defineProperty(Maker.prototype, 'shape', { get: () => loose })"},
		"Object.defineProperties": {source: "Object.defineProperties(maker, { make: { value: () => loose } });",
			id: "exactResultWrite", span: "Object.defineProperties(maker, { make: { value: () => loose } })"},
		"Reflect.set": {source: "Reflect.set(maker, 'make', () => loose);",
			id: "exactResultWrite", span: "Reflect.set(maker, 'make', () => loose)"},
		"Reflect.defineProperty": {source: "Reflect.defineProperty(maker, 'make', { value: () => loose });",
			id: "exactResultWrite", span: "Reflect.defineProperty(maker, 'make', { value: () => loose })"},
		"a key the rule can't read, assigned": {
			source: "export function write(key: any): void {\n    maker[key] = 0;\n}",
			id:     "unknownKeyOntoExactResult", span: "maker[key]"},
		"a key the rule can't read, by a call": {
			source: "export function write(key: string): void {\n    Reflect.set(maker, key, () => loose);\n}",
			id:     "unknownKeyOntoExactResult", span: "Reflect.set(maker, key, () => loose)"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := resultTarget + fixture.source
			result := runAdamic(test, NoHiddenKeyWrite, source)
			rule_testing.ExpectFindings(test, result, fixture.id)
			expectSpans(test, source, result, fixture.span)
		})
	}
}

// TestNoHiddenKeyWritePassesAnExactResultLeftInPlace: a write of another member of the class, a read of the method,
// and a write of the same name onto a value whose type declares no exact result replace nothing the contract trusts.
func TestNoHiddenKeyWritePassesAnExactResultLeftInPlace(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"another member":  "maker.other = 1;\nReflect.set(maker, 'other', 2);",
		"a read":          "const made = maker.make();\nconst read = maker.shape;",
		"an unmarked one": "const plain = { make: () => 1 };\nplain.make = () => 2;",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, NoHiddenKeyWrite, resultTarget+source))
		})
	}
}

// TestNoHiddenKeyWritePassesAnUnmarkedKeyOntoAMarkedType: a key the type declares and doesn't mark, onto a value of
// the interface, writes no value the contract checked, and a fresh target is nobody's yet. A property a bare `@exact`
// tags is no exact one, since no rule reads the tag, so a write of it replaces nothing the contract checked, and this
// rule leaves the tag itself to adamic/single-spread, so one tag is one finding (#6bjfem3).
func TestNoHiddenKeyWritePassesAnUnmarkedKeyOntoAMarkedType(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"an unmarked key":  "Reflect.set(labeled, 'label', 'x');",
		"a fresh target":   "const made = Object.assign({}, facts, { shape: wide });",
		"an unmarked type": "declare const loose: { shape: NameShape };\nReflect.set(loose, 'shape', wide);",
		"a tagged property": "interface Tagged {\n\t/** @exact */\n\treadonly shape: NameShape;\n}\n" +
			"declare const tagged: Tagged;\nReflect.set(tagged, 'shape', wide);",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, NoHiddenKeyWrite, exactTarget+source))
		})
	}
}

// recordTarget declares the marker's home, Holder, whose readonly byKey is a marked readonly record, a value of it,
// one of a look-alike whose record is unmarked, and a record to write.
const recordTarget = `export type ExactType<T> = T;
export interface Holder {
	readonly byKey: Readonly<Record<string, ExactType<{ a: number }>>>;
}
declare const holder: Holder;
declare const plain: { readonly byKey: Readonly<Record<string, { a: number }>> };
declare const records: Readonly<Record<string, { a: number }>>;
`

// TestNoHiddenKeyWriteGuardsAMarkedRecordProperty (#3b0v08n, form 3, 2b): a property declaring a marked readonly
// record holds a record whose every value adamic/single-spread checked, so lib's writes of its name onto a holder
// replace it with one nothing checked, and are reported as a marked key's are. The same write onto a holder whose
// record is unmarked replaces nothing the contract trusts.
func TestNoHiddenKeyWriteGuardsAMarkedRecordProperty(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		id     string
		span   string
	}{
		"Object.assign": {source: "Object.assign(holder, { byKey: records });",
			id: "exactKeyWrite", span: "Object.assign(holder, { byKey: records })"},
		"Reflect.set": {source: "Reflect.set(holder, 'byKey', records);",
			id: "exactKeyWrite", span: "Reflect.set(holder, 'byKey', records)"},
		"an unmarked holder": {source: "Reflect.set(plain, 'byKey', records);"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := recordTarget + fixture.source
			result := runAdamic(test, NoHiddenKeyWrite, source)
			if fixture.id == "" {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, fixture.id)
			expectSpans(test, source, result, fixture.span)
		})
	}
}
