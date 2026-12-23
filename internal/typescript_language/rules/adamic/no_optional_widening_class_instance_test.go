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
