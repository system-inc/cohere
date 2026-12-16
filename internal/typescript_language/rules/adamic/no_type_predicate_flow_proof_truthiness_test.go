package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestNoTypePredicateProvesExactTruthiness: a truthiness test of a parameter whose every type member is `true`,
// `false`, `undefined` or `null` is trusted for any claim (predicateExactTruthiness), since its falsy branch leaves
// exactly `false`, `undefined` or `null`. Nexus's Assert.false shape is proven, as its `!== false` spelling, which
// another rule refuses, already was. The checker's narrowing is still held to the claim, so a claim wider or narrower
// than the branch reports, and a parameter that can hold another falsy value is not trusted at all.
func TestNoTypePredicateProvesExactTruthiness(test *testing.T) {
	test.Parallel()
	proven := map[string]string{
		"Assert.false's shape, asserts false over if(condition) throw": "export function assertFalse(\n" +
			"    condition: boolean,\n" +
			"): asserts condition is false {\n" +
			"    if(condition) {\n" +
			"        throw new Error('expected false');\n" +
			"    }\n" +
			"}\n",
		"asserts true over if(!condition) throw, which stage 0 already trusts": "export function assertTrue(\n" +
			"    condition: boolean,\n" +
			"): asserts condition is true {\n" +
			"    if(!condition) {\n" +
			"        throw new Error('expected true');\n" +
			"    }\n" +
			"}\n",
		"the !== false spelling of Assert.false, proven before as after": "export function assertFalse(\n" +
			"    condition: boolean,\n" +
			"): asserts condition is false {\n" +
			"    if(condition !== false) {\n" +
			"        throw new Error('expected false');\n" +
			"    }\n" +
			"}\n",
		"an optional boolean asserted absent or false": "export function assertUnset(\n" +
			"    flag: boolean | undefined,\n" +
			"): asserts flag is false | undefined {\n" +
			"    if(flag) {\n" +
			"        throw new Error('expected unset');\n" +
			"    }\n" +
			"}\n",
		"a boolean or null asserted false or null": "export function assertOff(\n" +
			"    flag: boolean | null,\n" +
			"): asserts flag is false | null {\n" +
			"    if(flag) {\n" +
			"        throw new Error('expected off');\n" +
			"    }\n" +
			"}\n",
		"a guard claiming false, returning !condition": "export function isFalse(\n" +
			"    condition: boolean,\n" +
			"): condition is false {\n" +
			"    return !condition;\n" +
			"}\n",
		"a guard claiming true, returning condition": "export function isTrue(\n" +
			"    condition: boolean,\n" +
			"): condition is true {\n" +
			"    return condition;\n" +
			"}\n",
		"a guard claiming true behind an if": "export function isTrue(condition: boolean): condition is true {\n" +
			"    if(condition) {\n" +
			"        return true;\n" +
			"    }\n" +
			"    return false;\n" +
			"}\n",
	}
	for name, source := range proven {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if sourceErrors := runAdamic(test, predicateCompileProbe, source).MessageIds(); len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			rule_testing.ExpectClean(test, runAdamic(test, NoTypePredicate, source))
		})
	}

	refused := map[string]string{
		"a boolean or number asserted false over if(condition) throw": "export function assertFalse(\n" +
			"    condition: boolean | number,\n" +
			"): asserts condition is false {\n" +
			"    if(condition) {\n" +
			"        throw new Error('expected false');\n" +
			"    }\n" +
			"}\n",
		"a boolean or string asserted false over if(condition) throw": "export function assertFalse(\n" +
			"    condition: boolean | string,\n" +
			"): asserts condition is false {\n" +
			"    if(condition) {\n" +
			"        throw new Error('expected false');\n" +
			"    }\n" +
			"}\n",
		"a boolean or number guarded false by !condition": "export function isFalse(\n" +
			"    condition: boolean | number,\n" +
			"): condition is false {\n" +
			"    return !condition;\n" +
			"}\n",
		"a boolean or a literal zero, whose falsy side holds 0 beside false": "export function isFalse(\n" +
			"    condition: boolean | 0,\n" +
			"): condition is false {\n" +
			"    return !condition;\n" +
			"}\n",
		"an optional boolean asserted false, which leaves undefined beside it": "export function assertFalse(\n" +
			"    flag: boolean | undefined,\n" +
			"): asserts flag is false {\n" +
			"    if(flag) {\n" +
			"        throw new Error('expected false');\n" +
			"    }\n" +
			"}\n",
		"a boolean asserted false over if(!condition) throw, the wrong branch": "export function assertFalse(\n" +
			"    condition: boolean,\n" +
			"): asserts condition is false {\n" +
			"    if(!condition) {\n" +
			"        throw new Error('expected false');\n" +
			"    }\n" +
			"}\n",
		// tsc narrows an object out of a falsy branch, so the checker alone would read this as exactly false, but the
		// gate keeps an object's truthiness untrusted: the platform has a falsy object, `document.all`.
		"a boolean or an object asserted false, which only the gate refuses": "export function assertFalse(\n" +
			"    condition: boolean | Date,\n" +
			"): asserts condition is false {\n" +
			"    if(condition) {\n" +
			"        throw new Error('expected false');\n" +
			"    }\n" +
			"}\n",
		"a boolean or a symbol guarded false, which only the gate refuses": "export function isFalse(\n" +
			"    condition: boolean | symbol,\n" +
			"): condition is false {\n" +
			"    return !condition;\n" +
			"}\n",
		// The checker keeps void whole on the falsy side, so the claim matches it exactly, but a void value is
		// whatever a function returned, `0` among them, which its truthiness can't tell apart: only the type test
		// refuses it.
		"a boolean or void asserted false or void, only the gate refusing": "export function assertFalse(\n" +
			"    condition: boolean | void,\n" +
			"): asserts condition is false | void {\n" +
			"    if(condition) {\n" +
			"        throw new Error('expected false');\n" +
			"    }\n" +
			"}\n",
		"a generic boolean asserted false": "export function assertFalse<Condition extends boolean>(\n" +
			"    condition: Condition,\n" +
			"): asserts condition is Condition & false {\n" +
			"    if(condition) {\n" +
			"        throw new Error('expected false');\n" +
			"    }\n" +
			"}\n",
	}
	for name, source := range refused {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if sourceErrors := runAdamic(test, predicateCompileProbe, source).MessageIds(); len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			rule_testing.ExpectFindings(test, runAdamic(test, NoTypePredicate, source), "unprovenPredicate")
		})
	}
}
