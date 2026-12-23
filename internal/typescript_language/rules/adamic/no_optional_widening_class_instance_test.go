package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// wideningClasses is a class with an optional member, one that holds what it's given, and a value whose type hides the
// text it carries as `y`.
const wideningClasses = `class Options { x = 1; y?: number; }
class Sealed extends Options { readonly seal = true; }
class Box<Held> { held: Held; constructor(held: Held) { this.held = held; } }
const hidden = { x: 1, y: 'text' };
const narrow: { x: number } = hidden;
const box: Box<{ x: number }> = new Box(narrow);
`

// runWideningBeside runs adamic/no-optional-widening over source with adamic/nominal-class set as classes says, the
// rule itself as own says, and the rules it trusts an exact const under at an error.
func runWideningBeside(
	test *testing.T,
	source string,
	classes rule_testing.GuardSetting,
	own rule_testing.GuardSetting,
) rule_testing.Result {
	test.Helper()
	return runWideningGuarded(test, map[string]string{"Case.ts": source}, rule_testing.Guards{
		NoOptionalWidening.Name: own,
		NoHiddenKeyWrite.Name:   rule_testing.GuardOnEverywhere,
		InvariantMutable.Name:   rule_testing.GuardOnEverywhere,
		NominalClass.Name:       classes,
	})
}

// TestNoOptionalWideningJudgesAClassNominalClassLeaves: `y` holds a string and reads as a number through a class as
// through any object, `(options.y ?? 0).toFixed()` throwing in Node. nominal-class reports the pair, so this rule
// leaves it there, and judges it itself where that rule is off for the file or only warns beside this rule's error
// (#pkjhz78).
func TestNoOptionalWideningJudgesAClassNominalClassLeaves(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct{ source, span, slot string }{
		"a value that is no instance": {`export const seen: Options = narrow;`, "narrow", "narrow"},
		"an instance with other type arguments": {
			`export const seen: Box<{ x: number; y?: number }> = box;`, "box", "box.held",
		},
		"one inside an object": {
			"const holder = { box };\nexport const seen: { box: Box<{ x: number; y?: number }> } = holder;",
			"holder", "holder.box.held",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := wideningClasses + row.source + "\n"
			files := map[string]string{"Case.ts": source}
			expectNoTypeErrors(test, files)
			if nominal := runAdamicIn(test, NominalClass, files, "Case.ts"); len(nominal.Diagnostics) == 0 {
				test.Error("nominal-class reports nothing here, so there is nothing to take over")
			}
			for settingName, setting := range classSettings {
				result := runWideningBeside(test, source, setting.classes, setting.own)
				if setting.takesOver {
					expectOneFinding(test, settingName, source, result, "optionalWidening", row.span, row.slot)
				} else if len(result.Diagnostics) != 0 {
					test.Errorf("%s: expected no findings, got\n%s", settingName, messagesOf(result))
				}
			}
		})
	}
}

// TestNoOptionalWideningJudgesAUnionNeitherRuleWouldReport: each rule clears the union for the member only the other
// finds wrong, so this rule looks again and reports it, whatever nominal-class is at (#cnyj0tx).
func TestNoOptionalWideningJudgesAUnionNeitherRuleWouldReport(test *testing.T) {
	test.Parallel()
	source := wideningClasses + "export const seen: Box<{ x: number; y?: number }> | " +
		"{ held: { x: number; y?: number } } = box;\n"
	files := map[string]string{"Case.ts": source}
	expectNoTypeErrors(test, files)
	rule_testing.ExpectClean(test, runAdamicIn(test, NominalClass, files, "Case.ts"))
	for name, setting := range classSettings {
		result := runWideningBeside(test, source, setting.classes, setting.own)
		expectOneFinding(test, name, source, result, "optionalWidening", "box", "box.held")
	}
}

// TestNoOptionalWideningReportsAValueClassOrItsInit: a parameter that takes a class, its init or a number, given an
// object that may hide the init's optional member, is reported whatever nominal-class is at, an error too: that rule
// clears the site for the init, and this one used to clear it for the class. Node calls `toUpperCase` on 840.
func TestNoOptionalWideningReportsAValueClassOrItsInit(test *testing.T) {
	test.Parallel()
	source := `class Money {
	readonly amount: number;
	readonly currency?: string;
	constructor(amount: number, currency?: string) {
		this.amount = amount;
		if(currency !== undefined) { this.currency = currency; }
	}
}
interface MoneyInit { amount: number; currency?: string }
function money(value: Money | MoneyInit | number): Money {
	return typeof value === 'number' ? new Money(value) : new Money(value.amount, value.currency);
}
export function price(row: { amount: number }): string { return money(row).currency?.toUpperCase() ?? 'none'; }
const row = { amount: 1, currency: 840 };
price(row);
`
	expectNoTypeErrors(test, map[string]string{"Case.ts": source})
	for name, setting := range classSettings {
		result := runWideningBeside(test, source, setting.classes, setting.own)
		expectOneFinding(test, name, source, result, "optionalWidening", "row", "row")
	}
}

// TestNoOptionalWideningSaysWhatIsWrongWithTheMemberItNames: a union whose every member is wrong is reported by its
// first, so the message gives that member's own fault and not the last one's.
func TestNoOptionalWideningSaysWhatIsWrongWithTheMemberItNames(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		types, seen, id string
		says            []string
	}{
		"a class with an optional member, then a record": {
			types: "class Failure { message = ''; code?: number; }\n", seen: "Failure | Record<string, unknown>",
			id: "exactWidening", says: []string{"'Failure'", "`code`"},
		},
		"an interface with an optional member, then a record": {
			types: "interface Failure { message: string; code?: number }\n", seen: "Failure | Record<string, unknown>",
			id: "exactWidening", says: []string{"'Failure'", "`code`"},
		},
		"a type with an index signature, then one with an optional member": {
			// The compiler lists a union's members by name, so Detail comes first.
			types: "interface Detail { [key: string]: unknown }\n" +
				"interface Failure { message: string; code?: number }\n",
			seen: "Detail | Failure", id: "exactIndexWidening", says: []string{"'Detail'"},
		},
		"two with an optional member each": {
			types: "interface Failure { message: string; code?: number }\n" +
				"interface Warning { message: string; level?: number }\n",
			seen: "Failure | Warning", id: "exactWidening", says: []string{"'Failure'", "`code`"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := row.types + "const context = { message: 'slow', user: 'ada' };\n" +
				"export const seen: " + row.seen + " = context;\n"
			expectNoTypeErrors(test, map[string]string{"Case.ts": source})
			for settingName, setting := range classSettings {
				result := runWideningBeside(test, source, setting.classes, setting.own)
				expectOneFinding(test, settingName, source, result, row.id, "context", "context")
				for _, words := range row.says {
					expectDescriptionSays(test, result, words)
				}
			}
		})
	}
}

// TestNoOptionalWideningReportsAPrivateListNothingLeaves is a known false report: `#entries` is added to and counted,
// so nobody reads an entry as another type. invariant-mutable and nominal-class report the shape too (p5 there).
func TestNoOptionalWideningReportsAPrivateListNothingLeaves(test *testing.T) {
	test.Parallel()
	source := `class Log<Entry> {
	readonly #entries: Entry[] = [];
	add(entry: Entry): void { this.#entries.push(entry); }
	get size(): number { return this.#entries.length; }
}
const log = new Log<{ id: string }>();
export const seen: Log<{ id: string; note?: string }> = log;
`
	expectNoTypeErrors(test, map[string]string{"Case.ts": source})
	for name, setting := range classSettings {
		result := runWideningBeside(test, source, setting.classes, setting.own)
		if setting.takesOver {
			expectOneFinding(test, name, source, result, "optionalWidening", "log", "log.#entries[]")
		} else if len(result.Diagnostics) != 0 {
			test.Errorf("%s: expected no findings, got\n%s", name, messagesOf(result))
		}
	}
}

// TestNoOptionalWideningLeavesAClassNominalClassAccepts: a subclass seen as its base, a literal and a fresh `new` are
// silent however nominal-class is set, so turning it off adds no finding to them.
func TestNoOptionalWideningLeavesAClassNominalClassAccepts(test *testing.T) {
	test.Parallel()
	for name, line := range map[string]string{
		"a subclass seen as its base": `const sealed = new Sealed(); export const seen: Options = sealed;`,
		"a subclass whose own field is narrower than its base's": "class Base { part: { x: number; y?: number } = " +
			"{ x: 1 }; }\nclass Sub extends Base { override part: { x: number } = { x: 1 }; }\n" +
			"const sub = new Sub(); export const seen: Base = sub;",
		"the same type arguments": `export const seen: Box<{ x: number }> = box;`,
		"a literal":               `export const seen: Options = { x: 1 };`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := wideningClasses + line + "\n"
			expectNoTypeErrors(test, map[string]string{"Case.ts": source})
			for settingName, setting := range classSettings {
				result := runWideningBeside(test, source, setting.classes, setting.own)
				if len(result.Diagnostics) != 0 {
					test.Errorf("%s: expected no findings, got\n%s", settingName, messagesOf(result))
				}
			}
		})
	}
}
