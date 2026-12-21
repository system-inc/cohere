package program_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// TestAnAccessorClassInAnotherFileReachesACopy: adamic/no-prototype-member-copy reports a copy of a data member some
// class's accessor holds when a site carries one of its values to the copy's source type (#bhn8acw), and that site may
// sit in a file the copy never imports, so no import closure carries it. Case.ts copies a Data, quiet while Getter.ts's
// `x` accessor reaches no Data; then Site.ts carries a Getter to Data, and the warm run, keyed on the run before, must
// report the copy exactly as a cold run does. Only the rule's program fingerprint, which names every file of the
// program, can move the copy's key here.
func TestAnAccessorClassInAnotherFileReachesACopy(test *testing.T) {
	test.Parallel()
	var subject *rule.Entry
	for _, registered := range registry.All() {
		if registered.Name == "adamic/no-prototype-member-copy" {
			found := registered
			subject = &found
		}
	}
	if subject == nil || !subject.HasProgramFingerprint {
		test.Fatal("adamic/no-prototype-member-copy is not registered with a program fingerprint, so this proves " +
			"nothing")
	}
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"Case.ts": "export interface Data {\n  x: number;\n}\n" +
			"export function copied(data: Data): Data {\n  return { ...data };\n}\n",
		"Getter.ts": "export class Getter {\n  get x(): number {\n    return 7;\n  }\n}\n",
		"Reader.ts": "export const label: string = \"reader\";\n",
	})
	rules := append(findingsReuseRules(test), *subject)

	before, recorded := walkAndRecord(test, root, rules, nil)
	for _, diagnostic := range before.Diagnostics {
		if diagnostic.RuleName == subject.Name {
			test.Fatalf("the copy was reported before the carrying site came, so its report after proves nothing: %v",
				diagnosticKeys(before.Diagnostics))
		}
	}
	recordedCopy := false
	for _, entry := range recorded.Entries {
		if filepath.Base(entry.Path) == "Case.ts" {
			for _, name := range entry.DerivedRules {
				recordedCopy = recordedCopy || name == subject.Name
			}
		}
	}
	if !recordedCopy {
		test.Fatal("Case.ts was not recorded with the rule, so a stale replay is untested here")
	}

	if writeError := os.WriteFile(
		filepath.Join(root, "Site.ts"),
		[]byte("import { Getter } from \"./Getter\";\nimport type { Data } from \"./Case\";\n"+
			"export const carried: Data = new Getter();\n"),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	after, _ := walkAndRecord(test, root, rules, recorded)
	truth := plainWalk(test, root, rules)

	reported := false
	for _, diagnostic := range truth.Diagnostics {
		if filepath.Base(diagnostic.SourceFile.FileName().AsString()) == "Case.ts" &&
			diagnostic.Message.Id == "prototypeAccessor" {
			reported = true
		}
	}
	if !reported {
		test.Fatalf("a cold run with the carrying site doesn't report the copy, so the fixture proves nothing: %v",
			diagnosticKeys(truth.Diagnostics))
	}
	if !reflect.DeepEqual(diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
		test.Errorf("a warm run after another file carried an accessor class's value differs from a cold run, so the "+
			"copy's quiet verdict replayed:\n warm %v\n cold %v",
			diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics))
	}
}
