package core

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

/*
 * ESLint 10.8.1's prefer-const, run through the installed rule under @typescript-eslint/parser over
 * the edges this port's own reading raised (#jjfa7qb), with every finding written here where ESLint
 * placed it and the file as ESLint's fix leaves it. ESLint's own test corpus is replayed with the same
 * place and fix by TestCohereAgreesWithEsLintsCoreCorpus in internal/typescript_language/registry.
 *
 * The edge rows were written for this port: an assignment that is not the whole of its
 * statement, a destructuring assignment by every pattern shape, defaults standing where an element
 * goes, rest targets, a pattern's names from every kind of declaration, "all" grouping by the
 * assignment, and the read that moves a finding from the write to the declaration.
 *
 * Six edges are left out because the rule departs from ESLint there on purpose. Five fail toward
 * silence where the declaration ESLint invites would not compile: a pattern that also writes a `var`,
 * a function or an import from the same scope, an outer `let` nested below the pattern's top level,
 * which ESLint reads only at the top, and an array rest that is a property, `[a, ...o.p] = xs`, which
 * ESLint's member test does not descend into. The sixth is an uninitialized `let` written in a namespace, which
 * ESLint leaves since a namespace body is not a block it knows, and which converts there as it does in
 * any block; ESLint reports the initialized one. Their own tests say what the rule does instead.
 *
 * Each finding is its text and byte offset. The fixed column is the whole file after ESLint's fixes,
 * or empty where ESLint offers none.
 */
func TestPreferConstAgreesWithEsLint(test *testing.T) {
	test.Parallel()

	decode := rule.DecodeOptionsInto[PreferConstOptions]()
	cases := []struct {
		origin  string
		options string
		code    string
		want    []string
		fixed   string
	}{
		{"edge", "", "let x; foo() || (x = 0);", []string{}, ""},
		{"edge", "", "let x; foo() && (x = 0); bar(x);", []string{}, ""},
		{"edge", "", "let x; y = x = 0;", []string{}, ""},
		{"edge", "", "let x, y; x = y = 0;", []string{"x@10"}, ""},
		{"edge", "", "let x; foo(), x = 0;", []string{}, ""},
		{"edge", "", "let x; label: x = 0;", []string{}, ""},
		{"edge", "", "let x; (x = 0);", []string{"x@8"}, ""},
		{"edge", "", "let x; ((x)) = 0;", []string{"x@9"}, ""},
		{"edge", "", "let x; foo(x = 0);", []string{}, ""},
		{"edge", "", "let a: number; a = 1;", []string{"a@15"}, ""},
		{"edge", "", "let a; [a = 0] = xs;", []string{"a@8"}, ""},
		{"edge", "", "let a; ({k: a = 0} = o);", []string{"a@12"}, ""},
		{"edge", "", "let a; ({a = 1} = o);", []string{"a@9"}, ""},
		{"edge", "", "let a; [a] = [1]; foo(a);", []string{"a@8"}, ""},
		{"edge", "", "let a; foo([a = 0]);", []string{}, ""},
		{"edge", "", "let a; [a = 0];", []string{}, ""},
		{"edge", "", "let a; for ({a} of xs) {}", []string{}, ""},
		{"edge", "", "let a; for ([a] of xs) {}", []string{}, ""},
		{"edge", "", "let a; ({a} = obj);", []string{"a@9"}, ""},
		{"edge", "", "let a; [a] = xs;", []string{"a@8"}, ""},
		{"edge", "", "let a, b; ({a, b} = obj);", []string{"a@12", "b@15"}, ""},
		{"edge", "", "let a; let b; [a, b] = xs;", []string{"a@15", "b@18"}, ""},
		{"edge", "", "let a, b; [a, [b]] = xs;", []string{"a@11", "b@15"}, ""},
		{"edge", "", "for (const b of c) { let a; ({a} = b); }", []string{"a@30"}, ""},
		{"edge", "", "let w; [...w] = [];", []string{"w@11"}, ""},
		{"edge", "", "let w; ({...w} = {});", []string{"w@12"}, ""},
		{"edge", "", "let w; [a, ...w] = [];", []string{"w@14"}, ""},
		{"edge", "", "let w; ({a, ...w} = {});", []string{"w@15"}, ""},
		{"edge", "", "let w; ({ x: [...w] } = {});", []string{"w@17"}, ""},
		{"edge", "", "let w; [...(w)] = [];", []string{"w@12"}, ""},
		{"edge", "", "let w; ({...(w)} = {});", []string{"w@13"}, ""},
		{"edge", "", "let w; [, [...w]] = [];", []string{"w@14"}, ""},
		{"edge", "", "let w = []; [...w] = [];", []string{}, ""},
		{"edge", "", "let w = []; for ([...w] of pairs) {}", []string{}, ""},
		{"edge", "", "let o; { let a; [o, a] = foo(); }", []string{}, ""},
		{"edge", "", "let a; [a = 0, o.p] = foo();", []string{}, ""},
		{"edge", "", "let a; { [a] = xs; }", []string{}, ""},
		{"edge", "", "let a; if (c) [a] = xs;", []string{}, ""},
		{"edge", "", "let a; const b = [a] = xs;", []string{}, ""},
		{"edge", "", "let a, b; ({a, b} = obj); b = 0;", []string{"a@12"}, ""},
		{"edge", "{\"destructuring\":\"all\"}", "let a, b; ({a, b} = obj); b = 0;", []string{}, ""},
		{"edge", "{\"destructuring\":\"all\"}", "let a; let b = 1; [a, b] = xs;", []string{}, ""},
		{"edge", "", "let a; let b = 1; [a, b] = xs;", []string{"a@19"}, ""},
		{"edge", "{\"destructuring\":\"all\"}", "let a, b; ({a, b} = obj);", []string{"a@12", "b@15"}, ""},
		{"edge", "{\"destructuring\":\"all\"}", "let a, b; [a, [b]] = xs;", []string{"a@11", "b@15"}, ""},
		{"edge", "{\"destructuring\":\"all\"}", "let a; [a, u] = xs;", []string{"a@8"}, ""},
		{"edge", "", "let x; foo(x); x = 0;", []string{"x@4"}, ""},
		{"edge", "", "let x; function f() { x; } x = 0;", []string{"x@4"}, ""},
		{"edge", "", "let x; x = 0; foo(x);", []string{"x@7"}, ""},
		{"edge", "{\"ignoreReadBeforeAssign\":true}", "let x; x = 0;", []string{"x@7"}, ""},
		{"edge", "{\"ignoreReadBeforeAssign\":true}", "(function() { let x; x = 1; })();", []string{"x@21"}, ""},
		{"edge", "{\"ignoreReadBeforeAssign\":true}", "let x; foo(x); x = 0;", []string{}, ""},
		{"edge", "", "namespace N { let x = 0; foo(x); }", []string{"x@18"}, "namespace N { const x = 0; foo(x); }"},
		{"edge", "", "let x; x = 0; x;", []string{"x@7"}, ""},
		{"edge", "", "let a; ({a, ...o.p} = obj);", []string{}, ""},
		{"edge", "", "let a; [a, escape] = xs;", []string{}, ""},
		{"edge", "", "let a; ({ a } = obj as any);", []string{"a@10"}, ""},
	}

	for index, testCase := range cases {
		var options rule.Given[PreferConstOptions]
		if testCase.options != "" {
			decoded, decodeError := decode([]byte(testCase.options))
			if decodeError != nil {
				test.Fatalf(
					"case %d (%s): ESLint accepts %s and the decoder refused it: %v",
					index,
					testCase.origin,
					testCase.options,
					decodeError,
				)
			}
			options = rule.Configured(decoded)
		}
		result := rule_testing.RunTypedVerbatimGiven(test, PreferConst, "input.ts", testCase.code, options)
		source := result.SourceFile.Text()
		got := []string{}
		type pending struct {
			start, end int
			text       string
		}
		fixes := []pending{}
		for _, diagnostic := range result.Diagnostics {
			got = append(
				got,
				fmt.Sprintf("%s@%d", source[diagnostic.Range.Pos():diagnostic.Range.End()], diagnostic.Range.Pos()),
			)
			for _, fix := range diagnostic.Fixes {
				fixes = append(fixes, pending{fix.Range.Pos(), fix.Range.End(), fix.Text})
			}
		}
		want := append([]string{}, testCase.want...)
		sort.Strings(got)
		sort.Strings(want)
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			test.Errorf(
				"case %d (%s, %s): %q\n got: %q\nwant: %q",
				index,
				testCase.origin,
				testCase.options,
				testCase.code,
				got,
				want,
			)
			continue
		}

		fixed := ""
		if len(fixes) > 0 {
			sort.Slice(fixes, func(first, second int) bool { return fixes[first].start > fixes[second].start })
			fixed = source
			for _, fix := range fixes {
				fixed = fixed[:fix.start] + fix.text + fixed[fix.end:]
			}
		}
		if fixed != testCase.fixed {
			test.Errorf(
				"case %d (%s, %s): %q\nfixed to: %q\n  ESLint: %q",
				index,
				testCase.origin,
				testCase.options,
				testCase.code,
				fixed,
				testCase.fixed,
			)
		}
	}
}
