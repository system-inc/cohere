package go_language

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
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
		{"handed_channel", "SA1003"},
		{"hidden_lock", "copylocks"},
		{"interface_example", "tests"},
		{"interface_methods", "stdmethods"},
		{"literal_element_destination", "consistency-no-any"},
		{"named_function_parameter", "consistency-no-any"},
		{"package_name_alias", "consistency-no-redundant-import-alias"},
		{"pointer_example", "tests"},
		{"pointer_field_tags", "SA5008"},
		{"pointer_methods", "testing-require-failure-path"},
		{"pointer_receiver", "S1030"},
		{"promoted_field_ambiguous", "tests"},
		{"promoted_field_example", "tests"},
		{"promoted_field_example_name", "consistency-no-screaming-snake-case"},
		{"promoted_field_hidden", "tests"},
		{"promoted_method", "correctness-require-handled-error"},
		{"range_element_wrapper", "printf"},
		{"range_yield_type", "printf"},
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

// A package that does not compile in an extra build is not restored there from a host where it does (#ecravkb). In each
// case of the fixture reader's files are the same in every build and only windows refuses them, by something of
// platform's that is no type of an expression of reader's: where a value or a nil goes, what a range hands its
// variables and a yield returns, the constraint of a generic alias, what an interface that one of its own embeds makes
// of it, a name a dot import brings in, or the name of platform itself. Windows says so restoring from the host as it
// does checking every package itself.
func TestAnExtraBuildFindsAPackageThatDoesNotCompileThere(test *testing.T) {
	test.Parallel()

	restoring, alone := recordedTypesRuns(test, "restore-recorded-compile-error")
	messages := func(run buildRun, name string) []string {
		var found []string
		for _, diagnostic := range run.typeErrors {
			if strings.Contains(filepath.ToSlash(diagnostic.File), "/"+name+"/reader/") {
				found = append(found, diagnostic.Message)
			}
		}
		slices.Sort(found)
		return slices.Compact(found)
	}
	for name, says := range map[string]string{
		"array_type_argument":       "does not satisfy comparable",
		"compared_result":           "cannot be compared",
		"dot_import_conflict":       "Start already declared",
		"dot_imports_collide":       "redeclared in this block",
		"embedded_comparable":       "outside a type constraint",
		"embedded_comparable_below": "outside a type constraint",
		"embedded_type_terms":       "outside a type constraint",
		"generic_alias_constraint":  "int8 does not satisfy platform.Small",
		"literal_element":           "platform.Handler",
		"map_key":                   "invalid map key",
		"nil_element":               "cannot use nil",
		"nil_parameter":             "cannot use nil",
		"nil_sent":                  "cannot use nil",
		"package_name":              "undefined: platform",
		"range_array_element":       "missing method Run",
		"range_channel_element":     "missing method Run",
		"range_function_value":      "missing method Run",
		"range_function_yield":      "string",
		"range_map_key":             "missing method Run",
		"range_map_value":           "missing method Run",
		"range_slice_element":       "missing method Run",
		"range_yield_result":        "yield func does not return bool",
		"sized_result":              "overflows",
		"unexported_method":         "missing method sealed",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			want := messages(windowsRun(test, alone), name)
			if !strings.Contains(strings.Join(want, "\n"), says) {
				test.Fatalf("windows, checking every package itself, says %q of reader, want %q", want, says)
			}
			if onHost := messages(restoring.buildRuns[0], name); len(onHost) != 0 {
				test.Fatalf("the host says %q too, so nothing here turns on the platform", onHost)
			}
			if got := messages(windowsRun(test, restoring), name); !slices.Equal(got, want) {
				test.Errorf("windows, restoring from the host, says %q, want %q", got, want)
			}
		})
	}
}

// optionalFiles are a module whose Option has methods with a type parameter of their own (go 1.27), handing back
// its own type, another generic that hands one back, and itself around a larger type, and a package that holds and
// calls them, with a file windows alone compiles.
var optionalFiles = map[string]string{
	"go.mod": "module example.com/optional\n\ngo 1.27\n",
	"option/option.go": "// Package option holds values that may be missing.\npackage option\n\n" +
		"// Option is a value, or none.\ntype Option[Value any] struct{ values []Value }\n\n" +
		"// Of is an option of value.\nfunc Of[Value any](value Value) Option[Value] {\n" +
		"\treturn Option[Value]{values: []Value{value}}\n}\n\n" +
		"// Map is the option's value changed.\n" +
		"func (option Option[Value]) Map[Changed any](change func(Value) Changed) Option[Changed] {\n" +
		"\tvar mapped Option[Changed]\n\tfor _, value := range option.values {\n" +
		"\t\tmapped.values = append(mapped.values, change(value))\n\t}\n\treturn mapped\n}\n\n" +
		"// Group is the option's value changed, in a slice.\n" +
		"func (option Option[Value]) Group[Changed any](change func(Value) Changed) Option[[]Changed] {\n" +
		"\treturn Of(option.Map(change).values)\n}\n\n" +
		"// List is the option's value changed, in a list.\n" +
		"func (option Option[Value]) List[Changed any](change func(Value) Changed) List[Changed] {\n" +
		"\treturn List[Changed](option.Map(change).values)\n}\n",
	"option/list.go": "package option\n\n// List is a list of values.\ntype List[Value any] []Value\n\n" +
		"// Options are the list's values changed, each an option.\n" +
		"func (list List[Value]) Options[Changed any](change func(Value) Changed) List[Option[Changed]] {\n" +
		"\tvar options List[Option[Changed]]\n\tfor _, value := range list {\n" +
		"\t\toptions = append(options, Of(change(value)))\n\t}\n\treturn options\n}\n",
	"user/user.go": "// Package user changes options.\npackage user\n\nimport \"example.com/optional/option\"\n\n" +
		"// Lengths are the lengths of a name.\nfunc Lengths(name option.Option[string]) int {\n" +
		"\tlength := func(name string) int { return len(name) }\n" +
		"\tisLong := func(length int) bool { return length > 9 }\n" +
		"\tgrouped := name.Group(length)\n\tlisted := name.List(length).Options(isLong)\n" +
		"\t_ = grouped\n\treturn len(listed)\n}\n",
	"user/user_windows.go": "package user\n\n// Here is where windows is.\nconst Here = 1\n",
}

// A run ends on a package whose methods have type parameters of their own, and on one that calls them, cold and then
// warm, in every build, with no rule stopped by it (#3y3vs57). A run that doesn't end takes all the stack or memory
// there is, so the process is stopped by its own words well before that.
func TestARunEndsOnAMethodWithATypeParameterOfItsOwn(test *testing.T) {
	test.Parallel()

	root := test.TempDir()
	writeFixtureFiles(test, root, optionalFiles)
	stopped := time.AfterFunc(time.Minute, func() { panic("the run over a generic method doesn't end") })
	defer stopped.Stop()
	for _, run := range []string{"cold", "warm"} {
		pipeline, stream := runOverWith(test, root, exitClean)
		if len(pipeline.buildRuns) != 2 {
			test.Fatalf("the %s run made %d builds, want the host's and windows'", run, len(pipeline.buildRuns))
		}
		for _, build := range pipeline.buildRuns {
			if len(build.result.Crashes) > 0 || len(build.typeErrors) > 0 {
				test.Errorf("the %s run stopped %d rules and found %d type errors:\n%s", run,
					len(build.result.Crashes), len(build.typeErrors), stream)
			}
		}
	}
}

// growingModules are modules whose dependency declares a type that holds an ever larger instance of itself, which a
// user in the module holds, by what else is wrong with it, each with the words the run says of it: go/types looks for
// the cycle only in a package with no other error.
var growingModules = map[string]struct{ beside, says string }{
	"alone":                {says: "instantiation cycle"},
	"beside another error": {beside: "\nvar Wrong string = 1\n", says: "cannot use 1"},
}

// A run over a type that never stops growing ends, and says what go/types says of it (#2xn3qbq), in every build: the
// windows file has windows checked too. A run that doesn't end takes all the memory there is, so the process is
// stopped by its own words well before that.
func TestARunEndsOnATypeThatHoldsALargerInstanceOfItself(test *testing.T) {
	test.Parallel()

	for name, module := range growingModules {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			root := test.TempDir()
			writeFixtureFiles(test, root, map[string]string{
				"go.mod":         "module example.com/growing\n\ngo 1.27\n",
				"grows/grows.go": "package grows\n\ntype Ref[Element any] *Ref[[]Element]\n" + module.beside,
				"user/user.go": "package user\n\nimport \"example.com/growing/grows\"\n\n" +
					"var Held grows.Ref[int]\n",
				"user/user_windows.go": "package user\n\nvar Here = Held\n",
			})
			stopped := time.AfterFunc(time.Minute, func() {
				panic("the run over a growing type " + name + " doesn't end")
			})
			defer stopped.Stop()
			_, stream := runOver(test, root, exitFindings)
			if !strings.Contains(stream, module.says) {
				test.Errorf("the run says nothing of %q:\n%s", module.says, stream)
			}
		})
	}
}
