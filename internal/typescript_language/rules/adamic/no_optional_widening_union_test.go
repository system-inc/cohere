package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestNoOptionalWideningSaysWhatIsWrongWithTheMemberItNames: a union whose every member is wrong is reported by its
// first, so the message gives that member's own fault and not the last one's. The compiler lists the members by name.
func TestNoOptionalWideningSaysWhatIsWrongWithTheMemberItNames(test *testing.T) {
	test.Parallel()
	const failure = "interface Failure { message: string; code?: number }\n"
	for name, row := range map[string]struct {
		types, value, seen, id string
		says                   []string
	}{
		"an optional member, then a record": {
			types: failure, value: "{ message: 'slow', user: 'ada' }", seen: "Failure | Record<string, unknown>",
			id: "exactWidening", says: []string{"'Failure'", "`code`"},
		},
		"an index signature, then an optional member": {
			types: failure + "interface Detail { [key: string]: unknown }\n",
			value: "{ message: 'slow', user: 'ada' }", seen: "Detail | Failure",
			id: "exactIndexWidening", says: []string{"'Detail'"},
		},
		"two with an optional member each": {
			types: failure + "interface Warning { message: string; level?: number }\n",
			value: "{ message: 'slow', user: 'ada' }", seen: "Failure | Warning",
			id: "exactWidening", says: []string{"'Failure'", "`code`"},
		},
		"two with an optional member each, from a value that may hide keys": {
			types: failure + "interface Warning { message: string; level?: number }\n" +
				"declare const given: { message: string };\n",
			value: "given", seen: "Failure | Warning",
			id: "optionalWidening", says: []string{"'Failure'", "`code`"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := row.types + "const context = " + row.value + ";\nexport const seen: " + row.seen + " = context;\n"
			expectNoTypeErrors(test, map[string]string{"Case.ts": source})
			result := runAdamic(test, NoOptionalWidening, source)
			rule_testing.ExpectFindings(test, result, row.id)
			expectSpans(test, source, result, "context")
			for _, words := range row.says {
				expectDescriptionSays(test, result, words)
			}
		})
	}
}
