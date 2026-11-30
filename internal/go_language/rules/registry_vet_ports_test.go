package rules

import (
	"flag"
	"maps"
	"slices"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/suite/vet"
	"honnef.co/go/tools/simple"
	"honnef.co/go/tools/staticcheck"
	"honnef.co/go/tools/stylecheck"

	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules/nil_ness"
	"github.com/system-inc/cohere/internal/go_language/rules/unused_write"
)

// TestVetsSuiteOpensTheRegistryInItsOwnOrder holds the promise that `cohere` is never weaker than
// `go vet`: every pass vet runs is a rule, under vet's name, in vet's order, running vet's own analyzer or, for a
// pass we have ported, the port that matched it finding for finding.
func TestVetsSuiteOpensTheRegistryInItsOwnOrder(test *testing.T) {
	test.Parallel()
	expected := []*analysis.Analyzer{}
	for _, pass := range vet.Suite {
		expected = append(expected, portOrOriginal(pass, ports).analyzer)
	}
	expectBlock(test, 0, expected, rule.OriginVet)
}

// portedVet is vet's passes cohere runs as its own ports, written out here rather than read from the registry's own
// table, so a port's line dropped from or added to that table by mistake fails the test below.
var portedVet = []string{
	"appends", "asmdecl", "assign", "atomic", "bools", "buildtag", "cgocall", "composites", "copylocks", "defers",
	"directive", "errorsas", "framepointer", "hostport", "httpresponse", "ifaceassert", "loopclosure", "lostcancel",
	"nilfunc", "printf", "scannererr", "shift", "sigchanyzer", "slog", "sqlrowserr", "stdmethods", "stdversion",
	"stringintconv", "structtag", "testinggoroutine", "tests", "timeformat", "unmarshal", "unreachable", "unsafeptr",
	"unusedresult", "waitgroup",
}

// TestExactlyThePortedVetPassesRunTheirPorts holds every vet pass portedVet names to a registered rule running a port,
// not vet's original, and every other vet pass to the original itself, so the registry's table can neither lose a port
// nor gain one unannounced. Each name in portedVet is a pass vet runs, so the list cannot name a port that pins
// nothing.
func TestExactlyThePortedVetPassesRunTheirPorts(test *testing.T) {
	test.Parallel()
	vetPasses := map[string]bool{}
	for _, pass := range vet.Suite {
		vetPasses[pass.Name] = true
		registeredRule, registered := registeredRuleNamed(rule.Namespace + pass.Name)
		switch {
		case !registered:
			test.Errorf("vet's %q is not registered", pass.Name)
		case slices.Contains(portedVet, pass.Name) && registeredRule.Analyzer == pass:
			test.Errorf("vet's %q runs the original, expected its port", pass.Name)
		case !slices.Contains(portedVet, pass.Name) && registeredRule.Analyzer != pass:
			test.Errorf("vet's %q runs a port that portedVet does not name", pass.Name)
		}
	}
	for _, name := range portedVet {
		if !vetPasses[name] {
			test.Errorf("portedVet names %q, which vet does not run", name)
		}
	}
}

// borrowedChecks is every borrowed check a port may stand in for, by its name: vet's passes, staticcheck's SA, S and
// ST checks, each the original.
func borrowedChecks() map[string]*analysis.Analyzer {
	originals := map[string]*analysis.Analyzer{}
	for _, pass := range vet.Suite {
		originals[pass.Name] = pass
	}
	for _, wrapped := range slices.Concat(staticcheck.Analyzers, simple.Analyzers, stylecheck.Analyzers) {
		originals[wrapped.Analyzer.Name] = wrapped.Analyzer
	}
	return originals
}

// TestEveryPortStandsInForABorrowedCheck holds each port in ports to the check it replaces: keyed by a name vet or
// staticcheck gives a check, named that same name, so the rule and its ignores keep it, and never the original itself,
// which would port nothing. A port of a vet pass is also documented in the original's words and at its address, so
// `go vet`'s documentation describes the rule exactly as before.
func TestEveryPortStandsInForABorrowedCheck(test *testing.T) {
	test.Parallel()
	originals := borrowedChecks()
	vetPasses := map[string]bool{}
	for _, pass := range vet.Suite {
		vetPasses[pass.Name] = true
	}
	for name, ported := range ports {
		original, borrowed := originals[name]
		switch {
		case !borrowed:
			test.Errorf("ports holds a port for %q, which neither vet nor staticcheck names", name)
		case ported.analyzer == original:
			test.Errorf("ports maps %q to the original's own analyzer, so nothing is ported", name)
		case ported.analyzer.Name != name:
			test.Errorf("the port for %q is named %q, so its rule would be renamed", name,
				ported.analyzer.Name)
		case vetPasses[name] && (ported.analyzer.Doc != original.Doc || ported.analyzer.URL != original.URL):
			test.Errorf("the port for vet's %q is documented differently from the original", name)
		case !maps.Equal(flagDefaults(ported.analyzer), flagDefaults(original)):
			test.Errorf("the port for %q takes flags %v, and the original %v, so a setting would read differently",
				name, flagDefaults(ported.analyzer), flagDefaults(original))
		}
	}
}

// flagDefaults is each flag analyzer takes, by name, with its default, so a port that drops, adds or defaults a flag
// differently from its original, printf's -funcs for one, reads as different.
func flagDefaults(analyzer *analysis.Analyzer) map[string]string {
	defaults := map[string]string{}
	analyzer.Flags.VisitAll(func(defined *flag.Flag) {
		defaults[defined.Name] = defined.DefValue
	})
	return defaults
}

// TestFlagDefaultsTellFlagSetsApart holds flagDefaults to telling analyzers apart by their flags: a flag one takes and
// the other lacks, and the same flag with another default, each differ, and the same flag with the same default does
// not, so the port check above cannot pass by reading every analyzer's flags as the same.
func TestFlagDefaultsTellFlagSetsApart(test *testing.T) {
	test.Parallel()
	withFlag := func(defaultValue string) *analysis.Analyzer {
		planted := &analysis.Analyzer{Name: "planted"}
		planted.Flags.String("funcs", defaultValue, "planted takes a flag")
		return planted
	}
	without := &analysis.Analyzer{Name: "planted"}
	if maps.Equal(flagDefaults(withFlag("")), flagDefaults(without)) {
		test.Error("an analyzer with a flag reads the same as one without it")
	}
	if maps.Equal(flagDefaults(withFlag("Warn")), flagDefaults(withFlag(""))) {
		test.Error("the same flag with another default reads the same")
	}
	if !maps.Equal(flagDefaults(withFlag("Warn")), flagDefaults(withFlag("Warn"))) {
		test.Error("the same flag with the same default reads as different")
	}
}

// TestAPortRunsInItsOriginalsPlace plants a port for bools and one for SA4006 and holds portOrOriginal to them: each
// planted port in its original's place, and every other check the original, so the table cannot fall silent and
// leave every check borrowed.
func TestAPortRunsInItsOriginalsPlace(test *testing.T) {
	test.Parallel()
	planted := map[string]port{}
	for _, name := range []string{"bools", "SA4006"} {
		planted[name] = port{analyzer: &analysis.Analyzer{
			Name: name,
			Doc:  "planted finds nothing; it stands in for a port of " + name,
			Run: func(pass *analysis.Pass) (any, error) {
				return nil, nil
			},
		}}
	}
	replaced := 0
	for name, original := range borrowedChecks() {
		running := portOrOriginal(original, planted).analyzer
		plantedPort, isPlanted := planted[name]
		switch {
		case isPlanted && running != plantedPort.analyzer:
			test.Errorf("%s runs its original, expected the planted port", name)
		case !isPlanted && running != original:
			test.Errorf("%s runs a planted port, expected its original", name)
		case isPlanted:
			replaced++
		}
	}
	if replaced != len(planted) {
		test.Errorf("the planted ports ran in %d places, expected %d", replaced, len(planted))
	}
}

// TestNilnessAndUnusedwriteFollowVetsSuite holds the two x/tools passes vet leaves out to the registry,
// after vet's suite, as tools rules under the originals' names, each running our port onto cohere-go's own
// intermediate representation through its dispatcher.
func TestNilnessAndUnusedwriteFollowVetsSuite(test *testing.T) {
	test.Parallel()
	expected := []struct {
		name     string
		listener *rule.Listener
	}{{"nilness", &nil_ness.Listener}, {"unusedwrite", &unused_write.Listener}}
	analyzers := []*analysis.Analyzer{}
	for _, port := range expected {
		registeredRule, found := registeredRuleNamed(rule.Namespace + port.name)
		if !found {
			test.Fatalf("%s is not registered", port.name)
		}
		if registeredRule.Listener != port.listener {
			test.Errorf("%q does not register its port's listener", port.name)
		}
		if !registeredRule.TypeAware {
			test.Errorf("%q reads a program form built from type information, so it is type aware", port.name)
		}
		analyzers = append(analyzers, registeredRule.Analyzer)
	}
	expectBlock(test, len(vet.Suite), analyzers, rule.OriginTools)
}

// TestNoCheckDuplicatesAVetPass holds the registry to one rule per judgment: a staticcheck check that judges
// what a vet pass judges is left out while that pass is registered. SA5009 is named, so the test cannot pass
// by the table emptying.
func TestNoCheckDuplicatesAVetPass(test *testing.T) {
	test.Parallel()
	if duplicatesOfVet["SA5009"] != "printf" {
		test.Errorf("SA5009 is no longer recorded as printf's twin: %q", duplicatesOfVet)
	}
	for code, vetPass := range duplicatesOfVet {
		if _, found := registeredRuleNamed(rule.Namespace + vetPass); !found {
			test.Errorf("%s is left out as %s's twin, and %s is not registered", code, vetPass, vetPass)
		}
		if _, found := registeredRuleNamed(rule.Namespace + code); found {
			test.Errorf("%s is registered beside %s, so one mistake would be two findings", code, vetPass)
		}
	}
}

// sharedReaders is the packages under rules/ that several rules read through and that hold no rule of their own: marker
// reads the reasoned marker comments, inert_value judges a value that cannot carry syntax, marker_type judges a sum
// type's variant whose methods only mark it, served finds the types a file serves for the two rules that count them,
// positions is the line table rules read a node's position from without the FileSet's lock, function_purity judges
// which functions are pure for the rules asking which calls have side effects, return_nil_ness judges whether each
// function's results may be nil for the rule asking what a call returns, build_intermediate_representation builds
// cohere's own intermediate representation for the rules that read it, and the four kits the ports of staticcheck's
// checks share (#d8s4rsy) are staticcheck_report, where they report, staticcheck_code, the helpers they call,
// staticcheck_call, the walk of call arguments, and staticcheck_wants, the reader of staticcheck's own fixtures, and
// dispatch walks a package once for every rule with a listener and builds each such rule's analyzer, holding no rule
// itself, child_process names the pipe, command and wait the two rules about a child's piped output share, and
// load_memo keeps what the rules reading the import closure read off each package once for the whole load,
// function_triviality judges which of a package's functions are trivial for the rule asking whether a callee does
// real work, standing_facts settles which function bodies an extra build leaves to the host's findings, for every
// rule to ask of a body before it lints it (#5vbs1np), standing_presence takes out of that set the bodies a
// package-wide rule reads along one edge, which standing_facts asks it of (#xeafx79), link_names reads the local names
// of a package's //go:linkname directives for the naming rules that leave them alone, and re_export tells a
// package-level name that re-exports another package's object under its own name for the naming rules that judge it
// where that object is declared.
// One name a line, in a slice rather than a map, since gofmt aligns a map's values to its longest key and would rewrite
// every line when a branch adds a longer one; a line of a slice is never rewritten for another's sake.
var sharedReaders = []string{
	"build_intermediate_representation",
	"child_process",
	"dispatch",
	"function_purity",
	"function_triviality",
	"inert_value",
	"link_names",
	"load_memo",
	"marker",
	"marker_type",
	"positions",
	"re_export",
	"return_nil_ness",
	"served",
	"standing_facts",
	"standing_presence",
	"staticcheck_call",
	"staticcheck_code",
	"staticcheck_report",
	"staticcheck_wants",
}

// portedPasses is the packages under rules/ that hold an upstream pass ported as cohere's own: onto staticcheck's
// intermediate representation, over the syntax, or, for vet, one package for each of vet's passes (#z2x1c7g). Each
// runs beside its original until it matches it finding for finding, and then All registers it under the original's
// name in the original's place (#pn1xvnd), so House never lists it. One entry a line, and this comment names none, so
// each port's branch adds its own line and the ports land one after another without touching each other's lines.
var portedPasses = []string{
	"address_compared_to_nil",
	"argument_overwritten_before_use",
	"assertion_to_own_type",
	"assigned_benchmark_iterations",
	"boolean_constant_comparison",
	"boolean_return_of_condition",
	"buffer_string_conversion",
	"byte_slice_write_string",
	"bytes_compare_equality",
	"case_insensitive_comparison",
	"constant_group_type",
	"cyclic_finalizer",
	"defer_in_channel_range_loop",
	"defer_in_infinite_loop",
	"deferred_lock_after_lock",
	"deprecated_use",
	"discarded_pure_call",
	"dot_import",
	"double_negation",
	"duplicate_build_constraint",
	"duplicate_import",
	"duplicate_trim_character",
	"duration_unit_suffix",
	"dynamic_printf_format",
	"early_deferred_close",
	"elaborate_sleep",
	"empty_critical_section",
	"empty_select_default",
	"error_variable_name",
	"errors_new_of_sprintf",
	"extreme_comparison",
	"failed_type_assertion_read",
	"find_all_zero_limit",
	"guarded_delete",
	"guarded_map_access",
	"hoisted_map_key_conversion",
	"http_status_literal",
	"identical_operands",
	"impossible_target_comparison",
	"impossible_type_assertion",
	"inappropriate_context_key",
	"inconsistent_receiver_name",
	"index_compared_as_contains",
	"ineffective_bitwise_operation",
	"ineffective_break",
	"ineffective_copy",
	"ineffective_field_assignment",
	"ineffective_random_integer",
	"ineffective_sort",
	"ineffective_url_query_modification",
	"infinite_loop_condition",
	"infinite_recursion",
	"integer_division_to_zero",
	"invalid_listen_address",
	"invalid_regular_expression",
	"invalid_string_conversion_argument",
	"invalid_struct_tag",
	"invalid_template",
	"invalid_time_layout",
	"invalid_url",
	"invalid_utf8_cut_set",
	"invisible_character",
	"ip_compared_as_bytes",
	"leaky_time_tick",
	"loop_copy",
	"manual_trim",
	"marshaled_struct_without_exported_fields",
	"math_on_converted_integer",
	"misaligned_atomic_field",
	"misplaced_error_result",
	"modified_writer_buffer",
	"modulo_by_one",
	"nan_comparison",
	"nanosecond_sleep",
	"negative_length_comparison",
	"negative_zero_float",
	"never_nil_comparison",
	"nil_context_argument",
	"nil_map_assignment",
	"nil_ness",
	"non_canonical_header_key",
	"non_octal_file_mode",
	"non_pointer_pool_value",
	"non_pointer_unmarshal",
	"odd_slice_argument",
	"overlapping_encode_buffers",
	"oversized_shift",
	"print_of_sprintf",
	"range_over_rune_conversion",
	"range_over_string_directly",
	"receiver_name",
	"redundant_assertion_nil_check",
	"redundant_canonical_header_key",
	"redundant_control_flow",
	"redundant_make_arguments",
	"redundant_nil_check_around_loop",
	"redundant_nil_check_on_length",
	"redundant_slice_length",
	"redundant_sprintf_of_string",
	"regular_expression_match_in_loop",
	"regular_expression_raw_string",
	"removed_user_directory",
	"repeated_if_else_condition",
	"replace_zero_count",
	"reversed_errors_is_arguments",
	"self_assignment",
	"separate_declaration_and_assignment",
	"shell_command_as_program",
	"single_append_concatenation",
	"single_argument_append",
	"single_case_select",
	"sliding_copy",
	"sort_helper_call",
	"sort_slice_on_non_slice",
	"spaced_compiler_directive",
	"spinning_empty_loop",
	"struct_conversion_by_field_copy",
	"swapped_seek_arguments",
	"test_failure_in_goroutine",
	"time_since",
	"time_until",
	"timer_reset_result_used",
	"type_switch_bound_value",
	"typed_nil_interface_comparison",
	"unbuffered_signal_channel",
	"uncalled_deferred_function",
	"unchanging_loop_condition",
	"unconditional_loop_exit",
	"unencodable_binary_value",
	"unexiting_test_main",
	"unnecessary_blank_identifier",
	"unnecessary_sprint",
	"unobserved_append",
	"unreachable_type_case",
	"unread_assigned_value",
	"unsupported_marshal_type",
	"untrappable_signal",
	"unused_code",
	"unused_write",
	"vet",
	"wait_group_add_in_goroutine",
	"yoda_condition",
}
