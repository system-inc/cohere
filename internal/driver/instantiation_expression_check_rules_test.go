//go:build cohere_rules

package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// An instantiation expression in a value position is read as a value by adamic/no-value-class-key, so the type check
// that runs after the walk reports no error for correct code (#5w2j78c, #hd4yar8).
//
// `Field<FieldNameType>` and `memo(Row<RowType>)` hand a generic function its type arguments. Asked for as a type, the
// checker resolves `Field` as a type, fails, and records TS2749 in the file's diagnostics, which the type check then
// reports whenever the walk reached the file first. COHERE_TEST_HOLD_EARLY_CHECK holds the early check until the walk
// is over, so that order is taken every time, and `--single-threaded` puts every file on the one checker the rule
// asked. Judging the expression as a type again fails this every time.
func TestAnInstantiationExpressionTheRuleReadsRaisesNoTypeError(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	write := func(name string, contents string) {
		test.Helper()
		path := filepath.Join(root, name)
		if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
			test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	write(
		"tsconfig.json",
		`{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",`+
			`"moduleResolution":"bundler"},"include":["source"]}`,
	)
	write("Cohere.ts", settings_fixture.CohereTypeScript(`{"rules":{"adamic/no-value-class-key":"error"}}`))
	write("package.json", `{"name":"fixture","private":true,"type":"module"}`)
	write(".gitignore", ".cache/\nnode_modules/\n")
	write("source/form.ts", "export type FieldNameType = 'name' | 'email';\n"+
		"export function Field<Name extends string>(name: Name): Name {\n    return name;\n}\n"+
		"export const form = { Field: Field<FieldNameType> };\n")
	write("source/table.ts", "export type RowType = { readonly id: string };\n"+
		"function memo<Component>(component: Component): Component {\n    return component;\n}\n"+
		"function Row<Value>(value: Value): Value {\n    return value;\n}\n"+
		"export const MemoRow = memo(Row<RowType>);\n")

	// The exit is not asked: the fixture's files are not formatted, which says nothing about the types.
	output, _ := runCohereInProcessWithEnvironment(test, root,
		[]string{"COHERE_TEST_HOLD_EARLY_CHECK=1"},
		"--no-fix", "--single-threaded",
	)

	if strings.Contains(output, "TS2749") {
		test.Fatalf("the rule's read of an instantiation expression raised TS2749 on correct code:\n%s", output)
	}
	// These prove the run type-checked both files and walked them with the rule, rather than passing by doing neither.
	if !strings.Contains(output, "types: 0 diagnostics over 2 files") {
		test.Fatalf("the types phase did not report 0 diagnostics over both files:\n%s", output)
	}
	if !strings.Contains(output, "lint: 0 findings") || !strings.Contains(output, "over 2 files") {
		test.Fatalf("the lint phase did not walk both files:\n%s", output)
	}
}
