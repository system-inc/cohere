package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// writtenAfterCase is values whose members a class's prototype holds: one accessor, two, a method, and an accessor
// named `__proto__`, each seen through an interface declaring the members as its own.
const writtenAfterCase = `export interface Source {
	weight: number;
}
export class Sized {
	get weight(): number {
		return 7;
	}
}
export const built: Source = new Sized();
export interface Pair {
	weight: number;
	height: number;
}
export class Measured {
	get weight(): number {
		return 7;
	}
	get height(): number {
		return 9;
	}
}
export const pair: Pair = new Measured();
export interface Steps {
	next(): number;
}
export class Stepper {
	next(): number {
		return 1;
	}
}
export const steps: Steps = new Stepper();
export interface Rooted {
	__proto__: string;
}
export class Root {
	get __proto__(): string {
		return 'root';
	}
}
export const rooted: Rooted = new Root();
`

// TestAMemberWrittenAfterASpreadIsTheCopysOwn: Adamic's ruling of 2026-12-22 on #bhn8acw. A member the same literal
// names after the spread is the copy's own, whatever the source held, so it isn't judged, whether an accessor or a
// method would have been lost.
func TestAMemberWrittenAfterASpreadIsTheCopysOwn(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"Adamic's probe, a property":   "export const copy = { ...built, weight: built.weight + 1 };\n",
		"a property named by a string": "export const copy = { ...built, 'weight': 3 };\n",
		"a shorthand":                  "const weight = 3;\nexport const copy = { ...built, weight };\n",
		"a method":                     "export const copy = { ...built, weight() {\n\treturn 3;\n} };\n",
		"an accessor":                  "export const copy = { ...built, get weight() {\n\treturn 3;\n} };\n",
		"a computed key of one literal type": "const key = 'weight';\n" +
			"export const copy = { ...built, [key]: 3 };\n",
		"every member of two":                      "export const copy = { ...pair, weight: 1, height: 2 };\n",
		"a property for a callable member":         "export const copy = { ...steps, next: () => 2 };\n",
		"a method for a callable member":           "export const copy = { ...steps, next() {\n\treturn 2;\n} };\n",
		"a computed `__proto__`, a key of its own": "export const copy = { ...rooted, ['__proto__']: 'own' };\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, NoPrototypeMemberCopy, writtenAfterCase+source))
		})
	}
}

// TestAMemberNotWrittenAfterASpreadIsStillLost: only a key the checker pins to one name clears a member, only after the
// spread, and only that member. A name before the spread, a later spread, a wide key and `__proto__: value`, which
// writes no own key, clear nothing, and the finding names the first member that is really lost.
func TestAMemberNotWrittenAfterASpreadIsStillLost(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		span   string
		id     string
		says   string
	}{
		"a name before the spread": {
			source: "export const copy = { weight: 1, ...built };\n",
			span:   "...built", id: "prototypeAccessor", says: "'weight'",
		},
		"one member rewritten and another lost": {
			source: "export const copy = { ...pair, weight: 1 };\n",
			span:   "...pair", id: "prototypeAccessor", says: "'height'",
		},
		"another name written after a callable member's spread": {
			source: "export const copy = { ...steps, label: 'steps' };\n",
			span:   "...steps", id: "prototypeMethod", says: "'next'",
		},
		"a later spread": {
			source: "const plain = { weight: 1 };\nexport const copy = { ...built, ...plain };\n",
			span:   "...built", id: "prototypeAccessor", says: "'weight'",
		},
		"a key typed string": {
			source: "declare const key: string;\nexport const copy = { ...built, [key]: 3 };\n",
			span:   "...built", id: "prototypeAccessor", says: "'weight'",
		},
		"a key of two literal types": {
			source: "declare const key: 'weight' | 'height';\nexport const copy = { ...built, [key]: 3 };\n",
			span:   "...built", id: "prototypeAccessor", says: "'weight'",
		},
		"`__proto__: value`, which sets a prototype": {
			source: "export const copy = { ...rooted, __proto__: null };\n",
			span:   "...rooted", id: "prototypeAccessor", says: "'__proto__'",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := writtenAfterCase + fixture.source
			result := runAdamic(test, NoPrototypeMemberCopy, source)
			rule_testing.ExpectFindings(test, result, fixture.id)
			expectSpans(test, source, result, fixture.span)
			expectDescriptionSays(test, result, fixture.says)
		})
	}
	// The Duration whose days are written after its spread still loses its years.
	result := runAdamic(test, NoPrototypeMemberCopy, durationCase+
		"export function zonedDifference(days: number): SplitDurationInterface {\n"+
		"\treturn { calendar: until(days), time: 0n };\n}\n"+roundedCase)
	rule_testing.ExpectFindings(test, result, "prototypeAccessor")
	expectDescriptionSays(test, result, "'years'")
}

// TestAJsxAttributeWrittenAfterASpreadIsThePropertiesOwn: an attribute of a plain name after a JSX spread is the prop
// the component gets, so that member isn't judged. An attribute before the spread, a later spread, `__proto__`, React's
// `key`, which it never hands on, and children written between the tags clear nothing, and every other member is still
// judged. In an object literal `key` is a name like any other.
func TestAJsxAttributeWrittenAfterASpreadIsThePropertiesOwn(test *testing.T) {
	test.Parallel()
	keyed := "export interface Keyed {\n\tkey: string;\n}\n" +
		"export class Lock {\n\tget key(): string {\n\t\treturn 'held';\n\t}\n}\n" +
		"export const keyed: Keyed = new Lock();\n"
	parented := "export interface Parented {\n\tchildren: string;\n}\n" +
		"export class Parent {\n\tget children(): string {\n\t\treturn 'held';\n\t}\n}\n" +
		"export const parented: Parented = new Parent();\n"
	for name, fixture := range map[string]struct {
		source string
		span   string
		id     string
		says   string
	}{
		"an attribute after, for an accessor": {
			source: "export const page = <div {...built} weight={3} />;\n",
		},
		"a bare attribute after": {
			source: "export const page = <div {...built} weight />;\n",
		},
		"`key` written after in an object literal": {
			source: keyed + "export const copy = { ...keyed, key: 'own' };\n",
		},
		"React's `key` after": {
			source: keyed + "export const page = <div {...keyed} key=\"own\" />;\n",
			span:   "{...keyed}", id: "prototypeAccessor", says: "'key'",
		},
		"an attribute after, for a callable member": {
			source: "export const page = <div {...steps} next={() => 2} />;\n",
		},
		"an attribute before": {
			source: "export const page = <div weight={1} {...built} />;\n",
			span:   "{...built}", id: "prototypeAccessor", says: "'weight'",
		},
		"one member given and another lost": {
			source: "export const page = <div {...pair} weight={1} />;\n",
			span:   "{...pair}", id: "prototypeAccessor", says: "'height'",
		},
		"a later spread": {
			source: "const plain = { weight: 1 };\nexport const page = <div {...built} {...plain} />;\n",
			span:   "{...built}", id: "prototypeAccessor", says: "'weight'",
		},
		"an attribute named `__proto__`": {
			source: "export const page = <div {...rooted} __proto__=\"root\" />;\n",
			span:   "{...rooted}", id: "prototypeAccessor", says: "'__proto__'",
		},
		"children between the tags": {
			source: parented + "export const page = <div {...parented}>written</div>;\n",
			span:   "{...parented}", id: "prototypeAccessor", says: "'children'",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := writtenAfterCase + fixture.source
			result := runAdamicJsx(test, source)
			if fixture.span == "" {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, fixture.id)
			expectSpans(test, source, result, fixture.span)
			expectDescriptionSays(test, result, fixture.says)
		})
	}
}
