package guard

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
)

const (
	registryPackage        = "github.com/system-inc/cohere/internal/typescript_language/registry"
	everyRulePackage       = "github.com/system-inc/cohere/internal/typescript_language/every_rule"
	stubRulesPackage       = "github.com/system-inc/cohere/internal/typescript_language/stub_rules"
	testingPrograms        = "github.com/system-inc/cohere/internal/testing/"
	processBoundaryPackage = "github.com/system-inc/cohere/internal/process_boundary"
	ruleTreePackage        = "github.com/system-inc/cohere/internal/typescript_language/rules"
	ruleFrameworkPackage   = "github.com/system-inc/cohere/internal/typescript_language/rule"
	// typeScriptMessagesPackage embeds the message files that speak for TypeScript alone, and only the TypeScript
	// rule packages link it (#m6wfcwn): a binary that linked it would rerun for an edit to a TypeScript rule's wording.
	typeScriptMessagesPackage = "github.com/system-inc/cohere/policy/messages/typescript"
)

// The driver's own build links no TypeScript rule (#ed15d0h). Go keys a package's test result on the linked test
// binary, so a driver that linked every rule reran all of its tests, and its race run, for an edit to a rule that
// touches nothing the driver does. The driver reads the rule catalog (registry, rule) and links none of what fills it:
// a binary that wants the rules imports every_rule, which the next guard holds every one that runs the driver to.
// The driver's tests link the rules through a test file of their own, which this listing, of the build without tests,
// does not see.
//
// This sits in the guard package rather than beside the driver because it is one of two halves of one claim about
// where the rules are linked, and the other half reads the whole module. Steward's guard (links_no_rule_test.go)
// sits in steward because it is about steward's own binary alone.
func TestTheDriversBuildLinksNoRulePackage(test *testing.T) {
	test.Parallel()
	root := filepath.Join("..", "..", "..")
	listed := build_inputs.Listing(test, root, []string{"ImportPath"}, "-buildvcs=false", "./internal/driver")
	// The control: the driver reads the rule framework, so an empty or truncated listing fails here rather than
	// passing with nothing compared.
	readsFramework := false
	for _, each := range listed {
		if each.ImportPath == ruleFrameworkPackage {
			readsFramework = true
		}
		if each.ImportPath == everyRulePackage || each.ImportPath == ruleTreePackage ||
			strings.HasPrefix(each.ImportPath, ruleTreePackage+"/") {
			test.Errorf("the driver's build links %s, so a change to a rule reruns every test of the driver: the "+
				"driver names a rule by internal/typescript_language/rule_names, and a binary that runs it imports "+
				"every_rule itself", each.ImportPath)
		}
		if each.ImportPath == typeScriptMessagesPackage {
			test.Errorf("the driver's build links %s, so an edit to a TypeScript rule's wording reruns every test of "+
				"the driver: policy/messages/typescript is for the TypeScript rule packages alone", each.ImportPath)
		}
	}
	if !readsFramework {
		test.Fatalf("the driver's build, as listed, holds no %s among its %d packages, so this test compared "+
			"nothing it knows", ruleFrameworkPackage, len(listed))
	}
}

// Every program that reads the rule catalog links every rule: each package main of the module, and the root cohere
// package that hosts a run in another program's process, whose build links the registry also links every_rule
// (#ed15d0h). The registry reads the catalog the rule packages fill and links none of them, so a program that forgot
// the import would read a partial or empty catalog: the driver, which refuses an empty one by name, and the generators,
// which would write files from what they saw. This fails before any such program is built.
//
// A program under internal/testing may link stub_rules instead: the cohere on stub rules (stub_cohere) is for tests
// that judge the driver and not a rule, and its catalog holds every rule's name without its code. It must link one of
// the two, and a program outside internal/testing may take only every_rule, since a shipped binary on stubs reports
// nothing.
func TestEveryProgramThatReadsTheCatalogLinksEveryRule(test *testing.T) {
	test.Parallel()
	root := filepath.Join("..", "..", "..")
	const rootPackage = "github.com/system-inc/cohere"
	checked := []string{}
	for _, each := range build_inputs.Listing(
		test,
		root,
		[]string{"ImportPath", "Name", "DepOnly", "Deps"},
		"-buildvcs=false",
		"./...",
	) {
		if each.DepOnly || (each.Name != "main" && each.ImportPath != rootPackage) {
			continue
		}
		linksRegistry, linksRules, linksStubs := false, false, false
		for _, listedDependency := range each.Deps {
			// A listing of the whole module names a dependency as `path [importer]`.
			dependency, _, _ := strings.Cut(listedDependency, " ")
			if dependency == registryPackage {
				linksRegistry = true
			}
			if dependency == everyRulePackage {
				linksRules = true
			}
			if dependency == stubRulesPackage {
				linksStubs = true
			}
		}
		if !linksRegistry {
			continue
		}
		checked = append(checked, each.ImportPath)
		isTestingProgram := strings.HasPrefix(each.ImportPath, testingPrograms)
		if !linksRules && !(linksStubs && isTestingProgram) {
			test.Errorf("%s links the registry and not every_rule, so it reads a catalog without the TypeScript "+
				"rules: import internal/typescript_language/every_rule for its side effect (only a program under "+
				"internal/testing may import stub_rules instead)", each.ImportPath)
		}
	}
	// The control: the cohere binary and the root package run the driver and the schema generator writes from the
	// catalog, so a listing that lost them, or a condition that matched nothing, fails here rather than passing with
	// nothing compared.
	for _, expected := range []string{
		rootPackage,
		rootPackage + "/command/cohere",
		rootPackage + "/internal/testing/stub_cohere",
		rootPackage + "/internal/settings/schema/tools/generate",
	} {
		found := false
		for _, path := range checked {
			found = found || path == expected
		}
		if !found {
			test.Fatalf("%s was not among the programs that link the registry %v, so this test compared nothing it "+
				"knows", expected, checked)
		}
	}
}

// The stub cohere links no TypeScript rule (#ed15d0h). Its point is that a test starting it as a child reruns for a
// change to the driver and never for a change to a rule, which holds only while the build of the program lists no
// package under typescript_language/rules and not every_rule. A rule imported by the stub main, or by anything it
// imports, would bring every rule's source back into what Go keys those tests on, quietly, since the tests would
// still pass.
func TestTheStubCohereBuildLinksNoRulePackage(test *testing.T) {
	test.Parallel()
	root := filepath.Join("..", "..", "..")
	listed := build_inputs.Listing(
		test,
		root,
		[]string{"ImportPath"},
		"-buildvcs=false",
		"./internal/testing/stub_cohere",
	)
	// The controls: the stub main links the boundary it calls and the stubs it registers, so an empty or truncated
	// listing fails here rather than passing with nothing compared.
	linked := map[string]bool{}
	for _, each := range listed {
		linked[each.ImportPath] = true
		if each.ImportPath == everyRulePackage || each.ImportPath == ruleTreePackage ||
			strings.HasPrefix(each.ImportPath, ruleTreePackage+"/") {
			test.Errorf("the stub cohere's build links %s, so a change to a rule rebuilds it and reruns every test "+
				"that starts it: the stub main registers stub_rules and imports no rule", each.ImportPath)
		}
		if each.ImportPath == typeScriptMessagesPackage {
			test.Errorf("the stub cohere's build links %s, so an edit to a TypeScript rule's wording rebuilds it and "+
				"reruns every test that starts it: policy/messages/typescript is for the TypeScript rule packages "+
				"alone, and the stub's findings never render a TypeScript rule's message", each.ImportPath)
		}
	}
	for _, expected := range []string{stubRulesPackage, processBoundaryPackage} {
		if !linked[expected] {
			test.Fatalf("the stub cohere's build, as listed, holds no %s among its %d packages, so this test compared "+
				"nothing it knows", expected, len(listed))
		}
	}
}
