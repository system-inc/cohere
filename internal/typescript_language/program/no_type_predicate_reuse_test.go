package program_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// TestAnImportedCalleesBodyEditReachesItsForwardersVerdict: adamic/no-type-predicate proves an inferred claim that
// forwards to an imported function on that function's body, so an edit inside the body alone, one that leaves every
// shape where it was, has to reach the forwarder's verdict. lib.ts's isText proves `value is string` until its body
// also passes null; consumer.ts's arrow forwards to it. The warm run, keyed on the run before, must report exactly
// what a cold run reports: the forwarder's finding appears. A rule claiming Shapes would replay consumer.ts's silence.
func TestAnImportedCalleesBodyEditReachesItsForwardersVerdict(test *testing.T) {
	test.Parallel()
	var subject *rule.Entry
	for _, registered := range registry.All() {
		if registered.Name == "adamic/no-type-predicate" {
			found := registered
			subject = &found
		}
	}
	if subject == nil {
		test.Fatal("adamic/no-type-predicate is not registered, so this proves nothing")
	}
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"lib.ts": "export function isText(value: unknown): value is string {\n" +
			"  return typeof value === \"string\";\n" +
			"}\n",
		"consumer.ts": "import { isText } from \"./lib\";\n" +
			"export const keep = (values: readonly unknown[]) => values.filter((value) => isText(value));\n",
	})
	counter := &countingRule{ran: map[string]int{}}
	rules := append(findingsReuseRules(test), counter.wrap(*subject))

	before, recorded, shapes := shapeWalk(test, root, rules, nil, nil)
	for _, key := range diagnosticKeys(before.Diagnostics) {
		test.Fatalf("the proven forwarder reported before the edit, so its finding after proves nothing: %s", key)
	}

	if writeError := os.WriteFile(
		filepath.Join(root, "lib.ts"),
		[]byte("export function isText(value: unknown): value is string {\n"+
			"  return typeof value === \"string\" || value === null;\n"+
			"}\n"),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	counter.ran = map[string]int{}
	after, _, _ := shapeWalk(test, root, rules, recorded, shapes)
	ran := counter.snapshot()
	truth := plainWalk(test, root, rules)

	forwarder := false
	for _, diagnostic := range truth.Diagnostics {
		if filepath.Base(diagnostic.SourceFile.FileName().AsString()) == "consumer.ts" &&
			diagnostic.Message.Id == "unprovenInferredPredicate" {
			forwarder = true
		}
	}
	if !forwarder {
		test.Fatalf("a cold run after the edit doesn't report the forwarder, so the fixture proves nothing: %v",
			diagnosticKeys(truth.Diagnostics))
	}
	if !reflect.DeepEqual(diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
		test.Errorf("a warm run after an edit inside an imported callee's body differs from a cold run:\n"+
			" warm %v\n cold %v", diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics))
	}
	if ran["consumer.ts"] == 0 {
		test.Error("the rule replayed on the forwarder's file after its callee's body changed")
	}
}
