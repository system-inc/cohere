package adamic

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestSingleSpreadRefusesTheExactTag (#6bjfem3): an `@exact` tag, naming a parameter or bare on a property, is refused
// wherever a doc comment carries it, and grants nothing: the body it once let spread is reported, a call it once held
// to the contract passes unchecked, and a read of the property it once held exact is no exact value. A tag on a module
// `let`, which the contract never read, is refused too. The marker alone stays quiet, and a backticked mention and the
// `'@exact'` import alias are no tag.
func TestSingleSpreadRefusesTheExactTag(test *testing.T) {
	test.Parallel()
	runExactRows(test, map[string]exactRow{
		"a tag naming a parameter, whose body's spread reports and whose call goes unchecked": {
			`/** @exact shape */
function tagged(shape: { a: number }): object { return { ...base, ...shape }; }
tagged(wide);`, []string{"contractTag", "laterSpread"}, []string{"@exact shape ", "...shape"}},
		"a bare tag on a property, whose read is no exact value": {`interface Facts {
	/** @exact */
	readonly shape: { readonly a: number };
}
declare const facts: Facts;
const made = { ...base, ...facts.shape };`, []string{"contractTag", "laterSpread"},
			[]string{"@exact ", "...facts.shape"}},
		"a tag naming no parameter": {`/** @exact nothing */
function named(shape: { a: number }): object { return shape; }`, []string{"contractTag"},
			[]string{"@exact nothing "}},
		"a tag on a module let": {`/** @exact the one shape every reader takes */
let current = { a: 1 };
export function read(): { a: number } { return current; }`, []string{"contractTag"},
			[]string{"@exact the one shape every reader takes "}},
		"the marker alone": {source: `// The shape carries exactly its keys.
function marked(shape: ExactType<{ a: number }>): object { return { ...base, ...shape }; }
marked({ a: 1 });`},
		"a backticked mention and the alias": {source: "/** Says what the `@exact` tag said. */\n" +
			"export const alias = '@exact';\n"},
	})
}

// TestSingleSpreadContractTagNamesItsMarker: the refusal names the tag and the marker that replaced it, and says where
// the reason goes.
func TestSingleSpreadContractTagNamesItsMarker(test *testing.T) {
	test.Parallel()
	const source = "/** @exact shape */\nexport function named(shape: { a: number }): object { return shape; }\n"
	result := runGuarded(test, map[string]string{"Case.ts": source}, heldGuardsOn)
	rule_testing.ExpectFindings(test, result, "contractTag")
	description := result.Diagnostics[0].Message.Description
	for _, want := range []string{
		"`@exact` tag is no longer read",
		"`ExactType<Shape>` on the parameter's or the property's annotation",
		"keep the tag's reason as an ordinary comment beside the declaration",
	} {
		if !strings.Contains(description, want) {
			test.Errorf("the refusal reads %q, want it to hold %q", description, want)
		}
	}
}

// TestNoHiddenKeyWriteLeavesTheExactTagToSingleSpread: no-hidden-key-write reads the tag nowhere and reports none, so
// a project running both gets one finding for one tag, and a project running it alone fails closed: no rule trusts what
// the tag claims, so there is nothing for it to guard (#6bjfem3).
func TestNoHiddenKeyWriteLeavesTheExactTagToSingleSpread(test *testing.T) {
	test.Parallel()
	const source = "interface Facts {\n\t/** @exact */\n\treadonly shape: { readonly a: number };\n}\n" +
		"declare const facts: Facts;\ndeclare const wide: { readonly a: number };\nReflect.set(facts, 'shape', wide);\n"
	rule_testing.ExpectClean(test, runAdamic(test, NoHiddenKeyWrite, source))
}
