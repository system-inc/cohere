package adamic

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// runAdamicWithErrorLibrary is runAdamic with es2026's error library beside es2024's, where lib declares
// `Error.isError`, and with exactOptionalPropertyTypes as exactOptional says.
func runAdamicWithErrorLibrary[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	source string,
	exactOptional bool,
) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithSetup(test, subject, map[string]string{"Case.ts": source}, "Case.ts",
		func(directory string) {
			writeAdamicSupport(test)(directory)
			configuration := strings.Replace(adamicConfiguration, `"lib": ["es2024"]`,
				`"lib": ["es2024", "es2026.error"]`, 1)
			if !exactOptional {
				configuration = strings.Replace(configuration, `"exactOptionalPropertyTypes": true`,
					`"exactOptionalPropertyTypes": false`, 1)
			}
			if !strings.Contains(configuration, "es2026.error") ||
				exactOptional != strings.Contains(configuration, `"exactOptionalPropertyTypes": true`) {
				test.Fatal("adamicConfiguration no longer names its lib and options as this setup expects")
			}
			path := filepath.Join(directory, "tsconfig.json")
			if writeError := os.WriteFile(path, []byte(configuration), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
		})
}

// codedErrorInterface is a claim that adds one optional field, code, to Error.
const codedErrorInterface = "interface CodedErrorInterface extends Error {\n    code?: string;\n}\n"

// codedBranch tests code absent or a string, the branch for CodedErrorInterface's one field.
const codedBranch = "(!('code' in value) || typeof value.code === 'string')"

// branchWithUndefined is isSystemErrorBranches' template for a field absent, undefined or its type.
const branchWithUndefined = "!('%s' in value) || value.%s === undefined || typeof value.%s === '%t'"

// isCodedErrorReturning is a predicate claiming CodedErrorInterface whose body returns expression.
func isCodedErrorReturning(expression string) string {
	return codedErrorInterface +
		"export function isCodedError(value: unknown): value is CodedErrorInterface {\n" +
		"    return " + expression + ";\n}\n"
}

// systemErrorInterface is the shape of a Node system error: four optional fields added to Error.
const systemErrorInterface = "interface SystemErrorInterface extends Error {\n" +
	"    errno?: number;\n    code?: string;\n    path?: string;\n    syscall?: string;\n}\n"

// isSystemErrorBranches is a predicate claiming SystemErrorInterface that tests each field by branch, a template
// with `%s` for the field and `%t` for its type.
func isSystemErrorBranches(branch string) string {
	fields := [][2]string{{"errno", "number"}, {"code", "string"}, {"path", "string"}, {"syscall", "string"}}
	tests := []string{"Error.isError(value)"}
	for _, field := range fields {
		tests = append(tests, "("+strings.ReplaceAll(strings.ReplaceAll(branch, "%s", field[0]), "%t", field[1])+")")
	}
	return systemErrorInterface +
		"export function isSystemError(value: unknown): value is SystemErrorInterface {\n" +
		"    return " + strings.Join(tests, " &&\n        ") + ";\n}\n"
}

// TestNoTypePredicateProvesErrorIsErrorWithItsFields: #fx409cc 3.3. `Error.isError` proves Error, and one branch per
// field a claim adds proves each, both ways, when its tests accept exactly the field's declared type with the field
// absent.
func TestNoTypePredicateProvesErrorIsErrorWithItsFields(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source        string
		exactOptional bool
	}{
		"Error.isError alone": {
			source:        "export function isError(value: unknown): value is Error { return Error.isError(value); }",
			exactOptional: true,
		},
		"one field, absent or its type": {
			source:        isCodedErrorReturning("Error.isError(value) && " + codedBranch),
			exactOptional: true,
		},
		"four fields, absent or their types": {
			source:        isSystemErrorBranches("!('%s' in value) || typeof value.%s === '%t'"),
			exactOptional: true,
		},
		// Without exactOptionalPropertyTypes an optional field may hold undefined, so the branch accepts it.
		"four fields, absent, undefined or their types, with optional undefined": {
			source:        isSystemErrorBranches(branchWithUndefined),
			exactOptional: false,
		},
		"a field that may be null": {
			source: "interface NullableErrorInterface extends Error {\n    detail?: string | null;\n}\n" +
				"export function isNullableError(value: unknown): value is NullableErrorInterface {\n" +
				"    return Error.isError(value) &&\n" +
				"        (!('detail' in value) || value.detail === null || typeof value.detail === 'string');\n}\n",
			exactOptional: true,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if sourceErrors := runAdamicWithErrorLibrary(test, predicateCompileProbe, fixture.source,
				fixture.exactOptional).MessageIds(); len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			rule_testing.ExpectClean(test,
				runAdamicWithErrorLibrary(test, NoTypePredicate, fixture.source, fixture.exactOptional))
		})
	}
}

// TestNoTypePredicateRefusesErrorFieldsOutsideTheRuling: each way a claim or its branches fall short.
func TestNoTypePredicateRefusesErrorFieldsOutsideTheRuling(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source        string
		exactOptional bool
	}{
		"a required added member": {
			source: "interface CodedErrorInterface extends Error {\n    code: string;\n}\n" +
				"export function isCodedError(value: unknown): value is CodedErrorInterface {\n" +
				"    return Error.isError(value) && (!('code' in value) || typeof value.code === 'string');\n}\n",
			exactOptional: true,
		},
		"an untested added member": {
			source: "interface CodedErrorInterface extends Error {\n    code?: string;\n    errno?: number;\n}\n" +
				"export function isCodedError(value: unknown): value is CodedErrorInterface {\n" +
				"    return Error.isError(value) && (!('code' in value) || typeof value.code === 'string');\n}\n",
			exactOptional: true,
		},
		// Under exactOptionalPropertyTypes a present undefined isn't a string, so accepting it widens the field.
		"undefined accepted where the option rules it out": {
			source:        isSystemErrorBranches(branchWithUndefined),
			exactOptional: true,
		},
		// Without the option a present undefined is the field's, and a branch answering false for it lies.
		"undefined refused where the field holds it": {
			source:        isCodedErrorReturning("Error.isError(value) && " + codedBranch),
			exactOptional: false,
		},
		"a branch that never accepts the field absent": {
			source:        isCodedErrorReturning("Error.isError(value) && typeof value.code === 'string'"),
			exactOptional: true,
		},
		"a branch whose type is narrower than the field's": {
			source: "interface CodedErrorInterface extends Error {\n    code?: string | number;\n}\n" +
				"export function isCodedError(value: unknown): value is CodedErrorInterface {\n" +
				"    return Error.isError(value) && (!('code' in value) || typeof value.code === 'string');\n}\n",
			exactOptional: true,
		},
		"a test on a field the claim doesn't add": {
			source: isCodedErrorReturning("Error.isError(value) && " + codedBranch + " && " +
				"(!('errno' in value) || typeof value.errno === 'number')"),
			exactOptional: true,
		},
		"a field tested in two branches": {
			source:        isCodedErrorReturning("Error.isError(value) && " + codedBranch + " && " + codedBranch),
			exactOptional: true,
		},
		// Each branch must test one field: crossed, each field is absent only when the other is its type.
		"branches each testing two fields": {
			source: "interface CodedErrorInterface extends Error {\n    code?: string;\n    errno?: number;\n}\n" +
				"export function isCodedError(value: unknown): value is CodedErrorInterface {\n" +
				"    return Error.isError(value) && (!('code' in value) || typeof value.errno === 'number') &&\n" +
				"        (!('errno' in value) || typeof value.code === 'string');\n}\n",
			exactOptional: true,
		},
		// The ruling is Error.isError's: another built-in predicate's claim with fields added stays reported.
		"a field added to ArrayBuffer.isView's claim": {
			source: "interface TaggedViewInterface extends ArrayBufferView {\n    tag?: string;\n}\n" +
				"export function isTaggedView(value: unknown): value is TaggedViewInterface {\n" +
				"    return ArrayBuffer.isView(value) && (!('tag' in value) || typeof value.tag === 'string');\n}\n",
			exactOptional: true,
		},
		"a claim that is a union of two errors": {
			source: "interface FirstErrorInterface extends Error {\n    code?: string;\n}\n" +
				"interface SecondErrorInterface extends Error {\n    code?: string;\n}\n" +
				"export function isCodedError(\n    value: unknown,\n" +
				"): value is FirstErrorInterface | SecondErrorInterface {\n" +
				"    return Error.isError(value) && (!('code' in value) || typeof value.code === 'string');\n}\n",
			exactOptional: true,
		},
		"Error's own member narrowed": {
			source: "interface NamedErrorInterface extends Error {\n    name: 'NamedError';\n}\n" +
				"export function isNamedError(value: unknown): value is NamedErrorInterface {\n" +
				"    return Error.isError(value) && (!('name' in value) || typeof value.name === 'string');\n}\n",
			exactOptional: true,
		},
		"a typeof object branch": {
			source: "interface DetailErrorInterface extends Error {\n    detail?: object | null;\n}\n" +
				"export function isDetailError(value: unknown): value is DetailErrorInterface {\n" +
				"    return Error.isError(value) && (!('detail' in value) || typeof value.detail === 'object');\n}\n",
			exactOptional: true,
		},
		// The look-alike's own claim is proven, so only the predicate built on it is judged here.
		"an isError look-alike": {
			source: "const Errors = { isError(value: unknown): value is Error { return value instanceof Error; } };\n" +
				isCodedErrorReturning("Errors.isError(value) && "+codedBranch),
			exactOptional: true,
		},
		"a claim that is a union": {
			source: "interface CodedErrorInterface extends Error {\n    code?: string;\n}\n" +
				"export function isCodedError(value: unknown): value is CodedErrorInterface | string {\n" +
				"    return Error.isError(value) && (!('code' in value) || typeof value.code === 'string');\n}\n",
			exactOptional: true,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamicWithErrorLibrary(test, NoTypePredicate, fixture.source, fixture.exactOptional)
			rule_testing.ExpectFindings(test, result, "unprovenPredicate")
		})
	}
	test.Run("Error.isError where the target's lib doesn't declare it", func(test *testing.T) {
		test.Parallel()
		result := runAdamic(test, NoTypePredicate,
			"export function isError(value: unknown): value is Error { return Error.isError(value); }")
		rule_testing.ExpectFindings(test, result, "unprovenPredicate")
	})
}
