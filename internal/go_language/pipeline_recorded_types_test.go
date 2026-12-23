package go_language

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// readerFindings are run's findings of rule in name's reader package, of the recorded types fixture, each by its file
// and message, sorted, each once: a package and its test variant both report a shared file's.
func readerFindings(run buildRun, name string, rule string) []string {
	var found []string
	for _, finding := range run.result.Findings {
		if (finding.Rule == rule || strings.HasSuffix(finding.Rule, "/"+rule)) &&
			strings.HasSuffix(filepath.ToSlash(filepath.Dir(finding.File)), "/"+name+"/reader") {
			found = append(found, filepath.Base(finding.File)+" "+finding.Message)
		}
	}
	slices.Sort(found)
	return slices.Compact(found)
}

// recordedTypesRuns are the runs of every build over fixture, one whose builds restore from the host's run, and one
// whose builds check every package themselves.
func recordedTypesRuns(test *testing.T, fixture string) (*pipeline, *pipeline) {
	test.Helper()

	path := filepath.Join("testdata", fixture)
	restoring, _ := runOver(test, copyFixture(test, path), exitFindings)
	alone, _ := runOverConfigured(test, copyFixture(test, path), exitFindings,
		func(pipeline *pipeline) { pipeline.keepsHostRestoreOff = true }, "--no-cache")
	return restoring, alone
}

// requireFoundRestoring fails the test unless windows finds in name's reader by rule, restoring from the host, what it
// finds checking every package itself, and finds something there the host does not.
func requireFoundRestoring(test *testing.T, restoring *pipeline, alone *pipeline, name string, rule string) {
	test.Helper()

	checked := windowsRun(test, alone)
	want := readerFindings(checked, name, rule)
	if len(want) == 0 {
		test.Fatalf("windows, checking every package itself, finds no %s in reader: %q", rule,
			findingsUnder(checked, name))
	}
	if onHost := readerFindings(restoring.buildRuns[0], name, rule); len(onHost) != 0 {
		test.Fatalf("the host finds %q too, so nothing here turns on the platform", onHost)
	}
	if got := readerFindings(windowsRun(test, restoring), name, rule); !slices.Equal(got, want) {
		test.Errorf("windows, restoring from the host, finds %q, want %q", got, want)
	}
}

// An extra build finds in a package what it finds checking every package itself, whatever of another package's types
// the finding turns on (#ecravkb, #jcmjt2a, #05dv761). In each case of the fixture, platform's types differ on windows
// alone, reader's files are the same in every build, and windows alone has a finding in reader: through an alias
// reader never names, an alias of an alias, a result nobody uses, the operand of a selector or an assertion, or a type
// held behind a pointer, an interface or reader's own type, a field promoted through an embedded one, or the type a
// value goes to, which nothing of reader's names. The host's run finds nothing there, so a read of platform the
// recorder misses restores reader from the host and loses the finding. The defined cases are the controls, the same
// code over a defined type.
func TestAnExtraBuildFindsWhatTurnsOnAnotherPackagesTypes(test *testing.T) {
	test.Parallel()

	restoring, alone := recordedTypesRuns(test, "restore-recorded-types")

	for _, each := range []struct{ name, rule string }{
		{"alias_comparison", "SA4003"},
		{"alias_in_another_package", "SA4020"},
		{"alias_in_method", "SA4020"},
		{"alias_of_alias", "SA4020"},
		{"alias_parameter", "SA1013"},
		{"alias_printf", "printf"},
		{"alias_shift", "shift"},
		{"alias_slog", "slog"},
		{"alias_string_conversion", "stringintconv"},
		{"alias_to_a_pointer", "correctness-require-handled-error"},
		{"alias_unmarshal", "unmarshal"},
		{"alias_unsafe_pointer", "unsafeptr"},
		{"alias_unused_result", "unusedresult"},
		{"asserted_operand", "ifaceassert"},
		{"asserted_operand_staticcheck", "SA5010"},
		{"blank_result", "correctness-require-handled-error"},
		{"constraint_embedded", "shift"},
		{"constraint_shift", "shift"},
		{"constraint_slog", "slog"},
		{"constraint_string_conversion", "stringintconv"},
		{"deferred_function", "SA9010"},
		{"deferred_result", "correctness-require-handled-error"},
		{"defined_printf", "printf"},
		{"defined_shift", "shift"},
		{"defined_string_conversion", "stringintconv"},
		{"dropped_result", "correctness-require-handled-error"},
		{"interface_example", "tests"},
		{"interface_methods", "stdmethods"},
		{"literal_element_destination", "consistency-no-any"},
		{"named_function_parameter", "consistency-no-any"},
		{"pointer_example", "tests"},
		{"pointer_field_tags", "SA5008"},
		{"pointer_methods", "testing-require-failure-path"},
		{"pointer_receiver", "S1030"},
		{"promoted_field_example", "tests"},
		{"promoted_field_example_name", "consistency-no-screaming-snake-case"},
		{"promoted_method", "correctness-require-handled-error"},
		{"selected_operand", "unsafeptr"},
		{"sent_value_destination", "consistency-no-any"},
	} {
		test.Run(each.name, func(test *testing.T) {
			test.Parallel()

			requireFoundRestoring(test, restoring, alone, each.name, each.rule)
		})
	}
}

// findingsUnder are run's findings in name's packages of the fixture, by rule and file, for a failure to name.
func findingsUnder(run buildRun, name string) []string {
	var found []string
	for _, finding := range run.result.Findings {
		if strings.Contains(filepath.ToSlash(finding.File), "/"+name+"/") {
			found = append(found, finding.Rule+" "+filepath.Base(finding.File))
		}
	}
	return found
}

// A field's place in its struct turns on the size of each field before it, one step past what the struct declares, so
// taking its address reads the struct whole: windows, where a platform type before it is 4 bytes and not 8, finds the
// atomic operation on a field 4 bytes off a word's alignment that a host of its own word size does not (SA1027). Both
// builds are 32-bit, where alone the rule asks, since a build of another word size than the host's restores nothing.
//
// Not parallel: it sets the process's own `GOOS` and `GOARCH`, which decide the host's build.
func TestAnExtraBuildFindsAFieldPlacedByAnotherPackagesTypes(test *testing.T) {
	test.Setenv("GOOS", "linux")
	test.Setenv("GOARCH", "386")
	test.Setenv("CGO_ENABLED", "0")
	restoring, alone := recordedTypesRuns(test, "restore-recorded-offset")
	requireFoundRestoring(test, restoring, alone, "pointer_field", "SA1027")
}

// A package that does not compile in an extra build is not restored there from a host where it does: reader puts a
// function in a slice of platform's, whose element windows declares as another function type, and nothing in reader
// names the element. Windows says so restoring from the host as it does checking every package itself.
func TestAnExtraBuildFindsAnErrorInWhereAValueGoes(test *testing.T) {
	test.Parallel()

	restoring, alone := recordedTypesRuns(test, "restore-recorded-compile-error")
	messages := func(run buildRun) []string {
		var found []string
		for _, diagnostic := range run.typeErrors {
			found = append(found, filepath.Base(diagnostic.File)+" "+diagnostic.Message)
		}
		slices.Sort(found)
		return slices.Compact(found)
	}
	want := messages(windowsRun(test, alone))
	if len(want) != 1 || !strings.Contains(want[0], "platform.Handler") {
		test.Fatalf("windows, checking every package itself, says %q, want reader's one error", want)
	}
	if onHost := messages(restoring.buildRuns[0]); len(onHost) != 0 {
		test.Fatalf("the host says %q too, so nothing here turns on the platform", onHost)
	}
	if got := messages(windowsRun(test, restoring)); !slices.Equal(got, want) {
		test.Errorf("windows, restoring from the host, says %q, want %q", got, want)
	}
}
