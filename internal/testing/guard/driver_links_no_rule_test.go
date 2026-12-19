package guard

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
)

const (
	driverPackage        = "github.com/system-inc/cohere/internal/driver"
	everyRulePackage     = "github.com/system-inc/cohere/internal/typescript_language/every_rule"
	ruleTreePackage      = "github.com/system-inc/cohere/internal/typescript_language/rules"
	ruleFrameworkPackage = "github.com/system-inc/cohere/internal/typescript_language/rule"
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
	}
	if !readsFramework {
		test.Fatalf("the driver's build, as listed, holds no %s among its %d packages, so this test compared "+
			"nothing it knows", ruleFrameworkPackage, len(listed))
	}
}

// Every program that runs the driver links every rule: each package main of the module, and the root cohere package
// that hosts a run in another program's process, whose build links internal/driver also links every_rule
// (#ed15d0h). The driver reads the catalog the rule packages fill and links none of them, so a binary that forgot
// the import would run with no rules, which the driver refuses by name at the start of a run, and this fails before
// that binary is built.
func TestEveryProgramThatRunsTheDriverLinksEveryRule(test *testing.T) {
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
		linksDriver, linksRules := false, false
		for _, listedDependency := range each.Deps {
			// A listing of the whole module names a dependency as `path [importer]`.
			dependency, _, _ := strings.Cut(listedDependency, " ")
			if dependency == driverPackage {
				linksDriver = true
			}
			if dependency == everyRulePackage {
				linksRules = true
			}
		}
		if !linksDriver {
			continue
		}
		checked = append(checked, each.ImportPath)
		if !linksRules {
			test.Errorf("%s links the driver and not every_rule, so it would run with no TypeScript rules: import "+
				"internal/typescript_language/every_rule for its side effect", each.ImportPath)
		}
	}
	// The control: the cohere binary and the root package both run the driver, so a listing that lost them, or a
	// condition that matched nothing, fails here rather than passing with nothing compared.
	for _, expected := range []string{rootPackage, rootPackage + "/command/cohere"} {
		found := false
		for _, path := range checked {
			found = found || path == expected
		}
		if !found {
			test.Fatalf("%s was not among the programs that link the driver %v, so this test compared nothing it "+
				"knows", expected, checked)
		}
	}
}
