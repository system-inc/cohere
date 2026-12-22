package program_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/nexus"
)

// nexus/consistency-require-pascal-case-string-literal leaves a literal alone when a contract declares its property
// too, and a const's name can make it one: `ReplyExternalSchema` holds an outside system's spellings, `reply` holds
// ours (rule.IsDeclaredByAContract). The const may be a local of an imported function, reached through the return type
// the checker infers, so renaming it turns the importer's verdict by an edit inside a body, with no declaration output
// changed.

// literalContractLibrary is lib.ts, whose make() returns a local const named name, with no return type written.
func literalContractLibrary(name string) string {
	return "export function make() {\n  const " + name + " = { status: \"ready\" as string };\n" +
		"  return " + name + ";\n}\n"
}

// Renaming the local const in lib.ts reaches consumer.ts's verdict, in a run that replays the one before it exactly
// as in a cold run: a contract's name becoming ours brings the finding, and ours becoming a contract's clears it.
func TestARenameInsideAnImportedBodyReachesALiteralsVerdict(test *testing.T) {
	test.Parallel()
	for _, tc := range []struct {
		name                          string
		before, after                 string
		findingsBefore, findingsAfter int
	}{
		{"a contract's name becomes ours", "ReplyExternalSchema", "reply", 0, 1},
		{"our name becomes a contract's", "reply", "ReplyExternalSchema", 1, 0},
	} {
		test.Run(tc.name, func(test *testing.T) {
			test.Parallel()
			root := writeProject(test, map[string]string{
				"tsconfig.json": minimalConfiguration,
				"lib.ts":        literalContractLibrary(tc.before),
				"consumer.ts": "import type { make } from \"./lib\";\n" +
					"export type RowType = ReturnType<typeof make> & { status: \"ready\" };\n",
			})
			counter := &countingRule{ran: map[string]int{}}
			rules := []rule.Entry{
				counter.wrap(rule_testing.EntryOf(test, nexus.ConsistencyRequirePascalCaseStringLiteral)),
			}
			before, recorded, shapes := shapeWalk(test, root, rules, nil, nil)
			if len(before.Diagnostics) != tc.findingsBefore {
				test.Fatalf("before the rename, want %d findings, got %v",
					tc.findingsBefore, diagnosticKeys(before.Diagnostics))
			}
			path := filepath.Join(root, "lib.ts")
			// A shape keyed on content moves on any edit, so only a real signature leaves the replay a chance to be
			// stale.
			if entry, found := shapes[path]; !found || entry.Signature == entry.Version {
				test.Fatal("lib.ts has no real signature, so a replay after the rename would prove nothing")
			}

			if writeError := os.WriteFile(
				path, []byte(literalContractLibrary(tc.after)), 0o644,
			); writeError != nil {
				test.Fatal(writeError)
			}
			counter.ran = map[string]int{}
			after, _, _ := shapeWalk(test, root, rules, recorded, shapes)
			ran := counter.snapshot()
			cold := plainWalk(test, root, rules)

			if len(cold.Diagnostics) != tc.findingsAfter {
				test.Fatalf("after the rename, want %d findings from a cold walk, got %v",
					tc.findingsAfter, diagnosticKeys(cold.Diagnostics))
			}
			if !reflect.DeepEqual(diagnosticKeys(after.Diagnostics), diagnosticKeys(cold.Diagnostics)) {
				test.Errorf("a replay after a rename inside an imported body differs from a cold walk:\n"+
					" replay %v\n cold   %v", diagnosticKeys(after.Diagnostics), diagnosticKeys(cold.Diagnostics))
			}
			if ran["consumer.ts"] == 0 {
				test.Error("the rule replayed on the importer after the const its verdict read was renamed")
			}
		})
	}
}
