package correctness_require_every_sealed_variant_test

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/check/analysistest"
	"github.com/system-inc/cohere/internal/go_language/rules/correctness_require_every_sealed_variant"
	"github.com/system-inc/cohere/policy"
)

// The registry's entry is well formed and its name fits the house scheme, so the rule reaches a finding line as a
// name a reader can look up.
func TestRuleIsAWellFormedHouseRule(test *testing.T) {
	test.Parallel()
	if validateError := correctness_require_every_sealed_variant.Rule.Validate(); validateError != nil {
		test.Fatal(validateError)
	}
	_, parseError := policy.Naming.ParseRuleName("cohere-go", "correctness-require-every-sealed-variant")
	if parseError != nil {
		test.Fatal(parseError)
	}
}

// The flagged fixtures carry a // want on every type switch over a sealed interface that misses a variant and ends in
// no default: a pointer-receiver variant missed, two missed and listed in order, a case listing several, a switch
// through an alias, a nil case, a switch with no clause, switches nested in a case and in a function literal, the
// sealed interface of another package, and an interface declared here and sealed by another package's method.
// analysistest fails on a finding no want expects as much as on a want nothing found, so the allowed and lookalike
// fixtures prove the rule stays quiet on every variant named, an empty default, a variant named through a
// sub-interface or through the interface itself, a variant named by its other form, the alias and the other package
// fully named, and on a switch over any, an unnamed interface, an interface with only exported methods, a generic
// interface, an interface with a generic type among its candidates, an interface sealed by two packages, an
// expression switch, an interface sealed by a package of another module nested under this module's path, and one
// sealed by the standard library. withtest's test file declares a variant, asked of its own switch and never of the
// ordinary file's, which is checked in the test build too and can never name it. The fixtures are a module in a
// workspace beside that nested one, since a package's module decides whether its switches are judged.
func TestAnalyzer(test *testing.T) {
	test.Parallel()
	analysistest.Run(
		errorsOnly{test},
		filepath.Join(analysistest.TestData(), "module"),
		correctness_require_every_sealed_variant.Analyzer,
		"example.com/sealedswitch/flagged",
		"example.com/sealedswitch/allowed",
		"example.com/sealedswitch/lookalike",
		"example.com/sealedswitch/withtest",
	)
}

// A package in no module, as `GOPATH` loads the nomodule fixture and as the standard library's packages are, is never
// judged, so its switch that names one of two variants carries no want.
func TestAnalyzerLeavesAPackageInNoModuleAlone(test *testing.T) {
	test.Parallel()
	analysistest.Run(errorsOnly{test}, analysistest.TestData(), correctness_require_every_sealed_variant.Analyzer,
		"nomodule")
}

// errorsOnly hands analysistest.Run a reporter that isn't a testing.TB. Given a testing.TB, Run first proves the go
// command works by building a throwaway program, and a runner of prebuilt test binaries refuses a test that builds.
// Loading the fixtures needs only go list.
type errorsOnly struct{ test *testing.T }

func (reporter errorsOnly) Errorf(format string, arguments ...any) {
	reporter.test.Helper()
	reporter.test.Errorf(format, arguments...)
}
