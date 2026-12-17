package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestNoInstanceofRedefinitionGuardsRegExpTest: no-unchecked-cast's pattern proof trusts lib's RegExp `test` to say
// whether a string matches (#1yyh50g), so a program that writes over it is reported, in each form a write to
// `Array.isArray` is, onto `RegExp.prototype` or onto a pattern. Each program compiles.
func TestNoInstanceofRedefinitionGuardsRegExpTest(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		want   []instanceofGuardFinding
	}{
		"an assignment to RegExp.prototype.test": {
			source: "declare const accept: RegExp['test'];\nRegExp.prototype.test = accept;",
			want:   []instanceofGuardFinding{{"builtinPredicateAssigned", "RegExp.prototype.test"}},
		},
		"an assignment by a string key": {
			source: "declare const accept: RegExp['test'];\nRegExp.prototype['test'] = accept;",
			want:   []instanceofGuardFinding{{"builtinPredicateAssigned", "RegExp.prototype['test']"}},
		},
		"an assignment onto a pattern": {
			source: "declare const accept: RegExp['test'];\nconst pattern = /^\\d{4}$/;\npattern.test = accept;",
			want:   []instanceofGuardFinding{{"builtinPredicateAssigned", "pattern.test"}},
		},
		"Object.defineProperty onto RegExp.prototype": {
			source: "declare const value: RegExp['test'];\nObject.defineProperty(RegExp.prototype, 'test', { value });",
			want:   []instanceofGuardFinding{{"builtinPredicateAssigned", "'test'"}},
		},
		"Reflect.defineProperty by a template key": {
			source: "declare const accept: RegExp['test'];\n" +
				"Reflect.defineProperty(RegExp.prototype, `test`, { value: accept });",
			want: []instanceofGuardFinding{{"builtinPredicateAssigned", "`test`"}},
		},
		"Reflect.set onto RegExp.prototype": {
			source: "declare const accept: RegExp['test'];\nReflect.set(RegExp.prototype, 'test', accept);",
			want:   []instanceofGuardFinding{{"builtinPredicateAssigned", "'test'"}},
		},
		"Object.assign onto RegExp.prototype": {
			source: "declare const accept: RegExp['test'];\nObject.assign(RegExp.prototype, { test: accept });",
			want:   []instanceofGuardFinding{{"builtinPredicateAssigned", "test"}},
		},
		"Object.defineProperties onto RegExp.prototype": {
			source: "declare const accept: RegExp['test'];\n" +
				"Object.defineProperties(RegExp.prototype, { test: { value: accept } });",
			want: []instanceofGuardFinding{{"builtinPredicateAssigned", "test"}},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if sourceErrors := runAdamic[rule.NoOptions](test, predicateCompileProbe, fixture.source).
				MessageIds(); len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			result := runAdamic(test, NoInstanceofRedefinition, fixture.source)
			var ids []string
			var wantSpans []string
			for _, finding := range fixture.want {
				ids = append(ids, finding.id)
				wantSpans = append(wantSpans, finding.span)
			}
			rule_testing.ExpectFindings(test, result, ids...)
			expectSpans(test, fixture.source, result, wantSpans...)
		})
	}
}

// TestNoInstanceofRedefinitionLeavesRegExpTestReadsAlone: reading `RegExp.prototype.test`, calling a pattern's
// `test` or passing it on is silent, and so is a write to a program's own `test`.
func TestNoInstanceofRedefinitionLeavesRegExpTestReadsAlone(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"reading RegExp.prototype.test": "export const test = RegExp.prototype.test;\n" +
			"export const matched = RegExp.prototype.test.call(/^\\d{4}$/, '2026');",
		"calling and passing a pattern's test": "const pattern = /^\\d{4}$/;\n" +
			"export const matched = pattern.test('2026');\n" +
			"export const years = ['2026', 'later'].filter((value) => pattern.test(value));",
		"a program's own test written": "const checks = { test: (value: string): boolean => value !== '' };\n" +
			"checks.test = (value: string): boolean => value === '';",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if sourceErrors := runAdamic[rule.NoOptions](test, predicateCompileProbe, source).
				MessageIds(); len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			rule_testing.ExpectClean(test, runAdamic(test, NoInstanceofRedefinition, source))
		})
	}
}
