package nexus

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// What the tests of nexus/correctness-require-clock, nexus/correctness-require-random and
// nexus/correctness-require-working-directory share: a fix driven to its fixpoint, and the fixed program built to
// show it type-checks.

// fixedThroughTheFixPass is the subject after a capability rule's fixes are driven through the fix pass to its
// fixpoint, the rule asked again over each pass's text, as a run does, with no options. Where two findings each carry
// the import, this is what shows it is written once.
func fixedThroughTheFixPass[Options any](
	test *testing.T,
	capabilityRule rule.Rule[Options],
	files map[string]string,
	subject string,
) string {
	test.Helper()
	result, fixTextError := edit.FixText(
		"/"+subject,
		rule_testing.FixtureText(files[subject]),
		func(_ string, text string) ([]edit.Proposal, error) {
			next := map[string]string{}
			for name, contents := range files {
				next[name] = contents
			}
			next[subject] = text
			ran := rule_testing.RunTypedFiles(test, capabilityRule, next, subject)
			return edit.ProposalsFrom(ran.Diagnostics), nil
		},
		edit.DefaultMaxPasses,
	)
	if fixTextError != nil {
		test.Fatalf("the fix pass failed: %v", fixTextError)
	}
	if !result.Converged {
		test.Fatalf("the fix pass did not converge in %d passes", result.Passes)
	}
	return result.Text
}

// expectFixedProgramTypeChecks builds the fixture with the subject's fixed text and fails the test on any type error,
// so a fix is shown to write code the compiler accepts: the call, and the import that brings its name in.
func expectFixedProgramTypeChecks(test *testing.T, files map[string]string, subject string, fixed string) {
	test.Helper()
	directory := test.TempDir()
	for name, contents := range files {
		if name == subject {
			contents = fixed
		}
		filePath := filepath.Join(directory, name)
		if createError := os.MkdirAll(filepath.Dir(filePath), 0o755); createError != nil {
			test.Fatalf("creating the folder for %s: %v", name, createError)
		}
		if writeError := os.WriteFile(filePath, []byte(rule_testing.FixtureText(contents)), 0o644); writeError != nil {
			test.Fatalf("writing %s: %v", name, writeError)
		}
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(directory, "tsconfig.json"),
		CurrentDirectory:      directory,
		SingleThreaded:        true,
	})
	if buildError != nil {
		test.Fatalf("building the fixed program: %v", buildError)
	}
	diagnostics := graph.Program.GetSemanticDiagnostics(context.Background(), nil)
	for _, diagnostic := range diagnostics {
		test.Errorf("the fixed program has a type error: %s", diagnostic.String())
	}
	if len(diagnostics) > 0 {
		test.Fatalf("the fixed source:\n%s", fixed)
	}
}
