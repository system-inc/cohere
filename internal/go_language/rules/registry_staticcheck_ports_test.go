package rules

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/suite/vet"
	"honnef.co/go/tools/simple"
	"honnef.co/go/tools/staticcheck"
	"honnef.co/go/tools/stylecheck"

	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules/address_compared_to_nil"
	"github.com/system-inc/cohere/internal/go_language/rules/argument_overwritten_before_use"
	"github.com/system-inc/cohere/internal/go_language/rules/assertion_to_own_type"
	"github.com/system-inc/cohere/internal/go_language/rules/assigned_benchmark_iterations"
	"github.com/system-inc/cohere/internal/go_language/rules/boolean_constant_comparison"
	"github.com/system-inc/cohere/internal/go_language/rules/boolean_return_of_condition"
	"github.com/system-inc/cohere/internal/go_language/rules/buffer_string_conversion"
	"github.com/system-inc/cohere/internal/go_language/rules/byte_slice_write_string"
	"github.com/system-inc/cohere/internal/go_language/rules/bytes_compare_equality"
	"github.com/system-inc/cohere/internal/go_language/rules/case_insensitive_comparison"
	"github.com/system-inc/cohere/internal/go_language/rules/constant_group_type"
	"github.com/system-inc/cohere/internal/go_language/rules/cyclic_finalizer"
	"github.com/system-inc/cohere/internal/go_language/rules/defer_in_channel_range_loop"
	"github.com/system-inc/cohere/internal/go_language/rules/defer_in_infinite_loop"
	"github.com/system-inc/cohere/internal/go_language/rules/deferred_lock_after_lock"
	"github.com/system-inc/cohere/internal/go_language/rules/deprecated_use"
	"github.com/system-inc/cohere/internal/go_language/rules/discarded_pure_call"
	"github.com/system-inc/cohere/internal/go_language/rules/dot_import"
	"github.com/system-inc/cohere/internal/go_language/rules/double_negation"
	"github.com/system-inc/cohere/internal/go_language/rules/duplicate_build_constraint"
	"github.com/system-inc/cohere/internal/go_language/rules/duplicate_import"
	"github.com/system-inc/cohere/internal/go_language/rules/duplicate_trim_character"
	"github.com/system-inc/cohere/internal/go_language/rules/duration_unit_suffix"
	"github.com/system-inc/cohere/internal/go_language/rules/dynamic_printf_format"
	"github.com/system-inc/cohere/internal/go_language/rules/early_deferred_close"
	"github.com/system-inc/cohere/internal/go_language/rules/elaborate_sleep"
	"github.com/system-inc/cohere/internal/go_language/rules/empty_critical_section"
	"github.com/system-inc/cohere/internal/go_language/rules/empty_select_default"
	"github.com/system-inc/cohere/internal/go_language/rules/error_variable_name"
	"github.com/system-inc/cohere/internal/go_language/rules/errors_new_of_sprintf"
	"github.com/system-inc/cohere/internal/go_language/rules/extreme_comparison"
	"github.com/system-inc/cohere/internal/go_language/rules/failed_type_assertion_read"
	"github.com/system-inc/cohere/internal/go_language/rules/find_all_zero_limit"
	"github.com/system-inc/cohere/internal/go_language/rules/guarded_delete"
	"github.com/system-inc/cohere/internal/go_language/rules/guarded_map_access"
	"github.com/system-inc/cohere/internal/go_language/rules/hoisted_map_key_conversion"
	"github.com/system-inc/cohere/internal/go_language/rules/http_status_literal"
	"github.com/system-inc/cohere/internal/go_language/rules/identical_operands"
	"github.com/system-inc/cohere/internal/go_language/rules/impossible_target_comparison"
	"github.com/system-inc/cohere/internal/go_language/rules/impossible_type_assertion"
	"github.com/system-inc/cohere/internal/go_language/rules/inappropriate_context_key"
	"github.com/system-inc/cohere/internal/go_language/rules/inconsistent_receiver_name"
	"github.com/system-inc/cohere/internal/go_language/rules/index_compared_as_contains"
	"github.com/system-inc/cohere/internal/go_language/rules/ineffective_bitwise_operation"
	"github.com/system-inc/cohere/internal/go_language/rules/ineffective_break"
	"github.com/system-inc/cohere/internal/go_language/rules/ineffective_copy"
	"github.com/system-inc/cohere/internal/go_language/rules/ineffective_field_assignment"
	"github.com/system-inc/cohere/internal/go_language/rules/ineffective_random_integer"
	"github.com/system-inc/cohere/internal/go_language/rules/ineffective_sort"
	"github.com/system-inc/cohere/internal/go_language/rules/ineffective_url_query_modification"
	"github.com/system-inc/cohere/internal/go_language/rules/infinite_loop_condition"
	"github.com/system-inc/cohere/internal/go_language/rules/infinite_recursion"
	"github.com/system-inc/cohere/internal/go_language/rules/integer_division_to_zero"
	"github.com/system-inc/cohere/internal/go_language/rules/invalid_listen_address"
	"github.com/system-inc/cohere/internal/go_language/rules/invalid_regular_expression"
	"github.com/system-inc/cohere/internal/go_language/rules/invalid_string_conversion_argument"
	"github.com/system-inc/cohere/internal/go_language/rules/invalid_struct_tag"
	"github.com/system-inc/cohere/internal/go_language/rules/invalid_template"
	"github.com/system-inc/cohere/internal/go_language/rules/invalid_time_layout"
	"github.com/system-inc/cohere/internal/go_language/rules/invalid_url"
	"github.com/system-inc/cohere/internal/go_language/rules/invalid_utf8_cut_set"
	"github.com/system-inc/cohere/internal/go_language/rules/invisible_character"
	"github.com/system-inc/cohere/internal/go_language/rules/ip_compared_as_bytes"
	"github.com/system-inc/cohere/internal/go_language/rules/leaky_time_tick"
	"github.com/system-inc/cohere/internal/go_language/rules/loop_copy"
	"github.com/system-inc/cohere/internal/go_language/rules/manual_trim"
	"github.com/system-inc/cohere/internal/go_language/rules/marshaled_struct_without_exported_fields"
	"github.com/system-inc/cohere/internal/go_language/rules/math_on_converted_integer"
	"github.com/system-inc/cohere/internal/go_language/rules/misaligned_atomic_field"
	"github.com/system-inc/cohere/internal/go_language/rules/misplaced_error_result"
	"github.com/system-inc/cohere/internal/go_language/rules/modified_writer_buffer"
	"github.com/system-inc/cohere/internal/go_language/rules/modulo_by_one"
	"github.com/system-inc/cohere/internal/go_language/rules/nan_comparison"
	"github.com/system-inc/cohere/internal/go_language/rules/nanosecond_sleep"
	"github.com/system-inc/cohere/internal/go_language/rules/negative_length_comparison"
	"github.com/system-inc/cohere/internal/go_language/rules/negative_zero_float"
	"github.com/system-inc/cohere/internal/go_language/rules/never_nil_comparison"
	"github.com/system-inc/cohere/internal/go_language/rules/nil_context_argument"
	"github.com/system-inc/cohere/internal/go_language/rules/nil_map_assignment"
	"github.com/system-inc/cohere/internal/go_language/rules/non_canonical_header_key"
	"github.com/system-inc/cohere/internal/go_language/rules/non_octal_file_mode"
	"github.com/system-inc/cohere/internal/go_language/rules/non_pointer_pool_value"
	"github.com/system-inc/cohere/internal/go_language/rules/non_pointer_unmarshal"
	"github.com/system-inc/cohere/internal/go_language/rules/odd_slice_argument"
	"github.com/system-inc/cohere/internal/go_language/rules/overlapping_encode_buffers"
	"github.com/system-inc/cohere/internal/go_language/rules/oversized_shift"
	"github.com/system-inc/cohere/internal/go_language/rules/print_of_sprintf"
	"github.com/system-inc/cohere/internal/go_language/rules/range_over_rune_conversion"
	"github.com/system-inc/cohere/internal/go_language/rules/range_over_string_directly"
	"github.com/system-inc/cohere/internal/go_language/rules/receiver_name"
	"github.com/system-inc/cohere/internal/go_language/rules/redundant_assertion_nil_check"
	"github.com/system-inc/cohere/internal/go_language/rules/redundant_canonical_header_key"
	"github.com/system-inc/cohere/internal/go_language/rules/redundant_control_flow"
	"github.com/system-inc/cohere/internal/go_language/rules/redundant_make_arguments"
	"github.com/system-inc/cohere/internal/go_language/rules/redundant_nil_check_around_loop"
	"github.com/system-inc/cohere/internal/go_language/rules/redundant_nil_check_on_length"
	"github.com/system-inc/cohere/internal/go_language/rules/redundant_slice_length"
	"github.com/system-inc/cohere/internal/go_language/rules/redundant_sprintf_of_string"
	"github.com/system-inc/cohere/internal/go_language/rules/regular_expression_match_in_loop"
	"github.com/system-inc/cohere/internal/go_language/rules/regular_expression_raw_string"
	"github.com/system-inc/cohere/internal/go_language/rules/removed_user_directory"
	"github.com/system-inc/cohere/internal/go_language/rules/repeated_if_else_condition"
	"github.com/system-inc/cohere/internal/go_language/rules/replace_zero_count"
	"github.com/system-inc/cohere/internal/go_language/rules/reversed_errors_is_arguments"
	"github.com/system-inc/cohere/internal/go_language/rules/self_assignment"
	"github.com/system-inc/cohere/internal/go_language/rules/separate_declaration_and_assignment"
	"github.com/system-inc/cohere/internal/go_language/rules/shell_command_as_program"
	"github.com/system-inc/cohere/internal/go_language/rules/single_append_concatenation"
	"github.com/system-inc/cohere/internal/go_language/rules/single_argument_append"
	"github.com/system-inc/cohere/internal/go_language/rules/single_case_select"
	"github.com/system-inc/cohere/internal/go_language/rules/sliding_copy"
	"github.com/system-inc/cohere/internal/go_language/rules/sort_helper_call"
	"github.com/system-inc/cohere/internal/go_language/rules/sort_slice_on_non_slice"
	"github.com/system-inc/cohere/internal/go_language/rules/spaced_compiler_directive"
	"github.com/system-inc/cohere/internal/go_language/rules/spinning_empty_loop"
	"github.com/system-inc/cohere/internal/go_language/rules/struct_conversion_by_field_copy"
	"github.com/system-inc/cohere/internal/go_language/rules/swapped_seek_arguments"
	"github.com/system-inc/cohere/internal/go_language/rules/test_failure_in_goroutine"
	"github.com/system-inc/cohere/internal/go_language/rules/time_since"
	"github.com/system-inc/cohere/internal/go_language/rules/time_until"
	"github.com/system-inc/cohere/internal/go_language/rules/timer_reset_result_used"
	"github.com/system-inc/cohere/internal/go_language/rules/type_switch_bound_value"
	"github.com/system-inc/cohere/internal/go_language/rules/typed_nil_interface_comparison"
	"github.com/system-inc/cohere/internal/go_language/rules/unbuffered_signal_channel"
	"github.com/system-inc/cohere/internal/go_language/rules/uncalled_deferred_function"
	"github.com/system-inc/cohere/internal/go_language/rules/unchanging_loop_condition"
	"github.com/system-inc/cohere/internal/go_language/rules/unconditional_loop_exit"
	"github.com/system-inc/cohere/internal/go_language/rules/unencodable_binary_value"
	"github.com/system-inc/cohere/internal/go_language/rules/unexiting_test_main"
	"github.com/system-inc/cohere/internal/go_language/rules/unnecessary_blank_identifier"
	"github.com/system-inc/cohere/internal/go_language/rules/unnecessary_sprint"
	"github.com/system-inc/cohere/internal/go_language/rules/unobserved_append"
	"github.com/system-inc/cohere/internal/go_language/rules/unreachable_type_case"
	"github.com/system-inc/cohere/internal/go_language/rules/unread_assigned_value"
	"github.com/system-inc/cohere/internal/go_language/rules/unsupported_marshal_type"
	"github.com/system-inc/cohere/internal/go_language/rules/untrappable_signal"
	"github.com/system-inc/cohere/internal/go_language/rules/unused_code"
	"github.com/system-inc/cohere/internal/go_language/rules/wait_group_add_in_goroutine"
	"github.com/system-inc/cohere/internal/go_language/rules/yoda_condition"
)

// ruledStylecheck is the ST checks ruled on, written out here rather than read from the registry's own
// table, so a check added to or dropped from that table by mistake fails the test.
var ruledStylecheck = []string{
	"ST1001", "ST1006", "ST1008", "ST1011", "ST1012", "ST1013", "ST1016", "ST1017", "ST1018", "ST1019",
}

// portedStylecheck is each ST check switched to its port, with the port, written out here rather than read from
// ports, so a line dropped from or wrongly mapped in that table fails TestEveryPortedStylecheckRunsItsPort: a test
// that read ports would expect whatever the table says and pass with the original back in place. One check a line.
var portedStylecheck = []struct {
	name string
	port *analysis.Analyzer
}{
	{"ST1001", dot_import.Analyzer},
	{"ST1006", receiver_name.Analyzer},
	{"ST1008", misplaced_error_result.Analyzer},
	{"ST1011", duration_unit_suffix.Analyzer},
	{"ST1012", error_variable_name.Analyzer},
	{"ST1013", http_status_literal.Analyzer},
	{"ST1016", inconsistent_receiver_name.Analyzer},
	{"ST1017", yoda_condition.Analyzer},
	{"ST1018", invisible_character.Analyzer},
	{"ST1019", duplicate_import.Analyzer},
}

// portedStaticcheck is each of staticcheck's SA and S checks switched to its port, with the port, written out here
// rather than read from ports, so a line dropped from or wrongly mapped in that table fails
// TestEveryPortedStaticcheckRunsItsPort: a test that read ports would expect whatever the table says and pass with the
// original back in place. One check a line; each family's switch adds its own lines.
var portedStaticcheck = []struct {
	name string
	port *analysis.Analyzer
}{
	{"S1000", single_case_select.Analyzer},
	{"S1001", loop_copy.Analyzer},
	{"S1002", boolean_constant_comparison.Analyzer},
	{"S1003", index_compared_as_contains.Analyzer},
	{"S1004", bytes_compare_equality.Analyzer},
	{"S1005", unnecessary_blank_identifier.Analyzer},
	{"S1006", infinite_loop_condition.Analyzer},
	{"S1007", regular_expression_raw_string.Analyzer},
	{"S1008", boolean_return_of_condition.Analyzer},
	{"S1009", redundant_nil_check_on_length.Analyzer},
	{"S1010", redundant_slice_length.Analyzer},
	{"S1011", single_append_concatenation.Analyzer},
	{"S1012", time_since.Analyzer},
	{"S1016", struct_conversion_by_field_copy.Analyzer},
	{"S1017", manual_trim.Analyzer},
	{"S1018", sliding_copy.Analyzer},
	{"S1019", redundant_make_arguments.Analyzer},
	{"S1020", redundant_assertion_nil_check.Analyzer},
	{"S1021", separate_declaration_and_assignment.Analyzer},
	{"S1023", redundant_control_flow.Analyzer},
	{"S1024", time_until.Analyzer},
	{"S1025", redundant_sprintf_of_string.Analyzer},
	{"S1028", errors_new_of_sprintf.Analyzer},
	{"S1029", range_over_string_directly.Analyzer},
	{"S1030", buffer_string_conversion.Analyzer},
	{"S1031", redundant_nil_check_around_loop.Analyzer},
	{"S1032", sort_helper_call.Analyzer},
	{"S1033", guarded_delete.Analyzer},
	{"S1034", type_switch_bound_value.Analyzer},
	{"S1035", redundant_canonical_header_key.Analyzer},
	{"S1036", guarded_map_access.Analyzer},
	{"S1037", elaborate_sleep.Analyzer},
	{"S1038", print_of_sprintf.Analyzer},
	{"S1039", unnecessary_sprint.Analyzer},
	{"S1040", assertion_to_own_type.Analyzer},
	{"SA1000", invalid_regular_expression.Analyzer},
	{"SA1001", invalid_template.Analyzer},
	{"SA1002", invalid_time_layout.Analyzer},
	{"SA1003", unencodable_binary_value.Analyzer},
	{"SA1004", nanosecond_sleep.Analyzer},
	{"SA1005", shell_command_as_program.Analyzer},
	{"SA1006", dynamic_printf_format.Analyzer},
	{"SA1007", invalid_url.Analyzer},
	{"SA1008", non_canonical_header_key.Analyzer},
	{"SA1010", find_all_zero_limit.Analyzer},
	{"SA1011", invalid_utf8_cut_set.Analyzer},
	{"SA1012", nil_context_argument.Analyzer},
	{"SA1013", swapped_seek_arguments.Analyzer},
	{"SA1014", non_pointer_unmarshal.Analyzer},
	{"SA1015", leaky_time_tick.Analyzer},
	{"SA1016", untrappable_signal.Analyzer},
	{"SA1017", unbuffered_signal_channel.Analyzer},
	{"SA1018", replace_zero_count.Analyzer},
	{"SA1019", deprecated_use.Analyzer},
	{"SA1020", invalid_listen_address.Analyzer},
	{"SA1021", ip_compared_as_bytes.Analyzer},
	{"SA1023", modified_writer_buffer.Analyzer},
	{"SA1024", duplicate_trim_character.Analyzer},
	{"SA1025", timer_reset_result_used.Analyzer},
	{"SA1026", unsupported_marshal_type.Analyzer},
	{"SA1027", misaligned_atomic_field.Analyzer},
	{"SA1028", sort_slice_on_non_slice.Analyzer},
	{"SA1029", inappropriate_context_key.Analyzer},
	{"SA1030", invalid_string_conversion_argument.Analyzer},
	{"SA1031", overlapping_encode_buffers.Analyzer},
	{"SA1032", reversed_errors_is_arguments.Analyzer},
	{"SA2000", wait_group_add_in_goroutine.Analyzer},
	{"SA2001", empty_critical_section.Analyzer},
	{"SA2002", test_failure_in_goroutine.Analyzer},
	{"SA2003", deferred_lock_after_lock.Analyzer},
	{"SA3000", unexiting_test_main.Analyzer},
	{"SA3001", assigned_benchmark_iterations.Analyzer},
	{"SA4000", identical_operands.Analyzer},
	{"SA4001", ineffective_copy.Analyzer},
	{"SA4003", extreme_comparison.Analyzer},
	{"SA4004", unconditional_loop_exit.Analyzer},
	{"SA4005", ineffective_field_assignment.Analyzer},
	{"SA4006", unread_assigned_value.Analyzer},
	{"SA4008", unchanging_loop_condition.Analyzer},
	{"SA4009", argument_overwritten_before_use.Analyzer},
	{"SA4010", unobserved_append.Analyzer},
	{"SA4011", ineffective_break.Analyzer},
	{"SA4012", nan_comparison.Analyzer},
	{"SA4013", double_negation.Analyzer},
	{"SA4014", repeated_if_else_condition.Analyzer},
	{"SA4015", math_on_converted_integer.Analyzer},
	{"SA4016", ineffective_bitwise_operation.Analyzer},
	{"SA4017", discarded_pure_call.Analyzer},
	{"SA4018", self_assignment.Analyzer},
	{"SA4019", duplicate_build_constraint.Analyzer},
	{"SA4020", unreachable_type_case.Analyzer},
	{"SA4021", single_argument_append.Analyzer},
	{"SA4022", address_compared_to_nil.Analyzer},
	{"SA4023", typed_nil_interface_comparison.Analyzer},
	{"SA4024", negative_length_comparison.Analyzer},
	{"SA4025", integer_division_to_zero.Analyzer},
	{"SA4026", negative_zero_float.Analyzer},
	{"SA4027", ineffective_url_query_modification.Analyzer},
	{"SA4028", modulo_by_one.Analyzer},
	{"SA4029", ineffective_sort.Analyzer},
	{"SA4030", ineffective_random_integer.Analyzer},
	{"SA4031", never_nil_comparison.Analyzer},
	{"SA4032", impossible_target_comparison.Analyzer},
	{"SA5000", nil_map_assignment.Analyzer},
	{"SA5001", early_deferred_close.Analyzer},
	{"SA5002", spinning_empty_loop.Analyzer},
	{"SA5003", defer_in_infinite_loop.Analyzer},
	{"SA5004", empty_select_default.Analyzer},
	{"SA5005", cyclic_finalizer.Analyzer},
	{"SA5007", infinite_recursion.Analyzer},
	{"SA5008", invalid_struct_tag.Analyzer},
	{"SA5010", impossible_type_assertion.Analyzer},
	{"SA5012", odd_slice_argument.Analyzer},
	{"SA6000", regular_expression_match_in_loop.Analyzer},
	{"SA6001", hoisted_map_key_conversion.Analyzer},
	{"SA6002", non_pointer_pool_value.Analyzer},
	{"SA6003", range_over_rune_conversion.Analyzer},
	{"SA6005", case_insensitive_comparison.Analyzer},
	{"SA6006", byte_slice_write_string.Analyzer},
	{"SA9001", defer_in_channel_range_loop.Analyzer},
	{"SA9002", non_octal_file_mode.Analyzer},
	{"SA9004", constant_group_type.Analyzer},
	{"SA9005", marshaled_struct_without_exported_fields.Analyzer},
	{"SA9006", oversized_shift.Analyzer},
	{"SA9007", removed_user_directory.Analyzer},
	{"SA9008", failed_type_assertion_read.Analyzer},
	{"SA9009", spaced_compiler_directive.Analyzer},
	{"SA9010", uncalled_deferred_function.Analyzer},
}

// staticcheckAnalyzers is every SA and S check staticcheck runs by default, in its order, which is the order
// they follow the x/tools passes in, each as the registry runs it: its port when ports holds one.
func staticcheckAnalyzers() []*analysis.Analyzer {
	analyzers := []*analysis.Analyzer{}
	for _, wrapped := range slices.Concat(staticcheck.Analyzers, simple.Analyzers) {
		if wrapped.Doc != nil && wrapped.Doc.NonDefault || duplicatesOfVet[wrapped.Analyzer.Name] != "" {
			continue
		}
		analyzers = append(analyzers, portOrOriginal(wrapped.Analyzer, ports).analyzer)
	}
	return analyzers
}

// stylecheckAnalyzers is the ruled ST checks, in stylecheck's order, which is the order they follow the SA
// and S checks in, each as the registry runs it: its port when ports holds one.
func stylecheckAnalyzers() []*analysis.Analyzer {
	analyzers := []*analysis.Analyzer{}
	for _, wrapped := range stylecheck.Analyzers {
		if slices.Contains(ruledStylecheck, wrapped.Analyzer.Name) {
			analyzers = append(analyzers, portOrOriginal(wrapped.Analyzer, ports).analyzer)
		}
	}
	return analyzers
}

// TestStaticcheckFollowsTheToolsPasses holds the registry, after the x/tools passes, to every default SA
// and S check, then the ruled ST checks, then U1000 as our port, then the house rules, and nothing else, which
// also keeps out every QF check, since a quick fix is not a finding.
func TestStaticcheckFollowsTheToolsPasses(test *testing.T) {
	test.Parallel()
	offset := len(vet.Suite) + 2
	checks := staticcheckAnalyzers()
	expectBlock(test, offset, checks, rule.OriginStaticcheck)
	styleChecks := stylecheckAnalyzers()
	expectBlock(test, offset+len(checks), styleChecks, rule.OriginStaticcheck)

	unusedIndex := offset + len(checks) + len(styleChecks)
	expectedCount := unusedIndex + 1 + len(House())
	if len(registry) != expectedCount {
		test.Fatalf("the registry has %d rules, expected %d", len(registry), expectedCount)
	}
	expectedUnused := rule.Rule{
		Name:         "cohere-go/U1000",
		Origin:       rule.OriginStaticcheck,
		UpstreamName: "U1000",
		TypeAware:    true,
		Analyzer:     unused_code.Analyzer,
		MergeIfAll:   true,
	}
	// reflect.DeepEqual because ConfiguredBy is a slice, which leaves rule.Rule without ==.
	if unusedRule := registry[unusedIndex]; !reflect.DeepEqual(unusedRule, expectedUnused) {
		test.Errorf("rule %d is %+v, expected %+v", unusedIndex, unusedRule, expectedUnused)
	}
	for index, houseRule := range House() {
		registeredRule := registry[unusedIndex+1+index]
		if registeredRule.Name != houseRule.Name || registeredRule.Origin != rule.OriginHouse {
			test.Errorf("rule %d is %q (%s), expected the house rule %q", unusedIndex+1+index, registeredRule.Name,
				registeredRule.Origin, houseRule.Name)
		}
	}
}

// TestU1000RunsThePort holds the U1000 rule to cohere's port, under the original's name, so its settings, its docs
// and every //cohere:ignore naming it read as they did when it ran staticcheck's original, which is now the oracle
// the port's own tests hold it to.
func TestU1000RunsThePort(test *testing.T) {
	test.Parallel()
	registeredRule, found := registeredRuleNamed("cohere-go/U1000")
	if !found {
		test.Fatal("the registry holds no cohere-go/U1000")
	}
	if registeredRule.Analyzer != unused_code.Analyzer {
		test.Errorf("cohere-go/U1000 runs another analyzer named %q, not unused_code.Analyzer, cohere's port",
			registeredRule.Analyzer.Name)
	}
	if registeredRule.UpstreamName != "U1000" || registeredRule.Origin != rule.OriginStaticcheck ||
		!registeredRule.TypeAware {
		test.Errorf("cohere-go/U1000 is %+v, expected upstream U1000, origin staticcheck and type aware",
			registeredRule)
	}
}

// TestEveryPortedStylecheckRunsItsPort holds each switched ST check to its port: the registered rule under the
// check's name runs the port's own analyzer, and not stylecheck's original, which the switch replaced.
func TestEveryPortedStylecheckRunsItsPort(test *testing.T) {
	test.Parallel()
	originals := map[string]*analysis.Analyzer{}
	for _, wrapped := range stylecheck.Analyzers {
		originals[wrapped.Analyzer.Name] = wrapped.Analyzer
	}
	for _, ported := range portedStylecheck {
		registeredRule, found := registeredRuleNamed(rule.Namespace + ported.name)
		if !found {
			test.Errorf("%s%s is not registered", rule.Namespace, ported.name)
			continue
		}
		original, named := originals[ported.name]
		switch {
		case !named:
			test.Errorf("stylecheck names no check %s, so there is no original for its port to replace", ported.name)
		case registeredRule.Analyzer == original:
			test.Errorf("%s runs stylecheck's original, where its port was switched in", registeredRule.Name)
		case registeredRule.Analyzer != ported.port:
			test.Errorf("%s runs %q, where its port's own analyzer was expected", registeredRule.Name,
				registeredRule.Analyzer.Name)
		}
	}
}

// mergedIfAll is every registered rule whose finding stands, where builds differ, only if every build with a say on
// its file reports it, written out here rather than read from staticcheck's documentation, so a strategy the registry
// drops, or a port that stops merging as its original does, fails TestExactlyTheMergeIfAllChecksMergeIfAll. They are
// the registered checks whose documentation says MergeIfAll, and U1000, which staticcheck's runner merges that way by
// hand. One check a line.
var mergedIfAll = []string{
	"S1001",
	"S1002",
	"S1011",
	"S1016",
	"S1019",
	"S1025",
	"S1031",
	"S1039",
	"S1040",
	"SA4003",
	"SA4004",
	"SA4006",
	"SA4008",
	"SA4010",
	"SA4014",
	"SA4015",
	"SA4017",
	"SA4020",
	"SA9005",
	"SA9010",
	"U1000",
}

// TestExactlyTheMergeIfAllChecksMergeIfAll holds the registry's merge strategies to staticcheck's, both ways: every
// check mergedIfAll names merges if all, a port as its original, and every other rule merges if any.
func TestExactlyTheMergeIfAllChecksMergeIfAll(test *testing.T) {
	test.Parallel()
	var merged []string
	for _, registered := range registry {
		if registered.MergeIfAll {
			merged = append(merged, strings.TrimPrefix(registered.Name, rule.Namespace))
		}
	}
	slices.Sort(merged)
	if !slices.Equal(merged, mergedIfAll) {
		test.Errorf("the rules that merge if all are %v, where %v were expected", merged, mergedIfAll)
	}
}

// TestEveryPortedStaticcheckRunsItsPort holds each switched SA or S check to its port: the registered rule under the
// check's name runs the port's own analyzer, and not staticcheck's original, which the switch replaced.
func TestEveryPortedStaticcheckRunsItsPort(test *testing.T) {
	test.Parallel()
	originals := map[string]*analysis.Analyzer{}
	for _, wrapped := range slices.Concat(staticcheck.Analyzers, simple.Analyzers) {
		originals[wrapped.Analyzer.Name] = wrapped.Analyzer
	}
	for _, ported := range portedStaticcheck {
		registeredRule, found := registeredRuleNamed(rule.Namespace + ported.name)
		if !found {
			test.Errorf("%s%s is not registered", rule.Namespace, ported.name)
			continue
		}
		original, named := originals[ported.name]
		switch {
		case !named:
			test.Errorf("staticcheck names no check %s, so there is no original for its port to replace", ported.name)
		case registeredRule.Analyzer == original:
			test.Errorf("%s runs staticcheck's original, where its port was switched in", registeredRule.Name)
		case registeredRule.Analyzer != ported.port:
			test.Errorf("%s runs %q, where its port's own analyzer was expected", registeredRule.Name,
				registeredRule.Analyzer.Name)
		}
	}
}

// TestExactlyTheRuledStylecheckChecksAreRegistered holds the ST rules to the ruling, both ways: every ruled
// check is registered, and no other ST check is, the ruled-off ST1003 and ST1005 above all.
func TestExactlyTheRuledStylecheckChecksAreRegistered(test *testing.T) {
	test.Parallel()
	registeredStylecheck := []string{}
	for _, registeredRule := range registry {
		if strings.HasPrefix(registeredRule.UpstreamName, "ST") {
			registeredStylecheck = append(registeredStylecheck, registeredRule.UpstreamName)
		}
	}
	slices.Sort(registeredStylecheck)
	if !slices.Equal(registeredStylecheck, ruledStylecheck) {
		test.Errorf("the registered ST checks are %q, expected exactly %q", registeredStylecheck, ruledStylecheck)
	}
}

// TestNoDefaultOffSaOrSCheckIsRegistered holds the registry to staticcheck's own defaults for SA and S: a
// check its documentation marks NonDefault stays off until it is ruled on. SA9003 is named, so the test
// cannot pass by staticcheck marking nothing.
func TestNoDefaultOffSaOrSCheckIsRegistered(test *testing.T) {
	test.Parallel()
	nonDefault := []string{}
	for _, wrapped := range slices.Concat(staticcheck.Analyzers, simple.Analyzers) {
		if wrapped.Doc != nil && wrapped.Doc.NonDefault {
			nonDefault = append(nonDefault, wrapped.Analyzer.Name)
		}
	}
	if !slices.Contains(nonDefault, "SA9003") {
		test.Errorf("staticcheck's default-off SA and S checks are %q, which no longer holds SA9003", nonDefault)
	}
	for _, code := range nonDefault {
		if _, found := registeredRuleNamed(rule.Namespace + code); found {
			test.Errorf("%s is registered, and staticcheck leaves it off by default", code)
		}
	}
}

// ST1015 judges a misplaced default the way the house rule consistency-require-default-last does, so it stays out
// of the registry while that rule is in the house, and a misplaced default is one finding, not two.
func TestStylecheckLeavesTheDefaultClauseToTheHouseRule(test *testing.T) {
	test.Parallel()
	for _, registered := range All() {
		if registered.Name == rule.Namespace+"ST1015" {
			test.Fatalf("%s is registered beside cohere-go/consistency-require-default-last, which judges the same "+
				"default", registered.Name)
		}
	}
}
