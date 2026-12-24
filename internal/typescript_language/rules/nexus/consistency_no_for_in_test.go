package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const consistencyNoForInFile = "/repository/source/ConsistencyNoForIn.ts"

// Two loops upstream `guard-for-in` accepts as guarded come first, since a guarded `for...in` is still the
// shape being retired. The second shows why: its guard is `if(title === 'index') continue;`, which upstream
// counts as one while the loop still visits inherited keys. The other forms the statement takes follow.
func TestConsistencyNoForInReportsEveryForIn(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		lines []string
	}{
		{"a loop guarded with Object.hasOwn", []string{
			"for(const title in copies) {",
			"    if(Object.hasOwn(copies, title)) total += copies[title];",
			"}",
		}},
		{"a continue that upstream reads as a guard", []string{
			"for(const title in copies) {",
			"    if(title === 'index') continue;",
			"    total += copies[title];",
			"}",
		}},
		{"var and let declarations, and a bare identifier", []string{
			"for(var a in object) use(a);",
			"for(let b in object) use(b);",
			"let c;",
			"for(c in object) use(c);",
		}},
		{"nested inside a for...of", []string{
			"for(const item of items) {",
			"    for(const key in item) use(key);",
			"}",
		}},
		{"an empty body is still the statement", []string{
			"for(const key in object);",
		}},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			sourceText := strings.Join(testCase.lines, "\n") + "\n"
			result := rule_testing.Run(test, ConsistencyNoForIn, consistencyNoForInFile, sourceText)

			want := strings.Count(sourceText, " in ") - strings.Count(sourceText, "' in ")
			wantIds := make([]string, 0, want)
			for range want {
				wantIds = append(wantIds, consistencyNoForInId)
			}
			rule_testing.ExpectFindings(test, result, wantIds...)

			// The finding starts at the `for` keyword, so the line a reader is sent to is the loop
			// header rather than the comment or blank line above it.
			for _, diagnostic := range result.Diagnostics {
				if !strings.HasPrefix(sourceText[diagnostic.Range.Pos():], "for(") {
					test.Fatalf(
						"finding starts at %q, not at the for keyword",
						sourceText[diagnostic.Range.Pos():][:10],
					)
				}
			}
		})
	}
}

// The shapes the replacement is written in, and the constructs that share syntax with `for...in`
// without being it.
func TestConsistencyNoForInStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		lines []string
	}{
		{"Object.keys with for...of", []string{
			"for(const key of Object.keys(object)) use(key);",
		}},
		{"for await...of", []string{
			"async function run() {",
			"    for await(const chunk of stream) use(chunk);",
			"}",
		}},
		// A membership test, not a loop. Written inside a `for` header too, where the parser has to
		// tell the operator from the statement.
		{"the in operator", []string{
			"if('name' in object) use(object.name);",
			"const hasName = 'name' in object;",
			"for(let index = 0; ('length' in object) && index < 3; index++) use(index);",
		}},
		{"a classic for loop", []string{
			"for(let index = 0; index < items.length; index++) use(items[index]);",
		}},
		{"for...in inside a string and a comment", []string{
			"// for(const key in object) is what this file used to do",
			"const text = 'for(const key in object) {}';",
		}},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(
				test,
				ConsistencyNoForIn,
				consistencyNoForInFile,
				strings.Join(testCase.lines, "\n")+"\n",
			)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// The rewrite is not meaning-preserving in general (a prototype with enumerable properties, a body
// that mutates what it walks), so the finding carries no fix.
func TestConsistencyNoForInProposesNoFix(test *testing.T) {
	test.Parallel()

	result := rule_testing.Run(test, ConsistencyNoForIn, consistencyNoForInFile, "for(const key in object) use(key);\n")
	rule_testing.ExpectFindings(test, result, consistencyNoForInId)
	if len(result.Diagnostics[0].Fixes) != 0 || len(result.Diagnostics[0].Suggestions) != 0 {
		test.Fatalf("expected no fix and no suggestion, got %d and %d",
			len(result.Diagnostics[0].Fixes), len(result.Diagnostics[0].Suggestions))
	}
}
