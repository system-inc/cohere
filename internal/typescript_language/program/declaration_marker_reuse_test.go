package program_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rules/nexus"
)

// nexus/consistency-require-constant-casing judges an exported `new` of a class carrying the DeclarationInterface
// marker as data, and reads the marker on the class's own declaration, which may sit in another file. That file is in
// the using file's import closure, and the rule's findings are keyed on the closure's bytes (rule.TypeReachContents),
// so the reach is what carries a marker added there to the using file's cached verdict. These rows prove it each way.

// declarationProject is posts.ts exporting an instance of api.ts's class as PascalCase, api.ts implementing
// declaration.ts's marker when marked is set, and other.ts, which no file imports.
func declarationProject(test *testing.T, marked bool) string {
	test.Helper()
	return writeProject(test, map[string]string{
		"tsconfig.json":  minimalConfiguration,
		"declaration.ts": "export interface DeclarationInterface {}\n",
		"api.ts":         declarationLibrary(marked),
		"posts.ts": "import { ApiReadFunction } from \"./api\";\n" +
			"export const PostApiReadFunction = new ApiReadFunction(\"Post\");\n",
		"other.ts": "export const Other = 1;\n",
	})
}

// declarationLibrary is api.ts, its class implementing the marker when marked is set.
func declarationLibrary(marked bool) string {
	implements := ""
	if marked {
		implements = " implements DeclarationInterface"
	}
	return "import type { DeclarationInterface } from \"./declaration\";\n" +
		"export type UsedType = DeclarationInterface;\n" +
		"export class ApiReadFunction" + implements + " {\n" +
		"    constructor(readonly identifier: string) {}\n}\n"
}

// declarationRule is the casing rule from the registry, counting the files it runs on.
func declarationRule(test *testing.T, counter *countingRule) []rule.Entry {
	test.Helper()
	for _, registered := range registry.All() {
		if registered.Name == nexus.ConsistencyRequireConstantCasing.Name {
			return []rule.Entry{counter.wrap(registered)}
		}
	}
	test.Fatal("nexus/consistency-require-constant-casing is not registered, so this proves nothing")
	return nil
}

// declarationConfiguration turns the casing rule on.
func declarationConfiguration(root string) *settings.Configuration {
	return &settings.Configuration{
		Root: root,
		Rules: map[string]settings.RuleSetting{
			nexus.ConsistencyRequireConstantCasing.Name: {Severity: settings.SeverityError},
		},
	}
}

// TestAMarkerAddedInTheClassFileReachesTheUsingFilesVerdict: api.ts's class carries no marker in the recorded run, so
// posts.ts's PascalCase instance is reported. Marking the class in api.ts must clear it, in a warm run keyed on the
// recorded one exactly as in a cold run, with the rule run again on posts.ts.
func TestAMarkerAddedInTheClassFileReachesTheUsingFilesVerdict(test *testing.T) {
	test.Parallel()
	root := declarationProject(test, false)
	counter := &countingRule{ran: map[string]int{}}
	rules := declarationRule(test, counter)
	key := program.HashRuleSet([]string{"fixture"})

	before, recorded, shapes := spreadWalk(test, root, rules, declarationConfiguration(root), key, nil, nil)
	if got := exactFindings(before, "posts.ts"); !reflect.DeepEqual(got, []string{"requireCamelCaseInstance"}) {
		test.Fatalf("posts.ts reports %v before the class is marked, want the instance clause", got)
	}

	if writeError := os.WriteFile(filepath.Join(root, "api.ts"), []byte(declarationLibrary(true)),
		0o644); writeError != nil {
		test.Fatal(writeError)
	}
	counter.ran = map[string]int{}
	after, _, _ := spreadWalk(test, root, rules, declarationConfiguration(root), key, recorded, shapes)
	ran := counter.snapshot()
	truth, _, _ := spreadWalk(test, root, rules, declarationConfiguration(root), key, nil, nil)

	if got := exactFindings(truth, "posts.ts"); len(got) != 0 {
		test.Fatalf("a cold run after the marker reports %v in posts.ts, whose class is now a declaration", got)
	}
	if !reflect.DeepEqual(diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
		test.Errorf("a warm run after the marker differs from a cold run:\n warm %v\n cold %v",
			diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics))
	}
	if ran["posts.ts"] == 0 {
		test.Error("the rule replayed on posts.ts after the class it reads was marked")
	}
}

// TestAnEditOutsideTheClosureReplaysTheDeclarationsVerdict: with api.ts marked throughout, an edit to other.ts, which
// no file imports, leaves posts.ts replayed, its findings what a cold run gives.
func TestAnEditOutsideTheClosureReplaysTheDeclarationsVerdict(test *testing.T) {
	test.Parallel()
	root := declarationProject(test, true)
	counter := &countingRule{ran: map[string]int{}}
	rules := declarationRule(test, counter)
	key := program.HashRuleSet([]string{"fixture"})

	_, recorded, shapes := spreadWalk(test, root, rules, declarationConfiguration(root), key, nil, nil)
	if writeError := os.WriteFile(filepath.Join(root, "other.ts"), []byte("export const Other = 2;\n"),
		0o644); writeError != nil {
		test.Fatal(writeError)
	}
	counter.ran = map[string]int{}
	after, _, _ := spreadWalk(test, root, rules, declarationConfiguration(root), key, recorded, shapes)
	ran := counter.snapshot()
	truth, _, _ := spreadWalk(test, root, rules, declarationConfiguration(root), key, nil, nil)

	if !reflect.DeepEqual(diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
		test.Errorf("a warm run after an unrelated edit differs from a cold run:\n warm %v\n cold %v",
			diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics))
	}
	if ran["posts.ts"] != 0 {
		test.Error("the rule ran on posts.ts again after an edit outside its closure")
	}
}
